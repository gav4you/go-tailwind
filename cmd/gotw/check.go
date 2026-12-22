package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/gav4you/go-tailwind/gotw"
	"github.com/gav4you/go-tailwind/tailwind"
)

const checkUsage = `Usage: gotw check -c resolved-config.json [flags] [files]

Reports misspelled and unknown classes in the files, or in those that the
content globs match, one a line:

  views/home.templ:12:20: unknown class "flx"; did you mean "flex"?

It exits with status 1 when there are any and 2 when it could not check.

`

// runCheck runs gotw check and returns its exit status.
func runCheck(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("gotw check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprint(stderr, checkUsage)
		fs.PrintDefaults()
	}
	cfgPath := fs.String("c", "", "resolved config JSON")
	cwd := fs.String("cwd", ".", "directory content globs are relative to")
	content := fs.String("content", "", "comma-separated content globs replacing the config's, e.g. \"./**/*.templ,./**/*.go\"")
	input := fs.String("i", "", "input CSS; the classes in it and in the files it imports are known")
	css := fs.String("css", "", "comma-separated globs of more stylesheets with classes the project uses (those under -cwd are found without it, except in node_modules)")
	plugins := fs.String("plugins", "", "comma-separated Go plugins to enable ("+strings.Join(tailwind.PluginNames(), ", ")+")")
	ignore := fs.String("ignore", "", "comma-separated classes not to report; * stands for any text, e.g. \"js-*\"")
	strict := fs.Bool("strict", false, "report every class that is in no stylesheet, also those that do not look like Tailwind's")
	asJSON := fs.Bool("json", false, "print the problems as a JSON array")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *cfgPath == "" {
		fmt.Fprintln(stderr, "gotw: -c is required")
		return 2
	}
	o := gotw.Options{ConfigPath: *cfgPath, Dir: *cwd, Input: *input}
	if *plugins != "" {
		o.Plugins = strings.Split(*plugins, ",")
	}
	if *content != "" {
		o.Content = splitGlobs(*content)
	}
	co := gotw.CheckOptions{Files: fs.Args(), Strict: *strict}
	if *css != "" {
		co.CSS = splitGlobs(*css)
	}
	if *ignore != "" {
		co.Ignore = splitGlobs(*ignore)
	}
	res, err := gotw.Check(o, co)
	if err != nil {
		fmt.Fprintln(stderr, "gotw:", strings.TrimPrefix(err.Error(), "gotw: "))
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
	fmt.Fprintf(stderr, "gotw: %s in %s\n", count(len(res.Problems), "problem"), count(len(res.Files), "file"))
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
