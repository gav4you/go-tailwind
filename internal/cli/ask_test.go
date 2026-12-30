package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/go4wind"
)

// answers runs explain, find or theme in a folder.
func answers(t *testing.T, dir string, stdin io.Reader, args ...string) (status int, stdout, stderr string) {
	t.Helper()
	t.Chdir(dir)
	i := slices.IndexFunc(questions, func(q question) bool { return q.name == args[0] })
	var out, err bytes.Buffer
	status = questions[i].run(go4wind.Options{}, args[1:], stdin, &out, &err)
	return status, out.String(), err.String()
}

// projects writes files, whose names and texts are in turn.
func projects(t *testing.T, files ...string) (dir string) {
	t.Helper()
	dir = t.TempDir()
	for i := 0; i < len(files); i += 2 {
		path := filepath.Join(dir, filepath.FromSlash(files[i]))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(files[i+1]), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestQuestions(t *testing.T) {
	dir := projects(t,
		"one/go.mod", "module one\n",
		"one/input.css", `@import "tailwindcss"; @theme { --color-brand: #3f3cbb; --spacing: 5px }`,
		"one/pages/a.html", `<p class="card">`,
		"one/node_modules/cards/cards.css", `.card { color: red }`,
		"two/shop/input.css", `@import "tailwindcss"; @theme { --color-shop: #112233 }`,
		"two/shop/a.html", `<p>`,
		"two/blog/tailwind.config.js", `module.exports = { content: ["*.html"], theme: { extend: { colors: { blog: "#445566" } } } }`,
		"two/blog/input.css", `@tailwind utilities;`,
		"two/blog/a.html", `<p>`,
		"engine/tailwind.config.js", `module.exports = { content: ["*.html"], theme: { width: { today: new Date().getDay() } } }`,
		"plugin/input.css", `@import "tailwindcss"; @plugin "not-there";`,
		"nothing/a.html", `<p class="p-4">`,
	)
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)
	t.Setenv("TMP", temp) // on Windows
	for _, c := range []struct {
		name, folder string
		args         []string
		stdin        string
		status       int
		stdout       string // the whole of it, or with … at its end how it starts
		stderr       string // a part of it
	}{
		{name: "one class", folder: "one", args: []string{"explain", "px-4"}, stdout: "px-4 { padding-inline: 20px; }\n"},
		{name: "one with a shorter form", folder: "one", args: []string{"explain", "p-[20px]"}, stdout: "p-[20px] { padding: 20px; }\n  \"p-[20px]\" can be written as \"p-4\"\n"},
		{
			name: "several arguments", folder: "one", args: []string{"explain", "-mt-1 bg-brand", "nope", "-mt-px"},
			stdout: "-mt-1 { margin-top: -5px; }\nbg-brand { background-color: #3f3cbb; }\nnope: there is no such class, neither in Tailwind CSS nor in the project's stylesheets\n-mt-px { margin-top: -1px; }\n\n" +
				"On the same element:\n- \"-mt-1\" has no effect next to \"-mt-px\", …",
		},
		{
			name: "a class twice", folder: "one", args: []string{"explain", "px-4", "px-4 py-4"},
			stdout: "px-4 { padding-inline: 20px; }\npy-4 { padding-block: 20px; }\n\nOn the same element:\n- \"px-4 py-4\" can be written as \"p-4\"\n",
		},
		{name: "standard input", folder: "one", args: []string{"explain", "-"}, stdin: "<a class=\"\n px-4\">\n", stdout: "px-4 { padding-inline: 20px; }\n"},
		{name: "more stylesheets", folder: "one", args: []string{"explain", "-css", "node_modules/cards/*.css", "card"}, stdout: "card { color: red; }\n  It is a class of the project, with rules in node_modules/cards/cards.css\n"},
		{name: "in a folder of the project", folder: "one/pages", args: []string{"explain", "bg-brand"}, stdout: "bg-brand { background-color: #3f3cbb; }\n"},
		{name: "in another folder", folder: "two", args: []string{"explain", "-cwd", "../one", "-i=input.css", "bg-brand"}, stdout: "bg-brand { background-color: #3f3cbb; }\n"},
		{name: "Tailwind 3 as it is", folder: "nothing", args: []string{"explain", "-tailwind", "3", "shadow-sm"}, stdout: "shadow-sm { --tw-shadow: 0 1px 2px 0 rgb(0 0 0 / 0.05); }\n"},
		{name: "Tailwind 4 as it is", folder: "one", args: []string{"explain", "-tailwind", "4", "px-4"}, stdout: "px-4 { padding-inline: 1rem /* 16px */; }\n"},
		{name: "a plugin", folder: "nothing", args: []string{"explain", "-tailwind", "3", "-plugins", "@tailwindcss/typography", "prose-sm"}, stdout: "prose-sm {\n  font-size: 0.875rem /* 14px */;\n  line-height: 1.7142857;\n  & :where(p):not(:where([class~=\"not-prose\"],[class~=\"not-prose\"] *)) {\n    margin-top: 1.1428571em;\n…"},

		{name: "CSS", folder: "one", args: []string{"find", "padding: 20px;", "color: #3f3cbb"}, stdout: "p-4 text-brand\n\np-4 { padding: 20px; }\ntext-brand { color: #3f3cbb; }\n"},
		{name: "a stylesheet", folder: "one", args: []string{"find", "-"}, stdin: ".a { padding: 20px }\n.a:hover { color: #3f3cbb }\n", stdout: ".a: p-4 hover:text-brand\n\np-4 { padding: 20px; }\n…"},
		{name: "words", folder: "one", args: []string{"find", "-limit", "2", "scroll", "snap", "type"}, stdout: "snap-both { scroll-snap-type: both var(--tw-scroll-snap-strictness); }\nsnap-none { scroll-snap-type: none; }\n\nand 2 more: snap-x snap-y\n"},
		{name: "a variable", folder: "one", args: []string{"find", "--spacing", "-limit=1"}, stdout: "gap-2 { gap: 10px; }\n\nand …"},

		{name: "the theme", folder: "one", args: []string{"theme"}, stdout: "The project has Tailwind CSS 4.3.5 with input.css.\n\ncolors, as in bg-brand, text-brand and border-brand:\n  brand: #3f3cbb\n\nspacing, as in p-1, gap-1 and w-1:\n  one step, as in p-1: 5px\n"},
		{name: "a part", folder: "one", args: []string{"theme", "breakpoints"}, stdout: "The project has Tailwind CSS 4.3.5 with input.css.\n\nTailwind's own breakpoints, as in sm:flex and max-sm:flex:\n  sm: 40rem /* 640px */\n…"},
		{name: "a part of Tailwind 3", folder: "nothing", args: []string{"theme", "-tailwind=3", "breakpoints"}, stdout: "Tailwind's own breakpoints, as in sm:flex and max-sm:flex:\n  sm: 640px\n…"},

		{name: "two projects", folder: "two", args: []string{"theme"}, stdout: "For blog/input.css. There is also shop/input.css: name a file to ask about its project.\n\nThe project has Tailwind CSS 3.4.19 with blog/input.css and blog/tailwind.config.js.\n\ncolors, …"},
		{name: "one of two by a page", folder: "two", args: []string{"explain", "-file", "shop/a.html", "bg-shop"}, stdout: "For shop/input.css.\n\nbg-shop { background-color: #112233; }\n"},
		{name: "a page from another folder", folder: "one", args: []string{"explain", "-cwd=../two", "-file=shop/a.html", "bg-shop"}, stdout: "For shop/input.css.\n\nbg-shop { background-color: #112233; }\n"},
		{name: "a page above the folder", folder: "two/blog", args: []string{"explain", "-cwd", "..", "-file", "blog/a.html", "bg-blog"}, stdout: "For blog/input.css.\n\nbg-blog { background-color: #445566; }\n"},

		{name: "no class", folder: "one", args: []string{"explain"}, status: 2, stderr: "go4wind explain: it needs class names, such as px-4\nRun go4wind explain -h for the options.\n"},
		{name: "nothing on standard input", folder: "one", args: []string{"find", "-"}, stdin: " \n", status: 2, stderr: "go4wind find: it needs CSS or words, such as \"padding: 18px\" or brand\n"},
		{name: "no such part", folder: "one", args: []string{"theme", "colours"}, status: 2, stderr: "go4wind theme: the theme has no part \"colours\", only colors, fonts, "},
		{name: "a dash for a part", folder: "one", args: []string{"theme", "-"}, stdin: "colors", status: 2, stderr: "go4wind theme: the theme has no part \"-\", only colors, "},
		{name: "no such option", folder: "one", args: []string{"explain", "--json", "p-4"}, status: 2, stderr: "go4wind explain: there is no option --json\n"},
		{name: "a misspelled option", folder: "one", args: []string{"find", "--limt", "3", "brand"}, status: 2, stderr: "go4wind find: there is no option --limt; did you mean -limit?\n"},
		{name: "an option of find", folder: "one", args: []string{"explain", "-limit", "3", "p-4"}, status: 2, stderr: "go4wind explain: there is no option -limit\n"},
		{name: "a limit below zero", folder: "one", args: []string{"find", "-limit=-1", "brand"}, status: 2, stderr: "go4wind find: the option -limit can't be -1\n"},
		{name: "no such version", folder: "one", args: []string{"explain", "-tailwind", "5", "p-4"}, status: 2, stderr: "go4wind explain: the option -tailwind can be 3 or 4, not 5\n"},
		{name: "a version and a project", folder: "one", args: []string{"explain", "-tailwind", "4", "-i", "input.css", "p-4"}, status: 2, stderr: "go4wind explain: -tailwind is for Tailwind without a project, "},
		{name: "all of Tailwind", folder: "one", args: []string{"theme", "-tailwind", "4"}, status: 2, stderr: "go4wind theme: with -tailwind it needs a part, such as colors\n"},

		{name: "no project", folder: "nothing", args: []string{"explain", "-cwd", ".", "p-4"}, status: 1, stderr: "go4wind: there is no project: no stylesheet in "},
		{name: "no such page", folder: "two", args: []string{"explain", "-file", "shop/b.html", "p-4"}, status: 1, stderr: "go4wind: there is no shop/b.html in "},
		{name: "no such stylesheet", folder: "one", args: []string{"explain", "-i", "in.css", "p-4"}, status: 1, stderr: "go4wind: can't load in.css: "},
		{name: "a config with code", folder: "engine", args: []string{"theme"}, status: 1, stderr: "go4wind: can't load tailwind.config.js: tailwind.config.js:1:66: new Date() can't be read without a JavaScript engine. The command go4windjs has one, in Go too: https://github.com/"},
		{name: "a plugin that isn't there", folder: "plugin", args: []string{"theme"}, status: 1, stderr: "it is not installed, and not one of the plugins that go4wind has (@tailwindcss/aspect-ratio, "},
	} {
		t.Run(c.name, func(t *testing.T) {
			status, stdout, stderr := answers(t, filepath.Join(dir, c.folder), strings.NewReader(c.stdin), c.args...)
			start, isStart := strings.CutSuffix(c.stdout, "…")
			if status != c.status || !strings.HasPrefix(stdout, start) || !isStart && stdout != start || !strings.Contains(stderr, c.stderr) || c.stderr == "" && stderr != "" {
				t.Errorf("status %d, output\n%s\nerrors\n%s\nwant\n%s\n%s", status, stdout, stderr, c.stdout, c.stderr)
			}
			if n := strings.Count(stderr, "https://"); n > 1 {
				t.Errorf("%d addresses in %s", n, stderr)
			}
			if strings.Contains(stdout, "more characters") {
				t.Errorf("a rule is cut off in\n%s", stdout)
			}
		})
	}
	if left, err := os.ReadDir(temp); len(left) > 0 || err != nil {
		t.Errorf("-tailwind left %v behind: %v", left, err)
	}
}

func TestQuestionsHelp(t *testing.T) {
	for name, want := range map[string][]string{
		"explain": {"Usage: go4wind explain [options] class names\n", "  -file page\n"},
		"find":    {"Usage: go4wind find [options] CSS or words\n", "  -limit number\n"},
		"theme":   {"Usage: go4wind theme [options] [part]\n", "breakpoints, containers, radius,\n  shadows, animations, variants, classes, other\n"},
	} {
		status, stdout, stderr := answers(t, t.TempDir(), nil, name, "-h")
		for _, want := range want {
			if status != 0 || stderr != "" || !strings.Contains(stdout, want) {
				t.Errorf("%s -h: status %d, no %q in\n%s%s", name, status, want, stdout, stderr)
			}
		}
		for line := range strings.Lines(stdout) {
			if len(line) > 85 {
				t.Errorf("%s -h: a long line: %s", name, line)
			}
		}
	}
}

func TestInLines(t *testing.T) {
	for _, c := range []struct{ rule, want string }{
		{"{ color: red; }", "{\n  color: red;\n}\n"},
		{"{ color: red }", "{\n  color: red\n}\n"},
		{"{ }", "{\n}\n"},
		{"{ &:hover { @media (hover: hover) { color: red; top: 0; } } }", "{\n  &:hover {\n    @media (hover: hover) {\n      color: red;\n      top: 0;\n    }\n  }\n}\n"},
		{`{ content: "a;{}\";"; quotes: '}' ';'; }`, "{\n  content: \"a;{}\\\";\";\n  quotes: '}' ';';\n}\n"},
		{`{ background: url(data:image/png;base64,a{b}) /* ; */; &[data-a="{"]:b { top: 0; } }`, "{\n  background: url(data:image/png;base64,a{b}) /* ; */;\n  &[data-a=\"{\"]:b {\n    top: 0;\n  }\n}\n"},
		{`{ .a\;b\{ & { top: 0; } @apply p-1; }`, "{\n  .a\\;b\\{ & {\n    top: 0;\n  }\n  @apply p-1;\n}\n"},
		{`{ top: 0; /* not closed ; }`, "{\n  top: 0;\n  /* not closed ;\n}\n"}, // this has no other meaning in a rule
		{`{ content: "not closed; }`, "{\n  content: \"not closed; }\n"},
		{`{ content: "\`, "{\n  content: \"\\\n"},
	} {
		if got := inLines(c.rule); got != c.want {
			t.Errorf("%s: got\n%s\nwant\n%s", c.rule, got, c.want)
		}
	}
}

// TestQuestionsDocs asks the questions in the documentation about the project there.
func TestQuestionsDocs(t *testing.T) {
	b, err := os.ReadFile("../../docs/explain.md")
	if err != nil {
		t.Fatal(err)
	}
	page := strings.ReplaceAll(string(b), "\r\n", "\n")
	_, css, _ := strings.Cut(page, "\n```css\n")
	css, _, _ = strings.Cut(css, "```\n")
	dir := projects(t, "input.css", css)
	asked := regexp.MustCompile(`(?m)^    \$ go4wind (.+)\n((?:    [^$].*\n|\n)+)`).FindAllStringSubmatch(page, -1)
	var names []string
	for _, m := range asked {
		var args []string
		for _, arg := range regexp.MustCompile(`"[^"]*"|\S+`).FindAllString(m[1], -1) {
			args = append(args, strings.Trim(arg, `"`))
		}
		names = append(names, args[0])
		want := strings.TrimSpace(regexp.MustCompile(`(?m)^    `).ReplaceAllString(m[2], ""))
		if status, got, stderr := answers(t, dir, nil, args...); status != 0 || strings.TrimSpace(got) != want {
			t.Errorf("%s: status %d, got\n%s%s\nwant\n%s", m[1], status, got, stderr, want)
		}
	}
	if want := []string{"explain", "explain", "explain", "explain", "find", "find", "theme", "theme"}; !slices.Equal(names, want) {
		t.Errorf("found the examples %q, want %q", names, want)
	}
}
