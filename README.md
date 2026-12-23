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
| `-watch`, `-w` | Keep running, and update the output file at each save, see [Watch mode](#watch-mode). Needs `-o`. |

| Pipeline | Output |
|---|---|
| `cli` | What the `tailwindcss` command writes, autoprefixer included. |
| `postcss` | Plain Tailwind output, for a bundler to finish. |
| `next` | `postcss`, then the minify step of a Next 16 production build (Chrome, Edge and Firefox 111, Safari 16.4). |

It builds once and exits, unless you add `-watch`.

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

## Watch mode

With `-watch`, `gotw` keeps running. Each time you save a content file, the config or the input CSS, it updates the stylesheet:

    gotw -c tailwind.json -content "./**/*.templ,./**/*.go" -i input.css -o static/app.css -watch

- A save shows up in the stylesheet after about 0.15 seconds, because only what changed is done again. The result is always the same, byte for byte, as that of a new build.
- After an error, such as an unknown class in `@apply`, the last good stylesheet stays and `gotw` goes on.
- The file is written only when the CSS changed. Stop with Ctrl-C.

From Go, `gotw.Watch` calls a function after each build:

```go
err := gotw.Watch(ctx, options, func(e gotw.Event) {
	if e.Err != nil {
		log.Print(e.Err)
		return
	}
	// e.CSS is the stylesheet, e.Changed lists the files that were saved
})
```

To build when you ask for it instead, such as for each page load in development, keep a `gotw.NewBuilder(options)` and call its `Build` method.

## Serve it from a Go web app

Package `gotwhttp` serves the stylesheet from your own app. In production it is part of the binary, so there is no other file to deploy:

```go
import _ "embed"

//go:generate go run github.com/gav4you/go-tailwind/cmd/gotw -c tailwind.json -content templates/*.html -i input.css -pipeline next -o app.css

//go:embed app.css
var appCSS string

func main() {
	styles := gotwhttp.New("/styles/", appCSS)
	mux := http.NewServeMux()
	mux.Handle("/styles/", styles)
	// ...
}
```

Pages link to it with `<head>{{.Styles.Tags}}</head>` in html/template, or `<head>@styles</head>` in templ. The address contains a hash of the CSS (`/styles/app.cd34492492f8.css`), so browsers keep the file for good and still get the new one after a deploy. It is sent gzipped, unless middleware around it compresses.

In development, `gotwdev.New` takes the place of `gotwhttp.New`:

```go
styles := gotwdev.New(ctx, "/styles/", gotw.Options{
	ConfigPath: "tailwind.json",
	Content:    []string{"templates/*.html"},
	Input:      "input.css",
	Pipeline:   gotw.Next,
})
```

It builds the stylesheet from its sources, again whenever you save one of them, and open pages follow:

- new styles show without loading the page again;
- the page loads again when a template changes or the app restarts;
- an error in the CSS or in a template shows in the page until it is fixed.

[`examples/webapp`](examples/webapp) does both. Try it with `go run . -dev` in that folder, then edit `templates/index.html` or `input.css`.

Good to know:

- Run `go generate` before `go build`. The example has a test that fails when `app.css` is out of date.
- `gotwdev` brings the CSS engine, about 5 MB, into the binary. To leave it out of production, put the two calls in files with opposite build tags (`//go:build dev` and `//go:build !dev`), and develop with `go run -tags dev .`.
- With templ, run `templ generate --watch --proxy=http://localhost:8080 --cmd="go run -tags dev ."` and open the address it prints. Edits of `.templ` and Go files then show by themselves too.
- The stylesheet is under `/styles/`, so write addresses in `url()` in full: `url(/images/logo.svg)`.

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
