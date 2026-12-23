// Command gotwjs is gotw with a JavaScript engine (goja, written in Go) for
// configs and plugins that are programs. It takes the same flags and needs no
// Node:
//
//	gotwjs -i styles/input.css -o static/app.css
package main

import (
	"github.com/gav4you/go-tailwind/gotw"
	"github.com/gav4you/go-tailwind/gotwjs"
	"github.com/gav4you/go-tailwind/internal/cli"
)

func main() { cli.Main("gotwjs", gotw.Options{ReadConfig: gotwjs.ReadConfig}) }
