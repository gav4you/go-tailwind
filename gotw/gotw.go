// Package gotw builds a Tailwind CSS 3.4.17 stylesheet in pure Go, for use
// from Go code and go:generate.
//
// There is no JavaScript engine, so a tailwind.config.js cannot be loaded.
// The config is its resolved form exported once to JSON
// (reference/export-config.cjs in this repository: resolveConfig of the
// config, functions dropped), and plugins are the Go ports named in
// Plugins (tailwind.PluginNames lists them).
//
// From go:generate, either run the command:
//
//	//go:generate go run github.com/gav4you/go-tailwind/cmd/gotw -c tailwind.json -content "./**/*.templ,./**/*.go" -pipeline next -o static/app.css
//
// or call Write from a small generator program:
//
//	err := gotw.Write(gotw.Options{
//		ConfigPath: "tailwind.json",
//		Content:    gotw.TemplContent,
//		Input:      "styles/input.css",
//		Pipeline:   gotw.Next,
//	}, "static/app.css")
package gotw

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/gav4you/go-tailwind/lightningcss"
	"github.com/gav4you/go-tailwind/tailwind"
)

// Pipeline is what runs around Tailwind.
type Pipeline string

const (
	// CLI is the Tailwind CLI: postcss-import, formatting, autoprefixer
	// (unless NoAutoprefixer).
	CLI Pipeline = "cli"
	// PostCSS is postcss([tailwindcss]) as a bundler's PostCSS config runs
	// it (Next.js, Postiz): no formatting, no autoprefixer.
	PostCSS Pipeline = "postcss"
	// Next is PostCSS followed by the lightningcss minify of Next 16's
	// Turbopack build (targets chrome/edge/firefox 111, safari 16.4): the
	// CSS a Next production build ships. Checked byte for byte against npm
	// lightningcss 1.33.0 on Postiz's sheet, Tailwind's full utility set,
	// Tailwind's whole variant list as templ content, and Bootstrap, Pico,
	// Open Props and Bulma. Hand-written CSS or arbitrary values outside
	// that can print unminified where upstream would rewrite them; known
	// gaps include light-dark(), the lab/lch/oklch/color()/color-mix colour
	// spaces and math functions other than calc/min/max/clamp (the full list
	// is in NOTES.md, decision 10c). A path that is not ported returns an
	// error, not CSS.
	Next Pipeline = "next"
)

// TemplContent are content globs for a templ project: templ sources and Go
// files (which include templ's generated *_templ.go). Tailwind's default
// extractor reads them as plain text, like any other file. Packages of templ
// components that the app imports need no glob: see Options.NoLibraries.
var TemplContent = []string{"./**/*.templ", "./**/*.go"}

// Options says what to build.
type Options struct {
	// ConfigPath is the resolved Tailwind config as JSON. Required.
	ConfigPath string
	// Plugins are Go plugins to enable, by name (tailwind.PluginNames).
	Plugins []string
	// Content replaces the config's content globs when not nil.
	Content []string
	// Dir is the directory content globs are relative to (Tailwind uses the
	// process's working directory). Empty means ".".
	Dir string
	// Input is the input CSS file. Empty means
	// "@tailwind base; @tailwind components; @tailwind utilities;".
	Input string
	// NoLibraries scans only the content globs. Otherwise, when Go or templ
	// files are among the content, the packages of templ components they
	// import are scanned too, wherever the go command finds them: the module
	// cache, vendor, a go.work workspace or a replace directive. This needs
	// the go command. The config's theme applies to them as to the app.
	NoLibraries bool
	// Candidates, when not nil, are used instead of scanning content.
	Candidates []string
	// Pipeline defaults to CLI.
	Pipeline Pipeline
	// NoAutoprefixer skips autoprefixer in the CLI pipeline.
	NoAutoprefixer bool
}

// Result is a built stylesheet and what went into it.
type Result struct {
	CSS        string
	Files      []string // files scanned, libraries included (nil when Candidates were given)
	Candidates int      // candidates extracted or given
	Libraries  []string // modules of the imported component packages scanned
	Warnings   []string // imported packages that could not be scanned, and why
}

// runLightningCSS is the Next pipeline's minifier (a variable for tests).
var runLightningCSS = lightningcss.Run

// Build builds the stylesheet. Unsupported input that the Go ports would
// otherwise panic on comes back as an error.
func Build(o Options) (res Result, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("gotw: %v", r)
		}
	}()
	if o.ConfigPath == "" {
		return res, fmt.Errorf("gotw: ConfigPath is required")
	}
	cfg, err := tailwind.LoadResolvedConfigFile(o.ConfigPath)
	if err != nil {
		return res, err
	}
	for _, name := range o.Plugins {
		p, ok := tailwind.LookupPlugin(strings.TrimSpace(name))
		if !ok {
			return res, fmt.Errorf("gotw: unknown plugin %q (have %s)", name, strings.Join(tailwind.PluginNames(), ", "))
		}
		cfg.Plugins = append(cfg.Plugins, p)
	}
	if o.Content != nil {
		cfg.Content = o.Content
	}
	css := "@tailwind base;\n@tailwind components;\n@tailwind utilities;\n"
	if o.Input != "" {
		b, err := os.ReadFile(o.Input)
		if err != nil {
			return res, err
		}
		css = string(b)
	}
	cands := o.Candidates
	if cands == nil {
		dir := o.Dir
		if dir == "" {
			dir = "."
		}
		files, err := tailwind.GlobFiles(dir, cfg.Content)
		if err != nil {
			return res, err
		}
		if !o.NoLibraries {
			modules, found, warnings := findLibraries(dir, files)
			res.Libraries, res.Warnings = modules, append(res.Warnings, warnings...)
			files = sorted(append(files, found...))
		}
		set, err := tailwind.ExtractFiles(cfg, files)
		if err != nil {
			return res, err
		}
		for c := range set {
			cands = append(cands, c)
		}
		sort.Strings(cands)
		res.Files = files
	}
	res.Candidates = len(cands)
	var opts tailwind.Options
	switch o.Pipeline {
	case "", CLI:
		opts.Autoprefixer = !o.NoAutoprefixer
	case PostCSS, Next:
		opts.PostCSS = true
	default:
		return res, fmt.Errorf("gotw: pipeline must be cli, postcss or next, not %q", o.Pipeline)
	}
	out, err := tailwind.BuildWith(cfg, css, cands, opts)
	if err != nil {
		return res, err
	}
	if o.Pipeline == Next {
		out = runLightningCSS(out, lightningcss.NextTargets)
	}
	res.CSS = out
	return res, nil
}

// Write builds the stylesheet and writes it to path, leaving the file
// untouched when its content is already the same (so go:generate does not
// change timestamps needlessly). Warnings go to standard error, as from the
// command.
func Write(o Options, path string) error {
	res, err := Build(o)
	if err != nil {
		return err
	}
	for _, w := range res.Warnings {
		fmt.Fprintln(os.Stderr, "gotw: warning:", w)
	}
	if b, err := os.ReadFile(path); err == nil && string(b) == res.CSS {
		return nil
	}
	return os.WriteFile(path, []byte(res.CSS), 0o644)
}
