package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/tailwind"
)

const checkUsage = `Usage: %s check [options] [files]

Reports misspelled and unknown classes in the files, or in those that a build
scans, one a line:

  views/home.templ:12:20: unknown class "flx"; did you mean "flex"?

It also reports classes that Tailwind does not see, because they are put
together at run time or in a page that no content pattern matches, and ones
that have no effect because another class or a rule of the project wins.

It exits with status 1 when there are any and 2 when it could not check.

`

// runCheck runs the command's check and returns its exit status. o has what no
// argument sets.
func runCheck(o go4wind.Options, args []string, stdout, stderr io.Writer) int {
	f := NewFlags()
	input := f.String("i, input", "", "input CSS `file`, or - for standard input; the classes in it and in the files it imports are known (default for Tailwind 4: the stylesheet in the project that has @import \"tailwindcss\")")
	config := f.String("c, config", "", "config `file` for Tailwind 3 (default: tailwind.config.js, .cjs, .mjs, .ts, .cts, .mts or .json in -cwd, or else in a -frontend folder)")
	content := f.String("content", "", "comma-separated `globs` of the files to check, in place of those in the config, e.g. \"./**/*.templ,./**/*.go\"")
	cwd := f.String("cwd", ".", "`folder` to work in: the paths in the other options start there (default: the current folder)")
	version := f.Int("tailwind", "`version` of Tailwind CSS, 3 or 4 (default: the one that the input CSS is written for; without -i, 3 if there is a config, and otherwise 4)")
	frontend := f.String("frontend", "", "comma-separated `folders` of Node front ends, e.g. \"web\", to check together with the Go files and templates")
	css := f.String("css", "", "comma-separated `globs` of more stylesheets with classes the project uses (those in the project's folders are found without it, except in node_modules)")
	plugins := f.String("plugins", "", "comma-separated `names` of Go plugins to use besides the config's ("+strings.Join(tailwind.PluginNames(), ", ")+")")
	ignore := f.String("ignore", "", "comma-separated `classes` not to report; * stands for any text, e.g. \"js-*\"")
	forbid := f.String("forbid", "", "comma-separated `classes` to report although they exist, e.g. \"text-[*\" for sizes of text that are not in the theme; -ignore makes exceptions")
	strict := f.Bool("strict", "report every class that is in no stylesheet, also those that do not look like Tailwind's")
	asJSON := f.Bool("json", "print the problems as a JSON array")
	files, err := f.Parse(args)
	if err == flag.ErrHelp {
		fmt.Fprintf(stdout, checkUsage, command)
		f.List(stdout)
		return 0
	}
	if err != nil {
		return Misused(stderr, command+" check", err)
	}
	o.Version, o.ConfigPath, o.Dir, o.Input = *version, PathIn(*cwd, *config), *cwd, PathIn(*cwd, *input)
	if *plugins != "" {
		o.Plugins = strings.Split(*plugins, ",")
	}
	if *content != "" {
		o.Content = SplitGlobs(*content)
	}
	if *frontend != "" {
		o.Frontend = SplitGlobs(*frontend)
	}
	if *input == "-" {
		if err := readStandardInput(&o); err != nil {
			fmt.Fprintln(stderr, message(err))
			return 2
		}
	}
	co := go4wind.CheckOptions{Files: files, Strict: *strict}
	if *css != "" {
		co.CSS = SplitGlobs(*css)
	}
	if *ignore != "" {
		co.Ignore = SplitGlobs(*ignore)
	}
	if *forbid != "" {
		co.Forbid = SplitGlobs(*forbid)
	}
	res, err := go4wind.Check(o, co)
	if res.Version != 0 {
		fmt.Fprintln(stderr, chosen(go4wind.Result{Version: res.Version, VersionReason: res.VersionReason}))
	}
	if err != nil {
		fmt.Fprintln(stderr, message(err))
		markError(stderr, err)
		return 2
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		problems := res.Problems
		if problems == nil {
			problems = []go4wind.Problem{}
		}
		enc.Encode(problems)
	} else {
		for _, p := range res.Problems {
			fmt.Fprintln(stdout, p)
		}
		mark(stderr, res.Problems)
	}
	for _, r := range res.Remarks {
		fmt.Fprintf(stderr, "%s: %s\n", command, r)
	}
	fmt.Fprintf(stderr, "%s: %s in %s\n", command, count(len(res.Problems), "problem"), count(len(res.Files), "file"))
	if len(res.Problems) > 0 {
		return 1
	}
	return 0
}

func count(n int, what string) string {
	if n != 1 {
		what += "s"
	}
	return fmt.Sprint(n, " ", what)
}
