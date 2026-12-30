package cli

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/internal/designtokens"
	"github.com/gav4you/go4wind/internal/intellisense"
	"github.com/gav4you/go4wind/tailwind"
)

// question is a command that answers in a terminal what go4wind mcp answers an assistant.
type question struct {
	name     string
	tool     string // of the server
	argument string // of the tool, for what comes after the options
	needs    string // what that is, or "" if there can be nothing
	usage    string
}

var questions = []question{{
	name: "explain", tool: "explain_classes", argument: "classes", needs: "class names, such as px-4",
	usage: `Usage: %[1]s explain [options] class names

Says what class names do in this project: the CSS of each, with the values of the
project's theme, or that there is no such class, and which one could be meant. It
takes them for the classes of one element, and says which of them have no effect
next to the others, and which have a shorter form.

With - in place of the class names it reads them from standard input. That can be
a page too, or a part of one, and it takes each element by itself.

`,
}, {
	name: "find", tool: "find_classes", argument: "query", needs: `CSS or words, such as "padding: 18px" or brand`,
	usage: `Usage: %[1]s find [options] CSS or words

Finds the class names that this project has for some CSS, such as "padding: 18px",
or for whole rules with selectors and @media. If no class does the same, it says
which one is nearest to it. For words, such as brand or "scroll snap", it finds the
classes and variants that have them in their name or in their CSS.

With - in place of the CSS it reads it from standard input.

`,
}, {
	name: "theme", tool: "show_theme", argument: "about",
	usage: `Usage: %[1]s theme [options] [part]

Says which version of Tailwind CSS this project has, and what its theme has besides
Tailwind's own: colors, sizes, breakpoints, variants and classes. With a part, it
lists all that there is of it, also Tailwind's own. The parts are:

  ` + strings.Join(intellisense.Parts[:7], ", ") + `,
  ` + strings.Join(intellisense.Parts[7:], ", ") + `

With -o it writes the values into a file for a program, for mails, images and
charts: colors as #3f3cbb and sizes in pixels.

With -shades and a color, such as brand=#3f3cbb, it makes the shades of that color
from brand-50 to brand-950. Text can be read on each one that is 500 away from it.

With -tokens it makes a theme of what a design program has saved, such as
Light.tokens.json and Dark.tokens.json from Figma: the colors, sizes and fonts.

With -switch it has a script for pages, with which people choose a light or a dark
one. That is the same for all projects.

`,
}}

// runQuestion runs one of these commands, whose name is the first argument, and returns its exit
// status. o has what no argument sets.
func runQuestion(o go4wind.Options, args []string, stdout, stderr io.Writer) int {
	i := slices.IndexFunc(questions, func(q question) bool { return q.name == args[0] })
	return questions[i].run(o, args[1:], os.Stdin, stdout, stderr)
}

func (q question) run(o go4wind.Options, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	f := NewFlags()
	f.IsWord = isName
	if q.name == "find" {
		f.IsWord = func(word string) bool { return isName(word) || strings.HasPrefix(word, "--") } // as in --spacing
	}
	input := f.String("i, input", "", "`file` with the stylesheet of the project (default: the one in the current folder that loads Tailwind, or else in the project around it)")
	config := f.String("c, config", "", "config `file` for Tailwind 3")
	page := f.String("file", "", "`page` of the project that the answer should be about, if the folder has several of them")
	output, asJSON, isShades, isTokens, isSwitch := new(string), new(bool), new(bool), new(bool), new(bool)
	if q.name == "theme" {
		output = f.String("o, output", "", "write the values into this `file`: constants for theme.go, and data for theme.json")
		asJSON = f.Bool("json", "print the values as they are in theme.json")
		isShades = f.Bool("shades", "print the shades of a color, or write them into the file of -o: brand.css for Tailwind 4, and brand.json for Tailwind 3")
		isTokens = f.Bool("tokens", "print a theme with the colors, sizes and fonts of a design program, or write it into the file of -o: tokens.css for Tailwind 4, and tokens.json for Tailwind 3")
		isSwitch = f.Bool("switch", "print the script for a button that changes the theme of a page, or write it into the file of -o")
	}
	limit := new(int)
	if q.name == "find" {
		limit = f.Int("limit", "for words: how many classes to list with their CSS, as a `number` (default: 20)")
	}
	version := f.Int("tailwind", "ask about this `version` of Tailwind CSS, 3 or 4, as it is without a project")
	css := f.String("css", "", "comma-separated `globs` of more stylesheets with classes the project uses, as for check")
	plugins := f.String("plugins", "", "comma-separated `names` of Go plugins to use with Tailwind 3 besides the config's ("+strings.Join(tailwind.PluginNames(), ", ")+")")
	cwd := f.String("cwd", "", "`folder` to work in: the paths in the other options start there (default: the current folder)")
	words, err := f.Parse(args)
	name := command + " " + q.name
	fail := func(err error) int {
		text := strings.TrimPrefix(strings.TrimPrefix(err.Error(), "go4wind: "), "go4wind ") // as in "go4wind can't load input.css"
		fmt.Fprintln(stderr, command+": "+shortPaths(text))
		return 1
	}
	var colors []*shaded
	var tokens []designtokens.Source
	switch {
	case err == flag.ErrHelp:
		fmt.Fprintf(stdout, q.usage, command)
		f.List(stdout)
		return 0
	case err != nil:
		return Misused(stderr, name, err)
	case *limit < 0:
		return Misused(stderr, name, fmt.Errorf("the option -limit can't be %d", *limit))
	case *version != 0 && *version != 3 && *version != 4:
		return Misused(stderr, name, fmt.Errorf("the option -tailwind can be 3 or 4, not %d", *version))
	case *version != 0 && *input+*config+*page+*css+*cwd != "":
		return Misused(stderr, name, errors.New("-tailwind is for Tailwind without a project, so the options for one can't be with it"))
	case *isSwitch && (len(words) > 0 || *asJSON || *isShades || *isTokens || *version != 0 || *page != ""):
		return Misused(stderr, name, errors.New("-switch is for a script that is the same for all themes, so it goes with no other option than -o and those for the stylesheet"))
	case *isSwitch && *output != "" && filepath.Ext(*output) != ".js":
		return Misused(stderr, name, fmt.Errorf("with -switch the option -o takes a file for a script, such as theme.js, not %s", *output))
	case *isSwitch:
	case *isShades && (*version != 0 || *page != ""):
		return Misused(stderr, name, errors.New("-shades is for a color of a project, so it goes with no other option than -o, -json and those for the stylesheet"))
	case *isShades && *output != "" && !slices.Contains([]string{".css", ".json"}, filepath.Ext(*output)):
		return Misused(stderr, name, fmt.Errorf("with -shades the option -o takes a file for a stylesheet or a config, such as brand.css or brand.json, not %s", *output))
	case *isTokens && (*isShades || *version != 0 || *input+*config+*page+*css+*plugins != ""):
		return Misused(stderr, name, errors.New("-tokens reads files of a design program and no project, so it goes with no other option than -o, -json and -cwd"))
	case *isTokens && *output != "" && !slices.Contains([]string{".css", ".json"}, filepath.Ext(*output)):
		return Misused(stderr, name, fmt.Errorf("with -tokens the option -o takes a file for a stylesheet or a config, such as tokens.css or tokens.json, not %s", *output))
	case *output != "" && *asJSON:
		return Misused(stderr, name, errors.New("-json prints the values and -o writes them, so only one of them can be there"))
	case *isShades:
		if colors, err = shadesOf(words); err != nil {
			return Misused(stderr, name, err)
		}
	case *isTokens:
		if tokens, err = tokenFiles(words, cmp.Or(*cwd, ".")); err != nil {
			return Misused(stderr, name, err)
		}
		if err := writeTokens(tokens, words, PathIn(cmp.Or(*cwd, "."), *output), *asJSON, stdout, stderr); err != nil {
			return fail(err)
		}
		return 0
	case *output != "" && !slices.Contains([]string{".go", ".json"}, filepath.Ext(*output)):
		return Misused(stderr, name, fmt.Errorf("the option -o takes a file for Go or JavaScript, such as theme.go or theme.json, not %s", *output))
	case (*output != "" || *asJSON) && *page != "":
		return Misused(stderr, name, errors.New("name the stylesheet with -i in place of a page with -file, if the values are for a program"))
	}
	isFile := *output != "" || *asJSON

	asked := strings.Join(words, " ")
	if *isShades {
		asked = "" // the words are colors
	}
	if asked == "-" && q.needs != "" { // never without being told, because it may have no end
		text, err := io.ReadAll(stdin)
		if err != nil {
			return fail(err)
		}
		asked = string(text)
	}
	arguments := map[string]any{}
	switch asked = strings.TrimSpace(asked); {
	case asked == "" && q.needs != "":
		return Misused(stderr, name, errors.New("it needs "+q.needs))
	case asked == "" && *version != 0 && !isFile:
		return Misused(stderr, name, errors.New("with -tailwind it needs a part, such as "+intellisense.Parts[0]))
	case asked != "" && q.needs == "" && !slices.Contains(intellisense.Parts, asked):
		return Misused(stderr, name, fmt.Errorf("the theme has no part %q, only %s", asked, strings.Join(intellisense.Parts, ", ")))
	case asked != "":
		arguments[q.argument] = asked
	}
	if *limit > 0 {
		arguments["limit"] = *limit
	}
	if *page != "" {
		// The server knows the folder of the project, and not the one that the command runs in
		if arguments["file"], err = filepath.Abs(PathIn(cmp.Or(*cwd, "."), *page)); err != nil {
			return fail(err)
		}
	}
	if q.name == "explain" {
		arguments["whole"] = true
	}

	defer runtime.KeepAlive(headroom())
	var co go4wind.CheckOptions
	o.Dir = *cwd
	forEditor(&o, &co, *cwd, *input, *config, *plugins, *css, "", "")
	if *version != 0 {
		empty, err := os.MkdirTemp("", "go4wind-empty")
		if err != nil {
			return fail(err)
		}
		defer os.RemoveAll(empty)
		o.Dir, o.Version = empty, *version
	}
	if *isSwitch {
		if err := writeSwitch(o, co, *output, stdout, stderr); err != nil {
			return fail(err)
		}
		return 0
	}
	if *isShades {
		if err := writeShades(o, colors, PathIn(cmp.Or(*cwd, "."), *output), *asJSON, stdout, stderr); err != nil {
			return fail(err)
		}
		return 0
	}
	if isFile {
		if err := writeTheme(o, asked, PathIn(cmp.Or(*cwd, "."), *output), command+" "+q.name+" "+strings.Join(args, " "), stdout, stderr); err != nil {
			return fail(err)
		}
		return 0
	}
	answer, err := ask(o, co, q.tool, arguments)
	if err != nil {
		return fail(err)
	}
	switch {
	case q.name == "explain":
		answer = spread(answer)
	case q.name == "theme" && *version != 0:
		_, answer, _ = strings.Cut(answer, "\n\n") // before it, it says what the project has
	}
	fmt.Fprint(stdout, answer)
	return 0
}

// ask puts a question to the server for assistants, so that a command has the same answer.
func ask(o go4wind.Options, co go4wind.CheckOptions, tool string, arguments map[string]any) (string, error) {
	request, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": tool, "arguments": arguments},
	})
	if err != nil {
		return "", err
	}
	var out bytes.Buffer
	if err := go4wind.MCPServer(o, co, bytes.NewReader(request), &out); err != nil {
		return "", err
	}
	var answer struct {
		Result struct {
			Content []struct{ Text string }
			IsError bool
		}
		Error struct{ Message string }
	}
	if err := json.Unmarshal(out.Bytes(), &answer); err != nil {
		return "", err
	}
	text := answer.Error.Message
	for _, c := range answer.Result.Content {
		text += c.Text
	}
	if answer.Result.IsError || answer.Error.Message != "" {
		return "", errors.New(text)
	}
	return text, nil
}

// spread gives each declaration of a long rule a line of its own. In the answer each rule is on
// one line, after the name of its class, because an assistant pays for spaces too.
func spread(answer string) string {
	const longest = 160 // two lines in most terminals
	var b strings.Builder
	for line := range strings.Lines(answer) {
		name, rule, _ := strings.Cut(line, " ")
		if len(line) > longest && strings.HasPrefix(rule, "{ ") {
			line = name + " " + inLines(strings.TrimSpace(rule))
		}
		b.WriteString(line)
	}
	return b.String()
}

// inLines writes a rule as in a stylesheet.
func inLines(rule string) string {
	var b strings.Builder
	depth, brackets, start := 0, 0, 0
	end := func(at int) { // of a line
		if line := strings.TrimSpace(rule[start:at]); line != "" {
			if b.Len() > 0 {
				b.WriteString(strings.Repeat("  ", depth))
			}
			b.WriteString(line + "\n")
		}
		start = at
	}
	for i := 0; i < len(rule); i++ {
		switch c := rule[i]; c {
		case '\\':
			i++
		case '"', '\'':
			for i++; i < len(rule) && rule[i] != c; i++ {
				if rule[i] == '\\' {
					i++
				}
			}
		case '/':
			if strings.HasPrefix(rule[i:], "/*") {
				if length := strings.Index(rule[i+2:], "*/"); length >= 0 {
					i += length + 3
				}
			}
		case '(', '[':
			brackets++
		case ')', ']':
			brackets--
		case '{', ';', '}':
			switch {
			case brackets > 0:
			case c == '}':
				end(i)
				depth--
				end(i + 1)
			default:
				end(i + 1)
				if c == '{' {
					depth++
				}
			}
		}
	}
	end(len(rule))
	return b.String()
}
