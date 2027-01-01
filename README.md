# go4wind

Tailwind 3 and 4, written in Go, for Go developers.

`go4wind` reads your templates and your Tailwind config, and writes the stylesheet that Tailwind's own command writes, byte for byte. You don't need Node. It is pure standard Go: no cgo, no JavaScript engine, no wasm. ([An add-on](docs/config.md#configs-that-run-code) has an engine for configs that need one.)

    go install github.com/gav4you/go4wind/cmd/go4wind@latest
    go4wind init
    go4wind -i input.css -o static/app.css -watch

If your project has Tailwind already, start with [Moving to go4wind](docs/moving.md). [The other pages](#documentation) have every option, the config, and what Go apps need.

- **Quick to start.** [`go4wind init`](#start-a-project) writes the files that a project needs for its first build. If your pages load Tailwind with its [script for the browser](docs/moving.md#in-place-of-the-browser-script), it takes over the settings that they have for that.
- **Both versions of Tailwind.** One command builds for Tailwind 3 and 4, and [works out](docs/config.md#tailwind-3-or-4) which one a project uses.
- **Your config as it is.** It reads [`tailwind.config.js` and `.ts`](docs/config.md#config-for-tailwind-3), the `@theme` in a stylesheet, and has [common plugins](docs/config.md#plugins) built in.
- **Made for Go apps.** It finds the classes in templ, html/template and Go files, and in the [component libraries](docs/go.md#component-libraries) that you import. Build the stylesheet with [`go generate`](docs/go.md#go-package), or let [your web server](docs/go.md#serve-it-from-a-go-web-app) build and serve it, so that open pages follow your edits. An app can also [build it by itself](docs/go.md#build-it-inside-your-app), from the templates in its binary or from pages in a database. Components can [merge classes](docs/go.md#merge-conflicting-classes), so that a page's `p-4` replaces their `p-2`. It builds for [Hugo sites](docs/front-ends.md#in-a-hugo-site) too.
- **Corrects Tailwind, if you want.** From version 1.2 on, [one line in the stylesheet](docs/fixes.md) corrects 43 mistakes that people have reported to Tailwind, such as a `<dialog>` that opens in the corner of the page. Without the line the CSS stays Tailwind's.
- **Finds mistakes.** [`go4wind check`](docs/check.md) reports misspelled classes, those that Tailwind doesn't see and those that have no effect, also as one of your tests. `go4wind -diff` says when a stylesheet that you keep in the repository [is out of date](docs/go.md#publish-the-stylesheet-or-not).
- **Helps in your editor.** From version 1.2 on, [`go4wind lsp`](docs/editors.md) suggests class names while you type, with their CSS and colors, and shows these mistakes. It is for Neovim, Vim, Emacs, Helix, Zed, GoLand and others, and knows templ and Go files too.
- **Answers questions.** From version 1.2 on, [`go4wind explain`](docs/explain.md) says what a class does in your project, `go4wind find` which class has some CSS, and `go4wind theme` what your theme has. Claude Code, Cursor, Copilot and others can ask [`go4wind mcp`](docs/assistants.md) the same, and also what is wrong in the pages that they wrote.
- **Runs nothing from your project.** `go4wind` only works out the values in a config. Harmful code in a [project you don't trust](docs/limits.md#projects-you-dont-trust), or in a new release of a plugin, does nothing.
- **Works with Node too.** A front end in React, Vue or Svelte can [share the stylesheet](docs/front-ends.md#a-go-back-end-with-a-node-front-end) with your Go pages, or keep its own build and get its CSS [from `go4wind`](docs/front-ends.md#in-a-node-build). A project [without Go](docs/node.md) installs it from npm, in place of Tailwind's packages. If Node only has small jobs in your project, Go tools [can do them](docs/moving.md#what-else-node-did).

The tests compare its CSS with what Tailwind 3.4.19 and 4.3.5 write, for hundreds of thousands of classes, for Tailwind's own tests and for whole projects. Every day [a workflow](tools/releases/README.md) does the same with the newest Tailwind. The [known limits](docs/limits.md#known-limits) list what is different or missing. In [some cases](docs/moving.md#when-tailwinds-own-command-is-the-better-choice) Tailwind's own command is the better choice.

You can check it on your own project. Let Tailwind build the stylesheet, and `go4wind` compare it with its own:

    $ tailwindcss -i input.css -o theirs.css --minify
    $ go4wind -i input.css -o theirs.css -minify -diff
    go4wind: theirs.css is up to date

[This is how](docs/moving.md#compare-the-two-on-your-project) to get the right version of Tailwind for that.

go4wind is a project of its own. It is not made or endorsed by Tailwind Labs. If it is ever given up, Tailwind's own command writes the same stylesheet from the same files.

## Install

You need Go 1.24 or later. In a project with a `go.mod`:

    go get -tool github.com/gav4you/go4wind/cmd/go4wind@latest
    go tool go4wind -version

The version is in `go.mod` then, so everybody who works on the project gets the same one, and so does a server that builds it. Dependabot and Renovate update it as they do your other modules. Nobody has to install anything, and no other modules come along. The first run takes longer, because Go compiles the command. Write `go tool go4wind` where the documentation has `go4wind`.

If your `go.mod` asks for an older Go, `go get` raises it to 1.24. Then your Dockerfile and your workflows need Go 1.24 or later too: an older one stops with `unknown directive: tool`.

To leave `go.mod` as it is, for example in a library, write this in place of `go4wind`:

    go run github.com/gav4you/go4wind/cmd/go4wind@v1.1.0

To try it out, or for a project without a `go.mod`:

    go install github.com/gav4you/go4wind/cmd/go4wind@latest

Without Go: from version 1.0 on, each [release](https://github.com/gav4you/go4wind/releases) has the commands ready to run on Windows, Mac, Linux, FreeBSD, NetBSD and OpenBSD.

## Start a project

    $ go4wind init
    go4wind: Tailwind 4, because nothing in the project is for Tailwind 3
    go4wind: created input.css

    This builds the stylesheet:

        go4wind -i input.css -o static/app.css

    This loads it in a page, if the app serves the folder static:

        <link rel="stylesheet" href="/static/app.css">

It writes an input CSS for Tailwind 4, or a [`tailwind.config.js`](docs/config.md#config-for-tailwind-3) for Tailwind 3, and never changes a file that is there. If a project has them already, it says what they lack, such as the `content` of a config that is still empty. If they are in a folder such as `web`, it writes nothing, and prints the command for that folder:

    go4wind -cwd web -i src/input.css -o ../static/app.css

If Vite, Next.js, webpack or a tool like them builds the stylesheet there, it says from version 1.2 on what to change, so that this build gets its CSS [from `go4wind`](docs/front-ends.md#in-a-node-build).

`-tailwind 3` sets up a project for Tailwind 3, `-i` and `-c` name other files than the usual ones, and `-cwd` another folder.

The finished `static/app.css` can be in your repository or not: [this is how to decide](docs/go.md#publish-the-stylesheet-or-not). If AI assistants work on your project, [this text](docs/assistants.md#a-text-for-agentsmd) tells them how its stylesheet is made.

## Documentation

From version 1.2 on, [`go4wind docs`](docs/assistants.md#the-documentation-in-one-text) prints these pages too, as they are for your version.

| Page | What is in it |
|---|---|
| [Moving to go4wind](docs/moving.md) | [in place of Tailwind's command](docs/moving.md#in-place-of-tailwinds-command), [compare the two](docs/moving.md#compare-the-two-on-your-project), [if your Tailwind was older](docs/moving.md#if-your-tailwind-was-older), [rewrite a config that runs code](docs/moving.md#rewrite-a-config-that-runs-code), [what else Node did](docs/moving.md#what-else-node-did), [in place of the browser script](docs/moving.md#in-place-of-the-browser-script), [when Tailwind's own command is the better choice](docs/moving.md#when-tailwinds-own-command-is-the-better-choice) |
| [Command](docs/command.md) | [every option](docs/command.md), [watch mode](docs/command.md#watch-mode), [when no classes are found](docs/command.md#when-no-classes-are-found), [older browsers](docs/command.md#older-browsers) |
| [Config and plugins](docs/config.md) | [Tailwind 3 or 4](docs/config.md#tailwind-3-or-4), <a name="tailwind-4"></a>[Tailwind 4](docs/config.md#tailwind-4), [the config for Tailwind 3](docs/config.md#config-for-tailwind-3), [what `go4wind` reads in JavaScript](docs/config.md#what-it-reads-in-a-javascript-or-typescript-config), <a name="configs-that-run-code"></a>[configs that run code](docs/config.md#configs-that-run-code), [plugins](docs/config.md#plugins), [your own CSS](docs/config.md#your-own-css), [common surprises](docs/config.md#common-surprises-with-tailwind-4), [next to Bootstrap or an old stylesheet](docs/config.md#next-to-another-stylesheet), from version 1.2 on [base styles for a part of the page](docs/config.md#base-styles-for-a-part-of-the-page), [web components](docs/config.md#in-a-web-component) |
| [Themes and colors](docs/themes.md) | from version 1.2 on [one color for light and dark](docs/themes.md#light-dark-and-other-themes), [leave out classes that nobody should use](docs/themes.md#leave-out-classes), [shades of a color that can be read on each other](docs/themes.md#shades-of-a-color), [a button for light and dark](docs/themes.md#a-switch-for-the-theme), [the theme in a mail, an image or a chart](docs/themes.md#the-theme-in-a-program) |
| [Long texts](docs/typography.md) | from version 1.2 on [a look for articles and Markdown](docs/typography.md), [its classes and variants](docs/typography.md#classes-and-variants), [change the look](docs/typography.md#change-the-look), [in place of the typography plugin](docs/typography.md#if-you-have-the-plugin-now) |
| [More classes](docs/extra-classes.md) | [what projects write by hand](docs/extra-classes.md#do-you-need-them), [all classes that go4wind has beyond Tailwind's](docs/extra-classes.md#all-of-them), [which browsers know them](docs/extra-classes.md#what-works-in-which-browser) |
| [Tailwind's mistakes](docs/fixes.md) | from version 1.2 on [one line that corrects them](docs/fixes.md), [what looks different then](docs/fixes.md#should-you-turn-it-on), [all corrections](docs/fixes.md#all-corrections) |
| [In a Go app](docs/go.md) | [the Go package](docs/go.md#go-package), [serve the stylesheet](docs/go.md#serve-it-from-a-go-web-app), [component libraries](docs/go.md#component-libraries), [publish the stylesheet or not](docs/go.md#publish-the-stylesheet-or-not), [Docker and GitHub workflows](docs/go.md#in-a-dockerfile-or-a-github-workflow), [build it inside your app](docs/go.md#build-it-inside-your-app), [merge conflicting classes](docs/go.md#merge-conflicting-classes), [sizes and colors of a component](docs/go.md#sizes-and-colors-of-a-component) |
| [Node front ends and Hugo](docs/front-ends.md) | [one stylesheet for both sides](docs/front-ends.md#a-go-back-end-with-a-node-front-end), <a name="in-a-node-build"></a>[Vite, Next.js and other Node builds](docs/front-ends.md#in-a-node-build), [in a Dockerfile](docs/front-ends.md#in-a-dockerfile), [on Vercel, Netlify or Cloudflare](docs/front-ends.md#on-vercel-netlify-or-cloudflare), [esbuild](docs/front-ends.md#with-esbuild), [Hugo](docs/front-ends.md#in-a-hugo-site) |
| [Node projects](docs/node.md) | [in place of Tailwind's packages](docs/node.md#in-place-of-tailwinds-packages), [under its own name](docs/node.md#under-its-own-name), [configs and plugins](docs/node.md#configs-and-plugins), [in a page](docs/node.md#in-a-page), [for your own programs](docs/node.md#for-your-own-programs), [systems](docs/node.md#systems) |
| [In an editor](docs/editors.md) | from version 1.2 on [`go4wind lsp`](docs/editors.md), [how to set it up](docs/editors.md#set-it-up), [which stylesheet a file goes with](docs/editors.md#which-stylesheet-a-file-goes-with), [long lists out of the way](docs/editors.md#hide-long-lists), [colors for the parts of a name](docs/editors.md#colors-for-the-parts-of-a-name), [settings](docs/editors.md#settings), [Tailwind's own language server](docs/editors.md#tailwinds-own-language-server) |
| [AI assistants](docs/assistants.md) | from version 1.2 on [a skill](docs/assistants.md#a-skill) and [`go4wind mcp`](docs/assistants.md#a-server-that-it-can-ask), [how to set it up](docs/assistants.md#set-it-up), [what it answers](docs/assistants.md#what-it-answers), [a text for `AGENTS.md`](docs/assistants.md#a-text-for-agentsmd), [the documentation in one text](docs/assistants.md#the-documentation-in-one-text) |
| [Look up class names](docs/explain.md) | from version 1.2 on [what a class does](docs/explain.md#what-a-class-does), [which class does something](docs/explain.md#which-class-does-something), [what the theme has](docs/explain.md#what-the-theme-has) |
| [Check class names](docs/check.md) | [misspelled and unknown classes](docs/check.md), [classes that Tailwind does not see](docs/check.md#classes-that-tailwind-does-not-see), [rules of your own](docs/check.md#rules-of-your-own), [editors](docs/check.md#in-an-editor) |
| [Shorten class names](docs/canonicalize.md) | from version 1.2 on [`go4wind canonicalize`](docs/canonicalize.md), [in your files](docs/canonicalize.md#in-your-files), [in Go](docs/canonicalize.md#in-go), [where it differs from Tailwind](docs/canonicalize.md#where-it-differs-from-tailwind) |
| [Sort class names](docs/sort.md) | from version 1.2 on [`go4wind sort`](docs/sort.md), [when a list stays as it is](docs/sort.md#your-pages-look-the-same-afterwards), [long lists on several lines](docs/sort.md#long-lists-on-several-lines), [in an editor](docs/sort.md#in-an-editor), [in Go](docs/sort.md#in-go), [next to Prettier](docs/sort.md#next-to-prettier) |
| [Safety and limits](docs/limits.md) | [projects you don't trust](docs/limits.md#projects-you-dont-trust), [known limits](docs/limits.md#known-limits) |
| [Working on go4wind](AGENTS.md) | [where things stand](STATUS.md), [how go4wind compares with Tailwind](research/scorecard/README.md), [notes on each part](NOTES.md) |

<!-- Messages of go4wind, also of older versions, have the addresses of the three anchors in this table. So they have to stay. -->

## Versions

go4wind has version numbers of its own, which follow [semantic versioning](https://semver.org). The [changelog](CHANGELOG.md) says which release of Tailwind each one matches.

These stay the same in every release of version 1, apart from additions:

- the commands `go4wind` and `go4windjs` with their options, and the plugins that `go4wind` writes for a [Node build](docs/front-ends.md#in-a-node-build): a file from an older release works with a newer `go4wind`;
- the packages `go4wind`, `go4windhttp`, `go4windhttp/go4winddev`, `go4windmerge` and `go4windjs`, and from version 1.2 on `go4windcolor`;
- what a config or a plugin in Go is written with in the packages `tailwind` and `tailwind4`. Their documentation says what that is: [tailwind](tailwind/doc.go), [tailwind4](tailwind4/compiler.go).

[This list](tools/api/v1.txt) has every name and option that is released, and a test fails when one of them is gone or has changed.

These can change in any release:

- the CSS, because it follows Tailwind, and [`go4wind/fixes.css`](docs/fixes.md) can correct more;
- the rest of these two packages, and `tailwind4/scanner`, which `go4wind` is built on;
- what `go4wind check` finds, because each release knows more mistakes, so [a test with it](docs/check.md) can start to fail;
- what the commands print to standard error;
- the oldest version of Go that works.

The add-on `go4windjs` always needs the same version of go4wind. Update both at once, with [its `go get` line](docs/config.md#configs-that-run-code).

## Licence

Copyright 2026 gav4you. go4wind is under the [Apache License 2.0](LICENSE), except the minifier in `internal/lightningcss/`. That is ported from code under the [Mozilla Public License 2.0](internal/lightningcss/LICENSE) and stays under it.

What of it comes into your app depends on what you use:

- the command `go4wind`, to build a stylesheet: nothing;
- the packages `go4windhttp` and `go4windmerge`: only code under the Apache License;
- from version 1.2 on the package `go4windcolor`: the numbers of Tailwind's colors too, which are under the MIT License. If you pass on a program with it, pass on [NOTICE](NOTICE);
- the packages that build one, such as `go4wind` and `go4winddev`: the minifier too, and code ported from some 60 other projects, most of them under the MIT License. If you pass on a program with one of these packages in it, pass on [NOTICE](NOTICE) as well. It has the licences of all of them, and tools such as [go-licenses](https://github.com/google/go-licenses) find it.

[CREDITS.md](CREDITS.md) lists the projects this code is ported from, with their licences. [THIRD-PARTY.md](THIRD-PARTY.md) covers the test data, which is not part of the Go package.

---

## Sponsors

If this project saves you time, consider [sponsoring my work on GitHub](https://github.com/sponsors/gav4you) to help keep it actively maintained.

<p align="center">
  <a href="https://github.com/sponsors/gav4you">
    <img src="https://raw.githubusercontent.com/gav4you/sponsors/main/sponsors.svg" alt="Sponsors" />
  </a>
</p>
