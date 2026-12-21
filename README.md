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

`next` runs the Go port of the lightningcss minify Next 16 applies. It is checked byte for byte on Postiz's sheet and on Tailwind's output, not on arbitrary CSS: input outside that can stop with an error or print a value unminified. `postcss` is plain Tailwind output.

There is no JavaScript engine, so `tailwind.config.js` is not loaded directly: export its resolved form to JSON once with `reference/export-config.cjs`, and enable plugins by name from the Go ports (`gotw -h` lists them).
