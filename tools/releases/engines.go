package main

import (
	"slices"

	"github.com/gav4you/go4wind/internal/recorded"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// An engine is one of the two ports of Tailwind in this repository, with what it
// takes to bring it to another version.
type engine struct {
	major   int
	version string // of Tailwind, that it matches
	folder  string // with the port

	// npm is the folder with the scripts that run npm tailwindcss, and with
	// their package.json.
	npm string
	// copies are the files in npm that are the same as in Tailwind's source, with
	// their names there. The scripts read them.
	copies map[string]string
	// data are the scripts that write the tables that the engine reads.
	data []script
	// record are the scripts that write what the tests compare with. The groups
	// do not depend on each other, but the scripts in one run in this order.
	record [][]script
	// names are the files that have the version in their code. The scripts above
	// take it from the npm package.
	names []string

	// ported are the parts of Tailwind's source that the engine is a port of, and
	// packages and crates what it ports from other projects. The npm package user
	// brings the packages.
	ported   []string
	user     string
	packages []string
	crates   []string
	// suites reads the recordings that compare names one by one.
	suites func(testdata string) ([]recorded.Suite, error)
}

// A script is a file in the npm folder of an engine.
type script struct {
	file string
	args []string
	// source is set when it needs a checkout of Tailwind's source: its argument.
	source bool
	// compares is set when it also builds with the engine, and fails when that is
	// not the same.
	compares bool
}

var engines = []engine{
	{
		major:   3,
		version: tailwind.Version,
		folder:  "tailwind",
		npm:     "reference",
		copies: map[string]string{
			"tailwind-tests/default-extractor.test.js":    "tests/default-extractor.test.js",
			"tailwind-tests/extractor-edge-cases.test.js": "tests/extractor-edge-cases.test.js",
		},
		data: []script{
			{file: "export-static-plugins.cjs"},
			{file: "export-default-config.cjs"},
			{file: "export-autoprefixer.cjs"},
			{file: "export-cssnano.cjs"},
			{file: "export-typography.cjs"},
		},
		record: [][]script{
			{{file: "harvest-tailwind-tests.cjs", source: true}},
			{{file: "make-class-fixtures.cjs"}},
			{{file: "make-order-fixtures.cjs"}},
			{{file: "make-tailwind-full.cjs"}},
			// The third reads what the other two write
			{{file: "make-apply-fixtures.cjs"}, {file: "make-variant-fixture.cjs"}, {file: "make-settings-fixtures.cjs"}},
			// The second reads the projects that the first writes
			{{file: "make-config-fixtures.cjs"}, {file: "make-postcss-plugin-fixtures.cjs", compares: true}},
			{{file: "make-command-fixtures.cjs"}},
			{{file: "make-loading-fixtures.cjs"}},
			{{file: "make-glob-fixtures.cjs"}},
			{{file: "make-mixed-fixtures.cjs"}},
			{{file: "make-import-fixtures.cjs"}},
			{{file: "make-templ-fixtures.cjs"}},
			{{file: "make-color-fixtures.cjs"}},
			{{file: "make-browserslist-fixtures.cjs"}},
			{{file: "make-daisyui-fixtures.cjs"}},
			{{file: "make-plugin-fixtures.cjs"}},
			{{file: "dump-tailwind-extractor-tests.cjs"}},
			{{file: "dump-extractor.cjs"}},
			{{file: "fuzz/extractor.mjs", args: []string{"1000", "1", "../testdata/random/extractor.json.gz"}}},
			{{file: "fuzz/globs.mjs", args: []string{"40", "1", "../testdata/random/globs.json.gz"}}},
			{{file: "fuzz/imports.mjs", args: []string{"200", "1", "../testdata/random/imports.json.gz"}}},
			{{file: "fuzz/loading3.mjs", args: []string{"200", "1", "../testdata/random/loading3.json.gz", "examples"}}},
			// The same random projects, stylesheets and images as before
			{{file: "fuzz/tailwind3.mjs", args: []string{"../testdata/random/tailwind3.json.gz", "../testdata/random/tailwind3.json.gz"}}},
			{{file: "fuzz/cssnano.mjs", args: []string{"../testdata/minify.json", "../testdata/random/cssnano.json.gz"}}},
			{{file: "fuzz/images.mjs", args: []string{"../testdata/images.json", "../testdata/random/images.json.gz"}}},
			{{file: "fuzz/autoprefixer.mjs", args: []string{"../testdata/autoprefixer/examples.json", "../testdata/random/autoprefixer.json.gz"}}},
		},
		names:  []string{"reference/package.json", "tailwind/*.go"},
		ported: []string{"src", "stubs"},
		user:   "tailwindcss",
		packages: []string{
			"fast-glob", "glob-parent", "is-glob", "picomatch", "postcss", "postcss-import", "postcss-js", "postcss-nested", "postcss-selector-parser", "postcss-value-parser", "resolve",
		},
		suites: func(testdata string) ([]recorded.Suite, error) {
			return recorded.Tailwind3(testdata, tailwind.ReadConfigFile)
		},
	},
	{
		major:   4,
		version: tailwind4.Version,
		folder:  "tailwind4",
		npm:     "reference/tailwind4",
		data:    []script{{file: "export-data.mjs"}},
		record: [][]script{
			// Each reads what the ones before it write
			{{file: "harvest-tests.mjs", source: true}, {file: "make-fixtures.mjs"}, {file: "make-optimize-fixtures.mjs"}, {file: "make-postcss-fixtures.mjs", compares: true}, {file: "make-vite-fixtures.mjs", compares: true}, {file: "make-webpack-fixtures.mjs", compares: true}, {file: "make-bun-fixtures.mjs", compares: true}},
			// The same random stylesheets as before
			{{file: "any-css.mjs", args: []string{"../../testdata/lightningcss/examples.json.gz", "../../testdata/random/lightningcss.json.gz"}}},
			{{file: "make-scanner-fixtures.mjs", source: true}},
			{{file: "make-cli-fixtures.mjs"}},
			{{file: "make-command-fixtures.mjs"}},
			{{file: "plugins.mjs"}},
			{{file: "daisyui.mjs"}},
			{{file: "packages.mjs"}},
			// These stop when Tailwind has got one of the classes itself
			{{file: "extra.mjs"}},
			{{file: "typography.mjs"}},
			{{file: "switched-off.mjs"}},
		},
		names:    []string{"reference/tailwind4/package.json", "reference/tailwind4/lib.mjs", "tailwind4/*.go"},
		ported:   []string{"packages/tailwindcss/src", "packages/@tailwindcss-node/src", "packages/@tailwindcss-cli/src", "packages/@tailwindcss-postcss/src", "packages/@tailwindcss-vite/src", "packages/@tailwindcss-webpack/src", "packages/@tailwindcss-turbopack/src", "packages/tailwindcss/index.css", "packages/tailwindcss/preflight.css", "packages/tailwindcss/theme.css", "packages/tailwindcss/utilities.css", "crates"},
		user:     "@tailwindcss/node",
		packages: []string{"enhanced-resolve", "lightningcss"},
		crates:   []string{"fast-glob", "globset", "walkdir"},
		suites: func(testdata string) ([]recorded.Suite, error) {
			return recorded.Tailwind4(testdata, tailwind4.LoadModule)
		},
	},
}

// scripts returns all scripts of the engine, those for the data first.
func (e engine) scripts() []script {
	return append(slices.Clone(e.data), slices.Concat(e.record...)...)
}

// otherScripts are the scripts beside those of the engines that write something
// into the repository, with the reason why a new version of Tailwind does not
// run them.
var otherScripts = map[string]string{
	"reference/dump-candidates.cjs":            "reads the sources of Postiz, which are not in the repository",
	"reference/export-config.cjs":              "reads the sources of Postiz, which are not in the repository",
	"reference/make-pipeline.cjs":              "reads the sources of Postiz, which are not in the repository",
	"reference/make-shipped.cjs":               "reads the sources of Postiz, which are not in the repository",
	"reference/make-lightningcss-fixtures.cjs": "is about the minifier",
	"reference/harvest-lightningcss-tests.cjs": "is about the minifier",
	"reference/export-lightningcss-tables.cjs": "is about the minifier",
	"reference/make-sheets.cjs":                "is about the minifier",
	"reference/make-parse-classes.cjs":         "is about the minifier",
	"reference/make-parser-fixtures.cjs":       "is about PostCSS",
	"reference/make-module-cases.cjs":          "is about how Node finds modules",
	"reference/make-path-cases.cjs":            "is about Node's paths",
	"reference/make-math-cases.cjs":            "is about numbers in JavaScript",
	"reference/make-language-cases.cjs":        "is about numbers in JavaScript",
	"reference/make-sort-cases.cjs":            "is about how JavaScript sorts",
	"reference/export-daisyui.cjs":             "is about daisyUI",
	"reference/tailwind4/export-daisyui.mjs":   "is about daisyUI",
	"reference/tailwind4/export-packages.mjs":  "is about tw-animate-css and shadcn",
	"reference/tailwind4/fixes.mjs":            "needs its patch to fit the new version first, see research/tailwind-next.md",
	"reference/export-flowbite.cjs":            "is about Flowbite",
	// From Tailwind's next release on they belong to its engine, see "Shorter class names" in
	// tailwind4/NOTES.md
	"reference/tailwind4/canonicalize.mjs":         "needs corrections of Tailwind that are in no release yet",
	"reference/tailwind4/harvest-canonicalize.mjs": "needs corrections of Tailwind that are in no release yet",
	// See "From Tailwind 3 to Tailwind 4" in NOTES.md
	"reference/tailwind4/upgrade-tool.mjs":       "builds Tailwind's upgrade tool for the next three",
	"reference/tailwind4/upgrade.mjs":            "needs corrections of Tailwind that are in no release yet",
	"reference/tailwind4/upgrade-projects.mjs":   "needs corrections of Tailwind that are in no release yet",
	"reference/tailwind4/upgrade-real.mjs":       "is about real projects, which are not in the repository",
	"reference/make-merge-fixtures.cjs":          "is about tailwind-merge",
	"reference/make-prettier-fixtures.mjs":       "is about Prettier and its plugin for Tailwind",
	"reference/tailwind4/make-line-fixtures.mjs": "is about a plugin for ESLint",
	"reference/make-editor-fixtures.mjs":         "is about Tailwind's language server",
	"reference/make-calc-fixtures.mjs":           "is about css-calc, which Tailwind's language server uses",
	"reference/make-mcp-fixtures.mjs":            "is about the Model Context Protocol",
}
