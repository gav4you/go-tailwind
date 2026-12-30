# Node front ends and Hugo

[All pages](../README.md#documentation)

## A Go back end with a Node front end

Pages that Go renders and a front end in React, Vue, Svelte, Astro or plain JavaScript can share one theme and one stylesheet. Name the front end's folder:

    go4wind -frontend web -o static/app.css

From Go, set `Frontend: []string{"web"}` in `go4wind.Options`. Link that stylesheet from both sides, and the front end needs no Tailwind of its own:

- **Its config** can stay in its folder. `go4wind` looks there if the current folder has none. With Tailwind 4, the config is in the front end's CSS.
- **Its class names** get checked too: [`go4wind check -frontend web`](check.md) finds misspelled and unknown ones in React, Vue, Svelte and Astro components.
- **Its CSS** with `@apply` or `theme()` can be the input, `-i web/src/index.css`, or be [imported there](config.md#your-own-css). Only such CSS inside a Vue, Svelte or Astro component still needs Tailwind in the front end's build, which can be [`go4wind` too](#in-a-node-build).

With Tailwind 4, all files on both sides that git doesn't ignore get scanned. With Tailwind 3, these do:

- **Go side:** `.templ`, `.go`, `.gohtml`, `.gotmpl`, `.tmpl`, `.tpl` and `.html` files in the project.
- **Front end:** the config's `content` globs, if the config file is in the front end's folder. They start from that folder, as they do when Node runs Tailwind there. Without such globs, every HTML, JavaScript, TypeScript, JSX, Vue, Svelte, Astro and Markdown file in the folder, except scripts in `public` and `static`.
- **Left out:** `node_modules`, and the front end's `dist`, `build`, `out` and `coverage` folders. A glob that starts in one of them still works, such as `./node_modules/flowbite/**/*.js` for a component library.

[`examples/mixed`](../examples/mixed) is a small app that works this way: a page rendered by Go with a React form on it.

If the front end's build should make the stylesheet instead, it can get it [from `go4wind`](#in-a-node-build) as well. Either way, it needs to know about the Go files:

- **Tailwind 3:** add them to `content` in the front end's `tailwind.config.js`: `'../**/*.{templ,go,gohtml,tmpl}', '!../**/node_modules'`.
- **Tailwind 4:** add the project's folder to the front end's stylesheet. In `web/src/index.css` that is `@source "../..";`.

## In a Node build

A front end that is built with Vite, Next.js, webpack, Bun, esbuild or a tool that runs PostCSS can keep its build and get its Tailwind CSS from `go4wind`. A Go back end and a Node front end then share one config and one engine.

This page is for a front end next to Go code, which has `go4wind` already. A project without Go gets it from npm, from version 1.2 on: [Node projects](node.md).

`go4wind` writes the plugin for it, one small file without dependencies, which goes in the front end's folder. From version 1.2 on, `go4wind init` looks at your front end and says what to do there:

    $ go4wind init
    go4wind: Tailwind 4, because web/src/app.css loads it
    go4wind: web/src/app.css already exists

    web/vite.config.ts builds web/src/app.css with @tailwindcss/vite. This writes a file that takes its place:

        go4wind -vite-plugin -o web/go4wind.ts

    Then change this in web/vite.config.ts:

        - import tailwindcss from '@tailwindcss/vite'
        + import tailwindcss from './go4wind'

By hand it goes like this:

**With Vite and Tailwind 4,** also in SvelteKit, Astro, Nuxt and others that are built on Vite:

    go4wind -vite-plugin -o web/go4wind.js

In `web/vite.config.js`, or where else your framework has the plugins for Vite, it takes the place of `@tailwindcss/vite`. If that file is TypeScript, call the plugin `go4wind.ts` and import `./go4wind`.

```diff
-import tailwindcss from '@tailwindcss/vite'
+import tailwindcss from './go4wind.js'

 export default {
   plugins: [tailwindcss()],
 }
```

If the config for PostCSS names `@tailwindcss/postcss` too, take it out there. Vite gives that the finished stylesheet, so it has nothing to do.

**With all other tools, and with Tailwind 3,** it is a plugin for PostCSS:

    go4wind -postcss-plugin -o web/go4wind.cjs

In `web/postcss.config.cjs` it takes the place of `tailwindcss` or `@tailwindcss/postcss`:

    module.exports = {
      plugins: {
        [process.cwd() + '/go4wind.cjs']: {},
        autoprefixer: {}, // only for Tailwind 3
      },
    }

Angular and Parcel read a JSON file in its place, `web/.postcssrc.json` and `web/.postcssrc`. There the plugin is `{ "plugins": { "./go4wind.cjs": {} } }`. Where a function or a list in a script has the plugins, it is `require('./go4wind.cjs')`, as in `configurePostCss` for Docusaurus and in `webpack.mix.js` for Laravel Mix.

**With webpack, Rspack and Turbopack,** a loader can do it for Tailwind 4 without PostCSS, from version 1.2 on. It takes the place of `@tailwindcss/webpack` and `@tailwindcss/turbopack`:

    go4wind -webpack-loader -o web/go4wind-loader.cjs

In `webpack.config.js` or `rspack.config.js` it comes last, as loaders run from the end of the list:

    { test: /\.css$/, use: ['style-loader', 'css-loader', './go4wind-loader.cjs'] }

In `next.config.js` it replaces the config for PostCSS:

    turbopack: { rules: { '*.css': { loaders: ['./go4wind-loader.cjs'] } } }

For Rsbuild, the same file has a plugin in place of `@rsbuild/plugin-tailwindcss`:

```diff
-import { pluginTailwindcss } from '@rsbuild/plugin-tailwindcss'
+import { pluginTailwindcss } from './go4wind-loader.cjs'
```

**With Bun's bundler,** from version 1.2 on, it takes the place of `bun-plugin-tailwind`. That has Tailwind 4.1.14 inside, whatever version of `tailwindcss` you install.

    go4wind -bun-plugin -o web/go4wind-tailwind.js

Import it in the script that calls `Bun.build()`:

```diff
-import tailwind from 'bun-plugin-tailwind'
+import tailwind from './go4wind-tailwind.js'
```

For Bun's development server, name it in `bunfig.toml`:

```diff
 [serve.static]
-plugins = ["bun-plugin-tailwind"]
+plugins = ["./go4wind-tailwind.js"]
```

If there are other plugins, put it before them, so that it sees the files that they load. If the project has TypeScript, call it `go4wind-tailwind.ts`. Keep the word `tailwind` in the name, because the server looks for it. The page follows each save, from Bun 1.4.1 on also of a stylesheet that another one imports, of a new file and of the templates of a Go program, which `bun-plugin-tailwind` does not notice. Before Bun 1.5, two things go wrong with any plugin. The message about a mistake stays on the page after you mend it, until you load the page again. And if two pages are open when the server starts again, one of them can lack a script, and says `Failed to load bundled module`. Then close one of them, and start the server once more.

**With esbuild in a script,** the same file is a plugin for Tailwind 4, from version 1.2 on:

    go4wind -bun-plugin -o web/go4wind-tailwind.mjs

Here too it comes before other plugins:

```js
import * as esbuild from 'esbuild'
import tailwind from './go4wind-tailwind.mjs'

await esbuild.build({ entryPoints: ['src/app.js'], bundle: true, outdir: 'dist', plugins: [tailwind] })
```

For esbuild's watch mode, have git ignore the folder for the output. Otherwise Tailwind looks for classes there too, and a save starts more than one build. For a script in Go, there is [a plugin of a few lines](#with-esbuild).

Nothing else changes, neither the config nor the CSS files and components. The CSS is the same, byte for byte, as from `tailwindcss` 3.4.19, and from version 4.3.5 of `@tailwindcss/vite`, `@tailwindcss/postcss` and `@tailwindcss/webpack`, and the dev server still updates the page when you save a file with classes in it. From version 1.2 on, the plugin for Vite also finds the classes of a new file, in the dev server and in `vite build --watch`. Tailwind's own does not until you save another one. A page goes on by itself when you correct a mistake that was there when the server started, where Tailwind's own keeps the message until you load the page again. And with Vite 5 to 7, `vite build --watch` goes on noticing your edits after you change the branch, which it doesn't with Tailwind's own, nor with a plugin for PostCSS.

- **Classes in Go files:** with Tailwind 4, name their folder in the stylesheet, for example `@source "../../views";`, which starts from the stylesheet. With Tailwind 3, add the files to the config's `content`, for example `'../**/*.{templ,go,gohtml,tmpl}', '!../**/node_modules'`, which start in the folder where the Node tool runs. The [component libraries](go.md#component-libraries) that the files import are scanned as well. For files outside its own folder, Next.js also needs `turbopack: { root: path.join(__dirname, '..') }` in `next.config.js`. Parcel notices an edit only in the folder with the lock file, such as `package-lock.json`, and below it, also between two builds, unless you add `--watch-dir ..` to its command.
- **Several packages in one repository,** such as apps that share the package `packages/ui`: the plugin goes to the config that names it. In a config for PostCSS, its path starts in the folder where the build runs. So if `apps/web` loads `packages/ui/postcss.config.mjs`, the plugin there is `[process.cwd() + '/../../packages/ui/go4wind.cjs']`. `go4wind init` finds this out, at the top of the repository and in the folder of an app.
- **Yarn without `node_modules`,** which it calls [Plug'n'Play](https://yarnpkg.com/features/pnp): from version 1.2 on, `go4wind` finds the stylesheets, plugins and presets of packages in Yarn's zip files too, in these builds and as a command. It takes Yarn 3.2 or newer. There a shared package can name its components in its own stylesheet, as in `@source "./components";`, which Tailwind's own plugins pass over.
- **TypeScript** finds no types in the files that end with `.cjs`. If it checks your `vite.config.ts` or `rsbuild.config.ts`, put `// @ts-expect-error` above the import.
- **Another config file:** name it in the CSS with `@config`. With Tailwind 3 you can also do it in the plugin's options, `{ config: '../tailwind.config.js' }`. A whole config there, as in `tailwind(tailwindConfig)`, works only with [the package from npm](node.md), because `go4wind` reads the file itself.
- **The options of Tailwind's own plugins** for version 4 are the same here: `optimize`, `base` except with Vite, and with PostCSS also `transformAssetUrls`. So the CSS is minified in production, unless you set `{ optimize: false }`. Bun and esbuild minify it themselves, if you ask them to. In the file for these two, a function takes the options: `import { withOptions } from './go4wind-tailwind.js'`, and then `plugins: [withOptions({ base: '..' })]`.
- **The version of Tailwind** in a PostCSS build is 4 if the front end's `package.json` asks for that. Otherwise it is the version of the [stylesheet](config.md#tailwind-3-or-4). Many stylesheets of components don't tell it, and get the one of `package.json` or of the Tailwind in `node_modules`. `{ command: ['go4wind', '-tailwind', '4'] }` sets it.
- **What you can uninstall:** `tailwindcss`, and Tailwind's package for your build, such as `@tailwindcss/vite`. Tailwind's plugin for Prettier and its [extension for editors](editors.md#tailwinds-own-language-server) work without them. In four cases `tailwindcss` has to stay:
  - `tailwind.config.ts` takes its type `Config` from there, and types are checked, as in `next build`.
  - ESLint has a plugin for Tailwind, such as `eslint-plugin-tailwindcss`.
  - The PostCSS plugin runs in Vite. That looks for `@import "tailwindcss"` in `node_modules` before the plugin does.
  - The import is in the `<style>` of an Astro component, for the same reason.
- **The version of `go4wind` in your `go.mod`:** run `go get -tool github.com/gav4you/go4wind/cmd/go4wind`, and write the file with `go tool go4wind` in the commands above. From version 1.2 on, the file runs that as well. If `go.mod` is not in a folder above the front end but beside it, write the file from the folder with `go.mod`: `go tool go4wind -vite-plugin -o ../web/go4wind.js`. To run it in another way, the plugins have an option: `{ command: ['go', 'tool', 'go4wind'] }` for example, which a file from version 1.1 needs. If webpack, Rspack or Parcel has a cache on the disk, delete it after an update of `go4wind`, because the stylesheet from before is still in it.
- **A [config or plugin that runs code](config.md#configs-that-run-code):** run `go get -tool github.com/gav4you/go4wind/go4windjs/cmd/go4windjs@latest`, and write the file with `go tool go4windjs`.
- **Other PostCSS plugins** stay as they are. In place of `tailwindcss/nesting`, which is a part of the package `tailwindcss` 3, the file has the same from version 1.2 on: `require('./go4wind.cjs').nesting()`, before the plugin itself. Where only a name can be, keep that package installed for it.
- **Tests with Vitest:** Vitest 5 keeps a stylesheet on the disk until the file itself changes. So a test that looks at the CSS can get the classes of an earlier run. From version 1.2 on, the plugin for Vite prevents that. With PostCSS, set `test: { fsModuleCache: false }` in the config.
- **A file from `go4wind` 1.0** builds only with Tailwind 3. Write it again for Tailwind 4.

It is checked with Vite 5.2 to 8, Next.js 16, webpack 5, Rspack 2, Rsbuild 2, Angular 22, Parcel 2, postcss-cli 12, Bun 1.2 to 1.5 and esbuild 0.17 to 0.28. Apps with about 30 other tools and frameworks got the same CSS too, among them TanStack Start, React Router, SolidStart, Qwik, Laravel, Docusaurus, VitePress, Expo for the web, Quasar and WordPress. From version 1.2 on, Bun or Deno can run the build in place of Node. [NOTES.md](../NOTES.md#in-a-node-build) says how it works and what differs.

### In place of Nuxt's module

The module `@nuxtjs/tailwindcss` has Tailwind's plugin for PostCSS inside. Take it out of `nuxt.config.ts`, and put in what it did:

```diff
 export default defineNuxtConfig({
-  modules: ['@nuxtjs/tailwindcss', '@pinia/nuxt'],
-  tailwindcss: { cssPath: '~/assets/css/main.css' },
+  modules: ['@pinia/nuxt'],
+  css: ['~/assets/css/main.css'],
+  postcss: { plugins: { [process.cwd() + '/go4wind.cjs']: {} } },
 })
```

Without `cssPath`, the stylesheet is `assets/css/tailwind.css`. The module also told Tailwind where to look for classes. That is now for `tailwind.config.js` to say:

    content: ['./{app,components,composables,layouts,pages,plugins,utils}/**/*.{vue,js,ts}', './*.vue'],

If you write rules inside of rules, add `'tailwindcss/nesting': {}` before the plugin, as the module did. With Tailwind 4, take the plugin for Vite instead, `vite: { plugins: [tailwindcss()] }`.

### In a Dockerfile

Images for Node have no Go. If your `Dockerfile` builds the front end in one, let another stage make `go4wind`:

```dockerfile
FROM golang:1.27 AS go4wind
WORKDIR /src
COPY go.mod go.sum ./
RUN CGO_ENABLED=0 go build -o /go4wind github.com/gav4you/go4wind/cmd/go4wind

FROM node:24-alpine AS web
COPY --from=go4wind /go4wind /usr/local/bin/
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web ./
RUN npm run build
```

From version 1.2 on, the plugin runs this program when there is no `go` command.

- **The version** is the one in `go.mod`. If `go4wind` isn't in that, or Docker only gets the folder of the front end, the first stage needs just one line after `FROM`: `RUN CGO_ENABLED=0 GOBIN=/ go install github.com/gav4you/go4wind/cmd/go4wind@latest`.
- **For `go4windjs`,** write `/go4windjs` in place of `/go4wind`, and `github.com/gav4you/go4wind/go4windjs/cmd/go4windjs`.
- **Classes in Go files:** copy these too, to where the stylesheet looks for them, for example `COPY views /src/views`.

GitHub's runners have Go. In a workflow, put `actions/setup-go` before the front end's build, so that Go keeps the compiled `go4wind` for the next run.

### On Vercel, Netlify or Cloudflare

These build a front end from its repository, on Linux. In the build command there, get the program first:

    curl -fsSL https://github.com/gav4you/go4wind/releases/latest/download/go4wind-linux-x64.tar.gz | tar -xz --strip-components=1 -C node_modules/.bin go4wind-linux-x64/go4wind && npm run build

Scripts of npm find programs in that folder, and from version 1.2 on the plugin does too. For one version, write `releases/download/v1.2.0` in place of `releases/latest/download`.

Netlify and Cloudflare also have Go. So if the repository has the `go.mod` with `go4wind`, a file that was written with `go tool go4wind` needs nothing more there.

## With esbuild

[esbuild](https://esbuild.github.io) is written in Go too. So a Go program can build a front end from TypeScript, JSX and stylesheets, without Node. (For a script in Node, see [above](#in-a-node-build).) From version 1.2 on, this plugin for [esbuild's Go package](https://pkg.go.dev/github.com/evanw/esbuild/pkg/api) gets the CSS from `go4wind`:

```go
var stylesheets = api.Plugin{Name: "go4wind", Setup: func(build api.PluginBuild) {
	build.OnLoad(api.OnLoadOptions{Filter: `app\.css$`}, func(file api.OnLoadArgs) (api.OnLoadResult, error) {
		res, err := go4wind.Build(go4wind.Options{Dir: "web", Input: file.Path, Pipeline: go4wind.PostCSS})
		return api.OnLoadResult{Contents: &res.CSS, Loader: api.LoaderCSS, WatchFiles: append(res.Inputs, res.Files...)}, err
	})
}}
```

Put it into the options of a build, `Plugins: []api.Plugin{stylesheets}`, next to `Bundle: true`. A script imports the stylesheet with `import './css/app.css'`. `Filter` is a regular expression for the stylesheets that use Tailwind, and `Dir` the folder with the front end.

esbuild does the rest. It puts what `app.css` imports and names into the output, such as fonts if they have a `Loader`, makes the CSS smaller with `MinifySyntax` and `MinifyWhitespace`, and turns nested rules into others for the browsers in `Target` or `Engines`. In its watch mode and with its server, it builds again after each save, also of a file with classes.

Packages from npm that the scripts import, such as React, have to be in `node_modules`.

## In a Hugo site

`go4wind` builds the stylesheet of a [Hugo](https://gohugo.io) site without Node, with Tailwind 3 and 4. Run it beside Hugo's server, and the browser shows each save:

    go4wind -i assets/css/main.css -o assets/css/site.css -watch
    hugo server

[`examples/hugo`](../examples/hugo) is a guide with a small site. It also says what to do with themes that are made with Tailwind.
