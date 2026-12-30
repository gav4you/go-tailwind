package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"runtime"
	"strings"

	"github.com/gav4you/go4wind/go4wind"
)

const upgradeUsage = `Usage: %[1]s upgrade [options]

Moves a project from Tailwind 3 to Tailwind 4: the config goes into the stylesheet,
class names get their new names, and package.json, the PostCSS config and commands
are changed to fit. The project looks as it did. Where it can't, the command says
which class looks different, and where.

It only shows what it would change. -write changes the files, if git can bring them
back.

`

// runUpgrade runs the command's upgrade and returns its exit status. o has what no argument
// sets.
func runUpgrade(o go4wind.Options, args []string, stdout, stderr io.Writer) int {
	f := NewFlags()
	css := f.String("css, i, input", "", "`file` with the stylesheet that loads Tailwind (default: all in the project that do)")
	config := f.String("c, config", "", "config `file` for Tailwind 3 (default: the one that the stylesheet or a command names, or the nearest tailwind.config.js above the stylesheet)")
	content := f.String("content", "", "comma-separated `globs` of the files with class names, in place of the config's")
	writes := f.Bool("write", "change the files")
	force := f.Bool("force", "with -write: change files too that git could not bring back, and also when the new stylesheet does not build")
	newLook := f.Bool("new-look", "take what Tailwind 4 draws in another way on purpose, such as its colors and shadows, and don't keep the old ones in the stylesheet")
	respell := f.Bool("respell", "also change class names that work as they are to the way that Tailwind 4 recommends, as Tailwind's own upgrade tool does: rounded to rounded-sm, and h-[18rem] to h-72")
	format := f.String("format", "diff", "`format` of the output: diff, list for only the names of the files, or json")
	cwd := f.String("cwd", ".", "`folder` to work in: the paths in the other options start there (default: the current folder)")
	words, err := f.Parse(args)
	name := command + " upgrade"
	switch {
	case err == flag.ErrHelp:
		fmt.Fprintf(stdout, upgradeUsage, command)
		f.List(stdout)
		return 0
	case err != nil:
		return Misused(stderr, name, err)
	case len(words) > 0:
		return Misused(stderr, name, fmt.Errorf("%s needs an option before it, such as -i", listed(words)))
	case *format != "diff" && *format != "list" && *format != "json":
		return Misused(stderr, name, fmt.Errorf("the option -format can't be %q", *format))
	case *force && !*writes:
		return Misused(stderr, name, errors.New("-force needs -write"))
	}
	defer runtime.KeepAlive(headroom())
	o.Dir, o.Input, o.ConfigPath = *cwd, PathIn(*cwd, *css), PathIn(*cwd, *config)
	if *content != "" {
		o.Content = strings.Split(*content, ",")
	}
	fail := func(err error) int {
		var unsafe *go4wind.UnsafeError
		text := message(err)
		if errors.As(err, &unsafe) {
			text += "\nCommit them first, or use -force."
		}
		fmt.Fprintln(stderr, text)
		return 2
	}
	res, err := go4wind.Upgrade(o, go4wind.UpgradeOptions{Respell: *respell, NewLook: *newLook})
	if err != nil {
		return fail(err)
	}
	isBroken := len(res.Broken) > 0 && !*force
	if *writes && !isBroken {
		if err := res.Write(*force); err != nil {
			return fail(err)
		}
	}
	switch *format {
	case "json":
		fmt.Fprintln(stdout, asJSON(res, "", "  "))
	case "list":
		for _, file := range res.Files {
			fmt.Fprintln(stdout, file)
		}
	default:
		if !*writes {
			for _, file := range res.Files {
				fmt.Fprint(stdout, file.Diff())
			}
		}
	}
	if *format != "json" {
		explain(stderr, res)
	}
	switch {
	case isBroken:
		fmt.Fprintf(stderr, "%s: the new stylesheet does not build, so nothing is changed without -write -force\n", command)
		return 2
	case len(res.Files) == 0:
		fmt.Fprintf(stderr, "%s: there is nothing to change\n", command)
		return 0
	case !*writes:
		fmt.Fprintf(stderr, "%s: %s to change; -write changes them\n", command, count(len(res.Files), "file"))
		return 1
	}
	fmt.Fprintf(stderr, "%s: changed %s. `git diff` shows what\n", command, count(len(res.Files), "file"))
	return 0
}

// explain prints what somebody has to look at.
func explain(w io.Writer, res go4wind.UpgradeResult) {
	if len(res.Notes) > 0 {
		fmt.Fprintf(w, "\nTo look at (%d):\n", len(res.Notes))
		for _, n := range res.Notes {
			fmt.Fprintf(w, "  %s\n", n)
		}
	}
	if len(res.Broken) > 0 {
		fmt.Fprintf(w, "\nWhat Tailwind 4 can't build after this (%d):\n", len(res.Broken))
		for _, n := range res.Broken {
			fmt.Fprintf(w, "  %s\n", n)
		}
	}
	if len(res.Looks) > 0 {
		fmt.Fprintf(w, "\nWhat looks different (%d):\n", len(res.Looks))
		for _, l := range res.Looks {
			fmt.Fprintf(w, "  %s\n", l)
		}
	}
	if res.Compared > 0 {
		text := "each does the same as before"
		if len(res.Looks) > 0 {
			text = "the others do the same as before"
		}
		fmt.Fprintf(w, "\nCompared %s of classes in both versions: %s.\nThis is about each element by itself, so look at your pages too. Rules such as `.card p`, and what\nelements take over from those around them, are not in it.\n", count(res.Compared, "list"), text)
	} else if len(res.Files) > 0 {
		fmt.Fprint(w, "\nNo classes were compared, so look at the pages before you go on.\n")
	}
}
