// Command gotw builds a Tailwind CSS 3.4 stylesheet in pure Go.
//
//	gotw [-c config] [-cwd dir] [-content globs] [-i input.css] [-o out.css] [-candidates file] [-plugins a,b] [-pipeline cli|postcss|next] [-watch]
//
// The config is a tailwind.config.js or .ts file, or JSON with the same keys;
// it is read in Go, without Node. Without -c it is the one in -cwd. Without
// -candidates, the content globs (the config's, or -content) are scanned
// relative to -cwd with the Go port of Tailwind's default extractor. With
// -watch it keeps running, and builds again each time one of those files, the
// config, a file that it imports or the input CSS is saved. The library form is
// package gotw.
//
//	gotw check [-c config] [-cwd dir] [-content globs] [-i input.css] [-plugins a,b] [-css globs] [-ignore classes] [-strict] [-json] [files]
//
// reports misspelled and unknown classes in those files. gotw check -h says
// more.
package main

import (
	"github.com/gav4you/go-tailwind/gotw"
	"github.com/gav4you/go-tailwind/internal/cli"
)

func main() { cli.Main("gotw", gotw.Options{}) }
