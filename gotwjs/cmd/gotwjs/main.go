// Command gotwjs is gotw with a JavaScript engine (goja, written in Go) for
// configs and plugins that are programs. It takes the same flags and needs no
// Node:
//
//	gotwjs -i styles/input.css -o static/app.css
//
// "gotwjs migrate" writes the config anew so that gotw can read it, without an
// engine and without npm's packages:
//
//	gotwjs migrate -i styles/input.css -o tailwind.config.js
package main

import (
	"os"

	"github.com/gav4you/go-tailwind/gotw"
	"github.com/gav4you/go-tailwind/gotwjs"
	"github.com/gav4you/go-tailwind/internal/cli"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "migrate" {
		os.Exit(migrate(os.Args[2:], os.Stdout, os.Stderr))
	}
	cli.Main("gotwjs", gotw.Options{ReadConfig: gotwjs.ReadConfig})
}
