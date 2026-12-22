# go-tailwind

Tailwind CSS in pure standard Go (no cgo, no JS engine, no wasm).

Goal: take a Tailwind config and the class names used in templates, and write the same stylesheet real Tailwind writes.

- First target: Tailwind 3.4.17 (the version Postiz v2.26.4 ships), using Postiz's own `apps/frontend/tailwind.config.cjs` from github.com/gitroomhq/postiz-app at tag v2.26.4.
- Success: Go's output matches real Tailwind's output byte for byte for the same config and content. Any difference is listed with its cause.

Status: byte-identical to Tailwind 3.4.17 on all five reference sheets, and to the stylesheet Postiz v2.26.4 ships (Tailwind, then the lightningcss minify of Next's Turbopack build, ported to Go). See NOTES.md.

## Use

No Node is needed, neither to set a project up nor to build it.

Command, in a directory with a `tailwind.config.js` or `.ts`:

    go run github.com/gav4you/go-tailwind/cmd/gotw -i input.css -pipeline next -o static/app.css

From Go (for example a generator run by `go:generate`):

    err := gotw.Write(gotw.Options{
        Content:    gotw.TemplContent,     // ./**/*.templ and ./**/*.go, instead of the config's content
        Input:      "input.css",
        Pipeline:   gotw.Next,             // or gotw.CLI, gotw.PostCSS
    }, "static/app.css")

`next` runs the Go port of the lightningcss minify Next 16 applies. It is checked byte for byte against npm lightningcss 1.33.0 on Postiz's sheet, Tailwind's full utility set, Tailwind's whole variant list as templ content, and Bootstrap, Pico, Open Props and Bulma. Hand-written CSS or arbitrary values outside that can print unminified where upstream would rewrite them; known gaps include `light-dark()`, the lab/lch/oklch/`color()`/`color-mix()` colour spaces and math functions other than `calc()`/`min()`/`max()`/`clamp()` (full list in NOTES.md, decision 10c). A path that is not ported returns an error, not CSS. `postcss` is plain Tailwind output.

## Config

The config can be any of these:

- **The project's own file:** `tailwind.config.js`, `.cjs`, `.mjs`, `.ts`, `.cts` or `.mts`, unchanged. `gotw` finds it in the current directory; `-c` names another one.
- **JSON:** the same keys in `tailwind.config.json`, with plugins by name.

      {
        "content": ["./views/**/*.templ"],
        "theme": { "extend": { "colors": { "brand": "#0f766e" } } },
        "plugins": ["@tailwindcss/forms", ["@tailwindcss/typography", { "className": "wysiwyg" }]]
      }

- **A Go value:** `Options.Config`, with Go functions where a config file has functions ([example](tailwind/example_test.go)).
- **Nothing:** Tailwind's default theme. Give the files to scan with `-content "./**/*.templ,./**/*.go"`.

### What it reads in a JavaScript or TypeScript config

The file is read in Go. There is no JavaScript engine; the reader knows what configs are normally written with: values, variables, spreads, template strings, conditions, short functions (theme sections, colours, plugins written in the config), TypeScript types, presets, and `import` or `require` of other files, JSON, installed packages, `tailwindcss/colors`, `tailwindcss/defaultTheme` and `tailwindcss/plugin`.

A config that runs more of a program than that (loops, `.map()`, `Object.entries()`, classes, libraries) stops with an error that says where, never with wrong CSS:

    gotw: tailwind.config.js:12:28: .map can't be read without a JavaScript engine

Write those values out in the config. Or, where Node is at hand, export the config with [`reference/export-config.cjs`](reference/export-config.cjs) and give `-c` the JSON file it writes; plugins are not in that file, so name them with `-plugins`.

### Plugins

These are part of go-tailwind and don't have to be installed. They are used when the config has them, or with `-plugins`:

| Plugin | Same as version |
|---|---|
| `@tailwindcss/forms` | 0.5.11 |
| `@tailwindcss/typography` | 0.5.20 |
| `tailwind-scrollbar` (default options only) | 3.1.0 |
| `tailwindcss-rtl` | 0.9.0 |
| `@tailwindcss/line-clamp` | nothing to do: Tailwind has had it built in since 3.3 |

Plugins written in the config work too, and so do packages that are as plain as a config. Other JavaScript plugins stop with an error. From Go, a plugin is a `tailwind.Plugin`.
