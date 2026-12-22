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

## A Go back end with a Node front end

Pages that Go renders and a front end in React, Vue, Svelte, Astro or plain JavaScript can share one theme and one stylesheet. Name the front end's folder:

    gotw -c web/tailwind.json -frontend web -o static/app.css

Link that stylesheet from both sides. The front end then needs no Tailwind of its own, unless its own CSS uses `@apply` or `theme()`. From Go, set `Frontend: []string{"web"}` in `gotw.Options`.

This is what gets scanned:

- **Go side:** `.templ`, `.go`, `.gohtml`, `.gotmpl`, `.tmpl`, `.tpl` and `.html` files in the project.
- **Front end:** the config's `content` globs, if the config file is in the front end's folder. They start from that folder, as they do when Node runs Tailwind there. Without such globs, every HTML, JavaScript, TypeScript, JSX, Vue, Svelte, Astro and Markdown file in the folder, except scripts in `public` and `static`.
- **Left out:** `node_modules`, and the front end's `dist`, `build`, `out` and `coverage` folders. A glob that starts in one of them still works, such as `./node_modules/flowbite/**/*.js` for a component library.

[`examples/mixed`](examples/mixed) is a small app that works this way: a page rendered by Go with a React form on it.

If Node should build the stylesheet instead, add the Go files to `content` in the front end's `tailwind.config.js`: `'../**/*.{templ,go,gohtml,tmpl}', '!../**/node_modules'`.
