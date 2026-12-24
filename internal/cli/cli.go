// Package cli is the gotw command, shared by cmd/gotw and by gotwjs, which adds
// a JavaScript engine for the config.
package cli

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"
	"syscall"

	"github.com/gav4you/go4wind/gotw"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// Main runs the command name with the flags of this process. o has the options
// that no flag sets.
func Main(name string, o gotw.Options) {
	command = name
	if len(os.Args) > 1 && os.Args[1] == "check" {
		os.Exit(runCheck(o, os.Args[2:], os.Stdout, os.Stderr))
	}
	version := flag.Int("tailwind", 0, "version of Tailwind CSS, 3 or 4 (default: the one that the input CSS is written for; without -i, 3 if there is a config, and otherwise 4)")
	cfgPath := flag.String("c", "", "Tailwind config: a .js, .ts or .json file (default: tailwind.config.js, .cjs, .mjs, .ts, .cts, .mts or .json in -cwd, or else in a -frontend folder)")
	input := flag.String("i", "", "input CSS (default: @tailwind base/components/utilities, or @import \"tailwindcss\" for Tailwind 4)")
	output := flag.String("o", "", "output file (default stdout)")
	candPath := flag.String("candidates", "", "file with one candidate per line (default: scan the content globs)")
	cwd := flag.String("cwd", ".", "directory content globs are relative to (Tailwind uses the process cwd), and that Tailwind 4 scans")
	content := flag.String("content", "", "comma-separated content globs replacing the config's, e.g. \"./**/*.templ,./**/*.go\"")
	frontend := flag.String("frontend", "", "comma-separated folders of Node front ends, e.g. \"web\", to scan together with the Go files and templates in -cwd")
	noLibraries := flag.Bool("no-libraries", false, "do not scan the packages of templ components that the scanned files import")
	plugins := flag.String("plugins", "", "comma-separated Go plugins to enable besides the config's ("+strings.Join(tailwind.PluginNames(), ", ")+")")
	noPrefix := flag.Bool("no-autoprefixer", false, "skip the autoprefixer pass (the Tailwind CLI runs it by default)")
	pipeline := flag.String("pipeline", "cli", "cli: like the Tailwind CLI (postcss-import, formatNodes, autoprefixer); postcss: like postcss([tailwindcss]) in a bundler's PostCSS config (Postiz/Next.js), no autoprefixer; next: postcss, then the lightningcss minify Next 16's Turbopack build runs (what Postiz ships)")
	flag.BoolVar(&o.Minify, "minify", false, "make the output small, as --minify of Tailwind 4's command does")
	flag.BoolVar(&o.Minify, "m", false, "short for -minify")
	flag.BoolVar(&o.Optimize, "optimize", false, "only compile nesting and other new CSS for the browsers that Tailwind supports, as --optimize of Tailwind 4's command does")
	inlineImports := flag.Bool("inline-imports", false, "put the CSS files the input imports in the output of the postcss and next pipelines, like postcss-import before tailwindcss in a PostCSS config (cli always does)")
	watching := flag.Bool("watch", false, "keep running, and build again each time a file is saved (needs -o)")
	flag.BoolVar(watching, "w", false, "short for -watch")
	stdio := flag.Bool("stdio", false, "build what a Node build asks for on standard input: how the PostCSS plugin runs this command")
	postcssPlugin := flag.Bool("postcss-plugin", false, "write the PostCSS plugin that lets a Node build use this command in place of tailwindcss, e.g. with -o gotw.cjs")
	printVersion := flag.Bool("version", false, "print the version of this command and those of Tailwind CSS that it is a port of")
	flag.Parse()
	if *printVersion {
		fmt.Println(versions())
		return
	}
	if *watching && (*output == "" || *candPath != "") {
		fmt.Fprintln(os.Stderr, command+": -watch needs -o and cannot be used with -candidates")
		os.Exit(2)
	}
	o.Version, o.ConfigPath, o.Dir, o.NoLibraries, o.Input = *version, *cfgPath, *cwd, *noLibraries, *input
	o.Pipeline, o.NoAutoprefixer, o.InlineImports = gotw.Pipeline(*pipeline), *noPrefix, *inlineImports
	if *plugins != "" {
		o.Plugins = strings.Split(*plugins, ",")
	}
	if *content != "" {
		o.Content = SplitGlobs(*content)
	}
	if *frontend != "" {
		o.Frontend = SplitGlobs(*frontend)
	}
	if *candPath != "" {
		f, err := os.Open(*candPath)
		check(err)
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		o.Candidates = []string{}
		for sc.Scan() {
			if l := strings.TrimRight(sc.Text(), "\r"); l != "" {
				o.Candidates = append(o.Candidates, l)
			}
		}
		f.Close()
	}
	if *watching {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		check(watch(ctx, o, *output, os.Stderr))
		return
	}
	if *stdio {
		check(gotw.Stdio(o, os.Stdin, os.Stdout))
		return
	}
	if *postcssPlugin {
		save(*output, gotw.PostCSSPlugin)
		return
	}
	res, err := gotw.Build(o)
	if res.Version != 0 {
		fmt.Fprintln(os.Stderr, chosen(res))
	}
	check(err)
	for _, w := range res.Warnings {
		fmt.Fprintln(os.Stderr, warning(w))
	}
	if o.Candidates == nil {
		fmt.Fprintf(os.Stderr, "%s: %s\n", command, scanned(res))
	}
	save(*output, res.CSS)
}

// version is the version of a released program, which tools/programs sets.
var version string

// versions says what this program is. Without version, it asks Go, which knows
// the version that go install was asked for, or the commit.
func versions() string {
	own := version
	if info, ok := debug.ReadBuildInfo(); ok && own == "" {
		own = info.Main.Version
	}
	return fmt.Sprintf("%s %s, a port of Tailwind CSS %s and %s", command, own, tailwind.Version, tailwind4.Version)
}

// save writes text to the file at path, or to standard output without one.
func save(path, text string) {
	if path == "" {
		os.Stdout.WriteString(text)
		return
	}
	check(writeFile(path, text))
}

// writeFile writes the file, and creates its folder if there is none, as
// Tailwind's commands do.
func writeFile(path, text string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(text), 0o644)
}

// scanned says what a stylesheet was built from.
func scanned(res gotw.Result) string {
	s := fmt.Sprintf("%d files, %d candidates", len(res.Files), res.Candidates)
	if len(res.Libraries) > 0 {
		s += ", with components from " + strings.Join(res.Libraries, ", ")
	}
	return s
}

// chosen says which version of Tailwind CSS is in use, and why.
func chosen(res gotw.Result) string {
	s := fmt.Sprintf("%s: Tailwind %d", command, res.Version)
	if res.VersionReason != "" {
		s += ", because " + shortPaths(res.VersionReason)
	}
	return s
}

// SplitGlobs splits a comma-separated glob list at commas outside braces,
// so "./**/*.{templ,go},./x/*.html" is two globs.
func SplitGlobs(s string) []string {
	var out []string
	depth, start := 0, 0
	for i, c := range s {
		switch c {
		case '{':
			depth++
		case '}':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	return append(out, strings.TrimSpace(s[start:]))
}

var command string // the name in messages

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, message(err))
		os.Exit(1)
	}
}

func message(err error) string {
	s := command + ": " + shortPaths(strings.TrimPrefix(err.Error(), "gotw: "))
	var needsEngine *tailwind.UnsupportedError
	if errors.As(err, &needsEngine) {
		s += "\nThe command gotwjs has one, in Go too: https://github.com/gav4you/go4wind#configs-that-run-code"
	}
	return s
}

func warning(text string) string { return command + ": warning: " + shortPaths(text) }

// shortPaths makes the paths in a message relative that are in the working
// directory.
func shortPaths(text string) string {
	wd, err := os.Getwd()
	if err != nil {
		return text
	}
	dir := strings.TrimSuffix(wd, string(filepath.Separator)) + string(filepath.Separator)
	return regexp.MustCompile(`(^|[^\w./\\-])`+regexp.QuoteMeta(dir)+`([^\s:])`).ReplaceAllString(text, "$1$2")
}
