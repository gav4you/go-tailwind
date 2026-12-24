# go4wind

Tailwind 3 and 4, written in Go, for Go developers.

`gotw` reads your templates and your Tailwind config, and writes the stylesheet that Tailwind's own command writes, byte for byte. You don't need Node. It is pure standard Go: no cgo, no JavaScript engine, no wasm. ([An add-on](#configs-that-run-code) has an engine for configs that need one.)

    go install github.com/gav4you/go4wind/cmd/gotw@latest
    gotw init
    gotw -i input.css -o static/app.css -watch

- **Quick to start.** [`gotw init`](#start-a-project) writes the files that a project needs for its first build. If your pages load Tailwind with its [script for the browser](#in-place-of-the-browser-script), it takes over the settings that they have for that.
- **Both versions of Tailwind.** One command builds for Tailwind 3 and 4, and [works out](#tailwind-3-or-4) which one a project uses.
- **Your config as it is.** It reads [`tailwind.config.js` and `.ts`](#config), the `@theme` in a stylesheet, and has [common plugins](#plugins) built in.
- **Made for Go apps.** It finds the classes in templ, html/template and Go files, and in the [component libraries](#component-libraries) that you import. Build the stylesheet with [`go generate`](#go-package), or let [your web server](#serve-it-from-a-go-web-app) build and serve it, so that open pages follow your edits. An app can also [build it by itself](#build-it-inside-your-app), from the templates in its binary or from pages in a database. Components can [merge classes](#merge-conflicting-classes), so that a page's `p-4` replaces their `p-2`. It builds for [Hugo sites](#in-a-hugo-site) too.
- **Finds mistakes.** [`gotw check`](#check-class-names) reports misspelled classes and those that Tailwind doesn't see, also as one of your tests. `gotw -diff` says when a stylesheet that you keep in the repository [is out of date](#publish-the-stylesheet-or-not).
- **Runs nothing from your project.** `gotw` only works out the values in a config. Harmful code in a [project you don't trust](#projects-you-dont-trust), or in a new release of a plugin, does nothing.
- **Works with Node too.** A front end in React, Vue or Svelte can [share the stylesheet](#a-go-back-end-with-a-node-front-end) with your Go pages, or keep its own build and get its CSS [from `gotw`](#in-a-node-build). If Node only has small jobs in your project, Go tools [can do them](#what-else-node-did).

The tests compare its CSS with what Tailwind 3.4.19 and 4.3.5 write, for hundreds of thousands of classes, for Tailwind's own tests and for whole projects. Every day [a workflow](tools/releases/README.md) does the same with the newest Tailwind. The [known limits](#known-limits) list what is different or missing. In [some cases](#when-tailwinds-own-command-is-the-better-choice) Tailwind's own command is the better choice.

You can check it on your own project. Let Tailwind build the stylesheet, and `gotw` compare it with its own:

    $ tailwindcss -i input.css -o theirs.css --minify
    $ gotw -i input.css -o theirs.css -minify -diff
    gotw: theirs.css is up to date

[This is how](#compare-the-two-on-your-project) to get the right version of Tailwind for that.

go4wind is a project of its own. It is not made or endorsed by Tailwind Labs. If it is ever given up, Tailwind's own command writes the same stylesheet from the same files.

## Install

You need Go 1.24 or later. In a project with a `go.mod`:

    go get -tool github.com/gav4you/go4wind/cmd/gotw@latest
    go tool gotw -version

The version is in `go.mod` then, so everybody who works on the project gets the same one, and so does a server that builds it. Nobody has to install anything, and no other modules come along. The first run takes longer, because Go compiles the command. Write `go tool gotw` where this page has `gotw`.

To try it out, or for a project without a `go.mod`:

    go install github.com/gav4you/go4wind/cmd/gotw@latest

Without Go: from version 1.0 on, each [release](https://github.com/gav4you/go4wind/releases) has the commands ready to run on Windows, Mac, Linux, FreeBSD, NetBSD and OpenBSD.

## Start a project

    $ gotw init
    gotw: Tailwind 4, because nothing in the project is for Tailwind 3
    gotw: created input.css

    This builds the stylesheet:

        gotw -i input.css -o static/app.css

    This loads it in a page, if the app serves the folder static:

        <link rel="stylesheet" href="/static/app.css">

It writes an input CSS for Tailwind 4, or a [`tailwind.config.js`](#config) for Tailwind 3, and never changes a file that is there. If a project has them already, it says what they lack, such as the `content` of a config that is still empty. If they are in a folder such as `web`, it writes nothing, and prints the command for that folder:

    gotw -cwd web -i src/input.css -o ../static/app.css

`-tailwind 3` sets up a project for Tailwind 3, `-i` and `-c` name other files than the usual ones, and `-cwd` another folder.

The finished `static/app.css` can be in your repository or not: [this is how to decide](#publish-the-stylesheet-or-not). If AI assistants work on your project, [this text](#for-ai-assistants) tells them how its stylesheet is made.

## Tailwind 3 or 4

One `gotw` builds for both. It works out which version a project uses, and says so:

    $ gotw -i input.css -o static/app.css
    gotw: Tailwind 4, because input.css has @import "tailwindcss"
    gotw: 12 files, 345 candidates

The input CSS tells it, or a stylesheet that it imports. The first of these that is there counts:

| In the stylesheet | Tailwind |
|---|---|
| `@import "tailwindcss"`, or its `theme` or `preflight` | 4 |
| `@tailwind base`, or `@import "tailwindcss/base"` | 3 |
| Something else that only Tailwind 4 has, such as `@theme`, `@utility` or `@import "tailwindcss/utilities" layer(utilities)` | 4 |
| `@layer base`, `@layer components` or `@layer utilities`, but nothing that loads Tailwind: Tailwind 3 stops there | 4 |
| None of these | 3 |

Without an input CSS it is 3 if there is a [config](#config), or a `package.json` that asks for `tailwindcss` 3, or if you use an option that is only for Tailwind 3, such as `-content`, or the pipeline `postcss` or `next`. Otherwise it is 4.

- To choose the version yourself, use `-tailwind 3` or `-tailwind 4` (`Version` in Go).
- [Watch mode](#watch-mode), the [Go package](#go-package), the [web server packages](#serve-it-from-a-go-web-app) and [Node front ends](#a-go-back-end-with-a-node-front-end) work with both versions, and choose in the same way. When you move a project to Tailwind 4 while `gotw -watch` runs, it changes over when you save the stylesheet.
- Tailwind 4 uses a `tailwind.config.js` only if the stylesheet names it, with `@config "./tailwind.config.js";`. `gotw` warns about one that is still there from Tailwind 3 and not used.

## Tailwind 4

A stylesheet for Tailwind 4 has its config in it:

```css
@import "tailwindcss";

@theme {
  --color-brand: #663399;
}
```

    gotw -i input.css -o static/app.css

- It scans all files in the current folder that git doesn't ignore, `.templ` and `.go` files too, and the [component libraries](#component-libraries) that these import. `-cwd` names another folder. The stylesheet can add files with `@source "./node_modules/ui";` and leave files out with `@source not "./docs";`. What Go puts into a project is left out anyway: compiled programs, go4wind's own source in `vendor`, and Go's caches, which a CI job can have there. They are full of class names that no page uses.
- If git doesn't ignore the file that `gotw` writes, leave it out too, with `@source not "./static/app.css";`. Otherwise the variables of the theme that are in it stay in it, also when nothing else uses them any more. Tailwind's own command does that as well.
- `@import` finds files of the project, and packages in `node_modules`.
- `@plugin` knows Tailwind's own plugins `@tailwindcss/typography`, `@tailwindcss/forms`, `@tailwindcss/aspect-ratio` and `@tailwindcss/container-queries`, `tailwindcss-animate`, and [daisyUI](https://daisyui.com) 5.8.3 with `daisyui` and `daisyui/theme`, all with their options. They are written in Go and don't have to be installed. From Go, `tailwind4.RegisterPlugin` adds others.
- The files `daisyui.mjs` and `daisyui-theme.mjs`, which projects without Node download, work as well: `@plugin "./daisyui.mjs"` uses the daisyUI that is part of go4wind. The files don't even have to be there. There is a warning when they aren't, or when they are of another version. If they are there, add `@source not "./daisyui{,*}.mjs";`. Otherwise all the class names in them count as used, as with Tailwind's own command, and a page with one button gets 355 KB of CSS in place of 22.
- `@plugin` and `@config` can also name a package, or a file in JavaScript, TypeScript or JSON, if it is [plain enough to read](#what-it-reads-in-a-javascript-or-typescript-config). The plugin of [Flowbite](https://flowbite.com) is: `@plugin "flowbite/plugin"` when it is installed, or `@plugin "./flowbite.js"` with a copy of its `plugin.js` in the project. One that runs more code stops with an error. [`gotwjs`](#configs-that-run-code) builds with those.
- For production, `-minify` makes the file small. It also rewrites nesting and other new CSS for all browsers that Tailwind supports, with vendor prefixes. `-optimize` only does the rewriting, for a stylesheet that is [in git](#publish-the-stylesheet-or-not). Both match the same options of Tailwind's own command.

### Older browsers

Tailwind 4 is made for Chrome 111, Safari 16.4 and Firefox 128. Chrome 109, the last one for Windows 7 and 8, doesn't know the colours of its theme: text is black, and buttons have no background. If your pages have to work in such browsers, name the oldest ones:

    gotw -i input.css -o static/app.css -minify -browsers "chrome 99, safari 15.4"

The stylesheet then also has colours that these know, and the vendor prefixes that they need. New browsers show the same as before. Of 4,000 elements from public Go projects, 13.5% looked wrong in Chrome 109, and 0.8% with this option. The compressed file gets about 5% larger.

The names are `android`, `chrome`, `edge`, `firefox`, `ie`, `ios_saf` (Safari on iPhones and iPads), `opera`, `safari` and `samsung`. Some things can't be mended:

- **Before Chrome 99, Safari 15.4 and Firefox 97** nothing of Tailwind 4 works, because it needs cascade layers. Stay with Tailwind 3 for such browsers, which `gotw` builds [as well](#tailwind-3-or-4). There the option adds vendor prefixes.
- **Before Chrome 104** `translate-x-1/2`, `scale-95` and `rotate-45` do nothing, and before 108 neither does `min-h-dvh`.
- **Before Chrome 111** `bg-gradient-to-r`, the name from Tailwind 3, gives no background. `bg-linear-to-r` does. And where a colour in a variable is mixed with another, as in many components of daisyUI 5, the result is often too dark.

## Config

This is for Tailwind 3. Version 4 has its config [in the stylesheet](#tailwind-4), and can read these files too, with `@config`.

No Node is needed, neither to set a project up nor to build it. The config can be any of these:

- **The project's own file:** `tailwind.config.js`, `.cjs`, `.mjs`, `.ts`, `.cts` or `.mts`, unchanged. `gotw` finds it in the current folder; `-c`, or `@config` in the input CSS, names another one.
- **JSON:** the same keys in `tailwind.config.json`, with plugins by name.

      {
        "content": ["./views/**/*.templ"],
        "theme": { "extend": { "colors": { "brand": "#0f766e" } } },
        "plugins": ["@tailwindcss/forms", ["@tailwindcss/typography", { "className": "wysiwyg" }]]
      }

- **A Go value:** `Options.Config`, with Go functions where a config file has functions ([example](tailwind/example_test.go)).
- **Nothing:** Tailwind's default theme. It then scans all files in the current folder that git doesn't ignore, as with Tailwind 4, unless `-content "./**/*.templ,./**/*.go"` names others.

### What it reads in a JavaScript or TypeScript config

The file is read in Go. There is no JavaScript engine; the reader knows the part of JavaScript that configs are normally written with:

- values, variables, spreads, template strings, conditions, TypeScript types, and functions, for theme sections, colours and plugins written in the config;
- what makes values out of others: loops, regular expressions, `Map`, `Set` and `JSON`, and the functions of lists, objects, texts and numbers, such as `.map()`, `Object.fromEntries()`, `.replace()` and `.toFixed()`;
- presets, and `import` or `require` of other files, JSON, installed packages, `tailwindcss/colors`, `tailwindcss/defaultTheme` and `tailwindcss/plugin`;
- what plugins for icons and configs with design tokens need of Node: `readFileSync()`, `readdirSync()`, `existsSync()` and `statSync()` from `fs`, `path`, file URLs, `require.resolve()` and `import.meta`;
- what plugins use of [lodash](https://lodash.com) 4, such as `merge`, `mapValues` and `kebabCase`. These functions are in `gotw`, so lodash doesn't have to be installed;
- what compilers make of all that. Most plugins on npm are written by one, such as TypeScript, Babel, SWC, esbuild, Rollup or webpack.

Anything else stops with an error that says where, never with wrong CSS. That is code with other parts of Node, objects of your own classes, dates, and libraries that are made of these, such as [color](https://github.com/Qix-/color):

    gotw: tailwind.config.js:7:19: new Date() can't be read without a JavaScript engine

Build it with [`gotwjs`](#configs-that-run-code), or have it [write those values out](#moving-a-project-from-node).

A stylesheet is there for everyone to read, so a config doesn't get all that it asks for. Of the environment it is only `process.env.NODE_ENV`, because another name could be a password, and of files only the text of JSON, SVG and stylesheets.

### Configs that run code

`gotwjs` is `gotw` with a JavaScript engine that is written in Go as well ([goja](https://github.com/dop251/goja), with [esbuild](https://github.com/evanw/esbuild) for TypeScript). It takes the same options, still needs no Node, and runs the whole config: classes, the parts of Node below, and the JavaScript plugins and other packages that it imports. With Tailwind 4 it does so for what `@plugin` and `@config` name.

    go get -tool github.com/gav4you/go4wind/gotwjs/cmd/gotwjs@latest
    go tool gotwjs -i input.css -o static/app.css

From Go, it is one option for each version of Tailwind:

    res, err := gotw.Build(gotw.Options{
        ReadConfig: gotwjs.ReadConfig, // for Tailwind 3
        LoadModule: gotwjs.LoadModule, // for Tailwind 4
        Input:      "input.css",
    })

It is a module of its own, so that go4wind itself has no dependencies. It needs Go 1.26 or later, which an older `go` command gets by itself.

- **Packages** come from `node_modules`, however they got there; npm is not needed to build. `tailwindcss` and the plugins below don't have to be installed.
- **What a config can use of Node:** files, paths, URLs, the environment, `Buffer`, `events`, `assert` and hashes. Other parts of Node, such as starting programs or the network, are an error when they are used.
- **Checked against real Tailwind 3:** the CSS is the same, byte for byte, for every class of 43 popular plugins and for the configs of 143 public npm packages.
- **Checked against real Tailwind 4:** it is the same for every class of 52 plugins from npm, daisyUI 5, flowbite and iconify among them. 26 more stop with an error in both, because they are only for Tailwind 3. How all this was checked, and what differs from Node, is in [NOTES.md](NOTES.md#configs-that-run-code).

### Moving a project from Node

A project that was built with Node keeps its config: `gotw` reads it as it is, or `gotwjs` does if it runs code. To have neither an engine nor packages from npm in the build, let `gotwjs migrate` rewrite such a config for Tailwind 3 once, so that `gotw` can read it:

    go run github.com/gav4you/go4wind/gotwjs/cmd/gotwjs@latest migrate -i input.css -o tailwind.config.js

It keeps the file with its names, comments and order. Only what `gotw` can't read is replaced, by what that gave: a color that a package works out by the color, a plugin from npm by the styles and variants that it adds.

```diff
   theme: {
     extend: {
       colors: {
         brand: '#2fae76',
-        'brand-dark': Color('#2fae76').darken(0.25).hex(),
+        'brand-dark': '#238358',
       },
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

#### If your Tailwind was older

`gotw` is at Tailwind 3.4.19 and 4.3.5, so your first build is also an update to that version. From 3.4 and 4.1 on, pages look the same after it, apart from classes that the older version didn't know. This was tried in a browser with 24,000 elements from public Go projects. Two things can change:

**The default font** is another one since Tailwind 4.3.3. It looks the same on macOS, and on Windows in most languages, but not on Linux. If your pages set no font of their own, these lines in the input CSS keep the old one:

```css
@theme {
  --font-sans: ui-sans-serif, system-ui, sans-serif, "Apple Color Emoji", "Segoe UI Emoji", "Segoe UI Symbol", "Noto Color Emoji";
}
```

**daisyUI** is at 4.12.24 and 5.8.3. Its components look the same as with 4.10 and later. With version 5 some move by a few pixels, such as breadcrumbs and tabs. If your pages are written for version 4, [`gotw check`](#check-class-names) finds the class names that version 5 dropped. The add-on [`gotwjs`](#configs-that-run-code) takes the daisyUI that is installed instead.

**The stylesheet itself** changes more than the pages do, because each version writes some of it in another way. If yours is in git, the first diff can have hundreds of lines. `gotw` says so when it replaces such a file. From the same version nothing changes: of the 17 stylesheets in public Go projects that Tailwind 3.4.19 and 4.3.5 had written, 16 come out of `gotw` the same, byte for byte. The other one was out of date, and Tailwind's own command changes it in the same way.

#### What else Node did

Of 717 public Go projects with a `package.json`, 273 have Node for nothing but the stylesheet. About 200 more could do without it like this:

| Node did this | Without Node |
|---|---|
| The stylesheet | `gotw` |
| Scripts for the page, such as htmx and Alpine | Download each file once, into the folder that the app serves |
| Bundling your own scripts, or TypeScript | [esbuild](https://github.com/evanw/esbuild), which is written in Go, as a tool in `go.mod` |
| Running and reloading | [`gotwdev`](#serve-it-from-a-go-web-app) in the app, or [`gotw -watch`](#watch-mode) beside [`templ generate --watch`](https://templ.guide/developer-tools/live-reload-with-other-tools) or [air](https://github.com/air-verse/air) |

This gets esbuild and runs it:

    go get -tool github.com/evanw/esbuild/cmd/esbuild@latest
    go tool esbuild js/app.ts --bundle --minify --outfile=static/app.js

Then `package.json`, the lock file and `node_modules` can go, and so can the stage for Node [in a Dockerfile](#in-a-dockerfile-or-a-github-workflow).

- **You still need Node** for a front end in React, Vue or Svelte, which [can share the stylesheet](#a-go-back-end-with-a-node-front-end) with your Go pages, and for checks and tests that run in it, such as Prettier and Playwright.
- **Keep the scripts out of the stylesheet.** Tailwind 4 takes words in them for class names, and with htmx and Alpine that adds 3 KB. `@source not "./static";` leaves the folder out.
- **If your scripts import a package from npm,** esbuild looks for it in `node_modules`. Without that, download the package's module too, and import it by its path: `import Alpine from './alpine.js'`.

### Plugins

These are part of go4wind and don't have to be installed. They are used when the config has them, or with `-plugins`:

| Plugin | Same as version |
|---|---|
| `@tailwindcss/aspect-ratio` | 0.4.2 |
| `@tailwindcss/container-queries` | 0.1.1 |
| `@tailwindcss/forms` | 0.5.11 |
| `@tailwindcss/line-clamp` | 0.4.4, but you can take it out of the config: Tailwind has had it built in since 3.3 |
| `@tailwindcss/typography` | 0.5.20 |
| `daisyui` | 4.12.24, the one for Tailwind 3 ([Tailwind 4](#tailwind-4) has 5.8.3) |
| `flowbite/plugin` | 2.5.2, or whichever version is installed |
| `tailwind-scrollbar` | 3.1.0 |
| `tailwindcss-animate` | 1.0.7 |
| `tailwindcss-rtl` | 0.9.0 |

Their options stay where they are: those of daisyUI are in the config under `daisyui`, also in JSON. There is a warning when a project has another major version of a plugin, and when daisyUI leaves out a theme because it doesn't know the name or can't read a colour.

A config for [Flowbite](https://flowbite.com) also has `./node_modules/flowbite/**/*.js` in its `content`, for the classes in Flowbite's scripts. `gotw` knows these classes, so the page can load the script from somewhere else, and the package doesn't have to be there.

Plugins written in the config work too, and so do those installed from npm whose code [`gotw` can read](#what-it-reads-in-a-javascript-or-typescript-config): 70 of the 109 for Tailwind 3 that we tried. Those for icons are among them, such as `@iconify/tailwind`, `@iconify/tailwind4` and `@egoist/tailwindcss-icons` with the icon sets of [Iconify](https://iconify.design), and the plugin for Heroicons that Phoenix comes with. Others need [`gotwjs`](#configs-that-run-code). From Go, a plugin is a `tailwind.Plugin`.

## Command

    gotw -i input.css -o static/app.css -minify

It builds once and exits, unless you add `-watch`. Tailwind's own command has most of these options too, with the same meaning, so `gotw` can [take its place](#in-place-of-tailwinds-command).

| Option | Meaning |
|---|---|
| `-i`, `-input` | The input CSS, or `-` for standard input. Default: the three `@tailwind` directives, or `@import "tailwindcss"` for Tailwind 4. |
| `-o`, `-output` | The output file. Its folder is made if there is none. Default: standard output. |
| `-w`, `-watch` | Keep running, and update the output file at each save, see [Watch mode](#watch-mode). Needs `-o`. |
| `-diff` | Write nothing, but say how the output file differs from what the command would write, see [Publish the stylesheet or not?](#publish-the-stylesheet-or-not) Needs `-o`. |
| `-m`, `-minify` | Make the output small, for production. |
| `-optimize` | Only rewrite new CSS for the browsers that [Tailwind 4](#tailwind-4) supports. |
| `-browsers` | [Older browsers](#older-browsers) in which the stylesheet has to work as well, each with its oldest version, separated by commas: `-browsers "chrome 99, safari 15.4"`. Not with `-pipeline next`. |
| `-map` | With Tailwind 4, add a source map: the developer tools of a browser then show which line of which file a style comes from. `-map=static/app.css.map` puts it in a file of its own. Not together with `-minify`, `-optimize` or `-browsers` yet. |
| `-c`, `-config` | The [config](#config) for Tailwind 3. Default: the one in the current folder, or else in a `-frontend` folder. |
| `-content` | Globs of the files to scan with Tailwind 3, separated by commas. Default: the config's `content`, or all files if there is no config. |
| `-cwd` | The folder to work in, if it is not the current one. The paths in the other options start there. |
| `-tailwind` | The version of Tailwind, 3 or 4. Default: the one that the project [is written for](#tailwind-3-or-4). |
| `-frontend` | Folders of Node front ends, separated by commas, to scan together with the Go files and templates, [see below](#a-go-back-end-with-a-node-front-end). |
| `-no-libraries` | Leave out the [component libraries](#component-libraries) that your files import. |
| `-plugins` | Plugins to turn on besides the config's, separated by commas: those [above](#plugins). |
| `-no-autoprefixer` | Leave out the vendor prefixes that Tailwind 3's command adds. |
| `-pipeline` | `cli` (default), `postcss` or `next`, see below. |
| `-inline-imports` | Put the styles of `@import`ed files in the output of `postcss` and `next` for Tailwind 3 too, see [Your own CSS](#your-own-css). |
| `-candidates` | A file with one class name per line, used instead of scanning. |
| `-silent` | Print only errors. |
| `-postcss-plugin` | Write the PostCSS plugin for a [Node build](#in-a-node-build), and exit. |
| `-vite-plugin` | Write the plugin for [Vite](#in-a-node-build) with Tailwind 4, and exit. |
| `-version`, `-help` | Print the versions of `gotw` and of Tailwind, or all options. |

Two dashes work as well: `--minify`.

| Pipeline | Output |
|---|---|
| `cli` | What the `tailwindcss` command writes, autoprefixer included. |
| `postcss` | What Tailwind's PostCSS plugin makes, for a bundler to finish. |
| `next` | `postcss`, then the minify step of a Next 16 production build (Chrome, Edge and Firefox 111, Safari 16.4). |

With Tailwind 4, `postcss` changes the addresses in the stylesheets that yours imports, so that they start from yours: `url(logo.svg)` in `parts/logo.css` becomes `url(./parts/logo.svg)`.

With Tailwind 3, `cli` writes vendor prefixes for the browsers in the project's [browserslist](https://github.com/browserslist/browserslist#readme) config, as `tailwindcss` does: `"browserslist"` in a `package.json`, or a `.browserslistrc`, next to the input CSS or in a folder above it. Without one, it takes browserslist's defaults. `-browsers` adds others. `-minify` is for the same browsers. `next` always minifies for those in the table.

### When no classes are found

If the stylesheet asks for classes and the files have none, `gotw` says why:

    $ cd web
    $ gotw -i input.css -o ../static/app.css
    gotw: Tailwind 3, because input.css has @tailwind base
    gotw: warning: the stylesheet has no classes, because the content patterns in tailwind.config.js match no file. They start in the folder where the build runs, so run it in /home/me/app with -c web/tailwind.config.js -i web/input.css. In Go, set Dir to that folder

That is the most common reason. Others are a slip in a pattern, pages in a folder that no pattern is for, and with Tailwind 4 pages that git ignores. The warning names the pattern or one of the pages, and says what to write. [`gotw check`](#check-class-names) stops with the same reason.

There is no warning if the pages only use classes of your own, or if the stylesheet has `source(none)` because it needs none.

### In place of Tailwind's command

In a Makefile, a script or the config of a tool such as air, write `gotw` where it says `tailwindcss`. The options stay as they are, for Tailwind 3 and 4:

```diff
 css:
-	npx tailwindcss -i ./input.css -o ./static/app.css --minify
+	gotw -i ./input.css -o ./static/app.css --minify
```

`gotw` [was tried](NOTES.md#the-options-of-the-command) with the commands of 798 public Go projects, next to Tailwind's own. It does the same, apart from this:

- **The version of Tailwind** is 3.4.19 or 4.3.5. If yours was older, the first diff in git can be large, and `gotw` says why. [This is what changes](#if-your-tailwind-was-older).
- **`--map` with `--minify` or `--optimize`** gives a warning, and no source map yet. Without them the map is the same, but it names Tailwind's own stylesheets `tailwindcss/theme.css` and the like, because they are part of `gotw`.
- **`--postcss`** is an error, because the plugins in a PostCSS config are written in JavaScript. `gotw` inlines imports and adds vendor prefixes without it.
- **`--watch`** goes on until you stop it. Tailwind's command also ends when its standard input does, which `--watch=always` turns off. So without a terminal, as in most Docker containers, it ends at once, with no stylesheet and no error.
- **Options that do nothing,** such as `--clean`, or `--content` with Tailwind 4, get a warning. Tailwind says nothing. An option that looks like a typing mistake, such as `--minfy`, is an error.
- **Without a config,** `gotw` scans all files for Tailwind 3 too. Tailwind's command then finds no class, and gives a warning.
- **What Go puts into a project** isn't scanned: compiled programs, go4wind's own source in `vendor`, and Go's caches, which a CI job can have there. They are full of class names that no page uses.
- **`tailwindcss init`** writes a config that has to be filled in. The one from [`gotw init`](#start-a-project) is complete. In a project that has nothing for Tailwind 3 yet, add `-tailwind 3`. A PostCSS config, which `-p` asks for, isn't needed.
- **Tailwind's program without Node,** for version 4, writes the base styles with other quotes and line breaks than the npm package. `gotw` writes them as the npm package does. With `--minify` all three are the same.

#### Compare the two on your project

    $ npx tailwindcss@3.4.19 -i input.css -o theirs.css --minify
    $ gotw -i input.css -o theirs.css -minify -diff
    gotw: theirs.css is up to date

Tailwind's command writes the stylesheet into another file, and `gotw` compares it with its own. If they differ, it names the classes that only one of them has, or the first place that is different. When that is none of the [known limits](#known-limits), please [report it](https://github.com/gav4you/go4wind/issues/new?template=wrong-stylesheet.yml).

- **Tailwind has to be at 3.4.19 or 4.3.5,** like `gotw`. For version 4, `npx` only works if the project has it: run `npm install --no-save tailwindcss@4.3.5 @tailwindcss/cli@4.3.5` first, and then `npx tailwindcss`. Or take [Tailwind's program](https://github.com/tailwindlabs/tailwindcss/releases/tag/v4.3.5), which needs no Node.
- **If your pages use components from Go modules,** add `-no-libraries` to the second line. Tailwind [doesn't find their classes](#component-libraries).

The tests do this [every night](research/bench) with 958 stylesheets of public Go projects. 939 are the same, byte for byte. 7 have a plugin that needs [`gotwjs`](#configs-that-run-code), and the other 12 differ [for known reasons](research/bench/known.txt), such as a compiled program in the project, in which Tailwind looks for class names.

### When Tailwind's own command is the better choice

- **You want each release of Tailwind on the day it comes out.** `gotw` is a port of it, so new versions come here later.
- **You want what many people have used for years.** `gotw` is new.
- **Your stylesheet belongs to a front end with Vite or Next.js, and no Go file has classes.** Node is there anyway, and Tailwind has a plugin for it.
- **You keep thousands of files in watch mode.** With 6,600 files, a save shows up after half a second to a second, and after a tenth of a second with Tailwind's command. With a few hundred files you don't notice a difference.
- **You need a source map of the minified stylesheet.** `gotw` only has one without `-minify`.
- **Your config or a plugin has to start a program or use the network.** It can't with `gotw`, nor with the add-on [for configs that run code](#configs-that-run-code).

### In place of the browser script

Many projects start with Tailwind's script, which makes the styles in the browser. Tailwind says that it is [not for production](https://tailwindcss.com/docs/installation/play-cdn): each page has to load it, 75 KB for version 4 and 123 KB for version 3, and shows later. `gotw` makes a stylesheet with the same styles from the files of the project:

    $ gotw init
    gotw: Tailwind 3, because templates/base.html loads it in the browser
    gotw: created tailwind.config.js with the settings of templates/base.html:7

It finds the pages with the script and the settings that they have for it, writes the files for a build, and prints the command for the stylesheet. Then put a link in place of the script and its settings:

```diff
-<script src="https://cdn.tailwindcss.com"></script>
+<link rel="stylesheet" href="/static/app.css">
```

The stylesheet has to be built again when the pages change. [`go generate`](#go-package) does that together with your other files, [watch mode](#watch-mode) at each save, and a Go app can [do it by itself](#serve-it-from-a-go-web-app).

This is where the settings go:

| In the page | In the project |
|---|---|
| `tailwind.config = { … }` | A [`tailwind.config.js`](#config) with `module.exports = { content: ['./**/*.{html,templ,go}'], … }`. The `content` is new: it says where your classes are. |
| `?plugins=forms,typography` in the address | `plugins: [require('@tailwindcss/forms'), require('@tailwindcss/typography')]` in that file. Nothing has to be installed. |
| `<style type="text/tailwindcss">` | An input CSS for `-i`, with its text after `@import "tailwindcss";`, or for version 3 after `@tailwind base; @tailwind components; @tailwind utilities;` |

All pages share the stylesheet, and so they share the settings. `gotw init` warns about a page with other settings than most, and about settings that your app puts together while it runs, such as a colour from a database.

The script sees all classes that the page has in the end. A build only sees the text of your files, so write out class names that the app puts together, such as `"w-" + size`.

## Your own CSS

The input CSS can hold your own styles in `@layer base`, `@layer components` and `@layer utilities`. With Tailwind 3, classes in the last two work with variants (`md:btn`) and `@apply`, and only those you use come out. With Tailwind 4, that takes `@utility btn { … }`, and all that is in a `@layer` comes out.

When `@apply` names a class that doesn't exist, the message says what the class needs: a color in the theme, a plugin, another name, or `@utility`:

    input.css:7:10: Cannot apply unknown utility class `btn`. In Tailwind 4 `@apply` only takes utilities: write `.btn { … }` as `@utility btn { … }`

It can also `@import` other CSS files, and packages from `node_modules`. Their styles are in the output, as with the `tailwindcss` command. Only the pipelines `postcss` and `next` for Tailwind 3 leave the `@import` for a bundler and print a warning, unless there is `-inline-imports` (`InlineImports: true` in Go). That is like `postcss-import` before `tailwindcss` in a PostCSS config.

## Component libraries

Import a Go package of components made with [templ](https://templ.guide) or [gomponents](https://www.gomponents.com), and the classes it uses are in your stylesheet, with Tailwind 3 and 4. You don't have to list the library in `content` or with `@source`, wherever it is: the module cache, `vendor`, a `go.work` workspace or a `replace` directory. `gotw` follows what your Go and templ files import, and scans the `.templ`, `.go` and `.js` files of the packages that components come from. Packages you don't import are left out.

- This needs the project's `go.mod`. It also needs the `go` command if you use `vendor` or a workspace, or if a library has yet to be downloaded. You get a warning for each package that can't be looked at, because its classes may be missing.
- Your theme applies to the library too. If it uses its own colour names, such as `bg-primary`, add them to your config or `@theme`.
- A module that has class names but no such components isn't scanned. List its files in `content` or with `@source`.
- [templUI's guide](https://github.com/templui/templui/blob/v1.13.4/internal/service/content/docs/how-to-use.md) has a step for imported components that asks Go for the folder of the module and puts it into a stylesheet. With `gotw` you don't need that step.
- `-no-libraries` (`NoLibraries: true` in Go) turns this off.

## Go package

    go get github.com/gav4you/go4wind@latest

Package `gotw` does the same from Go, for Tailwind 3 and 4. For example, `internal/gencss/main.go`:

```go
package main

import (
	"log"

	"github.com/gav4you/go4wind/gotw"
)

func main() {
	err := gotw.Write(gotw.Options{
		Input:  "input.css",
		Minify: true,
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

For Tailwind 3 it uses the [config](#config) in the current folder; `ConfigPath` names another file, and `Config` takes a Go value. `gotw.Write` leaves the file alone when the CSS hasn't changed. `gotw.Build` returns the CSS instead of writing it, and [`gotw.Diff`](#publish-the-stylesheet-or-not) compares it with the file that is there.

A framework can put the input CSS together itself, from the project's stylesheet and rules of its own, and give it as a text in `InputCSS`. The paths in it start from the folder of `Input`, which then only stands for a file, or from `Dir` if there is no `Input`. Such a build still reads the files that the stylesheet names. [`gotw.BuildText`](#build-it-inside-your-app) reads none.

## Watch mode

With `-watch`, `gotw` keeps running. Each time you save a content file, the config, the input CSS or a file that one of these two imports, it updates the stylesheet:

    gotw -i input.css -o static/app.css -watch

- A save shows up in the stylesheet after about 0.15 seconds, because only what changed is done again. With thousands of files it can take a second. The result is always the same, byte for byte, as that of a new build.
- It follows [component libraries](#component-libraries) too: a new import, another version in `go.mod`, and edits in a library that you work on beside the app.
- After an error, such as an unknown class in `@apply`, the last good stylesheet stays and `gotw` goes on.
- The file is written only when the CSS changed. Stop with Ctrl-C.
- Start it as `gotw` or [`go tool gotw`](#install), not with `go run`: a script or a container that ends `go run` leaves `gotw` running.

From Go, `gotw.Watch` calls a function after each build:

```go
err := gotw.Watch(ctx, options, func(e gotw.Event) {
	if e.Err != nil {
		log.Print(e.Err) // and the last good stylesheet stays
		return
	}
	if err := os.WriteFile("static/app.css", []byte(e.CSS), 0o644); err != nil {
		log.Print(err)
	}
})
```

It returns when `ctx` ends. `e.Changed` lists the files that were saved. The function can do anything else with the stylesheet too, such as tell the open pages about it.

To build when you ask for it instead, such as for each page load in development, keep a `gotw.NewBuilder(options)` and call its `Build` method.

## Serve it from a Go web app

`http.FileServer` sends an embedded stylesheet uncompressed, and with nothing that lets a browser keep it, so every page loads all of it again. Package `gotwhttp` compresses it, and browsers load it once. This gets the package, and the command `gotw`:

    go get -tool github.com/gav4you/go4wind/cmd/gotw@latest

**If your app serves a folder with its files already,** the stylesheet gets a line of its own, and the pages stay as they are:

```go
//go:embed static/app.css
var css string

mux.Handle("GET /static/", http.FileServerFS(files)) // as before
mux.Handle("GET /static/app.css", gotwhttp.New("/static/", css))
```

With each page, a browser then only asks whether the stylesheet has changed. The file can also have another name than `app.css`. With chi the line is the same, and with other routers:

| Router | The line |
|---|---|
| echo | `e.GET("/static/app.css", echo.WrapHandler(gotwhttp.New("/static/", css)))` |
| fiber 2 | `app.Get("/static/app.css", adaptor.HTTPHandler(gotwhttp.New("/static/", css)))`, above the line for the folder |
| fiber 3 | `app.Get("/static/app.css", gotwhttp.New("/static/", css))`, above the line for the folder |
| gorilla/mux | `r.Handle("/static/app.css", gotwhttp.New("/static/", css))`, above the line for the folder |
| gin | `r.GET("/app.css", gin.WrapH(gotwhttp.New("/", css)))`, and `/app.css` in your pages. gin takes no address inside a folder that it serves |

**In a new app,** `gotwhttp` can choose the address too. Then browsers don't even ask:

```go
import _ "embed"

//go:generate go tool gotw -i input.css -minify -o app.css

//go:embed app.css
var appCSS string

func main() {
	styles := gotwhttp.New("/styles/", appCSS)
	mux := http.NewServeMux()
	mux.Handle("GET /styles/", styles)
	// ...
}
```

Pages link to it with `<head>{{.Styles.Tags}}</head>` in html/template, or `<head>@styles</head>` in templ. The address contains a hash of the CSS (`/styles/app.cd34492492f8.css`), so browsers keep the file for good and still get the new one after a deploy. It is sent gzipped, unless middleware around it compresses.

In development, `gotwdev.New` takes the place of `gotwhttp.New`:

```go
styles := gotwdev.New(ctx, "/styles/", gotw.Options{
	Input:  "input.css",
	Minify: true,
})
```

This is the same for Tailwind 3 and 4. All files in the folder that the app runs in are scanned, or for version 3 those that the `content` of your [config](#config) names. In development, `SourceMap: true` in place of `Minify` lets the developer tools of the browser show which line of your CSS a style comes from.

`gotwdev` builds the stylesheet from its sources, again whenever you save one of them, and open pages follow:

- new styles show without loading the page again;
- the page loads again when a template changes or the app restarts;
- an error in the CSS or in a template shows in the page until it is fixed.

[`examples/webapp`](examples/webapp) does both, with Tailwind 4. Try it with `go run . -dev` in that folder, then edit `templates/index.html` or `input.css`.

Good to know:

- Run `go generate` before `go build`. The example has a test that fails when `app.css` [is out of date](#publish-the-stylesheet-or-not).
- If git doesn't ignore `app.css`, keep Tailwind 4 from [scanning it](#tailwind-4): write `@source not "./app.css";` in `input.css`, or name the folder with your templates, `@import "tailwindcss" source("./templates");`.
- `gotwdev` brings the CSS engine, 11 to 15 MB, into the binary. To leave it out of production, put the two calls in files with opposite build tags (`//go:build dev` and `//go:build !dev`), each in a function that returns a `*gotwhttp.Styles`. Then develop with `go run -tags dev .`.
- With templ, run `templ generate --watch --proxy=http://localhost:8080 --cmd="go run -tags dev ."` and open the address it prints. Edits of `.templ` and Go files then show by themselves too.
- The stylesheet is under `/styles/`, so write addresses in `url()` in full: `url(/images/logo.svg)`.
- If your app sends a `Content-Security-Policy`, it has to allow `'self'` in `script-src`, `style-src` and `connect-src` for `gotwdev`. With nonces alone, the browser blocks the script that follows your edits. In production `style-src 'self'` is enough.

## Publish the stylesheet or not?

A finished stylesheet, such as `static/app.css`, can be in your repository, or be made again for each build of the program.

**Publish it if people get your project with `go install`, or import it.** Go runs no other command then, so the file has to be there. But nothing says that it is out of date: of 381 public Go projects that publish theirs, 28 do so without classes that their pages use. So check it in CI. Take the command that builds it, and add `-diff`:

    $ gotw -i input.css -o static/app.css -optimize -diff
    views/device.templ:95:58: "text-xl" is not in static/app.css
    static/app.css:1:1: "mt-3" and "text-lg" are not needed any more
    gotw: static/app.css is out of date; without -diff, this command writes it again

It writes nothing. The exit status is 1 when the file is not what the command would write, and 2 when it could not build.

- With Tailwind 4, take `-optimize` in place of `-minify`. A minified stylesheet is one long line, so git can't merge the changes of two people. It usually saves less than 2 KB once the server compresses the file, as [`gotwhttp`](#serve-it-from-a-go-web-app) does. But don't leave out both: some styles then don't work in the older browsers that Tailwind supports. In Chrome before 120, for example, text with a gradient (`bg-clip-text`) is a coloured box. With Tailwind 3 you need neither.
- If git can't merge the stylesheet, merge the other files first. Then run the command again, and add the file that it writes.
- If CI finds a difference and your computer doesn't, CI has another version of `gotw`, or not all files: new ones that are not in git yet, or those that `templ generate` makes. `go tool gotw` takes the version [from `go.mod`](#install).

It can also be one of your tests:

```go
func TestStylesheet(t *testing.T) {
	res, err := gotw.Diff(gotw.Options{Input: "input.css", Optimize: true}, "static/app.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range res.Problems {
		t.Error(p)
	}
}
```

**Otherwise leave it out:** put it in `.gitignore`, and build it before `go build`, [also in Docker and on GitHub](#in-a-dockerfile-or-a-github-workflow). Then name the file itself in the code, `//go:embed static/app.css`, so that a build without it stops. With `//go:embed static` such a build goes through when the folder has other files, and the pages have no styles.

## In a Dockerfile or a GitHub workflow

`gotw` comes with the project's Go modules, so there is no stage and no step for Node. These examples are for a project that has it [in `go.mod`](#install) and its stylesheet [not in git](#publish-the-stylesheet-or-not).

A `Dockerfile` for an app that has its stylesheet in the binary:

```dockerfile
FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download && go tool gotw -version
COPY . .
RUN go tool gotw -i input.css -o static/app.css -minify
RUN CGO_ENABLED=0 go build -o /app .

FROM scratch
COPY --from=build /app /app
ENTRYPOINT ["/app"]
```

`go tool gotw -version` compiles `gotw` before the project's own files are there. Docker keeps that until `go.mod` changes, so the stylesheet takes less than a second when you build the image again. Other tools in `go.mod`, such as [esbuild](#what-else-node-did), can be compiled there too.

A workflow, such as `.github/workflows/test.yml`:

```yaml
on: [push, pull_request]
jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
      - uses: actions/setup-go@v7
        with:
          go-version-file: go.mod
      - run: go tool gotw -i input.css -o static/app.css -minify
      - run: go tool gotw check -i input.css
      - run: go test ./...
```

`setup-go` keeps what Go compiles for the next run, so `gotw` too. The step with `check` fails when a class name [is wrong](#check-class-names).

Without Go, take the program from a [release](https://github.com/gav4you/go4wind/releases). This puts it into the current folder:

    curl -fsSL https://github.com/gav4you/go4wind/releases/latest/download/gotw-linux-x64.tar.gz | tar -xz --strip-components=1 gotw-linux-x64/gotw

**Or have no such file at all:** the app can [build the stylesheet when it starts](#build-it-inside-your-app), from the templates in its binary. That works with `go install` too, and nothing can be out of date.

## Build it inside your app

`gotw.BuildText` makes a stylesheet for Tailwind 4 from texts, in a running app. It reads nothing from the disk, and nothing in the texts is run.

### When the app starts

```go
//go:embed input.css
var inputCSS string

//go:embed templates
var templates embed.FS

// stylesheet builds the CSS for the classes in the templates.
func stylesheet() (string, error) {
	var pages []string
	err := fs.WalkDir(templates, ".", func(path string, file fs.DirEntry, err error) error {
		if err != nil || file.IsDir() {
			return err
		}
		page, err := templates.ReadFile(path)
		pages = append(pages, string(page))
		return err
	})
	if err != nil {
		return "", err
	}
	res, err := gotw.BuildText(gotw.TextOptions{CSS: inputCSS, Content: pages, Minify: true})
	return res.CSS, err
}
```

Call it once, and serve the result with [`gotwhttp.New`](#serve-it-from-a-go-web-app). That takes 10 to 100 ms at each start, and makes the binary 8 to 11 MB larger. [`examples/embedded`](examples/embedded) is a small app that does it:

    go run github.com/gav4you/go4wind/examples/embedded@latest

If your input CSS imports other stylesheets of yours, embed all of them, and give them to `BuildText` as `FS`. In `CSS`, paths then start from the root of `FS`, and in an imported stylesheet from its own folder:

```go
//go:embed css
var styles embed.FS

res, err := gotw.BuildText(gotw.TextOptions{
	CSS:     `@import "./css/input.css";`,
	FS:      styles,
	Content: pages,
	Minify:  true,
})
```

- Embed all files that have class names. With templ these are the `.templ` files, and the `.go` files if they have some too. [Component libraries](#component-libraries) are not in your folders, so an app that imports one needs a finished stylesheet.
- `//go:embed css` leaves out files whose names start with `_` or `.`. If you have some, write `//go:embed all:css`.
- `@plugin` can only name the [plugins that are part of go4wind](#tailwind-4). Another one is an error, and so are `@config` and the `@import` of an npm package.
- Call `stylesheet` in a test as well. Then you see a mistake in `input.css` before the app starts with it.
- While you work on the app, `gotwdev.New` [follows your edits](#serve-it-from-a-go-web-app), as for any other app.

### For pages from a database

No command can find the classes in the pages of a CMS, because they are in no file. Build the stylesheet again when somebody saves a page, with the texts of all pages as `Content`. If there is an error, keep the stylesheet that you have.

To give each customer other colours you don't need a stylesheet for each. The classes use the variables of the theme, so each page can set its own: `<style>:root { --color-brand: #0f766e }</style>`.

### For texts of people you don't know

A few lines can ask for more CSS than fits into the memory, and a text with a million brackets inside each other can end a Go program that reads it. `BuildText` returns an error for both, so nobody can stop your app that way. Three things are up to you:

- **Limit the length of the texts, and how many builds run at once.** A harmful text of 100 KB can still take two seconds and 600 MB.
- **Put only files into `FS` that they may see,** if they write the stylesheet too. An `@import` can show them each one.
- **Decide who may change your pages.** A class name can hold any CSS, such as `bg-[url(https://example.com/a.png)]`. So a page with the stylesheet can look different, and load pictures from anywhere. The CSS can't end the `<style>` element that you put it in.

## Merge conflicting classes

A component has classes of its own and takes more from the page that uses it. When the two contradict each other, such as `px-4` and `p-3`, the order in the stylesheet decides which one counts, not the page. `Merge` leaves out the classes that later ones replace:

```go
styles.Merge("px-4 py-2 bg-brand", "p-3") // "bg-brand p-3"
```

`styles` is the one from [the section above](#serve-it-from-a-go-web-app), in a variable of the package. A button in templ:

```templ
templ Button(class string) {
	<button class={ styles.Merge("px-4 py-2 bg-brand", class) }>
		{ children... }
	</button>
}
```

And in html/template:

```html
<button class="{{.Styles.Merge "px-4 py-2 bg-brand" .Class}}">Send</button>
```

What a class does is read from your stylesheet. So your theme, your plugins and your own utilities work without any settings, with Tailwind 3 and 4.

If something else serves your stylesheet, use package `gotwmerge` directly. It also takes one that Tailwind's own command made, minified or not:

```go
var merger = gotwmerge.New(appCSS) // once: it reads the whole stylesheet

merger.Merge("px-4 py-2 bg-brand", "p-3")
```

In [shadcn-templ](https://github.com/axadrn/shadcn-templ) all components merge through `utils.CN`. There, `return merger.Merge(flattenClasses(classes)...)` is the whole function. In templUI it is `utils.TwMerge`, with `return merger.Merge(classes...)`.

Good to know:

- A class goes when the ones after it set everything it sets, under the same variants. So `px-4 pl-8` stays as it is, and so does `p-2 hover:p-4`. The others keep their order.
- Classes that aren't in the stylesheet stay. With Tailwind 4, so do your own classes that are no utilities, such as those in `@layer components`.
- daisyUI's components replace each other, so `btn btn-primary btn-error` becomes `btn btn-error`. They replace no utilities.
- When a class is missing in a page, `Explain` takes the same lists and tells which later classes replaced it.
- It takes about 2 µs for a button with 25 classes.
- Version 1.1 is the first that has it.

## In a Hugo site

`gotw` builds the stylesheet of a [Hugo](https://gohugo.io) site without Node, with Tailwind 3 and 4. Run it beside Hugo's server, and the browser shows each save:

    gotw -i assets/css/main.css -o assets/css/site.css -watch
    hugo server

[`examples/hugo`](examples/hugo) is a guide with a small site. It also says what to do with themes that are made with Tailwind.

## A Go back end with a Node front end

Pages that Go renders and a front end in React, Vue, Svelte, Astro or plain JavaScript can share one theme and one stylesheet. Name the front end's folder:

    gotw -frontend web -o static/app.css

From Go, set `Frontend: []string{"web"}` in `gotw.Options`. Link that stylesheet from both sides, and the front end needs no Tailwind of its own:

- **Its config** can stay in its folder. `gotw` looks there if the current folder has none. With Tailwind 4, the config is in the front end's CSS.
- **Its CSS** with `@apply` or `theme()` can be the input, `-i web/src/index.css`, or be [imported there](#your-own-css). Only such CSS inside a Vue, Svelte or Astro component still needs Tailwind in the front end's build, which can be [`gotw` too](#in-a-node-build).

With Tailwind 4, all files on both sides that git doesn't ignore get scanned. With Tailwind 3, these do:

- **Go side:** `.templ`, `.go`, `.gohtml`, `.gotmpl`, `.tmpl`, `.tpl` and `.html` files in the project.
- **Front end:** the config's `content` globs, if the config file is in the front end's folder. They start from that folder, as they do when Node runs Tailwind there. Without such globs, every HTML, JavaScript, TypeScript, JSX, Vue, Svelte, Astro and Markdown file in the folder, except scripts in `public` and `static`.
- **Left out:** `node_modules`, and the front end's `dist`, `build`, `out` and `coverage` folders. A glob that starts in one of them still works, such as `./node_modules/flowbite/**/*.js` for a component library.

[`examples/mixed`](examples/mixed) is a small app that works this way: a page rendered by Go with a React form on it.

If the front end's build should make the stylesheet instead, it can get it [from `gotw`](#in-a-node-build) as well. Either way, it needs to know about the Go files:

- **Tailwind 3:** add them to `content` in the front end's `tailwind.config.js`: `'../**/*.{templ,go,gohtml,tmpl}', '!../**/node_modules'`.
- **Tailwind 4:** add the project's folder to the front end's stylesheet. In `web/src/index.css` that is `@source "../..";`.

## In a Node build

A front end that is built with Vite, Next.js, webpack or another tool that runs PostCSS can keep its build and get its Tailwind CSS from `gotw`. A Go back end and a Node front end then share one config and one engine.

`gotw` writes the plugin for it, one small file without dependencies, which goes in the front end's folder.

**With Vite and Tailwind 4,** also in SvelteKit, Astro, Nuxt and others that are built on Vite:

    gotw -vite-plugin -o web/gotw.js

In `web/vite.config.js`, or where else your framework has the plugins for Vite, it takes the place of `@tailwindcss/vite`. If that file is TypeScript, call the plugin `gotw.ts` and import `./gotw`.

```diff
-import tailwindcss from '@tailwindcss/vite'
+import tailwindcss from './gotw.js'

 export default {
   plugins: [tailwindcss()],
 }
```

**With all other tools, and with Tailwind 3,** it is a plugin for PostCSS:

    gotw -postcss-plugin -o web/gotw.cjs

In `web/postcss.config.cjs` it takes the place of `tailwindcss` or `@tailwindcss/postcss`:

    module.exports = {
      plugins: {
        [process.cwd() + '/gotw.cjs']: {},
        autoprefixer: {}, // only for Tailwind 3
      },
    }

Nothing else changes, neither the config nor the CSS files and components. The CSS is the same, byte for byte, as from `tailwindcss` 3.4.19, and from `@tailwindcss/vite` and `@tailwindcss/postcss` 4.3.5, and the dev server still updates the page when you save a file with classes in it.

- **Classes in Go files:** with Tailwind 4, name their folder in the stylesheet, for example `@source "../../views";`, which starts from the stylesheet. With Tailwind 3, add the files to the config's `content`, for example `'../**/*.{templ,go,gohtml,tmpl}', '!../**/node_modules'`, which start in the folder where the Node tool runs. The [component libraries](#component-libraries) that the files import are scanned as well. For files outside its own folder, Next.js also needs `turbopack: { root: path.join(__dirname, '..') }` in `next.config.js`.
- **Another config file:** name it in the CSS with `@config`. With Tailwind 3 you can also do it in the plugin's options, `{ config: '../tailwind.config.js' }`.
- **The options of Tailwind's own plugins** for version 4 are the same here: `optimize`, and with PostCSS also `base` and `transformAssetUrls`. So the CSS is minified in production, unless you set `{ optimize: false }`.
- **The version of Tailwind** in a PostCSS build is that of the [stylesheet](#tailwind-3-or-4). Many stylesheets of components don't tell it. For those it goes by the front end's `package.json`, and then by the Tailwind in `node_modules`. `{ command: ['gotw', '-tailwind', '4'] }` sets it.
- **What you can uninstall:** `tailwindcss`, `@tailwindcss/vite` and `@tailwindcss/postcss`. In two cases Vite looks for `@import "tailwindcss"` in `node_modules` before the plugin runs, so `tailwindcss` has to stay: with the PostCSS plugin in Vite, and when the import is in the `<style>` of an Astro component.
- **The version of `gotw` in your `go.mod`:** run `go get -tool github.com/gav4you/go4wind/cmd/gotw`, then give the plugin the command as an option: `{ command: ['go', 'tool', 'gotw'] }`. If `go.mod` is not in a folder above the front end but beside it: `['go', '-C', '../backend', 'tool', 'gotw']`.
- **A [config or plugin that runs code](#configs-that-run-code):** the same with `gotwjs`, so `go get -tool github.com/gav4you/go4wind/gotwjs/cmd/gotwjs@latest` and `{ command: ['go', 'tool', 'gotwjs'] }`.
- **Other PostCSS plugins** stay as they are. `tailwindcss/nesting` is a part of the package `tailwindcss` 3: keep that installed for it, or use `postcss-nested` and write `@media screen(md)` instead of `@screen md` inside a rule.
- **A file from `gotw` 1.0** builds only with Tailwind 3. Write it again for Tailwind 4.

It is checked with Vite 8, Next.js 16, webpack 5 and postcss-cli 12. [NOTES.md](NOTES.md#in-a-node-build) says how it works and what differs.

## Check class names

`gotw check` finds misspelled and unknown classes in your templates and code, and suggests the right one:

    $ gotw check -i input.css
    gotw: Tailwind 3, because input.css has @tailwind base
    views/home.templ:4:15: unknown class "flx"; did you mean "flex"?
    views/home.templ:4:25: unknown class "p-13"; did you mean "p-12", "p-14" or "p-[3.25rem]"?
    views/home.templ:5:15: unknown variant "hovr" in "hovr:underline"; did you mean "hover:underline"?
    gotw: 3 problems in 2 files

With Tailwind 4 it also finds what worked in Tailwind 3 and does nothing any more:

    views/home.templ:9:22: "bg-opacity-50" is not in Tailwind 4; did you mean "bg-black/50"?
    views/home.templ:9:36: "w-[--width]" does nothing in Tailwind 4; did you mean "w-(--width)"?

The same goes for class names that daisyUI 5 dropped:

    views/form.templ:4:16: "form-control" is not in daisyUI 5, which has "fieldset" in its place
    views/form.templ:5:23: "input-bordered" is not in daisyUI 5, where "input" has a border without it
    views/form.templ:9:19: "card-compact" is not in daisyUI 5; did you mean "card-sm"?

Often the class is right and the stylesheet lacks what it needs, because a component was copied without its colors or plugins. Then it says what is missing:

    views/card.templ:4:15: unknown class "bg-muted": the theme has no color "muted"
    views/card.templ:9:15: unknown class "animate-in": it is in the plugin tailwindcss-animate, which input.css doesn't load

With Tailwind 4 each takes one line in `input.css`: `@theme { --color-muted: #f4f4f5; }` and `@plugin "tailwindcss-animate";`. With Tailwind 3 both go into the config. [These plugins](#plugins) are part of go4wind, so there is nothing to install.

It also says why a class that exists is not in the stylesheet. Tailwind only finds a class that is written in full, in a file that it scans:

    views/status.templ:11:18: "text-green-700" and "text-red-700" are put together at run time, so Tailwind does not see them; write them out in full
    views/status.templ:12:32: "grid-cols-*" is put together at run time, so Tailwind does not see it; write out each class in full
    admin/users.templ:4:16: no pattern in "content" matches this file, so "mt-8" and 3 more of its classes are not in the CSS

[Below](#classes-that-tailwind-does-not-see) is what to do about these.

It checks the files that a [build](#command) scans, without tests and bundled scripts. With Tailwind 4 it also leaves out documents and data, such as Markdown and JSON. To check other files, name them after the options. `-c`, `-content`, `-cwd`, `-frontend`, `-i`, `-plugins` and `-tailwind` work as they do for a build. Without `-i` it uses the stylesheet in the project that has `@import "tailwindcss"`, if there is just one. The exit status is 1 when there are problems and 2 when it could not check, because the stylesheet doesn't build or [no classes are found](#when-no-classes-are-found).

Tailwind 4 takes class names from every text file of the project. When a file that is no page makes a large part of the stylesheet, such as a plugin or instructions for an AI assistant, there is a remark with the line that leaves it out:

    gotw: 304 of the 369 KB of CSS are only for class names in .github/instructions/daisyui.instructions.md. If your app does not use them, add this at the end of input.css: @source not "./.github/instructions/daisyui.instructions.md";

Some projects do that on purpose, so it does not count as a problem. In Go it is in `res.Remarks`.

It can also be one of your tests. Put this in the project's root folder, for example in `classes_test.go`:

```go
func TestClasses(t *testing.T) {
	res, err := gotw.Check(gotw.Options{Input: "input.css"}, gotw.CheckOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range res.Problems {
		t.Error(p)
	}
}
```

It looks at class attributes, at the arguments of class helpers such as `templ.KV`, `clsx` and `cn`, and at other strings that are plainly lists of classes. templ, Go, HTML, JSX, Vue and Svelte files all work.

**Your own classes** are known when a stylesheet or a `<style>` element in the project has a rule for them, or when a script looks them up. So are those of other Tailwind stylesheets and configs in the project, and those of Tailwind, daisyUI or Bootstrap if a page loads them from a CDN. Any other class is reported if it looks like one of Tailwind's, such as `text-smm`, `hover:btn` or `bg-primary`. A name like `card-title` is left alone.

In Tailwind 4 a variant only works with a class of your own that `@utility` defines. If `.btn` is an ordinary rule, `hover:btn` does nothing, so it is reported.

The classes that plugins and the config add are known too. When a config for Tailwind 3 needs [`gotwjs`](#configs-that-run-code), check with `gotwjs check`, or set `ReadConfig` in the test.

| Option | In Go | Meaning |
|---|---|---|
| `-css` | `CSS` | Globs of more stylesheets with classes you use, such as one in `node_modules`. |
| `-ignore` | `Ignore` | Classes not to report. `*` stands for any text: `-ignore "js-*,grid-cols-*"`. |
| `-forbid` | `Forbid` | Classes to report although they exist: `-forbid "text-[*"`. It is for [rules of your own](#rules-of-your-own). |
| `-strict` | `Strict` | Report every class that has no rule, `card-title` too. |
| `-json` | | Print the problems as JSON. |

### Classes that Tailwind does not see

**Put together at run time.** In `"text-" + color(ok) + "-700"` no file has the class `text-green-700`, so it gets no CSS. Write whole classes, for example in the function that chooses one:

```go
func color(ok bool) string {
	if ok {
		return "text-green-700"
	}
	return "text-red-700"
}
```

Or list them for Tailwind: in `safelist` for version 3, and with `@source inline("text-{green,red}-700");` for version 4.

The checker follows the values through variables, function calls, structs and maps in templ, Go and JavaScript code. Where it can't tell them, it writes a `*`.

**In a file that Tailwind doesn't scan.** Add a pattern for it to `content`, or an `@source` for version 4. If the file is left out on purpose, say so with `"!./admin/**"` or `@source not "./admin";`. A common slip is a space in the braces: `*.{templ, go}` matches no Go files, `*.{templ,go}` does. The checker points that out.

**A class that touches a value**, as in `` `p-4${more}` ``. Only Tailwind 4 doesn't see it. Put a space between them.

The checker leaves out what it can't be sure of:

- names that can be your own, such as `"tab-" + n`;
- tests, examples, emails and files that nothing in the app uses;
- all pages that no pattern matches, if the project has several stylesheets that load Tailwind;
- pages that can also be in a file that a build writes and git ignores, such as `home_templ.go` or a bundled script, if a pattern is for such files.

### Rules of your own

**Only the colors of your theme.** Take Tailwind's own colors out of it. Then `bg-red-500` has no CSS any more, and `gotw check` says where it is used:

```css
@import "tailwindcss";

@theme {
  --color-*: initial;
  --color-white: #fff;
  --color-brand: #0a7;
}
```

    views/home.templ:4:15: unknown class "bg-red-500": the theme has no color "red-500"

With Tailwind 3, name your colors in `theme.colors` of the config and not in `theme.extend.colors`. If you use `transparent` and `current`, name them too.

This also works for sizes of text, corners, shadows and fonts. In `@theme` they are `--text-*`, `--radius-*`, `--shadow-*` and `--font-*`, and in a config `fontSize`, `borderRadius`, `boxShadow` and `fontFamily`.

**No free values,** such as `text-[11px]` and `bg-[#0a7]`. `-forbid` names classes to report although they exist, and `-ignore` makes exceptions:

    $ gotw check -i input.css -forbid "*[*" -ignore "grid-cols-[*"
    views/home.templ:4:15: "text-[11px]" is forbidden by "*[*"

`*` stands for any text. A pattern also finds the class with a variant or a `!`, such as `md:text-[11px]`. `-forbid "text-[*"` is only for sizes and colors of text, and `-forbid "dark:*"` for all classes with that variant.

### In an editor

**Class names, their CSS and colours while you type** come from Tailwind's own language server. For Visual Studio Code that is the extension [Tailwind CSS IntelliSense](https://marketplace.visualstudio.com/items?itemName=bradlc.vscode-tailwindcss). It works for Tailwind 3 and 4 and without npm packages in your project. It only needs these lines in `.vscode/settings.json`:

```json
{
	"tailwindCSS.includeLanguages": { "templ": "html", "gotmpl": "html", "go": "javascript" },
	"tailwindCSS.classFunctions": ["(\\w+\\.)?Class"],
	"files.associations": { "*.gohtml": "html" }
}
```

`templ` is for templ files, and `gotmpl` for templates whose names end in `.tmpl` or `.gotmpl`. `go` and `classFunctions` are for Go code with [gomponents](https://www.gomponents.com), such as `Class("px-4 flex")`.

The extension also warns when two classes set the same property. It doesn't look into other Go strings and doesn't report names that don't exist. `gotw check` does both.

Other editors use the same server. It needs Node there: `npm install -g @tailwindcss/language-server`.

- **Neovim:** `nvim-lspconfig` has the line for templ already.
- **Zed:** its [page on Go](https://zed.dev/docs/languages/go) has the settings for templ.
- **Helix** starts only templ's own server for templ files. `tailwindcss-ls` and the line for templ have to be added in `languages.toml`.

The server has Tailwind's own plugins, such as `@tailwindcss/typography`. Any other must be in your project for it, even if [`gotw` has it in Go](#plugins):

- **With Tailwind 4** the classes of a missing plugin are unknown in the editor. For daisyUI, put the file [`daisyui.mjs`](https://daisyui.com/docs/install/standalone/) next to the stylesheet and write `@plugin "./daisyui.mjs";` and `@source not "./daisyui.mjs";`. Then the editor and `gotw` both know them, without Node. The second line keeps `gotw` from taking every class name in the file for one that you use.
- **With Tailwind 3** a missing plugin makes the server leave out your whole config, with your own colours, and it doesn't say so. Install the plugins that the config names, only for the editor.

**The problems that `gotw check` finds** can be listed in the editor too. For Visual Studio Code, put this in `.vscode/tasks.json`. The task "Check class names" then shows them in the Problems panel.

```json
{
	"version": "2.0.0",
	"tasks": [
		{
			"label": "Check class names",
			"type": "process",
			"command": "gotw",
			"args": ["check", "-i", "input.css"],
			"problemMatcher": { "base": "$go", "owner": "gotw", "source": "gotw" }
		}
	]
}
```

In Vim and Neovim, `:make` lists them with this setting, and `:cnext` goes to the next one.

    :set makeprg=gotw\ check\ -i\ input.css

## For AI assistants

An AI assistant reads a file such as `AGENTS.md` or `CLAUDE.md` before it changes a project. This text tells it how the stylesheet is made, and how to find its own mistakes:

```md
## Stylesheet

`go tool gotw` makes `static/app.css` from `input.css` and the class names in the pages. After a change of any of these, run:

    go tool gotw -i input.css -o static/app.css -optimize
    go tool gotw check -i input.css

The second command names classes that have no CSS, such as misspelled ones. `gotw` is in `go.mod`, so there is nothing to install, and it needs no Node.

- Write class names in full. `"text-" + color` gives no CSS.
- Never edit `static/app.css`, and commit it together with the pages. If it has a conflict in git, solve those in the pages, then run the first command again.
- `go tool gotw -i input.css -o static/app.css -optimize -diff` writes nothing, and says whether the file is out of date.
```

It is for a project that has `gotw` [in `go.mod`](#install). The names of the files are those that [`gotw init`](#start-a-project) uses, so change them if yours are others. With Tailwind 3, leave out `-optimize`. If the stylesheet is [not in git](#publish-the-stylesheet-or-not), leave out the last two lines.

Tailwind 4 looks for class names in these files too. This text adds nothing to your stylesheet, but others can, such as the one that daisyUI has for assistants. `gotw check` [says so](#check-class-names).

## Projects you don't trust

`gotw` runs nothing from the project that it builds, and writes only the stylesheet. It works out the values in a config and its plugins itself. For that it knows the [part of JavaScript](#what-it-reads-in-a-javascript-or-typescript-config) that computes with numbers, texts and lists, which can't change a file or start a program, and it stops with an error at any other code. Go makes the same promise for [fetching and building code](https://go.dev/blog/supply-chain).

With Node, Tailwind runs the config and every package that it loads, and these can do all that you can do. It happens: in April 2026 harmful code was found in [1,951 public repositories](https://github.com/OpenSourceMalware/PolinRider), mostly hidden behind the end of a build config such as `tailwind.config.js`. From July to October, 26 plugins were published on npm for [fake job interviews](https://osv.dev/vulnerability/MAL-2026-18082): the config of the project that people got to work on loaded one of them, and harmful code with it.

[Tests](cmd/gotw/untrusted_test.go) with harmful projects keep the promise. If you find a way around it, please [report it in private](SECURITY.md). This is all that `gotw` does:

- **It writes one file,** the stylesheet, and the source map if you name a file for it. If the project has a link in one of these places, it has to lead to a file with the same extension, so that nobody gets `gotw` to overwrite your `.bashrc`.
- **It may start one program,** `go list`, to find [component libraries](#component-libraries) in a workspace, in `vendor` or in a module that you don't have yet. That runs nothing from the project either. It downloads what `go.mod` asks for, and in a workspace it notes the checksums in `go.work.sum`. With `-no-libraries`, `gotw` starts nothing and doesn't use the network.

It can't protect you from everything:

- **What is in the stylesheet.** A stylesheet can import any text file that you can read, also outside of the project, and its text can end up in the result. On Linux that includes your environment, if a stylesheet for Tailwind 4 imports `/proc/self/environ`. A config or a plugin can do the same with JSON, SVG and stylesheets, and with the names of files. So look at the result before you publish it.
- **Time and memory.** A project can use up all that there is, as it can with Tailwind. Where that matters, run `gotw` with limits, such as in a container. For stylesheets that people send to your app, there is [a function with limits](#for-texts-of-people-you-dont-know).
- **Programs that do run code.** [`gotwjs`](#configs-that-run-code) runs the config. Its engine can't write files, start programs or use the network, but the code can read all your files and the whole environment. A [Node build](#in-a-node-build) that gets its stylesheet from `gotw` still runs the project's code itself.

## Known limits

These stop with an error:

- More than 1,000 levels of brackets inside each other, and with Tailwind 4 more than 100 MB of CSS.
- A range such as `{1..3}` in a content glob. Write `{1,2,3}`.
- Configs that run code, and JavaScript plugins that do, other than those [listed above](#plugins). The add-on [`gotwjs`](#configs-that-run-code) builds with them, or [rewrites them](#moving-a-project-from-node) for `gotw`.
- `safelist` patterns with `\p{...}`, `\u{...}`, the `v` flag, modifiers such as `(?i:...)` or something rarer that NOTES.md lists under "Config settings".
- In a browserslist config: shares of use in one country (`> 1% in US`) or in your own statistics, `supports …`, `extends …` and versions of Electron.
- With a config from `reference/export-config.cjs`: an arbitrary opacity such as `bg-brand/[0.33]` on a colour function that calculates with the opacity. The export only has its results for the opacities of the theme.

`next` is checked byte for byte against npm lightningcss 1.33.0 on Postiz's sheet, Tailwind's full utility set and all its variants, Bootstrap, Pico, Open Props, Bulma, 734 cases of modern colours, lightningcss's own 2,614 test inputs, and hundreds of thousands of random rules. There are no known differences. The last digit of 1 in 1,000 calculated colours depends on the system with npm's, which takes sines and powers from the C library: here it is always that of a Linux with glibc 2.41 or newer. If something fails in the minifier, you get an error, not CSS.

`next` leaves out CSS that is not valid, such as a rule with a mistake in its selector, and so do `-minify` and `-optimize` with Tailwind 4. The original tools do that too, but print a warning.

With Tailwind 3, `-minify` is checked byte for byte against Tailwind's command and cssnano 6.1.2, the minifier in it: on Tailwind's full utility set, Bootstrap, Pico, Open Props, Bulma, lightningcss's test inputs, 330 commands of public projects, and more than a million random stylesheets and images. It differs [on purpose](NOTES.md#the-minifier-for-tailwind-3) where cssnano stops with an error or makes a mistake, which only CSS that is wrong or very rare leads to. An SVG image that has a `<style>` in it, such as Pico's for something that loads, stays as it is.

## Versions

go4wind has version numbers of its own, which follow [semantic versioning](https://semver.org). The [changelog](CHANGELOG.md) says which release of Tailwind each one matches.

These stay the same in every release of version 1, apart from additions:

- the commands `gotw` and `gotwjs` with their options, and the plugins that `gotw` writes for a [Node build](#in-a-node-build): a file from an older release works with a newer `gotw`;
- the packages `gotw`, `gotwhttp`, `gotwhttp/gotwdev`, `gotwmerge` and `gotwjs`;
- what a config or a plugin in Go is written with in the packages `tailwind` and `tailwind4`. Their documentation says what that is: [tailwind](tailwind/doc.go), [tailwind4](tailwind4/compiler.go).

[This list](tools/api/v1.txt) has every name and option that is released, and a test fails when one of them is gone or has changed.

These can change in any release:

- the CSS, because it follows Tailwind;
- the rest of these two packages, and `tailwind4/scanner`, which `gotw` is built on;
- what the commands print to standard error;
- the oldest version of Go that works.

The add-on `gotwjs` always needs the same version of go4wind. Update both at once, with the `go get` line [above](#configs-that-run-code).

## Licence

Copyright 2026 gav4you. go4wind is under the [Apache License 2.0](LICENSE), except the minifier in `internal/lightningcss/`. That is ported from code under the [Mozilla Public License 2.0](internal/lightningcss/LICENSE) and stays under it.

What of it comes into your app depends on what you use:

- the command `gotw`, to build a stylesheet: nothing;
- the packages `gotwhttp` and `gotwmerge`: only code under the Apache License;
- the packages that build one, such as `gotw` and `gotwdev`: the minifier too, and code ported from some 60 other projects, most of them under the MIT License. If you pass on a program with one of these packages in it, pass on [NOTICE](NOTICE) as well. It has the licences of all of them, and tools such as [go-licenses](https://github.com/google/go-licenses) find it.

[CREDITS.md](CREDITS.md) lists the projects this code is ported from, with their licences. [THIRD-PARTY.md](THIRD-PARTY.md) covers the test data, which is not part of the Go package.
