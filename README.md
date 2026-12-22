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

Build it with [`gotwjs`](#configs-that-run-code), or have it [write those values out](#moving-a-project-from-node).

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

### Moving a project from Node

A project that was built with Node keeps its config: `gotw` reads it as it is, or `gotwjs` does if it runs code. To have neither an engine nor packages from npm in the build, let `gotwjs migrate` rewrite such a config once, so that `gotw` can read it:

    go run github.com/gav4you/go-tailwind/gotwjs/cmd/gotwjs migrate -i input.css -o tailwind.config.js

It keeps the file with its names, comments and order. Only what `gotw` can't read is replaced, by what that gave: a computed value by the value, a plugin from npm by the styles and variants that it adds.

```diff
   theme: {
     extend: {
       // each step is twice the one before
-      spacing: Object.fromEntries(steps.map((name, i) => [name, `${2 ** i}rem`])),
+      spacing: { card: '1rem', panel: '2rem', page: '4rem' },
     },
   },
-  plugins: [require('tailwind-scrollbar-hide')],
+  plugins: [
+    // tailwind-scrollbar-hide 1.3.1 (MIT)
+    ({ addUtilities }) => {
+      addUtilities({
+        '.scrollbar-hide': {
+          '-ms-overflow-style': 'none',
+          'scrollbar-width': 'none',
+          '&::-webkit-scrollbar': { display: 'none' },
+        },
```

Then it builds the project with the old and the new config and says whether the CSS is the same. If it isn't, it lists the rules that differ, and the exit status is 1.

- **`-o`** is the file to write: the config itself, or another name in its directory, because paths in a config are relative to it. Without `-o`, the new config is printed.
- **Node can use the new config too,** for example while a front end is still built there.
- **What was replaced stays as it is.** It no longer follows the environment, the date or files that the old code read. When one of those changes, migrate the old config again.
- **What needs an engine is left out,** with a note that says where: functions for `content.extract` and `content.transform`, and what a plugin does for some classes in a way that can't be written down.
- **Checked:** the configs of the 143 packages above give the same CSS after it, and so do 41 of the 43 plugins with every class that they have. The other two differ for a few rare classes, which the notes name.

### Plugins

These are part of go-tailwind and don't have to be installed. They are used when the config has them, or with `-plugins`:

| Plugin | Same as version |
|---|---|
| `@tailwindcss/forms` | 0.5.11 |
| `@tailwindcss/typography` | 0.5.20 |
| `tailwind-scrollbar` | 3.1.0 |
| `tailwindcss-rtl` | 0.9.0 |
| `@tailwindcss/line-clamp` | nothing to do: Tailwind has had it built in since 3.3 |

Plugins written in the config work too, and so do packages that are as plain as a config. Other JavaScript plugins need `gotwjs`. From Go, a plugin is a `tailwind.Plugin`.
