# Command

[All pages](../README.md#documentation)

    go4wind -i input.css -o static/app.css -minify

It builds once and exits, unless you add `-watch`. If `go4wind` is [in your `go.mod`](../README.md#install), write `go tool go4wind`. Tailwind's own command has most of these options too, with the same meaning, so `go4wind` can [take its place](moving.md#in-place-of-tailwinds-command).

| Option | Meaning |
|---|---|
| `-i`, `-input` | The input CSS, or `-` for standard input. Default: the three `@tailwind` directives, or `@import "tailwindcss"` for Tailwind 4. |
| `-o`, `-output` | The output file. Its folder is made if there is none. Default: standard output. |
| `-w`, `-watch` | Keep running, and update the output file at each save, see [Watch mode](#watch-mode). Needs `-o`. |
| `-diff` | Write nothing, but say how the output file differs from what the command would write, see [Publish the stylesheet or not?](go.md#publish-the-stylesheet-or-not) Needs `-o`. |
| `-m`, `-minify` | Make the output small, for production. |
| `-optimize` | Only rewrite new CSS for the browsers that [Tailwind 4](config.md#tailwind-4) supports. |
| `-browsers` | [Older browsers](#older-browsers) in which the stylesheet has to work as well, each with its oldest version, separated by commas: `-browsers "chrome 99, safari 15.4"`. Not with `-pipeline next`. |
| `-map` | With Tailwind 4, add a source map: the developer tools of a browser then show which line of which file a style comes from. `-map=static/app.css.map` puts it in a file of its own. From version 1.2 on also together with `-minify`, `-optimize` or `-browsers`. |
| `-c`, `-config` | The [config](config.md#config-for-tailwind-3) for Tailwind 3. Default: the one in the current folder, or else in a `-frontend` folder. |
| `-content` | Globs of the files to scan with Tailwind 3, separated by commas. Default: the config's `content`, or all files if there is no config. |
| `-cwd` | The folder to work in, if it is not the current one. The paths in the other options start there. |
| `-tailwind` | The version of Tailwind, 3 or 4. Default: the one that the project [is written for](config.md#tailwind-3-or-4). |
| `-frontend` | Folders of Node front ends, separated by commas, to scan together with the Go files and templates, see [Node front ends](front-ends.md#a-go-back-end-with-a-node-front-end). |
| `-no-libraries` | Leave out the [component libraries](go.md#component-libraries) that your files import, and never start the `go` command. |
| `-plugins` | Plugins to turn on besides the config's, separated by commas: those [that are part of go4wind](config.md#plugins). |
| `-no-autoprefixer` | Leave out the vendor prefixes that Tailwind 3's command adds. |
| `-pipeline` | `cli` (default), `postcss` or `next`, see below. |
| `-inline-imports` | Put the styles of `@import`ed files in the output of `postcss` and `next` for Tailwind 3 too, see [Your own CSS](config.md#your-own-css). |
| `-candidates` | A file with one class name per line, used instead of scanning. |
| `-silent` | Print only errors. |
| `-postcss-plugin` | Write the PostCSS plugin for a [Node build](front-ends.md#in-a-node-build), and exit. |
| `-vite-plugin` | Write the plugin for [Vite](front-ends.md#in-a-node-build) with Tailwind 4, and exit. |
| `-webpack-loader` | From version 1.2 on: write the loader for [webpack, Rspack, Rsbuild and Turbopack](front-ends.md#in-a-node-build) with Tailwind 4, and exit. |
| `-bun-plugin` | From version 1.2 on: write the plugin for [Bun's bundler and esbuild](front-ends.md#in-a-node-build) with Tailwind 4, and exit. |
| `-version`, `-help` | Print the versions of `go4wind` and of Tailwind, or all options. |

Two dashes work as well: `--minify`. From version 1.2 on, `--no-minify` switches such an option off, and options also count behind two dashes that stand alone, as pnpm writes them for `pnpm run css -- --watch`.

| Pipeline | Output |
|---|---|
| `cli` | What the `tailwindcss` command writes, autoprefixer included. |
| `postcss` | What Tailwind's PostCSS plugin makes, for a bundler to finish. |
| `next` | `postcss`, then the minify step of a Next 16 production build (Chrome, Edge and Firefox 111, Safari 16.4). |

With Tailwind 4, `postcss` changes the addresses in the stylesheets that yours imports, so that they start from yours: `url(logo.svg)` in `parts/logo.css` becomes `url(./parts/logo.svg)`.

With Tailwind 3, `cli` writes vendor prefixes for the browsers in the project's [browserslist](https://github.com/browserslist/browserslist#readme) config, as `tailwindcss` does: `"browserslist"` in a `package.json`, or a `.browserslistrc`, next to the input CSS or in a folder above it. Without one, it takes browserslist's defaults. `-browsers` adds others. `-minify` is for the same browsers. `next` always minifies for those in the table.

## Watch mode

With `-watch`, `go4wind` keeps running. Each time you save a content file, the config, the input CSS or a file that one of these two imports, it updates the stylesheet:

    go4wind -i input.css -o static/app.css -watch

- A save shows up in the stylesheet after about 0.03 seconds, and after 0.06 with thousands of files, because only what changed is done again. The result is always the same, byte for byte, as that of a new build.
- The system tells `go4wind` about a save. Where it doesn't, as on network drives, in some containers and for files on a Windows drive in WSL, `go4wind` finds the save by itself. That takes about 0.1 seconds, and up to half a second with thousands of files.
- It follows [component libraries](go.md#component-libraries) too: a new import, another version in `go.mod`, and edits in a library that you work on beside the app.
- After an error, such as an unknown class in `@apply`, the last good stylesheet stays and `go4wind` goes on.
- From version 1.2 on, what it says about a build ends with `Done in`, as in `go4wind: page.html: wrote static/app.css. Done in 4ms`, also after an error. So an editor or a script that waits for these words from Tailwind's command works with `go4wind` too.
- The file is written only when the CSS changed. Stop with Ctrl-C.
- From version 1.2 on, the file is never empty while it is written. So a page that loads during a save has its styles.
- Start it as `go4wind` or [`go tool go4wind`](../README.md#install), not with `go run`: a script or a container that ends `go run` leaves `go4wind` running.

From Go, `go4wind.Watch` calls a function after each build:

```go
err := go4wind.Watch(ctx, options, func(e go4wind.Event) {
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

To build when you ask for it instead, such as for each page load in development, keep a `go4wind.NewBuilder(options)` and call its `Build` method.

## When no classes are found

If the stylesheet asks for classes and the files have none, `go4wind` says why:

    $ cd web
    $ go4wind -i input.css -o ../static/app.css
    go4wind: Tailwind 3, because input.css has @tailwind base
    go4wind: warning: the stylesheet has no classes, because the content patterns in tailwind.config.js match no file. They start in the folder where the build runs, so run it in /home/me/app with -c web/tailwind.config.js -i web/input.css. In Go, set Dir to that folder

That is the most common reason. Others are a slip in a pattern, pages in a folder that no pattern is for, and with Tailwind 4 pages that git ignores. The warning names the pattern or one of the pages, and says what to write. [`go4wind check`](check.md) stops with the same reason.

There is no warning if the pages only use classes of your own, or if the stylesheet has `source(none)` because it needs none.

## Older browsers

Tailwind 4 is made for Chrome 111, Safari 16.4 and Firefox 128. Chrome 109, the last one for Windows 7 and 8, doesn't know the colours of its theme: text is black, and buttons have no background. If your pages have to work in such browsers, name the oldest ones:

    go4wind -i input.css -o static/app.css -minify -browsers "chrome 99, safari 15.4"

The stylesheet then also has colours that these know, and the vendor prefixes that they need. New browsers show the same as before. Of 4,000 elements from public Go projects, 13.5% looked wrong in Chrome 109, and 0.8% with this option. The compressed file gets about 5% larger.

The names are `android`, `chrome`, `edge`, `firefox`, `ie`, `ios_saf` (Safari on iPhones and iPads), `opera`, `safari` and `samsung`. Some things can't be mended:

- **Before Chrome 99, Safari 15.4 and Firefox 97** nothing of Tailwind 4 works, because it needs cascade layers. Stay with Tailwind 3 for such browsers, which `go4wind` builds [as well](config.md#tailwind-3-or-4). There the option adds vendor prefixes.
- **Before Chrome 104** `translate-x-1/2`, `scale-95` and `rotate-45` do nothing, and before 108 neither does `min-h-dvh`.
- **Before Chrome 111** `bg-gradient-to-r`, the name from Tailwind 3, gives no background. `bg-linear-to-r` does. And where a colour in a variable is mixed with another, as in many components of daisyUI 5, the result is often too dark.
