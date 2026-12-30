# Node projects

[All pages](../README.md#documentation)

A project that is built with Node can use `go4wind` as a package from npm, from version 1.2 on. It doesn't need Go. The package has the plugins for Vite, PostCSS, webpack, Bun and esbuild, the command, and functions for your own programs. All of them hand their work to the program `go4wind`, which npm installs along, for your system only. For a Node front end next to a Go app, the [plugin in one file](front-ends.md#in-a-node-build) does the same without npm.

- **The CSS is the same,** byte for byte, as from `tailwindcss` 3.4.19 and 4.3.5.
- **Fewer packages.** In a new Vite app, `npm install` gets 23 packages in place of 41, and none of them runs a script while it is installed.
- **Your config and plugins stay as they are,** also those that are programs. See [below](#configs-and-plugins).

## In place of Tailwind's packages

Nothing but `package.json` changes. There are packages that stand in for Tailwind's own, with the same names for everything in them, and npm puts them under Tailwind's names:

```diff
   "dependencies": {
-    "@tailwindcss/vite": "^4.3.5",
-    "tailwindcss": "^4.3.5"
+    "@tailwindcss/vite": "npm:@go4wind/vite@^4.3.5",
+    "tailwindcss": "npm:@go4wind/tailwindcss@^4.3.5"
   }
```

So `vite.config.js`, your stylesheets, `import plugin from 'tailwindcss/plugin'` and the types in `tailwind.config.ts` go on to work, and so do other packages that look for Tailwind, such as its extension for editors, its plugin for Prettier, and linters.

**With npm, take Tailwind's packages out first.** npm doesn't look at the name behind `npm:`, so it keeps a package that is there already and has the right version, and says nothing about it. These two commands change `package.json` too:

    npm uninstall tailwindcss @tailwindcss/vite
    npm install --save-dev tailwindcss@npm:@go4wind/tailwindcss@4 @tailwindcss/vite@npm:@go4wind/vite@4

In a project of several packages, take them out of all of them at once, with `-w` and the folder of each, and put them in again at once. `npm ls tailwindcss` shows which one is there. pnpm, Yarn and Bun take the new lines with a normal install. To go back, do the same with Tailwind's packages. `npx go4wind init` names the lines and the commands for your project, and says if npm has kept a package of Tailwind.

| Tailwind's | with `go4wind` |
|---|---|
| `tailwindcss` 4 | `npm:@go4wind/tailwindcss@^4.3.5` |
| `tailwindcss` 3 | `npm:@go4wind/tailwindcss@^3.4.19` |
| `@tailwindcss/vite` | `npm:@go4wind/vite@^4.3.5` |
| `@tailwindcss/postcss` | `npm:@go4wind/postcss@^4.3.5` |
| `@tailwindcss/webpack`, `@tailwindcss/turbopack` | `npm:@go4wind/webpack@^4.3.5`, `npm:@go4wind/turbopack@^4.3.5` |
| `bun-plugin-tailwind` | `npm:@go4wind/bun-plugin-tailwind@^0.1.2` |
| `@tailwindcss/cli` | `npm:@go4wind/cli@^4.3.5` |
| `@tailwindcss/node`, `@tailwindcss/oxide` | `npm:@go4wind/node@^4.3.5`, `npm:@go4wind/oxide@^4.3.5` |

A stand-in has the version of Tailwind that it matches.

**If another package brings Tailwind along,** such as `@nuxtjs/tailwindcss` or a component library, say so for the whole project as well. With npm this goes into `package.json`:

    "overrides": {
      "tailwindcss": "npm:@go4wind/tailwindcss@^4.3.5",
      "@tailwindcss/vite": "npm:@go4wind/vite@^4.3.5",
      "@tailwindcss/node": "npm:@go4wind/node@^4.3.5",
      "@tailwindcss/oxide": "npm:@go4wind/oxide@^4.3.5"
    }

npm only heeds this for what it installs anew. So take the other package out with `npm uninstall`, and put it in again. Yarn and Bun have the same under the name `resolutions`, and pnpm under `overrides` in `pnpm-workspace.yaml`.

## Under its own name

A new project needs no stand-ins:

    npm install --save-dev go4wind

- **Vite:** `import go4wind from 'go4wind/vite'`, then `plugins: [go4wind()]`.
- **PostCSS:** `plugins: { 'go4wind/postcss': {} }`.
- **webpack, Rspack and Turbopack:** `go4wind/webpack` as the last loader.
- **Bun:** `import tailwind from 'go4wind/bun-tailwind'`, then `plugins: [tailwind]`. For its development server, `plugins = ["go4wind/bun-tailwind"]` in `bunfig.toml`.
- **esbuild:** `import tailwind from 'go4wind/esbuild'`, then `plugins: [tailwind]`.
- **The command:** `npx go4wind -i src/app.css -o dist/app.css`, with [all of its options](command.md), `check`, `sort` and `canonicalize` included.

The options of the plugins are those of [the plugins in one file](front-ends.md#in-a-node-build). In the stylesheet, `@import 'tailwindcss'` stays: `go4wind` has that built in. Only the PostCSS plugin inside of Vite needs `@import 'go4wind'` for it, because Vite looks for the package first.

## The command of Tailwind 3

With the stand-in for version 3, `npx tailwindcss` does what the guides of your framework expect:

- **`npx tailwindcss init -p`** writes the same `tailwind.config.js` and `postcss.config.js` as Tailwind, with `--ts`, `--esm` and `--full` too.
- **`--postcss`** runs the plugins of your PostCSS config in your project's Node, and Tailwind between them. With `--watch`, it takes over changes to that config and to your own plugins, for which Tailwind has to be started again.
- **Your own `autoprefixer` and `cssnano`** are used if they are installed, as by Tailwind, because they can know newer browsers. That takes about 0.2 seconds more than with those in `go4wind`.

## Configs and plugins

`go4wind` [reads](config.md#what-it-reads-in-a-javascript-or-typescript-config) most configs and plugins by itself. What it can't read is run in your project's own Node, as Tailwind does it, and `go4wind` calls the functions in it. Everything that Tailwind does with the result stays in Go. This works in all versions of Node from 18 on, also for TypeScript and ES modules: `go4wind` compiles those itself.

- **A config that you pass on,** as in `postcss([tailwindcss({ content, plugins })])`, works with Tailwind 3 too.
- **`tailwindcss/nesting`** is there, also with another plugin for nested rules as its option.
- **To run nothing of a project,** set the variable `GO4WIND_NODE` to nothing: `GO4WIND_NODE= npx go4wind -o app.css`. Then the command [keeps the promise](limits.md#projects-you-dont-trust) that it keeps without npm. The plugins can't, because Node runs the config of the build itself.

These differ:

- **A plugin that changes the theme while it runs,** as in `theme('colors').brand = 'red'`, changes a copy in Node. `go4wind` sees such a change only in the configs that it reads by itself. Set the value in the config instead.
- **What Tailwind 3 has only for itself,** in `tailwindcss/lib`. What plugins and linters use most is there: the helpers in `lib/util` for colors, class names, shadows and paths, `lib/featureFlags`, `lib/lib/defaultExtractor`, `lib/public`, `lib/cli/build`, and `createContext` and `generateRules`. So NativeWind works. `twin.macro` uses more of it, so keep Tailwind's own package for that one.
- **TypeScript's namespaces and decorators** in a config, in versions of Node that can't run TypeScript by themselves.
- **In the browser** nothing of this works, because a page can't run a program. [This is what to do](#in-a-page) if yours asks Tailwind for something. StackBlitz and others that run Node in the browser need Tailwind's own packages.

## In a page

With Tailwind 3, some components read the theme, as in `resolveConfig(config).theme.colors.brand`. On a server that works: in Next.js, for example, in a component that runs there, also when it is built. In the browser there is no `go4wind`, so the build stops at it and says so. Let such a file take the function from Tailwind's own package, which you install under another name:

    npm install tailwindcss-in-page@npm:tailwindcss@3

```diff
-import resolveConfig from 'tailwindcss/resolveConfig'
+import resolveConfig from 'tailwindcss-in-page/resolveConfig'
```

`tailwindcss/colors`, `tailwindcss/defaultTheme` and `tailwindcss/plugin` work in the browser as they are. With Tailwind 4 the theme is in CSS variables, so a page needs no function for it.

A server that asks `go4wind` while it runs, and not only while it is built, needs the package there too. Put it into the `dependencies`, not the `devDependencies`. Next.js copies the files of a server with `output: 'standalone'` and on Vercel, but can't see this one. There, name it in `next.config.js`:

    outputFileTracingIncludes: { '/*': ['./node_modules/go4wind/**', './node_modules/@go4wind/**'] }

## For your own programs

```js
import { build } from 'go4wind'

const { css, files } = await build({ input: 'src/app.css', minify: true })
```

The other functions are those of Tailwind's packages, with the same results:

- `compile` returns a stylesheet that builds the CSS for class names that you give it, `Scanner` finds class names in files, and `optimize` makes CSS small.
- `loadDesignSystem` has what an editor or a linter wants to know: the order of classes, their CSS, all names and variants, shorter names, and the values of the theme.
- For Tailwind 3 there are `resolveConfig`, `loadConfig`, `createContext` and `generateRules` in the stand-in for `tailwindcss`, under the names that they have there.

They have types and descriptions for your editor. The first call starts `go4wind`, which then stays until your program ends. A call takes about a quarter of a millisecond, so ask for many classes at once where you can.

## Systems

There are programs for Linux (x64, arm64, arm, ia32, ppc64, riscv64 and s390x, with any C library), macOS, Windows, FreeBSD, OpenBSD and NetBSD (x64 and arm64). If npm leaves them out, as with `--omit=optional` or in a `node_modules` that comes from another system, the error says so. The variable `GO4WIND_BINARY` can name a program that you have built yourself.

It is checked with npm, pnpm, Yarn 1 and 4 (also without `node_modules`) and Bun, and with Vite, Next.js, Nuxt, SvelteKit, Astro, React Router, VitePress, webpack, Rsbuild, Parcel, postcss-cli and the command, each against the same app with Tailwind's packages. [Eight large projects](../research/data/real-node-projects-2026-12-30.md) get the same CSS too: Open WebUI, Documenso, Immich, Dify, Medusa, shadcn/ui, Supabase and cal.com. The plugin for Prettier, four linters, Tailwind's language server for editors, React Email and NativeWind say the same with both. The numbers are in [question 139](../research/questions/139-can-node-projects-use-go4wind-in-place-of-tailwind.md).
