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
