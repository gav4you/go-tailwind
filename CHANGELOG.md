# Changelog

## v0.1.0 (proposed, not released)

The first release: Tailwind CSS 3.4.17 in pure Go, as a command and a package. It needs no JavaScript engine, cgo or wasm, and has no dependencies. The same config, classes and input CSS give the same stylesheet that real Tailwind writes, byte for byte, apart from the [known limits](README.md#known-limits).

### What's in it

- The `gotw` command, and package `gotw` for calling it from Go or `go:generate`. The [README](README.md#install) shows how to use both.
- Three pipelines: `cli` matches the `tailwindcss` command, `postcss` is plain Tailwind output for a bundler, and `next` is minified the way a Next 16 production build does it.
- Scanning of any text file for class names with Tailwind's own rules, templ and Go files included.
- One build for a Go back end and its Node front ends (React, Vue, Svelte, Astro or plain JavaScript), so that both share a theme and a stylesheet: `-frontend web`. [`examples/mixed`](examples/mixed) is a small app that uses it.
- Go ports of the plugins `tailwind-scrollbar` 3.1.0 (default options only) and `tailwindcss-rtl` 0.9.0.
- `twdiff`, a command that compares two stylesheets rule by rule.

It is under the Apache License 2.0, except the minifier in `lightningcss/`, which stays under the Mozilla Public License 2.0.

### How it was checked

The tests compare the output with the real tools' output, byte for byte:

- all 139,978 classes of Tailwind's full utility set, and every Tailwind variant, through `postcss` and `next`;
- the production stylesheet that Postiz v2.26.4 ships;
- Bootstrap 5.3.9, Pico 2.1.1, Open Props 1.7.23 and Bulma 1.0.4 through the minifier, against npm lightningcss 1.33.0;
- 46 small cases for `@apply`, autoprefixer and class scanning, through the Tailwind command and its PostCSS plugin;
- the files found for 99 lists of content globs, and the CSS for a project with a small file of each Go and front-end type.

### Before you use it

- Export your `tailwind.config.js` to JSON once with Node. Builds don't need Node.
- `@layer` blocks in the input CSS stop with an error, and so does `@import` in the `cli` pipeline.
- `prefix`, JavaScript plugins and `safelist` patterns don't work yet and give no error. The [known limits](README.md#known-limits) have the full list.
