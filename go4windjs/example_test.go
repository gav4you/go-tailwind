package go4windjs_test

import (
	"fmt"
	"log"
	"os"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/go4windjs"
)

// The config of this project takes a colour from the environment. go4wind itself
// does not give a config the values that are there:
//
//	const colors = { brand: process.env.BRAND_COLOR ?? '#663399' }
//
//	module.exports = {
//	  content: ['./*.html'],
//	  theme: { extend: { colors } },
//	}
func ExampleReadConfig() {
	res, err := go4wind.Build(go4wind.Options{
		ReadConfig: go4windjs.ReadConfig,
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
	res, err := go4wind.Build(go4wind.Options{
		LoadModule: go4windjs.LoadModule,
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

// The same config again, written so that go4wind can read it without an engine.
func ExampleMigrate() {
	os.Setenv("BRAND_COLOR", "#663399")
	m, err := go4windjs.Migrate("testdata/example/tailwind.config.js")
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
