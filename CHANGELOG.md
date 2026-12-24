# Changelog

## v1.0.0 (not released yet)

The first release of go4wind: Tailwind CSS 3.4.19 and 4.3.5, written in Go for Go developers. It needs no Node, JavaScript engine, cgo or wasm, and has no dependencies. The same config, classes and input CSS give the stylesheet that Tailwind itself writes, byte for byte, apart from the [known limits](README.md#known-limits).

    go install github.com/gav4you/go4wind/cmd/gotw@v1.0.0

The [README](README.md) shows how to use it, and says [what stays the same](README.md#versions) in all releases of version 1.

### What's in it

- The `gotw` command, for Tailwind 3 and 4. It works out [which one](README.md#tailwind-3-or-4) a project uses, and says why.
- Package `gotw`, to build the stylesheet from Go or `go:generate`.
- For Tailwind 3, it reads the project's own `tailwind.config.js` or `.ts` in Go. The config can also be JSON or a Go value.
- For [Tailwind 4](README.md#tailwind-4), it reads the stylesheet with `@import "tailwindcss"` and the config in it, and finds the files to scan by itself.
- Three pipelines for Tailwind 3: `cli` matches the `tailwindcss` command, `postcss` is plain Tailwind output for a bundler, and `next` is minified the way a Next 16 production build does it.
- Scanning of any text file for class names with Tailwind's own rules, templ and Go files included.
- Styles for templ components that an app imports from other Go packages, with [nothing to set up](README.md#component-libraries).
- One build for a Go back end and its Node front ends (React, Vue, Svelte, Astro or plain JavaScript), so that both share a theme and a stylesheet: `-frontend web`. [`examples/mixed`](examples/mixed) is a small app that uses it.
- Your own CSS: `@layer` blocks, `@apply`, and `@import` of other files and of packages in `node_modules`.
- Watch mode: `gotw -watch`, or `gotw.Watch` from Go, updates the stylesheet each time a file is saved. It redoes only what changed, and gives the same result as a new build, byte for byte.
- `gotw check`, and `gotw.Check` for your tests: they find misspelled and unknown classes in your templates and code, and [suggest the right one](README.md#check-class-names).
- [Common plugins](README.md#plugins), without installing them. For both versions of Tailwind: `@tailwindcss/forms` 0.5.11, `@tailwindcss/typography` 0.5.20, `@tailwindcss/aspect-ratio` 0.4.2, `@tailwindcss/container-queries` 0.1.1, `tailwindcss-animate` 1.0.7, and `daisyui`, 4.12.24 for version 3 and 5.8.3 for version 4. For version 3 also `flowbite/plugin` 2.5.2, `tailwind-scrollbar` 3.1.0, `tailwindcss-rtl` 0.9.0 and `@tailwindcss/line-clamp` 0.4.4.
- `gotwjs`, an optional add-on for configs that run code and for other JavaScript plugins, for both versions of Tailwind. Its JavaScript engine is written in Go. It is a Go module of its own, so everything else has no dependencies.
- `gotwjs migrate`, which rewrites such a config for Tailwind 3 once, so that `gotw` can read it.
- Package `gotwhttp`, which [serves the stylesheet from a Go web app](README.md#serve-it-from-a-go-web-app): out of the binary in production, and following your edits in development.
- A guide for [Hugo sites](examples/hugo), with a small site: `gotw` runs beside `hugo server`, so Tailwind 3 and 4 and most themes made with them need no Node.
- For a front end that is built with Node: a PostCSS plugin that takes the place of `tailwindcss` and gets the CSS from `gotw`, with the same config. `gotw -postcss-plugin` writes it.
- `twdiff`, a command that compares two stylesheets rule by rule.

It is under the Apache License 2.0, except the minifier in `internal/lightningcss/`, which stays under the Mozilla Public License 2.0.

### How it was checked

The tests compare the output with the real tools' output, byte for byte:

- all 139,978 classes of Tailwind's full utility set, and every Tailwind variant, through `postcss` and `next`;
- the production stylesheet that Postiz v2.26.4 ships;
- 33,722 class names with unusual values, and the stylesheets in Tailwind's own tests: 533 of the 561 are the same, and `internal/recorded/gaps3.go` says why the others are not;
- 336,085 class names, and 2,316 of the 2,321 stylesheets in Tailwind's own tests, with their plugins and configs, through package `tailwind4`, against npm tailwindcss 4.3.5. The add-on builds three of the other five;
- 40,000 random texts and the 1,731 strings in the source and the tests of Tailwind's own scanner, each read as 16 languages, and 2,000 random folders, through package `tailwind4/scanner`, against npm @tailwindcss/oxide 4.3.5;
- 7,329 `@import`s and 2,529 `@plugin`s in 452 projects, through package `tailwind4`, against npm @tailwindcss/node 4.3.5;
- 12 projects with a stylesheet for Tailwind 4, two of them web apps with templ files, against the command of npm @tailwindcss/cli 4.3.5;
- 230 projects whose plugin or config for Tailwind 4 imports other files, and two plugins from npm, through the add-on, against npm @tailwindcss/node 4.3.5;
- the minify step that Tailwind 4 has of its own, on 80,062 class names and 5,125 stylesheets, against npm @tailwindcss/node 4.3.5;
- Bootstrap 5.3.9, Pico 2.1.1, Open Props 1.7.23, Bulma 1.0.4, 734 cases of modern colours, such as `oklch()`, `color-mix()` and `light-dark()`, and the 2,614 test inputs of lightningcss itself, of which 4 differ in the last digit of a colour, through the minifier, against npm lightningcss 1.33.0;
- 32 sample projects with a `tailwind.config.js`, `.ts` or JSON config, with forms, typography, daisyUI and other plugins, through the `tailwindcss` command, and 8 more whose configs run code, for the add-on;
- every class of `tailwindcss-animate`, `@tailwindcss/container-queries`, `@tailwindcss/aspect-ratio` and Flowbite, also with variants, values in brackets and other themes;
- every class of daisyUI 4, with its default settings, with a prefix, without its own look and with variants;
- every class of daisyUI 5, with and without a prefix, and 70 stylesheets that use its options, its themes and those of a project;
- 40 small configs with a `prefix`, an `important` selector, `safelist` patterns, colours written as functions or `raw` content;
- 152 small cases for `@layer`, `@import`, `@apply`, autoprefixer and class scanning, through the Tailwind command and its PostCSS plugin;
- 94 lists of browsers, and 27 small projects with a browserslist config, through the Tailwind command;
- the files found for 99 lists of content globs, and the CSS for a project with a small file of each Go and front-end type;
- the site in the guide for Hugo, through the commands of Tailwind 3.4.19 and 4.3.5, and in Hugo 0.146 and 0.173;
- the stylesheets of the 61 themes for Tailwind 3 and 4 in Hugo's list that have one to build: 50 are the same, and [the notes](NOTES.md#hugo-sites) say why the others are not;
- 123 stylesheets through `gotw`'s PostCSS plugin next to `tailwindcss` itself: the CSS, where each rule comes from, the errors and the files to watch;
- new random projects, stylesheets and class names [every night](NOTES.md#random-input-every-night), for both versions, on x64 and ARM.

`gotw check` was tried on published projects. It reported 97% of 4,575 typing errors put into 10 of them, one at a time, and no false alarm was found in 12.

### Before you use it

- `gotw` stops with an error at a config or a plugin that runs code, such as `.map()`, and says where. The add-on `gotwjs` builds with it, or rewrites it for `gotw`. The [README](README.md#config) says what works.
- With Tailwind 4, `gotw check` stops with an error, `cli` is the only pipeline, and Node builds can't use `gotw` yet.
- The [known limits](README.md#known-limits) have the full list.
