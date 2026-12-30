// Package cli is the go4wind command, shared by cmd/go4wind and by go4windjs, which adds
// a JavaScript engine for the config.
package cli

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/internal/crash"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/nodejs"
	"github.com/gav4you/go4wind/internal/outfile"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// Main runs the program name with the arguments of this process. o has what no
// argument sets, and more are the commands that only this program has.
func Main(name string, o go4wind.Options, more ...Command) {
	command, others = name, more
	tailwind.Console = os.Stderr
	if node := nodejs.FromEnvironment(); node != nil && o.ReadConfig == nil && o.LoadModule == nil {
		o.ReadConfig, o.LoadModule = node.ReadConfig, node.LoadModule
		projectNode = node
		jsmodule.HasNode.Store(true)
	}
	run, args := runBuild, os.Args[1:]
	if len(args) > 0 {
		for _, c := range more {
			if args[0] == c.Name {
				os.Exit(started(func() int { return c.Run(args[1:], os.Stdout, os.Stderr) }, os.Stderr))
			}
		}
		switch args[0] {
		case "check":
			run, args = runCheck, args[1:]
		case "init":
			run, args = runInit, args[1:]
			if isTailwind3() {
				run = func(_ go4wind.Options, args []string, stdout, stderr io.Writer) int {
					return runInit3(args, stdout, stderr)
				}
			}
		case "canonicalize":
			run, args = runCanonicalize, args[1:]
		case "sort":
			run, args = runSort, args[1:]
		case "lsp":
			run, args = runLSP, args[1:]
		case "mcp":
			run, args = runMCP, args[1:]
		case "docs":
			run, args = runDocs, args[1:]
		case "explain", "find", "theme":
			run = runQuestion
		}
	}
	os.Exit(started(func() int { return run(o, args, os.Stdout, os.Stderr) }, os.Stderr))
}

// started runs a command, and says what to do if that crashes.
func started(run func() int, stderr io.Writer) (status int) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintln(stderr, message(crash.Error(r)))
			status = 2 // as Go does
		}
	}()
	return run()
}

// projectNode runs the project's configs and plugins, if the package from npm started this.
var projectNode nodejs.Node

// Command is a command of a program, such as "migrate". Run returns its exit
// status.
type Command struct {
	Name string
	Run  func(args []string, stdout, stderr io.Writer) int
}

const buildUsage = `Builds a project's stylesheet with Tailwind CSS 3 or 4. It takes the options of
Tailwind's own command, so %[1]s can be written wherever that says tailwindcss.

`

// runBuild runs the command without a name, or with the name build, and returns
// its exit status. o has what no argument sets.
func runBuild(o go4wind.Options, args []string, stdout, stderr io.Writer) int {
	f := NewFlags()
	input := f.String("i, input", "", "input CSS `file`, or - for standard input (default: only Tailwind's own styles)")
	output := f.String("o, output", "", "output `file` (default: standard output)")
	watching := f.Optional("w, watch", "keep running, and build again each time a file is saved (needs -o)", isAlways)
	diff := f.Bool("diff", "write nothing, but say how the output file differs from what this command would write, and end with status 1 if it does (needs -o)")
	minify := f.Bool("m, minify", "make the output small, for production")
	optimize := f.Bool("optimize", "only compile new CSS for the browsers that Tailwind 4 supports")
	browsers := f.String("browsers", "", "comma-separated older `browsers` with their oldest versions, e.g. \"chrome 99, safari 15.4\", in which the stylesheet has to work as well; with Tailwind 4 this does what -optimize does")
	config := f.String("c, config", "", "config `file` for Tailwind 3 (default: tailwind.config.js, .cjs, .mjs, .ts, .cts, .mts or .json in -cwd, or else in a -frontend folder)")
	content := f.String("content", "", "comma-separated `globs` of the files to scan with Tailwind 3, in place of the config's, e.g. \"./**/*.templ,./**/*.go\" (default without a config: all files that git does not ignore)")
	cwd := f.String("cwd", ".", "`folder` to work in: the paths in the other options start there (default: the current folder)")
	version := f.Int("tailwind", "`version` of Tailwind CSS, 3 or 4 (default: the one that the input CSS is written for; without -i, 3 if there is a config, and otherwise 4)")
	frontend := f.String("frontend", "", "comma-separated `folders` of Node front ends, e.g. \"web\", to scan together with the Go files and templates")
	noLibraries := f.Bool("no-libraries", "do not scan the packages with templ or gomponents components that the scanned files import")
	plugins := f.String("plugins", "", "comma-separated `names` of Go plugins to use with Tailwind 3 besides the config's ("+strings.Join(tailwind.PluginNames(), ", ")+")")
	noPrefix := f.Bool("no-autoprefixer", "leave out the vendor prefixes that Tailwind 3's command adds")
	pipeline := f.String("pipeline", string(go4wind.CLI), "`name` of the tool whose output to write: cli for Tailwind's command (default), postcss for its plugin in a bundler's PostCSS config, without vendor prefixes, or next for a production build of Next 16, which also minifies")
	inlineImports := f.Bool("inline-imports", "put the CSS files that the input imports in the output of the pipelines postcss and next too, as Tailwind 4 always does")
	candidates := f.String("candidates", "", "`file` with a class name on each line, to use in place of scanning files")
	sourceMap := f.Optional("map", "add a source map for the developer tools of a browser, with Tailwind 4 (-map=`file`: in a file of its own)", isAnything)
	silent := f.Bool("silent", "print only errors")
	f.Optional("p, poll", "changes nothing, because -watch never relies on the system to report a save", isNumber)
	postcssPlugin := f.Bool("postcss-plugin", "write the PostCSS plugin that lets a Node build use this command in place of tailwindcss, e.g. with -o go4wind.cjs")
	vitePlugin := f.Bool("vite-plugin", "write the plugin that does the same for Vite with Tailwind 4, in place of @tailwindcss/vite, e.g. with -o go4wind.js, or go4wind.ts in a project with TypeScript")
	webpackLoader := f.Bool("webpack-loader", "write the loader that does the same for webpack, Rspack and Turbopack without PostCSS, in place of @tailwindcss/webpack, @tailwindcss/turbopack or @rsbuild/plugin-tailwindcss, e.g. with -o go4wind-loader.cjs")
	bunPlugin := f.Bool("bun-plugin", "write the plugin that does the same for Bun's bundler, in place of bun-plugin-tailwind, and for esbuild, with Tailwind 4, e.g. with -o go4wind-tailwind.js, or go4wind-tailwind.ts in a project with TypeScript")
	stdio := f.Bool("stdio", "build what a Node build asks for on standard input: how these plugins run this command")
	printVersion := f.Bool("version", "print the version of this command and those of Tailwind CSS that it is a port of")
	// Options of Tailwind's own commands that are not for new projects
	purge := f.String("purge", "", "")
	postcss := f.Optional("postcss", "", isAnything)

	var notes []string
	f.Unknown = func(option string) { notes = append(notes, "ignoring "+option+", because there is no such option") }
	f.ReadsOn = true // "pnpm run css -- --watch" passes the two dashes on
	words, err := f.Parse(args)
	switch {
	case err == flag.ErrHelp, len(args) == 0 && isTerminal(stdout), len(args) > 0 && args[0] == "help":
		fmt.Fprintf(stdout, "Usage: %[1]s [build] -i input.css -o output.css [options]\n       %[1]s check [options] [files]\n       %[1]s init [options]\n       %[1]s sort [options] [files]\n       %[1]s canonicalize [options] [class names]\n       %[1]s explain [options] class names\n       %[1]s find [options] CSS or words\n       %[1]s theme [options] [part]\n       %[1]s lsp [options]\n       %[1]s mcp [options]\n       %[1]s docs [pages]\n", command)
		for _, c := range others {
			fmt.Fprintf(stdout, "       %s %s [options]\n", command, c.Name)
		}
		fmt.Fprintf(stdout, "\n"+buildUsage, command)
		f.List(stdout)
		return 0
	case err != nil:
		return Misused(stderr, command, err)
	case *printVersion:
		fmt.Fprintln(stdout, versions())
		return 0
	case len(words) > 0 && words[0] == "build":
		words = words[1:]
	case len(args) > 0 && !isOption(args[0]) && !isStylesheet(args[0]):
		return Misused(stderr, command, fmt.Errorf("there is no command %s", args[0]))
	}

	if i := slices.IndexFunc(words, isStylesheet); i >= 0 && *input == "" {
		// Tailwind 3 takes it as well, and says that this is of the past
		*input = words[i]
		words = slices.Delete(words, i, i+1)
		notes = append(notes, "taking "+*input+" for the input CSS, but it is better with -i before it")
	}
	if len(words) > 0 {
		notes = append(notes, "ignoring "+listed(words)+", because a file needs -i or -o before it, and a glob quotes around it")
	}
	if *content == "" {
		*content = *purge
	}

	if *version == 0 && isTailwind3() {
		*version = 3
	}
	o.Version, o.Input, o.ConfigPath, o.Dir = *version, PathIn(*cwd, *input), PathIn(*cwd, *config), *cwd
	o.Minify, o.Optimize, o.SourceMap, o.NoLibraries = *minify, *optimize, sourceMap.Given, *noLibraries
	o.Pipeline, o.NoAutoprefixer, o.InlineImports = go4wind.Pipeline(*pipeline), *noPrefix, *inlineImports
	if *plugins != "" {
		o.Plugins = strings.Split(*plugins, ",")
	}
	if *browsers != "" {
		o.Browsers = strings.Split(*browsers, ",")
	}
	if *content != "" {
		o.Content = SplitGlobs(*content)
	}
	if *frontend != "" {
		o.Frontend = SplitGlobs(*frontend)
	}
	to := target{sourceMap: PathIn(*cwd, sourceMap.Value)}
	if *output != "-" { // which is standard output for Tailwind 4
		to.stylesheet = PathIn(*cwd, *output)
	}
	fail := func(status int, err error) int {
		fmt.Fprintln(stderr, message(err))
		markError(stderr, err)
		return status
	}
	writesPlugin := *postcssPlugin || *vitePlugin || *webpackLoader || *bunPlugin
	switch {
	case overwrites(*cwd, *input, to.stylesheet):
		from := to.stylesheet
		if *input != "-" {
			from = PathIn(*cwd, *input)
		}
		return fail(2, fmt.Errorf("Specified input file %s and output file %s are identical.", from, to.stylesheet))
	case sourceMap.Value == "-":
		return fail(2, errors.New("-map needs the name of a file, or nothing for a source map in the stylesheet"))
	case isStylesheet(sourceMap.Value):
		return fail(2, fmt.Errorf("-map=%[1]s would write the source map in place of the stylesheet. Write -map=%[1]s.map, or only -map to have it at the end of the output", sourceMap.Value))
	case watching.Given && (to.stylesheet == "" || *candidates != "" || writesPlugin):
		return fail(2, errors.New("-watch needs -o and cannot be used with -candidates, -postcss-plugin, -vite-plugin, -webpack-loader or -bun-plugin"))
	case *diff && (to.stylesheet == "" || watching.Given || *stdio || writesPlugin):
		return fail(2, errors.New("-diff needs -o and cannot be used with -watch, -stdio, -postcss-plugin, -vite-plugin, -webpack-loader or -bun-plugin"))
	}
	noBuild := 1
	if *diff {
		noBuild = 2 // because 1 stands for a difference
	}
	if *candidates != "" {
		if o.Candidates, err = readLines(PathIn(*cwd, *candidates)); err != nil {
			return fail(noBuild, err)
		}
	}
	if *input == "-" {
		if err := readStandardInput(&o); err != nil {
			return fail(noBuild, err)
		}
	}
	own, prefixes, minifies := ownPlugins(o)
	if len(own) > 0 && projectNode != nil {
		o.Around = projectNode.After(own...)
	}
	if postcss.Given {
		switch is3 := usesTailwind3(o); {
		case is3 && projectNode != nil:
			o.Around = projectNode.Around(PathIn(*cwd, postcss.Value), *cwd, own...)
		case is3:
			return fail(2, fmt.Errorf("the plugins of a PostCSS config are written in JavaScript, which %s does not run. Without -postcss it inlines imports and adds vendor prefixes by itself", command))
		default:
			notes = append(notes, "ignoring -postcss, because only Tailwind 3 has it")
		}
	}
	if o.Around != nil {
		o.Around.Prefixes, o.Around.Minifies = prefixes, minifies
	}
	news := stderr
	if *silent {
		news = io.Discard
	}
	if !*stdio {
		for _, note := range notes {
			fmt.Fprintln(news, warning(note))
		}
	}

	switch {
	case *diff:
		res, err := go4wind.Diff(o, to.stylesheet)
		report(res.Result, err, news)
		if err != nil {
			return fail(noBuild, inputMissing(err, o.Input))
		}
		if o.Candidates == nil {
			fmt.Fprintf(news, "%s: %s\n", command, scanned(res.Result))
		}
		for _, p := range res.Problems {
			fmt.Fprintln(stdout, p)
		}
		mark(stderr, res.Problems)
		if len(res.Problems) > 0 {
			return fail(1, fmt.Errorf("%s is out of date; without -diff, this command writes it again", to.stylesheet))
		}
		fmt.Fprintf(news, "%s: %s is up to date\n", command, to.stylesheet)
		return 0
	case watching.Given:
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		err = watch(ctx, o, to, news, stderr)
	case *stdio:
		if runtime.NumCPU() == 1 {
			// Go would let the builds wait for up to 10 ms each time that nothing
			// comes from standard input: reading from it takes one of these.
			runtime.GOMAXPROCS(2)
		}
		err = go4wind.Stdio(o, os.Stdin, stdout)
	case *postcssPlugin:
		err = save(to.stylesheet, withCommand(go4wind.PostCSSPlugin, to.stylesheet), stdout)
	case *vitePlugin:
		err = save(to.stylesheet, withCommand(go4wind.VitePlugin, to.stylesheet), stdout)
	case *webpackLoader:
		err = save(to.stylesheet, withCommand(go4wind.WebpackLoader, to.stylesheet), stdout)
	case *bunPlugin:
		err = save(to.stylesheet, withCommand(go4wind.BunPlugin, to.stylesheet), stdout)
	default:
		err = build(o, to, stdout, news)
	}
	if err != nil {
		return fail(noBuild, err)
	}
	return 0
}

// readStandardInput has a build take its input CSS from standard input, for "-i -".
// Imports start in the current folder then, also with -cwd, as with Tailwind's own
// commands.
func readStandardInput(o *go4wind.Options) error {
	css, err := io.ReadAll(os.Stdin)
	o.Input, o.InputCSS = "stdin.css", cmp.Or(string(css), "\n")
	return err
}

// overwrites reports whether the output goes to the file that the input CSS comes
// from, so that this would be lost.
func overwrites(cwd, input, output string) bool {
	from, err := os.Stat(PathIn(cwd, input))
	if input == "-" {
		from, err = os.Stdin.Stat()
	}
	to, missing := os.Stat(output)
	return err == nil && missing == nil && to.Mode().IsRegular() && os.SameFile(from, to)
}

// build builds the stylesheet once and saves it. It prints the warnings to news, what
// the stylesheet was made of and how long that took.
func build(o go4wind.Options, to target, stdout, news io.Writer) error {
	start := time.Now()
	head := headroom()
	res, err := go4wind.Build(o)
	runtime.KeepAlive(head)
	report(res, err, news)
	if err != nil {
		return inputMissing(err, o.Input)
	}
	css, err := to.addSourceMap(res)
	if err != nil {
		return err
	}
	update := ""
	if to.stylesheet == "" {
		err = save("", css, stdout)
	} else {
		_, update, err = outfile.WriteStylesheet(to.stylesheet, css)
	}
	if update != "" {
		fmt.Fprintf(news, "%s: %s\n", command, update)
	}
	if err != nil {
		return err
	}
	about := done(time.Since(start))
	if o.Candidates == nil {
		about = scanned(res) + ". " + about
	}
	fmt.Fprintf(news, "%s: %s\n", command, about)
	return nil
}

// done says how long a build took, in the words of Tailwind's own commands. Other
// programs wait for these: the tasks of an editor, or a script that starts the server
// after the first build.
func done(took time.Duration) string {
	return fmt.Sprintf("Done in %v", max(took.Round(time.Millisecond), time.Millisecond))
}

// inputMissing returns the error for an input CSS that is not there as Tailwind's
// commands word it, and any other err as it is.
func inputMissing(err error, input string) error {
	var open *fs.PathError
	if input == "" || !errors.Is(err, fs.ErrNotExist) || !errors.As(err, &open) {
		return err
	}
	if full, _ := filepath.Abs(input); full != filepath.Clean(open.Path) {
		return err // another file
	}
	return fmt.Errorf("Specified input file %s does not exist.", input)
}

// headroom has the garbage collector run less often. It does so each time the memory in
// use has doubled, which is often in a program that has just started. It counts these
// 32 MB too, although the system provides no memory for them, as nothing writes there.
func headroom() []byte {
	collectLater()
	return make([]byte, 32<<20)
}

// collectLater puts off the garbage collector's first run. It would be at 4 MB, and so
// at once because of these 32. With 1600 percent it is at 64 MB, and after it everything
// is as usual.
func collectLater() {
	if percent := debug.SetGCPercent(1600); percent == 100 {
		runtime.AddCleanup(new([64]byte), func(percent int) { debug.SetGCPercent(percent) }, percent)
	} else if percent != 1600 { // it is with two commands in one program, as in tests: the first puts it back
		debug.SetGCPercent(percent) // someone chose it, with GOGC
	}
}

// report prints the version of Tailwind CSS that a stylesheet was built with, and the
// warnings. err is that of the build.
func report(res go4wind.Result, err error, news io.Writer) {
	if res.Version != 0 {
		fmt.Fprintln(news, chosen(res))
	}
	if err != nil {
		return
	}
	for _, w := range res.Warnings {
		fmt.Fprintln(news, warning(w))
	}
}

// target is the files that a build writes.
type target struct {
	stylesheet string // "" for standard output
	sourceMap  string // "" for a source map in the stylesheet, if there is one
}

// addSourceMap returns the stylesheet with its source map, if it has one, or with
// the name of the file that it saves that in.
func (t target) addSourceMap(res go4wind.Result) (css string, err error) {
	if t.sourceMap == "" || res.SourceMap == "" {
		return res.WithSourceMap(), nil
	}
	if _, err := outfile.Write(t.sourceMap, res.SourceMap); err != nil {
		return "", err
	}
	file, err := filepath.Abs(t.sourceMap)
	if err != nil {
		return "", err
	}
	folder, err := filepath.Abs(filepath.Dir(t.stylesheet))
	if err != nil {
		return "", err
	}
	// The name starts in the folder of the stylesheet
	name, err := filepath.Rel(folder, file)
	if err != nil {
		return "", err
	}
	return res.CSS + "\n/*# sourceMappingURL=" + filepath.ToSlash(name) + " */\n", nil
}

// usesTailwind3 says whether a project is one for Tailwind 3.
func usesTailwind3(o go4wind.Options) bool {
	o.Candidates = []string{} // so that there is not much to do
	res, _ := go4wind.Build(o)
	return res.Version == 3
}

// Misused prints what is wrong with the options of a command such as "go4wind
// check", and returns the exit status for that.
func Misused(stderr io.Writer, name string, err error) int {
	fmt.Fprintf(stderr, "%[1]s: %[2]v\nRun %[1]s -h for the options.\n", name, err)
	return 2
}

// PathIn returns a path that starts in the folder dir. As with Tailwind's commands, the
// folder a in a/../b.css need not be there.
func PathIn(dir, path string) string {
	if path == "" || dir == "." && !strings.Contains(path, "..") {
		return path
	}
	return jsmodule.From(dir, path)
}

func isAlways(word string) bool { return word == "always" }

func isNumber(word string) bool {
	_, err := strconv.ParseFloat(word, 64)
	return err == nil
}

func isAnything(word string) bool { return true }

// isStylesheet says whether a word is the name of a .css file, or .pcss and the
// like.
func isStylesheet(word string) bool { return strings.HasSuffix(filepath.Ext(word), "css") }

func isTerminal(w io.Writer) bool {
	file, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// listed names the first of the words, and counts the rest.
func listed(words []string) string {
	if n := len(words) - 3; n > 0 {
		return fmt.Sprintf("%s and %d more", strings.Join(words[:3], ", "), n)
	}
	return strings.Join(words, ", ")
}

// readLines returns the lines of a file that have something in them.
func readLines(name string) ([]string, error) {
	file, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	lines := []string{}
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1<<20), 1<<20)
	for scanner.Scan() {
		if line := strings.TrimRight(scanner.Text(), "\r"); line != "" {
			lines = append(lines, line)
		}
	}
	return lines, scanner.Err()
}

// version is the version of a released program, which tools/programs sets.
var version string

// versions says what this program is.
func versions() string {
	return fmt.Sprintf("%s %s, a port of Tailwind CSS %s and %s", command, ownVersion(), tailwind.Version, tailwind4.Version)
}

// ownVersion returns the version of this program. Without version, it asks Go, which
// knows the version that go install was asked for, or the commit.
func ownVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok && version == "" {
		return info.Main.Version
	}
	return version
}

// save writes text to the file at path, or to standard output without one.
func save(path, text string, stdout io.Writer) error {
	if path == "" {
		_, err := io.WriteString(stdout, text)
		return err
	}
	_, err := outfile.Write(path, text)
	return err
}

// scanned says what a stylesheet was built from.
func scanned(res go4wind.Result) string {
	s := fmt.Sprintf("%d files, %d candidates", len(res.Files), res.Candidates)
	if len(res.Libraries) > 0 {
		s += ", with components from " + strings.Join(res.Libraries, ", ")
	}
	return s
}

// chosen says which version of Tailwind CSS is in use, and why.
func chosen(res go4wind.Result) string {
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

var (
	command string    // the name in messages
	others  []Command // of this program alone
)

func message(err error) string {
	s := command + ": " + shortPaths(strings.TrimPrefix(err.Error(), "go4wind: "))
	var needsEngine *tailwind.UnsupportedError
	switch {
	case errors.As(err, &needsEngine):
		s += "\nThe command go4windjs has one, in Go too: https://github.com/gav4you/go4wind#configs-that-run-code"
	case strings.Contains(s, ": it is not installed, and not one "):
		s += "\nHow to get it, with npm or without: https://github.com/gav4you/go4wind/blob/main/docs/config.md#plugins-from-npm"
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
	real, err := filepath.EvalSymlinks(wd) // Tailwind 4 finds files by their real paths
	if err != nil {
		real = wd
	}
	for _, dir := range slices.Compact([]string{wd, real}) {
		dir = strings.TrimSuffix(dir, string(filepath.Separator)) + string(filepath.Separator)
		text = regexp.MustCompile(`(^|[^\w./\\-])`+regexp.QuoteMeta(dir)+`([^\s:])`).ReplaceAllString(text, "$1$2")
	}
	return text
}
