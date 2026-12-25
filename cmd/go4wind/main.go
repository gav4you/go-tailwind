// Command go4wind builds a Tailwind CSS 3.4 or 4.3 stylesheet in pure Go. It takes
// the options of Tailwind's own command, and more:
//
//	go4wind [build] -i input.css -o output.css [-watch] [-diff] [-minify] [options]
//	go4wind check [options] [files]
//	go4wind init [options]
//
// It works out which version of Tailwind a project uses, and says so. Input CSS
// with @import "tailwindcss" is for Tailwind 4, and with @tailwind base for
// Tailwind 3. Without -i it is 3 if there is a config, and otherwise 4.
//
// For Tailwind 4 the config is in the input CSS, and the files in the current
// folder that git does not ignore are scanned, unless it says otherwise.
//
// For Tailwind 3 the config is a tailwind.config.js or .ts file, or JSON with
// the same keys; it is read in Go, without Node. The files that its content
// globs name are scanned with the Go port of Tailwind's default extractor.
//
// With both, the packages of templ components that the scanned Go and templ
// files import are scanned too.
//
// "go4wind check" reports misspelled and unknown classes in those files. "go4wind init"
// writes the input CSS or the config for a project's first build, with the
// settings that its pages have for Tailwind's script for the browser.
//
// go4wind -h, go4wind check -h and go4wind init -h list the options, and
// https://github.com/gav4you/go4wind#documentation says more about them. The
// library form is package go4wind.
package main

import (
	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/internal/cli"
)

func main() { cli.Main("go4wind", go4wind.Options{}) }
