# go-tailwind

Tailwind CSS in pure standard Go (no cgo, no JS engine, no wasm).

Goal: take a Tailwind config and the class names used in templates, and write the same stylesheet real Tailwind writes.

- First target: Tailwind 3.4.17 (the version Postiz v2.26.4 ships), using Postiz's own `apps/frontend/tailwind.config.cjs` from github.com/gitroomhq/postiz-app at tag v2.26.4.
- Success: Go's output matches real Tailwind's output byte for byte for the same config and content. Any difference is listed with its cause.

Status: byte-identical to Tailwind 3.4.17 on all five reference sheets, and to the stylesheet Postiz v2.26.4 ships (Tailwind, then the lightningcss minify of Next's Turbopack build, ported to Go). See NOTES.md.

## Use

Command:

    go run github.com/gav4you/go-tailwind/cmd/gotw -c tailwind.json -content "./**/*.templ,./**/*.go" -i input.css -pipeline next -o static/app.css

From Go (for example a generator run by `go:generate`):

    err := gotw.Write(gotw.Options{
        ConfigPath: "tailwind.json",       // the resolved config as JSON
        Content:    gotw.TemplContent,     // ./**/*.templ and ./**/*.go
        Input:      "input.css",
        Pipeline:   gotw.Next,             // or gotw.CLI, gotw.PostCSS
    }, "static/app.css")

`next` runs the Go port of the lightningcss minify Next 16 applies. It is checked byte for byte against npm lightningcss 1.33.0 on Postiz's sheet, Tailwind's full utility set, Tailwind's whole variant list as templ content, and Bootstrap, Pico, Open Props and Bulma. Hand-written CSS or arbitrary values outside that can print unminified where upstream would rewrite them; known gaps include `light-dark()`, the lab/lch/oklch/`color()`/`color-mix()` colour spaces and math functions other than `calc()`/`min()`/`max()`/`clamp()` (full list in NOTES.md, decision 10c). A path that is not ported returns an error, not CSS. `postcss` is plain Tailwind output.

There is no JavaScript engine, so `tailwind.config.js` is not loaded directly: export its resolved form to JSON once with `reference/export-config.cjs`, and enable plugins by name from the Go ports (`gotw -h` lists them).

## Watch mode

Add `-watch` (or `-w`) and `gotw` keeps running. Each time you save a content file, the config or the input CSS, it updates the stylesheet:

    gotw -c tailwind.json -content "./**/*.templ,./**/*.go" -i input.css -o static/app.css -watch

- A save shows up in the stylesheet after about 0.15 seconds, because only what changed is done again. The result is always the same, byte for byte, as that of a new build.
- After an error, such as an unknown class in `@apply`, the last good stylesheet stays and `gotw` goes on.
- The file is written only when the CSS changed. Stop with Ctrl-C.

From Go, `gotw.Watch` calls a function after each build:

    err := gotw.Watch(ctx, options, func(e gotw.Event) {
        if e.Err != nil {
            log.Print(e.Err)
            return
        }
        // e.CSS is the stylesheet, e.Changed lists the files that were saved
    })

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
