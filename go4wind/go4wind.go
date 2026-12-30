// Package go4wind builds a Tailwind CSS 3.4.19 or 4.3.5 stylesheet in pure Go, for
// use from Go code and go:generate.
//
// It works out from the project which of the two to use, see [Options.Version].
//
// For Tailwind 4 the config is in the input CSS, and it finds the files to scan
// by itself.
//
// For Tailwind 3 the config is the project's own tailwind.config.js or .ts, or
// the same thing as JSON or as a Go value. No Node is needed: the file is read
// in Go ([tailwind.LoadConfigFile]). There is no JavaScript engine, so a config
// that needs one is an error that says where. Plugins are written in the
// config, are Go ports of those on npm ([tailwind.PluginNames] lists them), or are
// installed packages that are as easy to read as a config.
//
// The input CSS for Tailwind 4 can name such files too, with @config and
// @plugin. [tailwind4.PluginNames] lists the Go ports that it knows.
//
// From go:generate, either run the command. This puts it into your go.mod:
//
//	go get -tool github.com/gav4you/go4wind/cmd/go4wind
//
// And this runs it:
//
//	//go:generate go tool go4wind -i styles/input.css -minify -o static/app.css
//
// Or call [Write] from a small generator program:
//
//	err := go4wind.Write(go4wind.Options{
//		Input:  "styles/input.css",
//		Minify: true,
//	}, "static/app.css")
//
// While you work on a project, [Watch] builds again each time a file is saved,
// and a [Builder] builds when it is asked to. Both redo only what changed:
//
//	err := go4wind.Watch(ctx, options, func(e go4wind.Event) {
//		if e.Err != nil {
//			log.Print(e.Err) // and the last good stylesheet stays
//			return
//		}
//		if err := os.WriteFile("static/app.css", []byte(e.CSS), 0o644); err != nil {
//			log.Print(err)
//		}
//	})
//
// A running app can make a stylesheet for Tailwind 4 with [BuildText], from texts
// in place of files: when it starts, from the templates in its binary, or from
// pages in a database.
//
// A Node build, such as Vite's, can get its stylesheets from here as well:
// [PostCSSPlugin], [VitePlugin], [WebpackLoader] or [BunPlugin] takes the place of
// Tailwind's own plugin in it, and asks [Stdio] for them.
//
// [Check] finds misspelled and unknown classes, for example as one of your tests.
package go4wind

import (
	"cmp"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/around"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/lightningcss"
	"github.com/gav4you/go4wind/internal/outfile"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// Pipeline is what runs around Tailwind.
type Pipeline string

const (
	// CLI is the Tailwind CLI. For Tailwind 3 that is postcss-import,
	// formatting, and autoprefixer (unless NoAutoprefixer) for the browsers in
	// the project's browserslist config.
	CLI Pipeline = "cli"
	// PostCSS is Tailwind's PostCSS plugin, as a bundler's PostCSS config runs
	// it. For Tailwind 3 (tailwindcss, as in Postiz) there is no formatting and
	// no autoprefixer. For Tailwind 4 (@tailwindcss/postcss) the addresses in
	// the stylesheets that Input imports start from Input, so that a bundler
	// finds the files.
	PostCSS Pipeline = "postcss"
	// Next is PostCSS followed by the lightningcss minify of Next 16's
	// Turbopack build (targets chrome/edge/firefox 111, safari 16.4): the
	// CSS a Next production build ships. Checked byte for byte against npm
	// lightningcss 1.33.0 on Postiz's sheet, Tailwind's full utility set and
	// all its variants, Bootstrap, Pico, Open Props, Bulma, lightningcss's own
	// test inputs and random rules. The last digit of a calculated colour,
	// for which npm's asks the C library, is that of a Linux with glibc 2.41
	// or newer. A failure in the minifier is an error, not CSS.
	Next Pipeline = "next"
)

// TemplContent are content globs for a templ project: templ sources and Go
// files (which include templ's generated *_templ.go). Tailwind's default
// extractor reads them as plain text, like any other file. Packages of templ
// components that the app imports need no glob: see [Options.NoLibraries]. For a
// project that also has a Node front end, set [Options.Frontend] instead.
var TemplContent = []string{"./**/*.templ", "./**/*.go", "!./**/node_modules"}

// Options says what to build.
type Options struct {
	// Version is the version of Tailwind CSS, 3 or 4. 0 means the one that the
	// project is written for:
	//
	//   - Input, or a stylesheet that it imports, tells it. With
	//     `@import "tailwindcss"` it is for 4, else with `@tailwind base` for 3,
	//     else with a rule that only Tailwind 4 has, such as @theme, for 4.
	//     Without any of these it is for 3, unless a package.json in Dir or in a
	//     folder that Frontend names asks only for tailwindcss 4.
	//   - Without an Input it is 3 if there is a config in one of these folders,
	//     or a package.json that asks for tailwindcss 3, or if there are options
	//     that are only for 3, or a Pipeline other than CLI. Otherwise it is 4.
	//
	// Tailwind 4 has its config in Input, which can name a config file with
	// @config and plugins with @plugin. It scans all files in Dir that git does
	// not ignore, unless Input says otherwise. Config and Plugins are errors with
	// it. ConfigPath and Content have no effect but a warning, as in Tailwind's
	// own command.
	Version int
	// ConfigPath is the Tailwind config: a .js, .cjs, .mjs, .ts, .cts, .mts
	// or .json file, see tailwind.LoadConfigFile. Empty means the one in Dir
	// (tailwind.ConfigFiles) or else in a folder that Frontend names, or
	// Tailwind's defaults when there is none. A config that Input names with
	// @config is used instead.
	ConfigPath string
	// Config is the config as a Go value, instead of a file: what
	// tailwind.ResolveConfig takes.
	Config *tailwind.Obj
	// ReadConfig reads the config file instead of tailwind.ReadConfigFile.
	// go4windjs.ReadConfig, in the module github.com/gav4you/go4wind/go4windjs,
	// runs it in a JavaScript engine.
	ReadConfig func(name string, readFile func(string) ([]byte, error)) (*tailwind.Obj, error)
	// LoadModule loads the plugins and configs that Input names with @plugin and
	// @config, for Tailwind 4, instead of tailwind4.LoadModule. go4windjs.LoadModule
	// runs them in a JavaScript engine.
	LoadModule func(tailwind4.ModuleRequest) (tailwind4.Module, error)
	// Plugins are Go plugins to enable besides the config's own, by name
	// (tailwind.PluginNames).
	Plugins []string
	// Content replaces the config's content globs when not nil. If it is nil and
	// there is no config, a build for Tailwind 3 scans all files in Dir that git
	// does not ignore, as one for Tailwind 4 does. Tailwind 3 itself would find
	// no classes.
	Content []string
	// Frontend names the folders of Node front ends, such as "web", that share
	// this stylesheet with the Go code. Next to the content globs, it scans the
	// templ, Go and html/template files in Dir, and the HTML, JavaScript,
	// TypeScript, JSX, Vue, Svelte, Astro and Markdown files of the front ends.
	//
	// If the config file is in one of these folders, its content globs start
	// from there, where Node runs Tailwind, and they alone say which files of
	// that front end to scan.
	//
	// It leaves out node_modules, the dist, build, out and coverage folders of
	// a front end, and scripts in its public and static folders. A glob that
	// starts in one of them, such as ./node_modules/flowbite/**/*.js, still
	// finds its files.
	//
	// With Tailwind 4 it scans all files in Dir and in these folders that git
	// does not ignore, also when a source(…) in Input names fewer.
	Frontend []string
	// Dir is the folder of the project, where content globs and the folders in
	// Frontend start (Tailwind uses the process's working directory). Empty means
	// ".". Input and ConfigPath don't start there: they are paths as for os.Open.
	Dir string
	// Input is the input CSS file. Empty means
	// "@tailwind base; @tailwind components; @tailwind utilities;", or
	// `@import "tailwindcss";` for Tailwind 4.
	// Its @imports are relative to its directory.
	Input string
	// InputCSS is the input CSS itself, when no file has it: a framework can put it
	// together from the project's stylesheet and rules of its own. Input can still
	// name the file that it stands for, which does not have to exist: then imports
	// and other paths in it start from the folder of that file, and messages name
	// it. Without Input they start from Dir.
	//
	// A build with it still reads files: those that the stylesheet imports, its
	// config and plugins, and the ones with the class names. For stylesheets from
	// people whom you don't trust with that, use BuildText, which never looks at the
	// disk.
	InputCSS string
	// NoLibraries leaves component libraries out. Otherwise, when Go or templ
	// files are among those to scan, the packages they import that have
	// components made with templ or gomponents are scanned too, wherever they
	// are: in the module cache, vendor, a go.work workspace or the directory of
	// a replace directive. The theme applies to them as to the app. For vendor
	// and workspaces, and to download a library that is not in the module cache
	// yet, this needs the go command. With NoLibraries it is never started, so the
	// stylesheet can then name files of a module by their path in Go only where
	// go.mod says enough.
	NoLibraries bool
	// Candidates, when not nil, are used instead of scanning content.
	Candidates []string
	// Pipeline defaults to CLI.
	Pipeline Pipeline
	// InlineImports puts the CSS files that Input imports in the output, as
	// postcss-import before tailwindcss in a PostCSS config does. The CLI
	// pipeline always does, and so does Tailwind 4; PostCSS and Next for
	// Tailwind 3 otherwise leave such an @import for a bundler, with a warning.
	InlineImports bool
	// NoAutoprefixer skips autoprefixer in the CLI pipeline.
	NoAutoprefixer bool
	// Minify makes the stylesheet small, for production, with the same result as
	// the option --minify of Tailwind's command. For Tailwind 4 that also compiles
	// nesting and other new CSS for the browsers that it supports. Optimize only
	// does the latter, like the option --optimize, and has no effect for Tailwind 3.
	Minify, Optimize bool
	// Browsers are older browsers in which the stylesheet has to work as well, each
	// with its oldest version, such as "chrome 99" and "safari 15.4". Their names are
	// android, chrome, edge, firefox, ie, ios_saf, opera, safari and samsung.
	//
	// Tailwind 4 is made for Chrome 111, Safari 16.4 and Firefox 128. Chrome 110 and
	// Firefox 112, for example, don't know the colours of its theme. For Browsers the
	// stylesheet also gets colours that they know, and vendor prefixes, and what
	// Optimize does. Nothing helps where a browser has no cascade layers, such as
	// Chrome 98: Tailwind 4 does nothing there. For those there is a warning.
	//
	// With Tailwind 3 these browsers count besides those of the project's browserslist
	// config, for autoprefixer and Minify. With the pipeline Next, which is for the
	// browsers of Next 16, they are an error.
	Browsers []string
	// SourceMap makes Result.SourceMap. Only Tailwind 4 has it.
	SourceMap bool
	// Around are other plugins for PostCSS that run before and after Tailwind 3. It is for the
	// command, which runs them in Node.
	Around *around.Plugins[*tailwind.Node]
}

// Result is a built stylesheet and what went into it.
type Result struct {
	CSS string
	// SourceMap says which line of which stylesheet each part of the CSS comes
	// from, for the developer tools of a browser: the text of a ".map" file. It is
	// empty without Options.SourceMap.
	SourceMap string
	Files     []string // files scanned, libraries included (nil when Candidates were given)
	// Inputs are the other files that the stylesheet comes from: the input CSS and
	// what it imports, the config, and plugins. Installed packages are left out. A tool
	// can watch Files and Inputs, and call Build again. Inputs are there also when the
	// build failed.
	Inputs     []string
	Candidates int      // candidates extracted or given
	Libraries  []string // modules of the imported component packages scanned
	// Version is the version of Tailwind CSS that is in use, 3 or 4, also when
	// the build failed. VersionReason says what in the project it comes from,
	// such as `input.css has @import "tailwindcss"`. It is empty when
	// Options.Version is set.
	Version       int
	VersionReason string
	// Warnings are what Tailwind prints about the config and the build, and
	// problems in the input CSS that did not stop it, as
	// "file:line:column: message", and imported packages that could not be
	// scanned. If the stylesheet asks for classes and has none, one says why.
	Warnings []string
}

// WithSourceMap returns the CSS with the source map in a comment at its end, if
// there is one.
func (r Result) WithSourceMap() string {
	if r.SourceMap == "" {
		return r.CSS
	}
	return r.CSS + "\n/*# sourceMappingURL=data:application/json;base64," +
		base64.StdEncoding.EncodeToString([]byte(r.SourceMap)) + " */\n"
}

// runLightningCSS is the Next pipeline's minifier (a variable for tests).
var runLightningCSS = lightningcss.Run

// Build builds the stylesheet. Unsupported input that the Go ports would
// otherwise panic on comes back as an error. To build again as files change,
// use [Watch] or a [Builder].
func Build(o Options) (Result, error) {
	b := NewBuilder(o)
	b.once = true
	return b.Build()
}

// check reports an option no edit to a file can put right.
func (o Options) check() error {
	switch o.Version {
	case 0, 3:
	case 4:
		if err := o.checkTailwind4(); err != nil {
			return err
		}
	default:
		return fmt.Errorf("go4wind: Version must be 3 or 4, not %d", o.Version)
	}
	if err := o.checkFrontends(); err != nil {
		return err
	}
	for _, name := range o.Plugins {
		if !slices.Contains(tailwind.PluginNames(), strings.TrimSpace(name)) {
			return fmt.Errorf("go4wind: unknown plugin %q (have %s)", name, strings.Join(tailwind.PluginNames(), ", "))
		}
	}
	if _, err := o.olderBrowsers(); err != nil {
		return err
	}
	switch o.Pipeline {
	case "", CLI, PostCSS:
		return nil
	case Next:
		if len(o.Browsers) > 0 {
			return errors.New("go4wind: the pipeline next is for the browsers of Next 16, so it cannot have older ones")
		}
		return nil
	}
	return fmt.Errorf("go4wind: pipeline must be cli, postcss or next, not %q", o.Pipeline)
}

// olderBrowsers reads Browsers.
func (o Options) olderBrowsers() (lightningcss.Browsers, error) {
	b, err := lightningcss.ParseBrowsers(o.Browsers)
	if err != nil {
		return b, fmt.Errorf("go4wind: %w", err)
	}
	return b, nil
}

// loadConfig is readConfig with the options that change the config.
func (o Options) loadConfig(at string, readFile func(string) ([]byte, error)) (cfg *tailwind.Config, path string, err error) {
	cfg, path, err = o.readConfig(at, readFile)
	if err != nil {
		return nil, path, err
	}
	if o.Content != nil {
		cfg.Content, cfg.RawContent = o.Content, nil
	}
	cfg.Content = o.addFrontends(cfg.Content, path)
	if o.Candidates != nil {
		cfg.RawContent = nil
	}
	return cfg, path, nil
}

// readConfig reads the config, with its own content globs. at is the file that
// the input CSS names, or "". path is "" when the config is in no file.
func (o Options) readConfig(at string, readFile func(string) ([]byte, error)) (cfg *tailwind.Config, path string, err error) {
	if path = at; path == "" && o.Config == nil {
		if path = o.ConfigPath; path == "" {
			path = o.findConfig(readFile)
		}
	}
	var plugins []any
	for _, name := range o.Plugins {
		plugins = append(plugins, strings.TrimSpace(name))
	}
	if path == "" {
		cfg, err = tailwind.ResolveConfig(o.Config, plugins...)
		return cfg, "", err
	}
	read := o.ReadConfig
	if read == nil {
		read = tailwind.ReadConfigFile
	}
	user, err := read(path, readFile)
	if err != nil {
		return nil, path, err
	}
	cfg, err = tailwind.ResolveConfigFile(path, user, plugins...)
	return cfg, path, err
}

// findConfig returns the config file in Dir or, if it has none, in the folder
// of a front end. It returns "" when there is none at all.
func (o Options) findConfig(readFile func(string) ([]byte, error)) string {
	for _, dir := range o.configDirs() {
		for _, name := range tailwind.ConfigFiles {
			p := filepath.Join(dir, name)
			if _, err := readFile(p); err == nil {
				return p
			}
		}
	}
	return ""
}

// configDirs returns the folders that the config can be in, in order.
func (o Options) configDirs() []string {
	dirs := []string{o.Dir}
	for _, f := range o.Frontend {
		dirs = append(dirs, o.frontendPath(f))
	}
	return dirs
}

// hasInput reports whether there is an input CSS, in a file or as a text.
func (o Options) hasInput() bool { return o.Input != "" || o.InputCSS != "" }

// inputName is what messages call the input CSS.
func (o Options) inputName() string { return cmp.Or(o.Input, "input.css") }

// inputDir returns the folder that the paths in the input CSS start from.
func (o Options) inputDir() string {
	if o.Input == "" {
		return o.Dir
	}
	return filepath.Dir(o.Input)
}

// readInput returns the input CSS, or "" when there is none.
func (o Options) readInput(readFile func(string) ([]byte, error)) (string, error) {
	if o.InputCSS != "" || o.Input == "" {
		return o.InputCSS, nil
	}
	css, err := readFile(o.Input)
	return jsmodule.Text(css), err
}

// loadInput returns the input CSS for Tailwind 3.
func (o Options) loadInput(readFile func(string) ([]byte, error)) (string, error) {
	switch {
	case o.hasInput():
		return o.readInput(readFile)
	case o.Pipeline == "" || o.Pipeline == CLI:
		return "@tailwind base; @tailwind components; @tailwind utilities", nil // as the command tailwindcss has it
	}
	return "@tailwind base;\n@tailwind components;\n@tailwind utilities;\n", nil
}

// isForBundler reports whether the pipeline is one of a Node build.
func (o Options) isForBundler() bool { return o.Pipeline == PostCSS || o.Pipeline == Next }

// isOptimized reports whether there is a second step after Tailwind 4 itself.
func (o Options) isOptimized() bool {
	return o.Minify || o.Optimize || len(o.Browsers) > 0 || o.Pipeline == Next
}

// engineOptions are Tailwind's options for the pipeline.
func (o Options) engineOptions() tailwind.Options {
	opts := tailwind.Options{From: o.Dir, InlineImports: o.InlineImports, Around: o.Around}
	if o.hasInput() {
		opts.From = filepath.Join(o.inputDir(), filepath.Base(o.inputName()))
	}
	switch o.Pipeline {
	case "", CLI:
		opts.Autoprefixer = !o.NoAutoprefixer
	case PostCSS, Next:
		opts.PostCSS = true
	}
	opts.Minify = o.Minify && o.Pipeline != Next // which has its own way
	// check has read them before
	older, _ := o.olderBrowsers()
	for _, browser := range older.Before(lightningcss.Browsers{}) {
		name, version, _ := strings.Cut(browser, " ")
		// The last one stands for a version that browserslist's data doesn't have yet
		opts.Browsers = append(opts.Browsers, name+" >= "+version, "last 1 "+name+" version")
	}
	return opts
}

// Write builds the stylesheet and writes it to path, leaving the file
// untouched when its content is already the same (so go:generate does not
// change timestamps needlessly). Like Tailwind's commands, it creates the
// file's folder if there is none. If path is a symbolic link, it has to lead to
// a file with the same extension, so that a project can't get another file
// overwritten. A source map is in the file too, see [Result.WithSourceMap]. Write
// prints the warnings to standard error, and a line if the file was from another
// version of Tailwind CSS, because then more of it can change than one expects.
func Write(o Options, path string) error {
	res, err := Build(o)
	if err != nil {
		return err
	}
	for _, w := range res.Warnings {
		fmt.Fprintln(os.Stderr, "go4wind: warning:", w)
	}
	_, update, err := outfile.WriteStylesheet(path, res.WithSourceMap())
	if update != "" {
		fmt.Fprintln(os.Stderr, "go4wind:", update)
	}
	return err
}
