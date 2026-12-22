# go-tailwind

Tailwind CSS in pure standard Go (no cgo, no JS engine, no wasm; [an add-on](#configs-that-run-code) has an engine for configs that need one).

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

The input CSS can hold your own styles in `@layer base`, `@layer components` and `@layer utilities`. As in Tailwind, classes in the last two work with variants (`md:btn`) and `@apply`, and only those you use come out.

It can also `@import` other CSS files, and packages from `node_modules`. `cli` puts their styles in the output, as the Tailwind CLI does. `postcss` and `next` do so with `-inline-imports` (`InlineImports: true` in Go), like `postcss-import` before `tailwindcss` in a PostCSS config. Without it they leave the `@import` for a bundler and print a warning.

## Watch mode

Add `-watch` (or `-w`) and `gotw` keeps running. Each time you save a content file, the config, the input CSS or a file that one of these two imports, it updates the stylesheet:

    gotw -i input.css -o static/app.css -watch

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

## In a Node build

A front end that is built with Vite, webpack, Next.js or another tool that runs PostCSS can get its Tailwind CSS from `gotw` too. A Go back end and a Node front end then share one config and one engine.

`gotw` writes the PostCSS plugin for it, one small file without dependencies. Put it in the front end's folder:

    go install github.com/gav4you/go-tailwind/cmd/gotw@latest
    gotw -postcss-plugin -o web/gotw.cjs

In `web/postcss.config.cjs` it takes the place of `tailwindcss`:

    module.exports = {
      plugins: {
        [process.cwd() + '/gotw.cjs']: {},
        autoprefixer: {},
      },
    }

Nothing else changes, neither the config nor the CSS files and components. The CSS is the same, byte for byte, as from `tailwindcss` 3.4.17, and the dev server still updates the page when you save a file with classes in it.

- **Classes in Go files:** add them to the config's `content`, for example `'../**/*.{templ,go,gohtml,tmpl}', '!../**/node_modules/**'`. These paths start in the folder where the Node tool runs. For files outside its own folder, Next.js also needs `turbopack: { root: path.join(__dirname, '..') }` in `next.config.js`.
- **Another config file:** name it in the plugin's options, `{ config: '../tailwind.config.js' }`, or in the CSS with `@config`.
- **The version in your `go.mod`:** run `go get -tool github.com/gav4you/go-tailwind/cmd/gotw`, then give the plugin the command: `{ command: ['go', 'tool', 'gotw'] }`.
- **A [config that runs code](#configs-that-run-code):** the same with `gotwjs`, so `go get -tool github.com/gav4you/go-tailwind/gotwjs/cmd/gotwjs@main` and `{ command: ['go', 'tool', 'gotwjs'] }`.
- **Other PostCSS plugins** stay as they are. `tailwindcss/nesting` is a part of the package `tailwindcss`: keep that installed for it, or use `postcss-nested` and write `@media screen(md)` instead of `@screen md` inside a rule.

It is checked with Vite 8, Next.js 16, webpack 5 and postcss-cli 12. [NOTES.md](NOTES.md#in-a-node-build) says how it works and what differs.

## Config

The config can be any of these:

- **The project's own file:** `tailwind.config.js`, `.cjs`, `.mjs`, `.ts`, `.cts` or `.mts`, unchanged. `gotw` finds it in the current directory; `-c`, or `@config` in the input CSS, names another one.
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

Write those values out in the config, or build it with `gotwjs`.

### Configs that run code

`gotwjs` is `gotw` with a JavaScript engine that is written in Go as well ([goja](https://github.com/dop251/goja), with [esbuild](https://github.com/evanw/esbuild) for TypeScript). It takes the same flags, still needs no Node, and runs the whole config: loops, functions, classes, and the JavaScript plugins and other packages that it imports.

    go get github.com/gav4you/go-tailwind@main github.com/gav4you/go-tailwind/gotwjs@main
    go run github.com/gav4you/go-tailwind/gotwjs/cmd/gotwjs -i input.css -o static/app.css

From Go, it is one option:

    res, err := gotw.Build(gotw.Options{
        ReadConfig: gotwjs.ReadConfig,
        Input:      "input.css",
    })

It is a module of its own, so that go-tailwind itself has no dependencies.

- **Packages** come from `node_modules`, however they got there; npm is not needed to build. `tailwindcss` and the plugins below don't have to be installed.
- **What a config can use of Node:** files, paths, URLs, the environment, `Buffer`, `events`, `assert` and hashes. Other parts of Node, such as starting programs or the network, are an error when they are used.
- **Checked against real Tailwind:** the CSS is the same, byte for byte, for every class of 43 popular plugins and for the configs of 143 public npm packages. How, and what differs from Node, is in [NOTES.md](NOTES.md#configs-that-run-code).

### Plugins

These are part of go-tailwind and don't have to be installed. They are used when the config has them, or with `-plugins`:

| Plugin | Same as version |
|---|---|
| `@tailwindcss/forms` | 0.5.11 |
| `@tailwindcss/typography` | 0.5.20 |
| `tailwind-scrollbar` (default options only) | 3.1.0 |
| `tailwindcss-rtl` | 0.9.0 |
| `@tailwindcss/line-clamp` | nothing to do: Tailwind has had it built in since 3.3 |

Plugins written in the config work too, and so do packages that are as plain as a config. Other JavaScript plugins need `gotwjs`. From Go, a plugin is a `tailwind.Plugin`.
