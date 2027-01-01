package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/tailwind"
)

const sortUsage = `Usage: %[1]s sort [options] [files]
       %[1]s sort -names [options] [class names]

Puts class names in the order that Tailwind recommends, as Tailwind's plugin for
Prettier does:

  hover:p-4 my-card p-2   is   my-card p-2 hover:p-4

It looks at the files, or at those that a build scans and the stylesheets with
@apply, and prints each list in another order, one a line. -write changes the
files. The pages look the same afterwards.

With -wrap 100, a list whose line has more than 100 characters goes over several
lines, with a new one for each group of names with the same variants.

It exits with status 1 when there are lists to change and nothing changed them,
and 2 when it could not look.

`

// runSort runs the command's sort and returns its exit status. o has what no argument sets.
func runSort(o go4wind.Options, args []string, stdout, stderr io.Writer) int {
	return sortNames(o, args, os.Stdin, isTerminal(os.Stdin), stdout, stderr)
}

func badWrap(n int) error {
	return fmt.Errorf("the option -wrap can't be %d: it is how many characters a line can have", n)
}

func sortNames(o go4wind.Options, args []string, stdin io.Reader, noStdin bool, stdout, stderr io.Writer) int {
	f := NewFlags()
	writes := f.Bool("w, write", "change the files")
	filePath := f.String("stdin-filepath", "", "read a file with this `name` from standard input, and print it with its class names in order: for an editor that does this when it saves")
	wrap := f.Int("wrap", "break a class attribute or an @apply into lines if its line is longer than this `number` of characters, where a tab counts as 4, and put one that fits back on one line")
	names := f.Bool("names", "sort class names in place of files: each argument, or each line of standard input, is a list")
	stream := f.Bool("stream", "with -names: read lists from standard input, and write the result of each line at once")
	format := f.String("format", "text", "`format` of the output: text, json or jsonl")
	input := f.String("i, input, css", "", "`file` with the stylesheet that loads Tailwind 4 (default: the one in the project that has @import \"tailwindcss\")")
	config := f.String("c, config", "", "config `file` for Tailwind 3 (default: tailwind.config.js, .cjs, .mjs, .ts, .cts, .mts or .json in -cwd, or else in a -frontend folder)")
	content := f.String("content", "", "comma-separated `globs` of the files to look at with Tailwind 3, in place of those in the config, e.g. \"./**/*.templ,./**/*.go\"")
	cwd := f.String("cwd", ".", "`folder` to work in: the paths in the other options start there (default: the current folder)")
	version := f.Int("tailwind", "`version` of Tailwind CSS, 3 or 4 (default: the one that the input CSS is written for; without -i, 3 if there is a config, and otherwise 4)")
	frontend := f.String("frontend", "", "comma-separated `folders` of Node front ends, e.g. \"web\", to look at together with the Go files and templates")
	plugins := f.String("plugins", "", "comma-separated `names` of Go plugins to use besides the config's ("+strings.Join(tailwind.PluginNames(), ", ")+")")
	f.IsWord = func(word string) bool { return *names && isName(word) }
	words, err := f.Parse(args)
	if err == flag.ErrHelp {
		fmt.Fprintf(stdout, sortUsage, command)
		f.List(stdout)
		return 0
	}
	name := command + " sort"
	switch {
	case err != nil:
		return Misused(stderr, name, err)
	case *format != "text" && *format != "json" && *format != "jsonl":
		return Misused(stderr, name, fmt.Errorf("the option -format can't be %q: it is text, json or jsonl", *format))
	case *stream && !*names:
		return Misused(stderr, name, errors.New("-stream needs -names"))
	case *names && (*writes || *filePath != ""), *filePath != "" && (*writes || len(words) > 0):
		return Misused(stderr, name, errors.New("-names, -write and -stdin-filepath can't be together"))
	case *wrap < 0:
		return Misused(stderr, name, badWrap(*wrap))
	case *names && *wrap > 0:
		return Misused(stderr, name, errors.New("-names and -wrap can't be together: -wrap is for files"))
	}
	defer runtime.KeepAlive(headroom())
	o.Version, o.Dir, o.Input, o.ConfigPath = *version, *cwd, PathIn(*cwd, *input), PathIn(*cwd, *config)
	if *plugins != "" {
		o.Plugins = strings.Split(*plugins, ",")
	}
	if *content != "" {
		o.Content = SplitGlobs(*content)
	}
	if *frontend != "" {
		o.Frontend = SplitGlobs(*frontend)
	}
	fail := func(err error) int {
		fmt.Fprintln(stderr, message(err))
		return 2
	}
	switch {
	case *names:
		if !*stream && len(words) == 0 {
			if noStdin {
				return Misused(stderr, name, errors.New("-names needs class names, as arguments or in standard input"))
			}
			if words, err = readLists(stdin); err != nil {
				return fail(err)
			}
		}
		s, err := go4wind.NewSorter(o)
		switch {
		case err != nil:
			return fail(err)
		case *stream:
			return streamLists(stdin, stdout, *format, s.List)
		}
		printLists(stdout, words, *format, s.List)
		return 0
	case *filePath != "":
		text, err := io.ReadAll(stdin)
		if err != nil {
			return fail(err)
		}
		s, err := go4wind.NewSorter(o)
		if err != nil {
			return fail(err)
		}
		s.Wrap = *wrap
		sorted, err := s.Text(PathIn(*cwd, *filePath), string(text))
		if err != nil {
			return fail(err)
		}
		io.WriteString(stdout, sorted)
		return 0
	}

	res, err := go4wind.Sort(o, go4wind.SortOptions{Files: words, Wrap: *wrap})
	if err != nil {
		return fail(err)
	}
	printChanges(stdout, res.Changes, *format, func(c go4wind.Change) string {
		text := fmt.Sprintf("%s:%d:%d: %s", c.File, c.Line, c.Column, c.New)
		switch c.Lines {
		case 0:
			return text
		case 1:
			return text + " (on one line)"
		}
		return text + fmt.Sprintf(" (on %d lines)", c.Lines)
	})
	for _, k := range res.Kept {
		fmt.Fprintln(stderr, k)
	}
	found := count(len(res.Changes), "list") + " of class names in " + count(len(res.Files), "file")
	todo, done, none := "to sort; -write does it", "sorted", "the class names in %s are in order"
	if *wrap > 0 {
		todo, done, none = "to sort or to wrap; -write does it", "sorted or wrapped", "the class names in %s are in order and fit"
	}
	switch {
	case len(res.Changes) == 0:
		fmt.Fprintf(stderr, "%s: "+none+"\n", command, count(len(res.Files), "file"))
		return 0
	case !*writes:
		fmt.Fprintf(stderr, "%s: %s %s\n", command, found, todo)
		return 1
	}
	if err := res.Write(); err != nil {
		return fail(err)
	}
	fmt.Fprintf(stderr, "%s: %s %s\n", command, done, found)
	return 0
}
