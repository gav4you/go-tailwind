package gotwjs_test

import (
	"fmt"
	"log"

	"github.com/gav4you/go4wind/gotw"
	"github.com/gav4you/go4wind/gotwjs"
)

// The config of this project reads its colours from a file, so it needs an
// engine:
//
//	const fs = require('fs')
//	const colors = JSON.parse(fs.readFileSync(__dirname + '/colors.json', 'utf8'))
//
//	module.exports = {
//	  content: ['./*.html'],
//	  theme: { extend: { colors } },
//	}
func ExampleReadConfig() {
	res, err := gotw.Build(gotw.Options{
		ReadConfig: gotwjs.ReadConfig,
		Dir:        "testdata/example",
		Input:      "testdata/example/tailwind3.css", // @tailwind utilities;
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Print(res.CSS)
	// Output:
	// .text-brand {
	//   --tw-text-opacity: 1;
	//   color: rgb(102 51 153 / var(--tw-text-opacity, 1))
	// }
}

// The same project with Tailwind 4, whose stylesheet names the config:
//
//	@import "tailwindcss/utilities" layer(utilities);
//	@config "./tailwind.config.js";
//
// A plugin that it names with @plugin runs in the same way.
func ExampleLoadModule() {
	res, err := gotw.Build(gotw.Options{
		LoadModule: gotwjs.LoadModule,
		Dir:        "testdata/example",
		Input:      "testdata/example/tailwind4.css",
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Print(res.CSS)
	// Output:
	// /*! tailwindcss v4.3.5 | MIT License | https://tailwindcss.com */
	// @layer utilities {
	//   .text-brand {
	//     color: #663399;
	//   }
	// }
}

// The same config again, written so that gotw can read it without an engine.
func ExampleMigrate() {
	m, err := gotwjs.Migrate("testdata/example/tailwind.config.js")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Print(m.Config)
	// Output:
	// const colors = { brand: '#663399' }
	//
	// module.exports = {
	//   content: ['./*.html'],
	//   theme: { extend: { colors } },
	// }
}
