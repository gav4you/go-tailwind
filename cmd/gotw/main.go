// Command gotw builds a Tailwind CSS 3.4 or 4.3 stylesheet in pure Go.
//
//	gotw [-tailwind 3|4] [-c config] [-cwd dir] [-content globs] [-frontend dirs] [-no-libraries] [-i input.css] [-o out.css] [-candidates file] [-plugins a,b] [-pipeline cli|postcss|next] [-inline-imports] [-watch]
//	gotw -postcss-plugin [-o gotw.cjs]
//
// It works out which version of Tailwind a project uses, and says so. Input CSS
// with @import "tailwindcss" is for Tailwind 4, and with @tailwind base for
// Tailwind 3. Without -i it is 3 if there is a config, and otherwise 4. The
// README has the rest.
//
// For Tailwind 4 the config is in the input CSS, and the files in -cwd that git
// does not ignore are scanned, unless it says otherwise.
//
// For Tailwind 3 the config is a tailwind.config.js or .ts file, or JSON with
// the same keys; it is read in Go, without Node. Without -c it is the one in
// -cwd. Without -candidates, the content globs (the config's, or -content) are
// scanned relative to -cwd with the Go port of Tailwind's default extractor.
//
// With both, -frontend scans a Go project together with the Node front ends in
// the folders it names. The packages of templ components that the scanned Go and
// templ files import are scanned too, unless -no-libraries is given.
//
// With -watch it keeps running, and builds again each time one of those files,
// the config, the input CSS or a file that one of these two imports is saved.
// The library form is package gotw.
//
// -postcss-plugin writes the PostCSS plugin that takes the place of tailwindcss
// in a Node build, such as Vite's. The plugin runs this command with -stdio.
//
//	gotw check [-tailwind 3|4] [-c config] [-cwd dir] [-content globs] [-frontend dirs] [-i input.css] [-plugins a,b] [-css globs] [-ignore classes] [-strict] [-json] [files]
//
// reports misspelled and unknown classes in those files. gotw check -h says
// more.
package main

import (
	"github.com/gav4you/go4wind/gotw"
	"github.com/gav4you/go4wind/internal/cli"
)

func main() { cli.Main("gotw", gotw.Options{}) }
