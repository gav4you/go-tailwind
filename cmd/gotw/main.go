// Command gotw builds a Tailwind CSS 3.4 stylesheet in pure Go.
//
//	gotw [-c config] [-cwd dir] [-content globs] [-no-libraries] [-i input.css] [-o out.css] [-candidates file] [-plugins a,b] [-pipeline cli|postcss|next] [-inline-imports] [-watch]
//
// The config is a tailwind.config.js or .ts file, or JSON with the same keys;
// it is read in Go, without Node. Without -c it is the one in -cwd. Without
// -candidates, the content globs (the config's, or -content) are scanned
// relative to -cwd with the Go port of Tailwind's default extractor, and so are
// the packages of templ components that Go and templ files there import (unless
// -no-libraries). With -watch it keeps running, and builds again each time one
// of those files, the config, the input CSS or a file that one of these two
// imports is saved. The library form is package gotw.
package main

import (
	"github.com/gav4you/go-tailwind/gotw"
	"github.com/gav4you/go-tailwind/internal/cli"
)

func main() { cli.Main("gotw", gotw.Options{}) }
