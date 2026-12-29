package go4wind

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCalls has the conversations in testdata/node-calls.txt, as the package for npm has them. A line that
// begins with > is a call, ? a question about it, = what a program answers, and < the result, or !
// an error. $DIR is a folder with the files below. The results are what Tailwind's own packages
// give, which reference/npm/calls.mjs compares with. UPDATE=1 writes them again: read the difference
// before you commit it.
func TestCalls(t *testing.T) {
	const file = "../testdata/node-calls.txt"
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	called := map[string]bool{}
	var now []string
	for i, part := range strings.Split(strings.TrimSpace(string(b)), "\n\n") {
		title, conversation, _ := strings.Cut(part, "\n")
		now = append(now, part)
		t.Run(strings.TrimPrefix(title, "# "), func(t *testing.T) {
			dir := t.TempDir()
			for name, text := range map[string]string{
				"index.html":          `<p class="flex p-1 text-brand md:hover:underline tab-2">`,
				"app.css":             "@import 'tailwindcss/utilities';\n@import './more.css';\n@theme { --color-brand: red }\n@plugin './plugin.js';\n",
				"more.css":            ".more { color: theme(--color-brand) }\n",
				"plugin.js":           "module.exports = ({ addUtilities }) => addUtilities({ '.tab-2': { 'tab-size': '2' } })\n",
				"tailwind.config.js":  "module.exports = { content: ['./*.html'] }\n",
				"old.css":             "@tailwind utilities;\n.x { @apply p-1 }\n",
				"ts/config.ts":        "import { a } from './a'\nexport default { a } satisfies object\n",
				"other.css":           ".other { top: 0 }\n",
				"ts/namespace.ts":     "namespace A { export const b = 1 }\n",
				"ts/a.ts":             "export const a: number = 1\n",
				"ts/tsconfig.json":    "{}",
				"ts/package.json":     `{ "name": "x" }`,
				"node_modules/x/x.js": "",
			} {
				path := filepath.Join(dir, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			real, err := filepath.EvalSymlinks(dir)
			if err != nil {
				t.Fatal(err)
			}
			inText, _ := json.Marshal(real) // on Windows a path has more characters as JSON
			folder := strings.Trim(string(inText), `"`)
			build := startStdio(t, Options{})
			said := []string{title}
			lines := strings.Split(conversation, "\n")
			id := 0
			for i := 0; i < len(lines); i++ {
				kind, text, _ := strings.Cut(lines[i], " ")
				if kind != ">" {
					t.Fatalf("no call, but %q", lines[i])
				}
				said = append(said, lines[i])
				id++
				name, args, _ := strings.Cut(text, " ")
				called[name] = true
				build.write(stdioRequest{ID: id, Call: name, Dir: real, Args: json.RawMessage(strings.ReplaceAll(args, "$DIR", folder))})
				for answered := false; !answered; {
					var answer struct {
						ID     int             `json:"id"`
						Find   json.RawMessage `json:"find"`
						Result json.RawMessage `json:"result"`
						Error  *stdioError     `json:"error"`
					}
					if err := json.Unmarshal(build.read(), &answer); err != nil || answer.ID != id {
						t.Fatal(answer.ID, err)
					}
					line := "< " + string(answer.Result)
					switch {
					case answer.Error != nil:
						text, _ := json.Marshal(answer.Error)
						line = "! " + string(text)
					case answer.Find != nil:
						line = "? " + string(answer.Find)
					}
					line = strings.ReplaceAll(strings.ReplaceAll(line, folder, "$DIR"), `$DIR\\`, "$DIR/")
					said = append(said, line)
					want := ""
					if i++; i < len(lines) {
						want = lines[i]
					}
					if os.Getenv("UPDATE") != "" && (want == "" || strings.HasPrefix(want, ">") || strings.HasPrefix(want, "=")) {
						i-- // the file has no result yet
					} else if line != want && os.Getenv("UPDATE") == "" {
						t.Errorf("%s\ngot  %s\nwant %s", said[len(said)-2], line, want)
					}
					if answered = answer.Find == nil; !answered {
						if i++; i == len(lines) || !strings.HasPrefix(lines[i], "= ") {
							t.Fatalf("no answer to %s", line)
						}
						said = append(said, lines[i])
						reply := stdioRequest{}
						if err := json.Unmarshal([]byte(strings.ReplaceAll(lines[i][2:], "$DIR", folder)), &reply); err != nil {
							t.Fatal(err)
						}
						reply.ID = id
						build.write(reply)
					}
				}
			}
			now[i] = strings.Join(said, "\n")
		})
	}
	for name := range nodeCalls {
		if !called[name] {
			t.Errorf("no conversation has the call %s", name)
		}
	}
	if os.Getenv("UPDATE") != "" {
		if err := os.WriteFile(file, []byte(strings.Join(now, "\n\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// TestStdioNesting asks for what tailwindcss/nesting does. TestNest in package tailwind has
// the stylesheets.
func TestStdioNesting(t *testing.T) {
	build := startStdio(t, Options{})
	for _, c := range []struct{ css, step, want string }{
		{".a { @apply x; &:hover { b: c } }", "all", ".a { @apply x; } .a:hover { b: c }"},
		{".a { @apply x; @screen md { b: c } }", "before", ".a { __apply: x; @media screen(md) { b: c } }"},
		{".a { __apply: x }", "after", ".a { @apply x }"},
		{".a { b: c }", "all", ""},
	} {
		a := build.ask(stdioRequest{CSS: c.css, Nesting: c.step, PostCSS: "8.5.26"})
		if a.Error != nil || a.Unchanged != (c.want == "") {
			t.Errorf("%s: %+v", c.css, a)
			continue
		}
		if c.want == "" {
			continue
		}
		var root postcssNode
		if err := json.Unmarshal(a.Root, &root); err != nil {
			t.Fatal(err)
		}
		if got := nodesText(root.Nodes, nil); got != c.want {
			t.Errorf("%s of %s\ngot  %s\nwant %s", c.step, c.css, got, c.want)
		}
	}
	if a := build.ask(stdioRequest{CSS: ".x { y: z }\n.a { :: { b: c } }", Nesting: "all"}); a.Error == nil || a.Error.Offset != 17 || a.Error.Reason != "Missed semicolon" {
		t.Errorf("%+v", a.Error)
	}
	if a := build.ask(stdioRequest{CSS: ".a {}", Nesting: "nope"}); a.Error == nil {
		t.Error("there is no step nope")
	}
}

// nodesText writes nodes as PostCSS would, for the few that TestStdioNesting has.
func nodesText(nodes []postcssNode, semicolon *bool) (css string) {
	for i, n := range nodes {
		raw := func(v *string) string {
			if v == nil {
				return " "
			}
			return *v
		}
		if n.Raws.Before != nil {
			css += *n.Raws.Before
		} else if i > 0 {
			css += " "
		}
		switch n.Type {
		case "decl":
			css += n.Prop + ": " + *n.Value
		case "atRule":
			css += "@" + n.Name + " " + *n.Params
		case "rule":
			css += *n.Selector
		}
		if n.Nodes != nil {
			css += " {" + nodesText(n.Nodes, n.Raws.Semicolon) + raw(n.Raws.After) + "}"
		} else if i < len(nodes)-1 || semicolon != nil && *semicolon {
			css += ";"
		}
	}
	return css
}

// TestStdioGiven builds with a config that the program has as an object.
func TestStdioGiven(t *testing.T) {
	build := startStdio(t, Options{})
	config := func(color string) *givenConfig {
		return &givenConfig{Link: 1, Config: json.RawMessage(`{"o": ["content", [{"o": ["raw", "text-brand p-1"]}], "theme", {"o": ["spacing", {"o": ["1", "1px"]}, "colors", {"o": ["brand", "` + color + `"]}]}, "corePlugins", {"o": ["preflight", false]}]}`)}
	}
	dir := t.TempDir()
	for _, color := range []string{"red", "red", "blue"} {
		a := build.ask(stdioRequest{CSS: "@tailwind utilities; .x { @apply text-brand }", Dir: dir, Given: config(color), Tailwind4: true})
		if a.Error != nil || a.Version == 4 || strings.Count(a.CSS, "color: "+color) != 2 && !strings.Contains(a.CSS, ".p-1") {
			t.Errorf("%s: %+v", color, a)
		}
	}
	// A stylesheet for Tailwind 4 is built with that
	if a := build.ask(stdioRequest{CSS: "@import 'tailwindcss';", Dir: dir, Given: config("red"), Tailwind4: true}); a.Version != 4 {
		t.Errorf("%+v", a)
	}
	if a := build.ask(stdioRequest{CSS: "@tailwind utilities;", Dir: dir, Given: &givenConfig{Config: json.RawMessage(`{"o": ["theme", {"f": 1}, "plugins", {"u": 1}, "content", "x", "presets", 5]}`)}, Tailwind4: true}); a.Error == nil {
		t.Error("that is no config")
	}
}
