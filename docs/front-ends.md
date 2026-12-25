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

A front end that is built with Vite, Next.js, webpack or another tool that runs PostCSS can keep its build and get its Tailwind CSS from `go4wind`. A Go back end and a Node front end then share one config and one engine.

`go4wind` writes the plugin for it, one small file without dependencies, which goes in the front end's folder.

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

**With all other tools, and with Tailwind 3,** it is a plugin for PostCSS:

    go4wind -postcss-plugin -o web/go4wind.cjs

In `web/postcss.config.cjs` it takes the place of `tailwindcss` or `@tailwindcss/postcss`:

    module.exports = {
      plugins: {
        [process.cwd() + '/go4wind.cjs']: {},
        autoprefixer: {}, // only for Tailwind 3
      },
    }

Angular and Parcel read a JSON file in its place, `web/.postcssrc.json` and `web/.postcssrc`. There the plugin is `{ "plugins": { "./go4wind.cjs": {} } }`.

**With webpack, Rspack and Turbopack,** a loader can do it for Tailwind 4 without PostCSS, from version 1.2 on. It takes the place of `@tailwindcss/webpack` and `@tailwindcss/turbopack`:

    go4wind -webpack-loader -o web/go4wind-loader.cjs

In `webpack.config.js` or `rspack.config.js` it comes last, as loaders run from the end of the list:

    { test: /\.css$/, use: ['style-loader', 'css-loader', './go4wind-loader.cjs'] }

In `next.config.js` it replaces the config for PostCSS:

    turbopack: { rules: { '*.css': { loaders: ['./go4wind-loader.cjs'] } } }

Nothing else changes, neither the config nor the CSS files and components. The CSS is the same, byte for byte, as from `tailwindcss` 3.4.19, and from version 4.3.5 of `@tailwindcss/vite`, `@tailwindcss/postcss` and `@tailwindcss/webpack`, and the dev server still updates the page when you save a file with classes in it.

- **Classes in Go files:** with Tailwind 4, name their folder in the stylesheet, for example `@source "../../views";`, which starts from the stylesheet. With Tailwind 3, add the files to the config's `content`, for example `'../**/*.{templ,go,gohtml,tmpl}', '!../**/node_modules'`, which start in the folder where the Node tool runs. The [component libraries](go.md#component-libraries) that the files import are scanned as well. For files outside its own folder, Next.js also needs `turbopack: { root: path.join(__dirname, '..') }` in `next.config.js`. Parcel's dev server notices an edit only in the folder with the lock file, such as `package-lock.json`, and below it.
- **Another config file:** name it in the CSS with `@config`. With Tailwind 3 you can also do it in the plugin's options, `{ config: '../tailwind.config.js' }`.
- **The options of Tailwind's own plugins** for version 4 are the same here: `optimize`, `base` except with Vite, and with PostCSS also `transformAssetUrls`. So the CSS is minified in production, unless you set `{ optimize: false }`.
- **The version of Tailwind** in a PostCSS build is 4 if the front end's `package.json` asks for that. Otherwise it is the version of the [stylesheet](config.md#tailwind-3-or-4). Many stylesheets of components don't tell it, and get the one of `package.json` or of the Tailwind in `node_modules`. `{ command: ['go4wind', '-tailwind', '4'] }` sets it.
- **What you can uninstall:** `tailwindcss`, and Tailwind's package for your build, such as `@tailwindcss/vite`. In two cases Vite looks for `@import "tailwindcss"` in `node_modules` before the plugin runs, so `tailwindcss` has to stay: with the PostCSS plugin in Vite, and when the import is in the `<style>` of an Astro component.
- **The version of `go4wind` in your `go.mod`:** run `go get -tool github.com/gav4you/go4wind/cmd/go4wind`, then give the plugin the command as an option: `{ command: ['go', 'tool', 'go4wind'] }`. For the loader that is `{ loader: './go4wind-loader.cjs', options: { command: ['go', 'tool', 'go4wind'] } }`. If `go.mod` is not in a folder above the front end but beside it: `['go', '-C', '../backend', 'tool', 'go4wind']`.
- **A [config or plugin that runs code](config.md#configs-that-run-code):** the same with `go4windjs`, so `go get -tool github.com/gav4you/go4wind/go4windjs/cmd/go4windjs@latest` and `{ command: ['go', 'tool', 'go4windjs'] }`.
- **Other PostCSS plugins** stay as they are. `tailwindcss/nesting` is a part of the package `tailwindcss` 3: keep that installed for it, or use `postcss-nested` and write `@media screen(md)` instead of `@screen md` inside a rule.
- **A file from `go4wind` 1.0** builds only with Tailwind 3. Write it again for Tailwind 4.

It is checked with Vite 5.2 to 8, Next.js 16, webpack 5, Rspack 2, Rsbuild 2, Angular 22, Parcel 2 and postcss-cli 12. From version 1.2 on, Bun can run the build in place of Node. [NOTES.md](../NOTES.md#in-a-node-build) says how it works and what differs.

## In a Hugo site

`go4wind` builds the stylesheet of a [Hugo](https://gohugo.io) site without Node, with Tailwind 3 and 4. Run it beside Hugo's server, and the browser shows each save:

    go4wind -i assets/css/main.css -o assets/css/site.css -watch
    hugo server

[`examples/hugo`](../examples/hugo) is a guide with a small site. It also says what to do with themes that are made with Tailwind.
