# Moving to go4wind

[All pages](../README.md#documentation)

## In place of Tailwind's command

In a Makefile, a script or the config of a tool such as air, write `go4wind` in place of all that is before the first option, such as `npx tailwindcss`, `npx @tailwindcss/cli` or `./bin/tailwindcss`. The options stay as they are, for Tailwind 3 and 4:

```diff
 css:
-	npx tailwindcss -i ./input.css -o ./static/app.css --minify
+	go4wind -i ./input.css -o ./static/app.css --minify
```

If PostCSS builds your stylesheet, as in `postcss input.css -o static/app.css`, the command is `go4wind -i input.css -o static/app.css`, with `--minify` if cssnano is in the PostCSS config. `go4wind` also does what `postcss-import` and `autoprefixer` do there. With other plugins, keep PostCSS and let it [get its CSS from `go4wind`](front-ends.md#in-a-node-build).

`go4wind` [was tried](../NOTES.md#the-options-of-the-command) with the commands of 798 public Go projects, next to Tailwind's own. It does the same, apart from this:

- **The version of Tailwind** is 3.4.19 or 4.3.5. If yours was older, the first diff in git can be large, and `go4wind` says why. [This is what changes](#if-your-tailwind-was-older).
- **`--map`** names Tailwind's own stylesheets `tailwindcss/theme.css` and the like, because they are part of `go4wind`. Otherwise the source map is the same. With `--minify` or `--optimize`, there is one from version 1.2 on.
- **`--postcss`** is an error, because the plugins in a PostCSS config are written in JavaScript. `go4wind` inlines imports and adds vendor prefixes without it. With the [package from npm](node.md#the-command-of-tailwind-3) it works.
- **`--watch`** goes on until you stop it. Tailwind's command also ends when its standard input does, which `--watch=always` turns off. So without a terminal, as in most Docker containers, it ends at once, with no stylesheet and no error.
- **Options that do nothing,** such as `--clean`, or `--content` with Tailwind 4, get a warning. Tailwind says nothing. An option that looks like a typing mistake, such as `--minfy`, is an error.
- **Without a config,** `go4wind` scans all files for Tailwind 3 too. Tailwind's command then finds no class, and gives a warning.
- **What Go puts into a project** isn't scanned: compiled programs, go4wind's own source in `vendor`, and Go's caches, which a CI job can have there. They are full of class names that no page uses.
- **What SQLite keeps beside a database**, such as `app.db-wal`, isn't scanned either, from version 1.2 on. Tailwind ignores only `app.db`, so the words of your data are class names for it.
- **`tailwindcss init`** writes a config that has to be filled in. The one from [`go4wind init`](../README.md#start-a-project) is complete. In a project that has nothing for Tailwind 3 yet, add `-tailwind 3`. A PostCSS config, which `-p` asks for, isn't needed. In a Node project with the package from npm, `npx tailwindcss init` [works as you know it](node.md#the-command-of-tailwind-3).
- **Tailwind's program without Node,** for version 4, writes the base styles with other quotes and line breaks than the npm package. `go4wind` writes them as the npm package does. With `--minify` all three are the same.

## Compare the two on your project

    $ npx tailwindcss@3.4.19 -i input.css -o theirs.css --minify
    $ go4wind -i input.css -o theirs.css -minify -diff
    go4wind: theirs.css is up to date

Tailwind's command writes the stylesheet into another file, and `go4wind` compares it with its own. If they differ, it names the classes that only one of them has, or the first place that is different. When that is none of the [known limits](limits.md#known-limits), please [report it](https://github.com/gav4you/go4wind/issues/new?template=wrong-stylesheet.yml).

- **Tailwind has to be at 3.4.19 or 4.3.5,** like `go4wind`. For version 4, `npx` only works if the project has it: run `npm install --no-save tailwindcss@4.3.5 @tailwindcss/cli@4.3.5` first, and then `npx tailwindcss`. Or take [Tailwind's program](https://github.com/tailwindlabs/tailwindcss/releases/tag/v4.3.5), which needs no Node.
- **If the project has Tailwind 3.4.19 installed, and `autoprefixer` or `cssnano` too,** Tailwind's command takes these in place of its own. Newer ones leave out prefixes such as `-webkit-backdrop-filter`, or put more rules together. `npm uninstall --no-save autoprefixer cssnano` takes them out until the next `npm install`.
- **If Tailwind's file lacks a rule, run its command again.** The minifier of version 4 [loses one now and then](../NOTES.md#tailwind-4s-own-minify-step), with some stylesheets in about one of 100 runs.
- **If your pages use components from Go modules,** add `-no-libraries` to the second line. Tailwind [doesn't find their classes](go.md#component-libraries).

The tests do this [every night](../research/bench) with 958 stylesheets of public Go projects. 944 are the same, byte for byte, and 2 have a config that needs [`go4windjs`](config.md#configs-that-run-code). From version 1.2 on, 950 are the same, and none needs it. The others differ [for known reasons](../research/bench/known.txt), such as a compiled program in the project, in which Tailwind looks for class names.

## If your Tailwind was older

`go4wind` is at Tailwind 3.4.19 and 4.3.5, so your first build is also an update to that version. From 3.4 and 4.0 on, pages look the same after it, apart from classes that the older version didn't know. This was tried in a browser with 24,000 elements from public Go projects. Two things can change:

**The default font** is another one since Tailwind 4.3.3. It looks the same on macOS, and on Windows in most languages, but not on Linux. If your pages set no font of their own, these lines in the input CSS keep the old one:

```css
@theme {
  --font-sans: ui-sans-serif, system-ui, sans-serif, "Apple Color Emoji", "Segoe UI Emoji", "Segoe UI Symbol", "Noto Color Emoji";
}
```

**daisyUI** is at 4.12.24 and 5.8.3. Its components look the same as with 4.10 and later. With version 5 some move by a few pixels, such as breadcrumbs and tabs. If your pages are written for version 4, [`go4wind check`](check.md) finds the class names that version 5 dropped. From version 1.2 on, a project that has another version of daisyUI [gets that one](config.md#another-version-of-a-plugin), so nothing moves. In version 1.1 only the add-on `go4windjs` does this.

**The stylesheet itself** changes more than the pages do, because each version writes some of it in another way. If yours is in git, the first diff can have hundreds of lines. `go4wind` says so when it replaces such a file. From the same version nothing changes: of the 17 stylesheets in public Go projects that Tailwind 3.4.19 and 4.3.5 had written, 16 come out of `go4wind` the same, byte for byte. The other one was out of date, and Tailwind's own command changes it in the same way.

## Rewrite a config that runs code

A project that was built with Node keeps its config: `go4wind` reads it as it is, or `go4windjs` does if it runs code. To have neither an engine nor packages from npm in the build, let `go4windjs migrate` rewrite such a config for Tailwind 3 once, so that `go4wind` can read it:

    go run github.com/gav4you/go4wind/go4windjs/cmd/go4windjs@latest migrate -i input.css -o tailwind.config.js

It keeps the file with its names, comments and order. Only what `go4wind` can't read is replaced, by what that gave: a color that a package works out by the color, a plugin from npm by the styles and variants that it adds.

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
- **Node can use the new config too,** for example while a front end is still built there. From version 1.2 on, that also holds for a config that is an ES module, and a new config in TypeScript passes TypeScript's checks, which `next build` runs for it, for example.
- **What was replaced stays as it is.** It no longer follows the environment, the date or files that the old code read. When one of those changes, migrate the old config again.
- **Some plugins stay.** From version 1.2 on, a plugin stays in the config if what it does can't be written down in full, or only in more than 5,000 lines, and `go4wind` can read its code. So does an older version of a plugin that `go4wind` has itself, such as typography 0.5.10, if it gives other CSS. A note names the packages that the new config needs for this. Keep their folders in your repository, as with [any plugin from npm](config.md#plugins-from-npm), and the build still needs neither Node nor npm.
- **What needs an engine is left out,** with a note that says where, such as what a plugin does for some classes. Functions for `content.extract` and `content.transform` stay from version 1.2 on, because `go4wind` can run them then.
- **Checked:** the configs of [143 public npm packages](config.md#configs-that-run-code) give the same CSS after it. From version 1.2 on, so do 720 of 723 plugins and presets from npm, all for Tailwind 3 that we found and that build with it. [The notes](../NOTES.md#moving-a-config-away-from-the-engine) name the others.

## What else Node did

Of 717 public Go projects with a `package.json`, 273 have Node for nothing but the stylesheet. About 200 more could do without it like this:

| Node did this | Without Node |
|---|---|
| The stylesheet | `go4wind` |
| Plugins for Tailwind | The most common ones are [part of `go4wind`](config.md#plugins). Download [any other](config.md#plugins-from-npm) once |
| Scripts for the page, such as htmx and Alpine | Download each file once, into the folder that the app serves |
| Bundling your own scripts, or TypeScript | [esbuild](https://github.com/evanw/esbuild), which is written in Go, as a tool in `go.mod`, or [in a Go program](front-ends.md#with-esbuild) that also builds the stylesheets |
| Sorting class names, with Prettier | From version 1.2 on [`go4wind sort`](sort.md), in templ and Go files too |
| Suggestions in an editor, with Tailwind's language server | From version 1.2 on [`go4wind lsp`](editors.md), except in Visual Studio Code, where [Tailwind's extension](editors.md#tailwinds-own-language-server) needs no Node |
| Running and reloading | [`go4winddev`](go.md#serve-it-from-a-go-web-app) in the app, or [`go4wind -watch`](command.md#watch-mode) beside [`templ generate --watch`](https://templ.guide/developer-tools/live-reload-with-other-tools) or [air](https://github.com/air-verse/air) |

This gets esbuild and runs it:

    go get -tool github.com/evanw/esbuild/cmd/esbuild@latest
    go tool esbuild js/app.ts --bundle --minify --outfile=static/app.js

Then `package.json`, the lock file and what npm has put into `node_modules` can go, and so can the stage for Node [in a Dockerfile](go.md#in-a-dockerfile-or-a-github-workflow).

- **You still need Node** for a front end in React, Vue or Svelte, which [can share the stylesheet](front-ends.md#a-go-back-end-with-a-node-front-end) with your Go pages, and for checks and tests that run in it, such as Prettier and Playwright.
- **If your stylesheet imports a package from npm,** put a copy of the package's stylesheet next to it, and import that by its path: `@import "./swiper.css";`. The packages `tw-animate-css` and `shadcn` are [part of go4wind](config.md#tailwind-4) from version 1.2 on.
- **Keep the scripts out of the stylesheet.** Tailwind 4 takes words in them for class names, and with htmx and Alpine that adds 3 KB. `@source not "./static";` leaves the folder out.
- **If your scripts import a package from npm,** esbuild looks for it in `node_modules`. Without that, download the package's module too, and import it by its path: `import Alpine from './alpine.js'`.

## In place of the browser script

Many projects start with Tailwind's script, which makes the styles in the browser. Tailwind says that it is [not for production](https://tailwindcss.com/docs/installation/play-cdn): each page has to load it, 75 KB for version 4 and 123 KB for version 3, and shows later. `go4wind` makes a stylesheet with the same styles from the files of the project:

    $ go4wind init
    go4wind: Tailwind 3, because templates/base.html loads it in the browser
    go4wind: created tailwind.config.js with the settings of templates/base.html:7

It finds the pages with the script and the settings that they have for it, writes the files for a build, and prints the command for the stylesheet. Then put a link in place of the script and its settings:

```diff
-<script src="https://cdn.tailwindcss.com"></script>
+<link rel="stylesheet" href="/static/app.css">
```

The stylesheet has to be built again when the pages change. [`go generate`](go.md#go-package) does that together with your other files, [watch mode](command.md#watch-mode) at each save, and a Go app can [do it by itself](go.md#serve-it-from-a-go-web-app).

This is where the settings go:

| In the page | In the project |
|---|---|
| `tailwind.config = { … }` | A [`tailwind.config.js`](config.md#config-for-tailwind-3) with `module.exports = { content: ['./**/*.{html,templ,go}'], … }`. The `content` is new: it says where your classes are. |
| `?plugins=forms,typography` in the address | `plugins: [require('@tailwindcss/forms'), require('@tailwindcss/typography')]` in that file. Nothing has to be installed. |
| `<style type="text/tailwindcss">` | An input CSS for `-i`, with its text after `@import "tailwindcss";`, or for version 3 after `@tailwind base; @tailwind components; @tailwind utilities;` |

All pages share the stylesheet, and so they share the settings. `go4wind init` warns about a page with other settings than most, and about settings that your app puts together while it runs, such as a colour from a database.

The script sees all classes that the page has in the end. A build only sees the text of your files, so write out class names that the app puts together, such as `"w-" + size`.

## When Tailwind's own command is the better choice

- **You want each release of Tailwind on the day it comes out.** `go4wind` is a port of it, so new versions come here later.
- **You want what many people have used for years.** `go4wind` is new.
- **Your stylesheet belongs to a front end with Vite or Next.js, and no Go file has classes.** Node is there anyway, and Tailwind has a plugin for it. From version 1.2 on, `go4wind` is [on npm too](node.md), with fewer packages and the same CSS.
- **Your config or a plugin has to start a program or use the network.** It can't with `go4wind`, nor with the add-on [for configs that run code](config.md#configs-that-run-code). In a project with Node, it can with [the package from npm](node.md).
