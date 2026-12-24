package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/gav4you/go4wind/gotw"
	"github.com/gav4you/go4wind/tailwind"
)

const checkUsage = `Usage: %s check [flags] [files]

Reports misspelled and unknown classes in the files, or in those that a build
scans, one a line:

  views/home.templ:12:20: unknown class "flx"; did you mean "flex"?

It exits with status 1 when there are any and 2 when it could not check.

`

// runCheck runs the command's check and returns its exit status. o has the
// options that no flag sets.
func runCheck(o gotw.Options, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet(command+" check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintf(stderr, checkUsage, command)
		fs.PrintDefaults()
	}
	version := fs.Int("tailwind", 0, "version of Tailwind CSS, 3 or 4 (default: the one that the input CSS is written for; without one, 3 if there is a config, and otherwise 4)")
	cfgPath := fs.String("c", "", "Tailwind config: a .js, .ts or .json file (default: tailwind.config.js, .cjs, .mjs, .ts, .cts, .mts or .json in -cwd, or else in a -frontend folder)")
	cwd := fs.String("cwd", ".", "directory content globs are relative to, and that Tailwind 4 scans")
	content := fs.String("content", "", "comma-separated content globs replacing the config's, e.g. \"./**/*.templ,./**/*.go\"")
	frontend := fs.String("frontend", "", "comma-separated folders of Node front ends, e.g. \"web\", to check together with the Go files and templates in -cwd")
	input := fs.String("i", "", "input CSS; the classes in it and in the files it imports are known (default for Tailwind 4: the stylesheet in the project that has @import \"tailwindcss\")")
	css := fs.String("css", "", "comma-separated globs of more stylesheets with classes the project uses (those in the project's folders are found without it, except in node_modules)")
	plugins := fs.String("plugins", "", "comma-separated Go plugins to enable besides the config's ("+strings.Join(tailwind.PluginNames(), ", ")+")")
	ignore := fs.String("ignore", "", "comma-separated classes not to report; * stands for any text, e.g. \"js-*\"")
	strict := fs.Bool("strict", false, "report every class that is in no stylesheet, also those that do not look like Tailwind's")
	asJSON := fs.Bool("json", false, "print the problems as a JSON array")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	o.Version, o.ConfigPath, o.Dir, o.Input = *version, *cfgPath, *cwd, *input
	if *plugins != "" {
		o.Plugins = strings.Split(*plugins, ",")
	}
	if *content != "" {
		o.Content = SplitGlobs(*content)
	}
	if *frontend != "" {
		o.Frontend = SplitGlobs(*frontend)
	}
	co := gotw.CheckOptions{Files: fs.Args(), Strict: *strict}
	if *css != "" {
		co.CSS = SplitGlobs(*css)
	}
	if *ignore != "" {
		co.Ignore = SplitGlobs(*ignore)
	}
	res, err := gotw.Check(o, co)
	if res.Version != 0 {
		fmt.Fprintln(stderr, chosen(gotw.Result{Version: res.Version, VersionReason: res.VersionReason}))
	}
	if err != nil {
		fmt.Fprintln(stderr, message(err))
		return 2
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		problems := res.Problems
		if problems == nil {
			problems = []gotw.Problem{}
		}
		enc.Encode(problems)
	} else {
		for _, p := range res.Problems {
			fmt.Fprintln(stdout, p)
		}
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
