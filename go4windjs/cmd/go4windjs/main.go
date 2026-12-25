// Command go4windjs is go4wind with a JavaScript engine (goja, written in Go) for
// configs and plugins that are programs, of Tailwind 3 and 4. It takes the same
// options and needs no Node:
//
//	go4windjs -i styles/input.css -o static/app.css
//
// "go4windjs migrate" writes a config for Tailwind 3 anew so that go4wind can read it,
// without an engine and without npm's packages:
//
//	go4windjs migrate -i styles/input.css -o tailwind.config.js
package main

import (
	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/go4windjs"
	"github.com/gav4you/go4wind/internal/cli"
)

func main() {
	cli.Main("go4windjs", go4wind.Options{ReadConfig: go4windjs.ReadConfig, LoadModule: go4windjs.LoadModule}, cli.Command{Name: "migrate", Run: migrate})
}
