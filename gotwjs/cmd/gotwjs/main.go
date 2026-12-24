// Command gotwjs is gotw with a JavaScript engine (goja, written in Go) for
// configs and plugins that are programs, of Tailwind 3 and 4. It takes the same
// options and needs no Node:
//
//	gotwjs -i styles/input.css -o static/app.css
//
// "gotwjs migrate" writes a config for Tailwind 3 anew so that gotw can read it,
// without an engine and without npm's packages:
//
//	gotwjs migrate -i styles/input.css -o tailwind.config.js
package main

import (
	"github.com/gav4you/go4wind/gotw"
	"github.com/gav4you/go4wind/gotwjs"
	"github.com/gav4you/go4wind/internal/cli"
)

func main() {
	cli.Main("gotwjs", gotw.Options{ReadConfig: gotwjs.ReadConfig, LoadModule: gotwjs.LoadModule}, cli.Command{Name: "migrate", Run: migrate})
}
