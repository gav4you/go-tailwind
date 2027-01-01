package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/tailwind"
)

const lspUsage = `Usage: %s lsp [options]

A language server for Tailwind CSS 3 and 4: an editor starts it and talks to it
over standard input and output. While you write, it suggests class names, shows
their CSS and their colors, and reports what check does, with repairs.

It finds the stylesheets and configs in the folders that are open in the editor.
Editors that know Tailwind's own server need no other settings than this command.

`

// runLSP runs the language server and returns its exit status. o has what no argument sets.
func runLSP(o go4wind.Options, args []string, stdout, stderr io.Writer) int {
	return serveEditor(o, args, os.Stdin, isTerminal(os.Stdin), stdout, stderr)
}

func serveEditor(o go4wind.Options, args []string, stdin io.Reader, noEditor bool, stdout, stderr io.Writer) int {
	f := NewFlags()
	input := f.String("i, input", "", "`file` with the stylesheet of the only project, if the server should not look for the projects itself")
	config := f.String("c, config", "", "config `file` for Tailwind 3 of the only project")
	cwd := f.String("cwd", ".", "`folder` of that project: the paths in the other options start there (default: the current folder)")
	css := f.String("css", "", "comma-separated `globs` of more stylesheets with classes the project uses, as for check")
	plugins := f.String("plugins", "", "comma-separated `names` of Go plugins to use with Tailwind 3 besides the config's ("+strings.Join(tailwind.PluginNames(), ", ")+")")
	ignore := f.String("ignore", "", "comma-separated `classes` not to report; * stands for any text, e.g. \"js-*\"")
	forbid := f.String("forbid", "", "comma-separated `classes` to report although they exist, as for check")
	strict := f.Bool("strict", "report every class that is in no stylesheet, also those that do not look like Tailwind's")
	wrap := f.Int("wrap", "when it sorts class names, break a list into lines if its line is longer than this `number` of characters, as sort does")
	fold := f.Int("fold", "let the editor hide each list of class names that has at least this `number` of characters")
	colors := f.Bool("colors", "give the variants, the names and the values in class names colors of their own, and those that don't exist none")
	f.Bool("stdio", "changes nothing, because the server always uses standard input and output")
	words, err := f.Parse(args)
	name := command + " lsp"
	switch {
	case err == flag.ErrHelp:
		fmt.Fprintf(stdout, lspUsage, command)
		f.List(stdout)
		return 0
	case err != nil:
		return Misused(stderr, name, err)
	case len(words) > 0:
		return Misused(stderr, name, fmt.Errorf("it takes no arguments besides options, but there is %s", words[0]))
	case *wrap < 0:
		return Misused(stderr, name, badWrap(*wrap))
	case *fold < 0:
		return Misused(stderr, name, fmt.Errorf("the option -fold can't be %d: it is how many characters a list needs to be hidden", *fold))
	case noEditor:
		return Misused(stderr, name, errors.New("it is for an editor to start, not for a terminal"))
	}
	// It runs all day beside an editor, and is fast enough with little memory
	if percent := debug.SetGCPercent(50); percent != 100 {
		debug.SetGCPercent(percent) // someone chose it, with GOGC
	}
	co := go4wind.CheckOptions{Strict: *strict}
	forEditor(&o, &co, *cwd, *input, *config, *plugins, *css, *ignore, *forbid)
	eo := go4wind.EditorOptions{Check: co, Sort: go4wind.SortOptions{Wrap: *wrap}, Fold: *fold, Colors: *colors}
	if err := go4wind.LanguageServer(o, eo, stdin, stdout); err != nil {
		fmt.Fprintln(stderr, message(err))
		return 1
	}
	return 0
}
