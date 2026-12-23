# go-tailwind

Tailwind CSS in pure standard Go (no cgo, no JS engine, no wasm).

Goal: take a Tailwind config and the class names used in templates, and write the same stylesheet real Tailwind writes.

- First target: Tailwind 3.4.17 (the version Postiz v2.26.4 ships), using Postiz's own `apps/frontend/tailwind.config.cjs` from github.com/gitroomhq/postiz-app at tag v2.26.4.
- Success: Go's output matches real Tailwind's output byte for byte for the same config and content. Any difference is listed with its cause.

Status: byte-identical to Tailwind 3.4.17 on all five reference sheets, and to the stylesheet Postiz v2.26.4 ships (Tailwind, then the lightningcss minify of Next's Turbopack build, ported to Go). See NOTES.md.

## Install

You need Go 1.24 or later.

    go install github.com/gav4you/go-tailwind/cmd/gotw@latest

To pin the version in a project's `go.mod` instead, and run the command as `go tool gotw`:

    go get -tool github.com/gav4you/go-tailwind/cmd/gotw@latest

## Export the config

There is no JavaScript engine, so `gotw` can't load `tailwind.config.js`. It reads a JSON export of the resolved config. Copy [`reference/export-config.cjs`](reference/export-config.cjs) into your project and run it with Node:

    npm install --no-save tailwindcss@3.4.17
    node export-config.cjs tailwind.config.js tailwind.json

Commit `tailwind.json`, and export again when the config changes. Builds don't need Node.

For Tailwind's default theme, skip this step and use [`testdata/default-resolved-config.json`](testdata/default-resolved-config.json) as `tailwind.json`. It names no files to scan, so pass `-content`.

## Command

    gotw -c tailwind.json -content "./**/*.templ,./**/*.go" -i input.css -pipeline next -o static/app.css

| Flag | Meaning |
|---|---|
| `-c` | The exported config. Required. |
| `-content` | Globs of the files to scan, separated by commas. Default: the config's `content`. |
| `-cwd` | The folder those globs start from. Default: the current folder. |
| `-i` | The input CSS. Default: the three `@tailwind` directives. |
| `-o` | The output file. Its folder must exist. Default: standard output. |
| `-pipeline` | `cli` (default), `postcss` or `next`, see below. |
| `-no-autoprefixer` | Skip autoprefixer in the `cli` pipeline. |
| `-plugins` | Go ports of plugins to turn on, separated by commas: `tailwind-scrollbar` (default options only), `tailwindcss-rtl`, `postiz-child` (Postiz's `child` and `child-hover` variants). |
| `-candidates` | A file with one class name per line, used instead of scanning. |

| Pipeline | Output |
|---|---|
| `cli` | What the `tailwindcss` command writes, autoprefixer included. |
| `postcss` | Plain Tailwind output, for a bundler to finish. |
| `next` | `postcss`, then the minify step of a Next 16 production build (Chrome, Edge and Firefox 111, Safari 16.4). |

It builds once and exits; there is no watch mode.

## Go package

    go get github.com/gav4you/go-tailwind@latest

Package `gotw` does the same from Go. For example, `internal/gencss/main.go`:

```go
package main

import (
	"log"

	"github.com/gav4you/go-tailwind/gotw"
)

func main() {
	err := gotw.Write(gotw.Options{
		ConfigPath: "tailwind.json",
		Content:    gotw.TemplContent, // ./**/*.templ and ./**/*.go
		Input:      "input.css",
		Pipeline:   gotw.Next, // or gotw.CLI, gotw.PostCSS
	}, "static/app.css")
	if err != nil {
		log.Fatal(err)
	}
}
```

Run it with `go generate` by adding this line to a Go file in the project's root folder:

```go
//go:generate go run ./internal/gencss
```

`gotw.Write` leaves the file alone when the CSS hasn't changed. `gotw.Build` returns the CSS instead of writing it.

## Check class names

`gotw check` finds misspelled and unknown classes in your templates and code, and suggests the right one:

    $ gotw check -c tailwind.json -content "./**/*.templ,./**/*.go" -i input.css
    views/home.templ:4:15: unknown class "flx"; did you mean "flex"?
    views/home.templ:4:25: unknown class "p-13"; did you mean "p-12", "p-14" or "p-[3.25rem]"?
    views/home.templ:5:15: unknown variant "hovr" in "hovr:underline"; did you mean "hover:underline"?
    gotw: 3 problems in 2 files

The exit status is 1 when there are problems and 2 when it could not check. Files named after the flags are checked instead of the content globs.

It can also be one of your tests. Put this in the project's root folder, for example in `classes_test.go`:

```go
func TestClasses(t *testing.T) {
	res, err := gotw.Check(gotw.Options{
		ConfigPath: "tailwind.json",
		Content:    gotw.TemplContent,
		Input:      "input.css",
	}, gotw.CheckOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range res.Problems {
		t.Error(p)
	}
}
```

It looks at class attributes, at the arguments of class helpers such as `templ.KV`, `clsx` and `cn`, and at other strings that are plainly lists of classes. templ, Go, HTML, JSX, Vue and Svelte files all work.

**Your own classes** are known when a stylesheet or a `<style>` element in the project has a rule for them, or when a script looks them up. Any other class is reported if it looks like one of Tailwind's, such as `mb-22`, `hover:btn` or `bg-primary`. A name like `card-title` is left alone.

| Flag | In Go | Meaning |
|---|---|---|
| `-css` | `CSS` | Globs of more stylesheets with classes you use: one in `node_modules`, or one that has the classes of a JavaScript plugin. |
| `-ignore` | `Ignore` | Classes not to report. `*` stands for any text: `-ignore "js-*,htmx-*"`. |
| `-strict` | `Strict` | Report every class that has no rule, `card-title` too. |
| `-json` | | Print the problems as JSON. |

### In an editor

**Visual Studio Code:** put this in `.vscode/tasks.json`. The task "Check class names" then lists the problems in the Problems panel.

```json
{
	"version": "2.0.0",
	"tasks": [
		{
			"label": "Check class names",
			"type": "process",
			"command": "gotw",
			"args": ["check", "-c", "tailwind.json", "-content", "./**/*.templ,./**/*.go", "-i", "input.css"],
			"problemMatcher": { "base": "$go", "owner": "gotw", "source": "gotw" }
		}
	]
}
```

**Vim and Neovim:** with this setting, `:make` lists the problems, and `:cnext` goes to the next one.

    :set makeprg=gotw\ check\ -c\ tailwind.json\ -content\ './**/*.templ,./**/*.go'\ -i\ input.css

## Known limits

These stop with an error:

- `@layer base`, `@layer components` and `@layer utilities` blocks in the input CSS. Write those rules without the `@layer` wrapper; variants such as `md:btn` then don't work on your own classes.
- `@import` in the input CSS, in the `cli` pipeline. Paste the imported CSS in instead.

These give no error, but the CSS is incomplete or wrong:

- `prefix`: rules come out without the prefix, so your classes match nothing.
- `important` set to a selector such as `'#app'`: rules that depend on another element (`group-*`, `peer-*`, `*:`, `space-*`, `divide-*`) lack Tailwind's `:is()` wrapper, so they don't apply when that element is `#app` itself or outside it. `important: true` works.
- JavaScript plugins, including `@tailwindcss/typography` and `@tailwindcss/forms`: ignored. Only the Go ports listed under `-plugins` work.
- `safelist` patterns: ignored. List the class names as strings.
- Colours written as functions: dropped. Strings like `'rgb(var(--brand) / <alpha-value>)'` work.
- `content` entries with `raw` text: ignored.
- `@config` in the input CSS: left in the output. So is `@import "tailwindcss/base"` in `postcss` and `next`; use `@tailwind base`.

`next` is checked byte for byte against npm lightningcss 1.33.0 on Postiz's sheet, Tailwind's full utility set, Tailwind's whole variant list as templ content, and Bootstrap, Pico, Open Props and Bulma. Hand-written CSS or arbitrary values outside that can print unminified where upstream would rewrite them; known gaps include `light-dark()`, the lab/lch/oklch/`color()`/`color-mix()` colour spaces and math functions other than `calc()`/`min()`/`max()`/`clamp()` (full list in NOTES.md, decision 10c). Where the minifier needs code that is not ported, you get an error, not CSS.

## Licence

Copyright 2026 gav4you. go-tailwind is under the [Apache License 2.0](LICENSE), except the minifier in `lightningcss/`. That is ported from code under the [Mozilla Public License 2.0](lightningcss/LICENSE) and stays under it.

[CREDITS.md](CREDITS.md) lists the projects this code is ported from, with their licences. [THIRD-PARTY.md](THIRD-PARTY.md) covers the test data, which is not part of the Go package.
