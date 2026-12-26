# Changelog

## v1.2.0 (not released yet)

### New

- Configs and plugins can have classes and constructor functions, so they can use the packages for colors that are made of them, such as `chroma-js`, `color`, `colord`, `tinycolor2`, `polished` and `d3-color`. Until now these needed `go4windjs`. Of the 109 plugins from npm that we tried, 100 work with `go4wind` alone now, 70 before.
- Plugins that change stylesheets with PostCSS, or selectors with postcss-selector-parser, no longer need `go4windjs` either. Neither do configs that run a plugin for PostCSS of their own, as in `postcss([plugin]).process(css)`, or use postcss-js. None of these packages has to be installed. `tailwindcss-children`, `tailwindcss-named-groups`, `tailwindcss-scoped-preflight`, `tailwindcss-touch` and the typography of [Fumadocs](https://fumadocs.dev) for Tailwind 4 are among the new ones.
- Tailwind's base styles [for a part of the page only](docs/config.md#base-styles-for-a-part-of-the-page), without npm: with `tailwindcss-scoped-preflight`, or with ten lines in a config for Tailwind 3.
- A project that has another version of a plugin than `go4wind` gets [the one that it has](docs/config.md#another-version-of-a-plugin), such as an installed daisyUI 4.10, or an older file `daisyui.mjs`. Until now `go4wind` used its own daisyUI, forms or typography for every project. So the stylesheet of such a project can change when you update `go4wind`, and is then the same as with Tailwind's own command. If `go4wind` can't read the project's plugin, it uses its own and says so.
- `go4wind` reads more of JavaScript in configs: `Proxy`, generator functions, templates with a function in front, `JSON` with a function that changes the values, labels, the functions of `Math` for angles, logarithms and powers of e, lists with gaps, `atob()` and `btoa()`, `structuredClone()`, `toPrecision()`, the names of functions, `new Uint8Array()`, regular expressions with the flag `y`, the time and random numbers from `Date.now()` and `Math.random()`, about 100 more functions of lodash, and `localeCompare()`, `toLocaleString()` and `Intl.NumberFormat` for English. `go4windjs` has the last one now too.
- Functions of a config for the content work with `go4wind` alone: `content.transform`, for example to make HTML of Markdown first, `content.extract`, and the `extractors` of Tailwind 2. So [`fluid-tailwind`](https://github.com/barvian/fluid-tailwind) works as its documentation sets it up. Until now such functions needed `go4windjs`, and `go4windjs migrate` left them out. They can also be generators now, as with Tailwind on Node 22 and later.
- A plugin can have lodash inside its own file, where a bundler has put it. That is so with the typography of Fumadocs 16.4 to 16.6, which needed `go4windjs`.
- Flowbite 5, which came out in December, works with Tailwind 3 too, without `go4windjs`. With Tailwind 4 it did already.
- A plugin of your own can have one inside that is part of `go4wind`, such as `@tailwindcss/forms`, for example to change its selectors. And a config can call `dotenv`, or ask for a variable of the environment that isn't set, as in `process.env.WIDTH || '1px'`. One that is set [stops the build](docs/config.md#what-it-reads-in-a-javascript-or-typescript-config) as before, because everyone can read a stylesheet.
- When a config loads a plugin with `import()`, as in `plugins: [import("tailwindcss-animate")]`, there is a warning that says what to write instead. Tailwind doesn't wait for the plugin, so its classes are missing, and Tailwind's own command says nothing about it. `go4wind` stopped at such a config.
- When a plugin is missing, the message says [how to get it](docs/config.md#plugins-from-npm), with npm or without.
- `go4windjs` builds with packages that `go4wind` has itself, such as lodash, when they are not installed. Its `Math.exp()`, `Math.log()` and `Math.atan2()` give the last digit that Node gives.
- Front ends with Tailwind 4 and many stylesheets build faster, in Vite and with PostCSS, because `go4wind` makes up to eight of them at the same time. A Vite build with 300 stylesheets of components takes 1.2 s in place of 2.1, and 6.6 s with Tailwind's own plugin. The plugin file in your project stays as it is.
- In a large front end with Tailwind 4 a save is in the stylesheet sooner, in Vite's dev server, with PostCSS and in watch mode, because `go4wind` remembers which words in the files are no classes. With 800 files it takes 0.036 s in Vite with a new class and 0.022 without one, which took 0.063. With Tailwind's own plugin it is 0.047 and 0.042.
- With Vite 5 and 6, new classes in a part of the app that the page has not loaded yet, such as one in `lazy(() => import('./settings.jsx'))`, are in the stylesheet right after the save. Vite itself updates no stylesheet for such a file, so with `@tailwindcss/vite` these classes are missing until the next save. Write the plugin file again for this. With Vite 7 and 8 it was right already.
- In Vite's dev server with Tailwind 4, the classes of a new file, such as a page or a template, are in the stylesheet at once. With `@tailwindcss/vite` they are missing until you save another file. When the new file is not in Vite's folder, such as a template of your Go program, they are there when you load the page. Write the plugin file again for this.
- `vite build --watch` with Tailwind 4 also finds the classes of a new file, about a second after you save it. With `@tailwindcss/vite` a new template has no styles there, not even after you edit it again, until you save a file that was there before. Write the plugin file again for this.
- In Vitest 5, a test that looks at the CSS sees the classes of your last edit. Vitest keeps a stylesheet until the file itself changes, so with `@tailwindcss/vite` the test gets the classes of an earlier run. Write the plugin file again for this too.
- A single build with Tailwind 3 is faster. A small project takes 10 ms, which took 26, one with daisyUI, typography and forms 31, which took 60, and one with 200 pages and 1,500 different classes 65, which took 87. Most of that went into getting ready, such as finding out which browsers need prefixes. A small project with Tailwind 4 takes 7 ms in place of 8.
- When a plugin has something to say, `go4wind` passes it on, such as `Cannot find "mdi--hom". Bad icon name?` from `@iconify/tailwind`. With Tailwind 4 such a name can end the build. Then the reason is with the error now, which was only "Cannot convert undefined or null to object".
- `go4wind check` reports each name that lacks a color or a font in your theme when it stands next to other classes of Tailwind's, such as `border-input` in a component that was copied from somewhere else, or `font-inter`. It kept some of them to itself. So if it is one of your tests, it can start to fail.
- `go4wind check` suggests the right class more often. For `min-w-sm` it had `max-w-sm`, which does the opposite, and has `min-w-[24rem]` now. For `hidden xs:block` it had `max-sm:block`, and now says that the theme has no breakpoint `xs`. With Tailwind 3 it says why `bg-brand/90` has no CSS when `bg-brand` has.
- [A loader for webpack, Rspack and Turbopack](docs/front-ends.md#in-a-node-build) with Tailwind 4, which `go4wind -webpack-loader` writes. It takes the place of `@tailwindcss/webpack` and `@tailwindcss/turbopack`, and the CSS is the same. It also has source maps, and says where a mistake is.
- `go4wind init` says how a front end [gets its CSS from `go4wind`](docs/front-ends.md#in-a-node-build), if Vite, Next.js, webpack or a tool like them builds the stylesheet: which command writes the plugin, and what to change in the config. Until now it printed a command for a second stylesheet.
- The plugins for Node builds run `go4wind` in the same way as the command that wrote them, such as `go tool go4wind`, and need no option for that. If there is no Go, they run `go4wind` itself. So a stage with Node can build the front end [in a Dockerfile](docs/front-ends.md#in-a-dockerfile), and so can [hosts such as Vercel](docs/front-ends.md#on-vercel-netlify-or-cloudflare). `go4wind init` names the Dockerfiles that need it there.
- A Go program that bundles scripts with esbuild can build their stylesheets too, [with a plugin of a few lines](docs/front-ends.md#with-esbuild). The new field `Inputs` of `go4wind.Result` is for tools like it: the stylesheets, configs and plugins that a build has read, which are worth watching.
- A theme copied from [shadcn/ui](https://ui.shadcn.com) builds without Node. The stylesheets that it imports, `tw-animate-css` 1.5.0 and `shadcn/tailwind.css` 4.24.1, [are part of `go4wind`](docs/config.md#tailwind-4). A project that has these packages gets its own.
- When a stylesheet imports a package that isn't installed, the message says how to go on without Node. If there is a file with that name, it says to write `./` in front of it.
- `go4wind -watch` and `go4wind.Watch` hear about a save from the system, on Linux, macOS, Windows and the BSDs. With 300 files a save is in the stylesheet after 0.03 s, which took 0.08, and with 6,600 after 0.06, which took 0.27. After the first save, waiting takes next to no time of the processor. Where the system says nothing, as on network drives, `go4wind` finds a save by itself, as before.
- `go4wind` warns about an `@import` or a `@tailwind` rule without its semicolon. With `@import "tailwindcss"` and another rule in the next line, browsers pass over all of Tailwind's CSS, and Tailwind's own command says nothing. With Tailwind 4 `go4wind check` has a remark about it too. There is also a warning when the input CSS is empty, and the first line of the output says when it has nothing of Tailwind.
- `go4wind check` finds a misspelled class that stands alone in more places of Go and JavaScript code: after the attribute's name, as in `SetAttr("class", "text-smm")`, `html.Attribute{Key: "class", Val: "text-smm"}` and `el.Call("setAttribute", "class", "text-smm")`, in `el.Get("classList").Call("add", "text-smm")`, and in variables and fields called `cls`.
- With Tailwind 4, `go4wind check` finds rules of your own that switch Tailwind's classes off, such as a `.card { padding: 1rem; }` that no `p-8` on the page can change. All of Tailwind's classes are in a layer, and in every browser a rule in no layer [wins against them](docs/config.md#your-own-css). The message has the rule, the first class that has no effect and the layer to put the rule into. One in twelve public projects has such places, among them a dark mode that never shows and a table that stays hidden on large screens. So if the check is one of your tests, it can start to fail. A build warns when a rule for all elements does it, such as `* { padding: 0; }`.
- `go4wind check` finds classes that have no effect because of another one in the same list, as in `text-white bg-clip-text text-transparent`. This text is white, because the order in Tailwind's CSS decides, and not the one in the list. With Tailwind 4 [`hidden` next to `inline-flex`](docs/check.md) is one of them: the element shows, and with Tailwind 3 it did not. One in twenty public projects has such places. So if the check is one of your tests, it can start to fail.
- It also finds classes that are there under a condition and never show, as in `class={ "border-transparent", templ.KV("border-blue-600", isOpen) }`. `border-transparent` is always there and comes later in Tailwind's CSS, so the open tab looks like all others. One in twenty public projects has such places too, among them fields with an error that do not turn red.
- It finds form fields that need Tailwind's plugin `@tailwindcss/forms` in a project that doesn't [load it](docs/config.md#plugins). Without the plugin `border-gray-300` and `focus:ring-blue-500` on an `<input>` do nothing, because the field has no border and no ring, and a checkbox with `text-blue-600` stays in the browser's color. One in thirteen public projects has such fields. So if the check is one of your tests, it can start to fail.
- It finds long texts that `truncate` does not cut off, because something around them [gets as wide as the text](docs/check.md), such as an item of a flex row without `min-w-0`. With short names all looks well, so this only shows with the first long one. The message names the element to change, the class that helps, and the screens if it is not on all. One in twenty public projects has such places. So if the check is one of your tests, it can start to fail.
- With Tailwind 4 it finds buttons, links and menus that [nobody sees on a phone](docs/check.md), because only a mouse brings them out, as in `opacity-0 group-hover:opacity-100`. With Tailwind 3 a tap did the same. The message names the class to add. One in fifteen public projects with Tailwind 4 has such places, most of them buttons that delete, edit or copy something. So if the check is one of your tests, it can start to fail.
- When `go4wind check` finds more than 20 problems, it says what most of them have in common, such as `41 of the 48 problems have one cause: the theme in input.css lacks the colors "muted", "border" and "card"`. In half of the public projects with that many, this explains more than 91% of them.
- In a workflow on GitHub, `go4wind check` and `go4wind -diff` show each problem at its line in the pull request, and a build that fails shows its error there. GitHub did that by itself only for Go files, and 95% of what `go4wind check` finds in public projects is in templates.
- With Tailwind 4, `go4wind -map` also works with `-minify`, `-optimize` and `-browsers`, and `SourceMap` in Go with `Minify` and the like. The source map says which rule of which file a part of the minified stylesheet comes from. The places in it are those from Tailwind's command. But they are also right with `-optimize`, and in a minified stylesheet behind a character such as `é`, where Tailwind's are off.
- On Windows, files that you write with `>` in PowerShell work, as in `'@import "tailwindcss";' > input.css`. They are in UTF-16. Tailwind's own command stops at such a stylesheet with an error such as "Invalid declaration", and finds no classes in such a page.
- Configs and plugins that compute a lot take less time. With all 14,001 Material Design Icons, a build takes 0.8 s with `addIconSelectors()` of `@iconify/tailwind`, which took 1.4, and 2.2 s with a class for each of them from `@egoist/tailwindcss-icons`, which took 3.7. There can be more of them too: up to about 100,000 icons as classes, where version 1.1 stopped at 40,000.

### Fixed

- The plugins for Vite and PostCSS stopped with an error when Bun runs the build itself (`bun --bun vite build`). Write the plugin file again with the new version for this and the next two.
- With Tailwind 3 in a Node build, plugins that come after `go4wind`'s now get the same nodes from it as from `tailwindcss`. Before, cssnano could drop another one of two equal declarations. A stylesheet also keeps the line ends of Windows now, and a bundler finds the file for `*background: url(…)` in an imported stylesheet.
- A warning from `go4wind` stopped a build with Angular.
- With Vite, a mistake such as a missing `}` stops the build also in a stylesheet that has nothing of Tailwind, as with `@tailwindcss/vite`.
- In Vite's dev server, a warning from `go4wind` came again after each save. Now it comes once.
- With Tailwind 4, `vite build --watch` built again and again after the first save if git doesn't ignore the output, for example because a Go program embeds it. That is so with `@tailwindcss/vite` too. Write the plugin file again for this.
- With Tailwind 4 and Vite 5 to 7, `vite build --watch` no longer noticed edits of the stylesheet when the project had got its first file of a kind that is new to Tailwind, such as `.templ`. That is so with `@tailwindcss/vite` too. Write the plugin file again for this.
- With Tailwind 3 in a Node build, the styles of a component, such as the `<style>` in a Vue file, can `@apply` the classes in the `@layer` rules of the main stylesheet, as with `tailwindcss`. Before, the build stopped and said that the class does not exist.
- With Tailwind 3 in Vite, a stylesheet that has `@tailwind` only in a comment went to the browser again after each save of a page. Now it stays as it is, as with `tailwindcss`.
- A front end that asks for Tailwind 4 in its `package.json` now gets that from the PostCSS plugin also when its stylesheet still has `@tailwind base`, a rule of Tailwind 3. So the CSS is the same as from `@tailwindcss/postcss`. To build such a stylesheet with Tailwind 3, name the config [in the plugin's options](docs/front-ends.md#in-a-node-build).
- With Tailwind 4 in a Node build, a word in the plugin's file could count as a class, such as `running` for `tailwindcss-animate` and `tw-animate-css`. The files that `go4wind` writes for these builds are left out of the search now.
- With Tailwind 3 in a Node build, the comment with Tailwind's licence had other spaces than from `tailwindcss` if the first comment in the stylesheet has no text. Then a tool that minifies the CSS after it, such as esbuild, could keep the comment.
- With Tailwind 3 in a Node build, some rules had other spaces and empty lines in front of them than from `tailwindcss`, if the build has a version of PostCSS before 8.5.19, as Next.js 14 and 15 do. A minified stylesheet doesn't show it.
- `go4windjs` builds with configs that use Node's `AsyncLocalStorage`, such as the one that Nuxt's module for Tailwind 3 writes. Functions given to `queueMicrotask()` and `process.nextTick()` run in the order of Node.
- Configs with rare JavaScript got other values than from Node, without an error: a regular expression or a function in a sum, such as `/a/ + 1`, one of JavaScript's own functions compared with itself, `arguments` as a text, half of a character such as `'\ud83d'`, and a name that is used above the line with its `let` or `const`. Now they get Node's, or `go4wind` says that it can't read them.
- `go4windjs` put items that count as equal in another order than Node when a config sorts from large to small with a minus sign, as in `sort((a, b) => -(a.size - b.size))`. The rules in the CSS could then be in another order. Random tests found it. And `go4wind` itself no longer stops at a list with 64 items or more and a function that is no real order, such as `(a, b) => a > b`.
- When the package `postcss` isn't installed, `go4windjs` gave other CSS than Tailwind for a plugin whose variants give a rule a new list of declarations, as in `rule.nodes = [...rule.nodes, other]`. Mostly only spaces differed. And a plugin that marks a rule, as in `rule.done = true`, stopped the build. Random tests found both.
- `go4windjs migrate` says so when it replaces a function that gives something else each time, such as a random color. The new config always has the same one.
- When a plugin asks `theme()` or `config()` for something that is not there, it gets its own default value back. It was a copy, so `go4windjs` gave other CSS for a plugin that compares it or changes it, and `go4wind` stopped at the change.
- A config that declares a name twice in the same place, as in `const a = 1; let a = 2`, stops the build and gets a message with the line, as in Node. Before, the second value counted.
- `go4wind` stopped at a function that a config declares in a block and calls after it.
- A plugin that asks for the other plugins of the project, with `config('plugins')`, got none, so rules could be missing. `fluid-tailwind` is one, and gives the same CSS with `go4windjs` now as with Tailwind. `config('corePlugins')` was missing too.
- With Tailwind 4, a plugin that makes a class for each value of `theme('borderWidth')`, `theme('opacity')` and the like stopped the build, because Tailwind has a function among these values. And so did `require("tailwindcss/lib/util/flattenColorPalette").default` in a config in TypeScript, as in the docs of Aceternity UI, with `go4wind`.
- What `resolveConfig()` gives a config shares its lists and objects with the config, as with Tailwind. So a change to one of them is in the other too. Before, it was a copy.
- `go4windjs` crashed at a config with a setting of `content` that is `undefined`, as in `content: { files, extract: undefined }`. And a function for the content that gives no text is an error now, as with Tailwind, where the stylesheet was empty.
- `go4windjs` sorted names with `localeCompare()` as in English when the system has another language, such as Danish, and with the option `numeric` it could put numbers that start with 0 in another order than Node. `toString(36)` gave other digits for very large numbers.
- With Tailwind 3, `-minify` wrote a few rare things in another way than Tailwind's command: selectors with a namespace, or with a comment or brackets at an attribute, addresses with a `^`, a wrong port or a number as the host, such as `http://127.1`, a few rules that `@apply` puts in one `@media` inside another, and SVG images with a path or a `transform` that isn't valid. Random tests found them. No public project that we tried has one.
- With Tailwind 4, a config or a plugin gave other CSS than with Tailwind's command, or stopped the build, where a value is of a kind that makes little sense there: a text in place of a list of sizes, `undefined` as the value of a class, `null` for a condition in `supports`, or a `sort` function for variants that doesn't always give a number. Trying values of all kinds in all places found them.
- With Tailwind 4, a config whose `plugins`, `presets` or `content` are of the wrong kind stops the build, as it does with Tailwind's command. An example is a preset that is `undefined`, because the config asks its file for a name that is not there. `go4wind` passed over some of these, and classes were missing. The name of a plugin in a config in JavaScript or TypeScript, as in `plugins: ["tailwindcss-animate"]`, is one of them. The message says to write `require("tailwindcss-animate")`. In a config in JSON, names are right.
- With Tailwind 4, `go4wind` stopped at some packages in a config in TypeScript and said that they have no default export. Now `x` in `import x from "tailwind-layouts"` is all that the package exports, as with Tailwind. Of 650 packages with plugins that we tried, 18 needed `go4windjs` for this.
- With Tailwind 3, `@apply` with a no-break space between two classes stopped the build and said that the class does not exist. Text that was copied from a web page can have such spaces. Now they separate the classes, as with `tailwindcss`, and `theme()`, colors, shadows and variants take them too. And `@supports (: grid)`, without a property, stops the build with a message, where Tailwind's command stops too.
- With Tailwind 3 and a browserslist config that asks for browsers from before 2013, `order` with `calc()`, as in `-order-[var(--place)]`, had another number in `-webkit-box-ordinal-group` than from Tailwind's command, and a `flex` without a value stopped the build. Random tests found both.
- When a page imports a package of the project itself that isn't there, because a tool such as sqlc has yet to write it, the warning said to add it with `go get`. Now it says to run that tool first, and the build doesn't wait for the `go` command.
- With Tailwind 3, a config that was written on Windows, with `content: ['.\\views\\**\\*.html']`, finds its pages on Linux and macOS too, as with `tailwindcss`. Before, the stylesheet had no classes there.
- Some rare things in configs and stylesheets for Tailwind 3 are as with `tailwindcss` now: a list as the path in `theme(['spacing', '1.5'])`, what a plugin gets from `config('content')` and `theme('')`, and `theme("spacing[1/2]")` in a stylesheet, which is an error and gave the value of `spacing[1]`. The comment `/* autoprefixer grid: on */` stops a build only where Internet Explorer needs something that `go4wind` can't write, and the message says what to do.
- In watch mode, an edit of the input CSS or the config that brings in other files, such as with a new `@source`, named all of these as changed. With `go4winddev`, open pages then loaded again, and now they only get the new styles.
- In development, a page with `go4winddev` stopped following your edits after its connection died without a word: behind the proxy of Vite or Browsersync when the app was restarted, and on a phone that changed its network. Behind the proxy of air before v1.64, new styles and errors never got to the page. Now they do.
- With Tailwind 4, watch mode and Node builds notice when a name in the stylesheet leads to another file, such as after an update of a package with pnpm. Until now they used the old file until the next edit of the stylesheet. And `go4wind -watch` says when the folder in `source(…)` is gone.
- In development with htmx 1 or 2 and `hx-boost` or `hx-push-url`, a page showed its old text after someone went back to it, if its template had changed. And with htmx and Turbo, the message about a mistake in the stylesheet went away with the next link.
- In watch mode, the reason why a stylesheet has no classes no longer counts pages that are gone.
- When a file was saved in the very moment in which watch mode looks at the files, it could also name others that nobody had touched, if they were only just written, as after a checkout. And a Go file that was removed in that moment could go unnoticed until the next save.
- When the messages of `go4wind -watch` go into a file of the project, as with `nohup`, each message was a change to that file and led to the next message, without end, as with Tailwind's own command. Only a name with `.log` at its end prevented it. Now `go4wind` sees that the change is its own message.
- With Tailwind 4, an app that writes to its SQLite database in the project no longer makes watch mode build the stylesheet each time, nor Vite update the page. Tailwind ignores `app.db`, but it scans `app.db-wal`, `app.db-shm` and `app.db-journal`, which SQLite keeps beside it, and takes words of the data for class names.
- With Tailwind 3, a mistake in a stylesheet that you import into a layer, as in `@import "./card.css" layer(components)`, is reported with the name of that file. It was `<css input>`. And an `@import` finds the stylesheet of a package whose `package.json` has an empty `style`.
- In a stylesheet that isn't in UTF-8, a character such as an `é` from an old editor becomes `�`, as with Tailwind's command. Browsers show it like that anyway.
- With Tailwind 4, some rare things in the files that a config or a plugin imports are as with Tailwind's command now: what `require()` gives in a file that Node runs for a config in TypeScript, `export *` from a file that is a text, and a list in the `exports` of a package with an empty name in it. Random tests found these.
- With Tailwind 3, a preset that is `false` no longer stops the build, as in `presets: [isProduction && preset]`.
- With Tailwind 3, a config or a plugin gets the same from the files that it imports as with Tailwind's command, in some rare cases too: a name that the other file doesn't export, which is `undefined` and was an error, `export { default as colors } from` a package, a package with a list in its `exports`, and files that change a value after they are imported. Random tests found these.
- On Windows, `go4wind` finds the same files as Tailwind for a few rare names: with a `?` in a content pattern without other wildcards, as in `./src/page?.html`, in a folder with brackets in its name that a `!` pattern leaves out, as in `!./src/(old)`, with a `\` in a `.gitignore`, and with a `/` behind the file in an `@import`.
- With Tailwind 3 in a Node build, all classes of the pages were missing if a text in quotes goes over two lines and ends in the line with `@tailwind utilities`. And with Tailwind 4, a `@utility` rule inside a `@custom-variant` stayed in the CSS. Random tests found both.
- With Tailwind 3, a config stopped the build with "contains itself" if it imports a file that exports an object by its name and also as the default, as in `export const colors = {…}; export default colors`. And `import tokens from "./tokens.cjs"` was `undefined` for a file that TypeScript compiled and that has no default export. Tailwind can use both with newer versions of Node, and now `go4wind` can too.
- With Tailwind 3, a content pattern that leaves out several folders with a `/` at the end, as in `!./src/{old/,generated/}`, had no effect. Now it leaves them out, as with `tailwindcss`. And `./src/*/(app)/*.tsx` found files in a folder `app`. It finds none now, as with `tailwindcss`: write `[(]app[)]` for a folder `(app)` after a wildcard.
- With Tailwind 4, a class such as `foo-[3px]/bar` was missing if a plugin makes `foo` twice with `matchUtilities()`, the first time with `type: []`. A random test found it.
- `go4wind` stopped at rare forms of types in a config in TypeScript: type arguments without a call, as in `const rem = toRem<string>`, or with a function in them, as in `Array<<T>(x: T) => T>`, a type such as `string[]` inside a template, and `x as number < 6`. It also stopped at `debugger`. And `go4windjs` runs configs with async generators now. Random tests found these.
- `go4wind -i in.css -oout.css`, without a space behind the `-o`, printed the stylesheet and wrote no file. Now it is an error that says so.
- A config that never ends stops the build with an error. With some, such as `while (!list.includes(name)) {}` and a long list, the build went on all the same.

## v1.1.0 (2026-12-25)

`go4wind init` writes the files for a first build. Most configs and plugins that needed the add-on `go4windjs` no longer do. Front ends with Tailwind 4 can get their CSS from `go4wind` in Vite, Next.js and other Node builds. An app can build its stylesheet by itself, and its components can merge classes. `go4wind -diff` says when a stylesheet is out of date. Builds take about half as long.

What works with version 1.0 goes on as it is, and the CSS stays the same, unless one of the fixes below is about it. With Tailwind 3, `-minify` puts the same rules into a smaller file. So if you keep that file in your repository, build it again with the new version. To update a project:

    go get -tool github.com/gav4you/go4wind/cmd/go4wind@v1.1.0

With the add-on, this updates both:

    go get -tool github.com/gav4you/go4wind/go4windjs/cmd/go4windjs@v1.1.0

### New

#### Start and build

- `go4wind init` [writes the files](README.md#start-a-project) that a project needs for its first build. If its pages load Tailwind with the [script for the browser](docs/moving.md#in-place-of-the-browser-script), the files get the settings and styles that the pages have for that. If the project has its setup in a folder such as `web`, it prints the command for that one.
- `go4wind -diff` says when a stylesheet that you keep in your repository is out of date, for example in CI. It writes nothing, names the classes that the file lacks and where they are used, and ends with status 1. `go4wind.Diff` does the same in a Go test. The documentation says [when to publish the stylesheet](docs/go.md#publish-the-stylesheet-or-not), and when not.
- When a stylesheet asks for classes and gets none, `go4wind` [says why](docs/command.md#when-no-classes-are-found). Mostly it runs in another folder than the one where the patterns for the pages start. Then it names that folder, and what to type there. Until now it wrote a stylesheet without classes and said nothing.
- Without a config, `go4wind -tailwind 3` scans all files that git doesn't ignore, as it does for Tailwind 4. Until now it wrote a stylesheet without classes, as Tailwind 3 does.
- Builds take less time, for the same output. A small project takes 11 to 15 ms instead of about 20, a large one with Tailwind 3 takes 0.2 s instead of 0.7, and one that scans minified scripts of up to 3.3 MB takes 2 s instead of 8, in half the memory. [The notes](NOTES.md#how-long-a-build-takes) have the details.
- With Tailwind 4, a long line with many brackets, such as the coordinates of a map, no longer takes the square of its length: 1 MB took minutes, as with Tailwind, and takes 0.2 s.
- With Tailwind 3, `-minify` gives the same file as that option of Tailwind's own command, byte for byte, and with the SVG images in it made smaller too. Version 1.0 only takes out white space and comments there, so the file is now often 5% to 20% smaller. [The notes](NOTES.md#the-minifier-for-tailwind-3) say how it is checked.
- `-browsers "chrome 99, safari 15.4"` makes the stylesheet work in [older browsers](docs/command.md#older-browsers) as well. With Tailwind 4 the colours of the theme are missing in Chrome before 111, and Tailwind's own command has no option for that.
- Source maps with Tailwind 4: `go4wind -map`, or `SourceMap: true` in Go. The developer tools of a browser then show which line of which file a style comes from. `go4winddev` can add them too.
- Messages about a mistake in a stylesheet for Tailwind 4 say where it is, for example `input.css:3:10: Cannot apply unknown utility class`. Warnings about CSS that is lost always name the line, also for what an `@apply` brings.
- With Tailwind 4, `go4wind` warns about the `@import` of a font that comes after `@import "tailwindcss"`. Browsers pass over it there, so the font is missing.
- When `go4wind` replaces a stylesheet that another version of Tailwind wrote, it says so. Then lines change that nobody touched, because each version writes some CSS in another way.

#### Configs and plugins

- `go4wind` reads configs and plugins that make their values with loops and functions, such as `.map()`, `Object.fromEntries()` and `.replace()`, still without a JavaScript engine. [This is what it reads](docs/config.md#what-it-reads-in-a-javascript-or-typescript-config). So `go4windjs migrate` keeps such code as it is.
- Many plugins from npm no longer need `go4windjs`: `go4wind` reads what TypeScript, Babel, SWC, esbuild, Rollup, webpack and other compilers write, and most plugins are published like that. This is so for both versions of Tailwind.
- `go4wind` has the functions of lodash that plugins and configs use, such as `merge` and `kebabCase`. So Franken UI and other plugins that import lodash no longer need `go4windjs`, and `go4windjs migrate` keeps such calls as they are.
- Plugins for icons work without Node or `go4windjs`: `@iconify/tailwind`, `@iconify/tailwind4` and `@egoist/tailwindcss-icons` with their icon sets, the plugin for Heroicons that Phoenix comes with, and your own that read a folder of SVG files. In watch mode, a new icon in the folder can be used at once. So do configs that read design tokens from files: `go4wind` knows `JSON`, `require.resolve()`, `import.meta`, and what Node's `fs`, `path` and `url` have for reading files. A config gets [the text of JSON, SVG and stylesheets](docs/limits.md#projects-you-dont-trust) only.
- When a plugin isn't there with Tailwind 4, the message names those that `go4wind` has itself, as with Tailwind 3.
- When `@apply` names a class that doesn't exist, the message also says [what the class needs](docs/config.md#your-own-css): a color in the theme, a plugin, another name, or `@utility` in place of a class of your own.
- `go4windjs` has what V8 gives to packages that ask which file calls them (`Error.prepareStackTrace`), and `paths` for `require.resolve()`.

#### Check class names

- `go4wind check` also says why a class that exists [is not in the stylesheet](docs/check.md#classes-that-tailwind-does-not-see): it is put together at run time, as in `"bg-" + color`, or it is in a page that no content pattern matches.
- `go4wind check` says [what the stylesheet lacks](docs/check.md) when a class is right and only needs a color, as `bg-muted` does, or a plugin, as `animate-in` does. In public projects that is more than half of the unknown classes. It also reports `prose` when the typography plugin isn't loaded.
- `go4wind check` reports [class names that daisyUI 5 dropped](docs/check.md), such as `form-control` and `input-bordered`, and says what to write in their place. More than half of the public Go projects with daisyUI 5 still have some. So if `go4wind check` is one of your tests, it can start to fail.
- When there are no classes to check, `go4wind check` says why and ends with status 2. Version 1.0 said "0 problems", so a test that looked in the wrong folder passed.
- `go4wind check -forbid "text-[*"` reports classes that exist and that you don't want, for [rules of your own](docs/check.md#rules-of-your-own). That page also says how to allow only the colors of your theme.
- With Tailwind 4, `go4wind check` also names a file that is no page and makes a large part of the stylesheet, such as daisyUI's plugin or its instructions for AI assistants, and gives [the line that leaves it out](docs/check.md).
- With Tailwind 3 and `tailwindcss-animate`, a class such as `duration-[500ms]` has no CSS, because the plugin has utilities of the same name. `go4wind check` now says so and what to write instead. Until now it called the class unknown.

#### In a Go app

- `go4wind.BuildText` builds a stylesheet for Tailwind 4 [inside a running app](docs/go.md#build-it-inside-your-app): when it starts, from the templates in its binary, or from pages in a database. An app that does so needs no generated file, and works after `go install`. It reads nothing from the disk: the stylesheets that yours imports can come from an `embed.FS`. Texts that would use up the memory are an error. [`examples/embedded`](examples/embedded) is a small app that uses it.
- Package `go4windmerge`, which [merges conflicting classes](docs/go.md#merge-conflicting-classes) while the app runs, so that a page's `p-4` replaces a component's `p-2`. It reads the app's own stylesheet, so it knows its theme, plugins and utilities, for both versions of Tailwind. `go4windhttp` has it for the stylesheet that it serves.
- `go4windhttp` can take over the address that an app's stylesheet has already, whatever the name of the file. Go's file server sends an embedded one in full for each page. Now [one line](docs/go.md#serve-it-from-a-go-web-app) changes that, and the pages stay as they are. The documentation has it for net/http and five other routers.
- `InputCSS` in `go4wind.Options` takes the input CSS as a text, for frameworks that [put it together themselves](docs/go.md#go-package). `go4wind -i -` reads it from standard input, as Tailwind's command does, and `-i` can also name a pipe.
- Components made with [gomponents](https://www.gomponents.com) are found when an app imports them from another Go module, [as those made with templ are](docs/go.md#component-libraries).
- The packages `go4windhttp`, `go4winddev`, `go4windmerge` and `go4windjs` have examples in their documentation.

#### In a Node build

- Tailwind 4 in [Vite](docs/front-ends.md#in-a-node-build), and in what is built on it, such as SvelteKit, Astro and Nuxt. `go4wind -vite-plugin` writes a plugin that takes the place of `@tailwindcss/vite`, with the same CSS, source maps and options, so the front end needs no npm package of Tailwind. A build with 300 stylesheets of components takes 1.7 s in place of 5.5.
- Tailwind 4 in [Node builds](docs/front-ends.md#in-a-node-build) with PostCSS, such as Next.js and webpack. The plugin that `go4wind -postcss-plugin` writes now also takes the place of `@tailwindcss/postcss`: the same CSS, source maps and options. Write the file again to get it. One from version 1.0 still works for Tailwind 3.
- The pipelines `postcss` and `next` for Tailwind 4 as well: `go4wind -pipeline next` writes the CSS of a Next.js production build, without Node.

#### Documentation

- The documentation has [pages of its own](README.md#documentation), so the README is short. New in it are a [Dockerfile and a GitHub workflow](docs/go.md#in-a-dockerfile-or-a-github-workflow) to copy, neither with a step for Node, and what can do [the other jobs of Node](docs/moving.md#what-else-node-did) in a Go project. There is also a [text for AI assistants](docs/check.md#for-ai-assistants), for a project's `AGENTS.md` or `CLAUDE.md`, that says how the stylesheet is made and checked. And it says [what changes](docs/moving.md#if-your-tailwind-was-older) when a project had an older Tailwind or daisyUI, and how to keep the old default font.

### Fixed

- With Tailwind 4, some stylesheets of a few lines used up all memory or took hours, and thousands of brackets inside each other could end the program. Both are [an error](docs/limits.md#known-limits) now.
- `-minify` and `-optimize` took minutes for some stylesheets of 200 KB, such as one with thousands of `@media` rules in a row. Now they take half a second at most, for the same output.
- With `-pipeline next`, rules inside one with a selector that not all browsers know, such as `::-moz-color-swatch`, could have other colors for older browsers than in Next.js.
- `go4wind check` gives far fewer false alarms. It [knows the classes](docs/check.md) that a project has from another Tailwind stylesheet or config, or from Tailwind, daisyUI or Bootstrap on a CDN, and it leaves out tests and bundled scripts. In 835 public projects it now reports 5,600 classes in place of 13,700, without those of daisyUI above. Of 200 of them, picked at random, 199 have no CSS anywhere in the project.
- It had no files to look at when the build only scans the Go files that templ generates.
- It said `0 problems` when it found no files with classes for Tailwind 4, and when a stylesheet for Tailwind 3 doesn't build, for example because `@apply` has a class that doesn't exist. Both are an error now, with the reason.
- It reported a class of your own as unknown when its rule starts with an escaped digit, as in `.\32 xl\:flex`, or has an escaped `&` in it. So it did with the rules of a page's `<style>` in more template languages, such as pongo2, GoHT, Vugu and Pug.
- It missed mistakes such as `text-smm` once the stylesheet was built, when a page has a class such as `[&_svg:not([class*='text-'])]:size-4`, as shadcn/ui's components do. Then it took all names with `text-` for the project's own.
- With `-strict` it called classes unknown that are only in the rule of another class, such as `dropdown-content` of daisyUI 5, which is in the one for `dropdown`.
- It took pieces of a regular expression that looks for classes, such as `class="(btn-[^"]+)"`, for classes.
- It missed classes such as `text-lg` when a theme has sizes, corners or shadows of its own in place of Tailwind's.
- It finds more of the other mistakes too: `font-old`, although that is a word, and one in a string with a single other class. Of 4,701 mistakes that were put into public projects it reports 98%, in place of 95%. And it no longer takes names of your own such as `trow` and `text-pending` for `grow` and `text-heading`.
- A config's import without a name, such as `import './env.js'`, was skipped without a word. Now that file is read too, and it is an error when it isn't there.
- A plugin that gives a function as a CSS value put a random number into the stylesheet. Now it is an error.
- In minified stylesheets, the last digit of a calculated colour, such as one from `oklch()`, could be another than Tailwind's. Now it is the one that Tailwind gives on a current Linux, on every system.
- Powers in a config, such as `1.25 ** -4 + 'rem'` in a type scale, have the last digit that Node 24 and newer give them. One in ten had that of older versions of Node: `0.40959999999999996rem` in place of `0.4096rem`.
- With Tailwind 3, a mistyped selector in a `@layer` or a plugin, such as `.card:hover:`, went into the stylesheet without a word. Now it is the error that Tailwind gives, and the message says where.
- With Tailwind 3, rules with several variants such as `@lg:max-md:` could be in another order than Tailwind's.
- With Tailwind 3, one class name in a page could hold up a build for many seconds, if its variant has a dozen rules inside each other. Now it takes a moment.
- With Tailwind 4 and mistakes in several imported stylesheets, the error is about the same one as in Tailwind.
- With Tailwind 4, a config or plugin that imports a file which passes on what others export, as `export * from "./colors.cjs"` does, got other values than in Node. So did `import * as colors from "tailwindcss/colors"`.
- `null` in a JSON file that a config imports was read as `undefined`.
- On Windows, a path that begins with a slash starts at the root of the drive, as in Node. Until now a content pattern such as `/pages/*.html` found the files in the project's own `pages`, and `go4windjs` stopped at `createRequire('/')`, which some npm packages have.
- `process.cwd()` and `path.resolve()` in a config give the folder where a Node build runs, also when its `command` starts `go4wind` in another one, such as `go -C ../backend tool go4wind`. And the path has no symbolic links in it, as in Node.
- A plugin that is an `async` function was refused. Now `go4wind` runs it like any other, unless it gets to an `await`.
- A config that computes a lot was refused after 20 million steps. Now it can take five times as many, and one that never ends needs less memory.
- `require('x')` of a package that has its plugin as `exports.default` gave that plugin. In Node it gives all exports, and Tailwind adds nothing for those until the config says `require('x').default`. Now `go4wind` does the same, with a warning.
- When a config changes an object after it gave that to `plugin()`, the change was lost, and with it the classes that need it. Tailwind reads the object later, and now `go4wind` does too.
- `Node.SetSelectors`, for plugins written in Go, puts between the selectors what PostCSS puts there. Until now that was a comma and a space, also for a rule without a space before its brace.

## v1.0.0 (2026-12-25)

The first release of go4wind: Tailwind CSS 3.4.19 and 4.3.5, written in Go for Go developers. It needs no Node, JavaScript engine, cgo or wasm, and has no dependencies. The same config, classes and input CSS give the stylesheet that Tailwind itself writes, byte for byte, apart from the [known limits](docs/limits.md#known-limits).

    go install github.com/gav4you/go4wind/cmd/go4wind@v1.0.0

The [README](README.md) shows how to use it, and says [what stays the same](README.md#versions) in all releases of version 1.

### What's in it

- The `go4wind` command, for Tailwind 3 and 4. It works out [which one](docs/config.md#tailwind-3-or-4) a project uses, and says why. It takes the options of Tailwind's own commands, so a project [only changes the name](docs/moving.md#in-place-of-tailwinds-command) in its Makefile or scripts.
- Package `go4wind`, to build the stylesheet from Go or `go:generate`.
- For Tailwind 3, it reads the project's own `tailwind.config.js` or `.ts` in Go. The config can also be JSON or a Go value.
- For [Tailwind 4](docs/config.md#tailwind-4), it reads the stylesheet with `@import "tailwindcss"` and the config in it, and finds the files to scan by itself. Unlike Tailwind, it leaves out [what Go puts into a project](docs/moving.md#in-place-of-tailwinds-command), such as compiled programs.
- `-minify` for production. With Tailwind 4 it gives the same file as that option of Tailwind's own command, and so does `-optimize`.
- Warnings about CSS that is lost. The minifier leaves out what is not valid, such as `color: var(...)`, and the declarations before it in the same rule, as Tailwind's own does. `go4wind` says what that is, and where. With Tailwind 4, it also says when a missing `)` takes the rest of a file along.
- Three pipelines for Tailwind 3: `cli` matches the `tailwindcss` command, `postcss` is plain Tailwind output for a bundler, and `next` is minified the way a Next 16 production build does it.
- It [runs nothing from the project](docs/limits.md#projects-you-dont-trust) that it builds, and writes only the stylesheet. So harmful code in a config or a plugin does nothing.
- Scanning of any text file for class names with Tailwind's own rules, templ and Go files included.
- Styles for templ components that an app imports from other Go packages, with [nothing to set up](docs/go.md#component-libraries).
- One build for a Go back end and its Node front ends (React, Vue, Svelte, Astro or plain JavaScript), so that both share a theme and a stylesheet: `-frontend web`. [`examples/mixed`](examples/mixed) is a small app that uses it.
- Your own CSS: `@layer` blocks, `@apply`, and `@import` of other files and of packages in `node_modules`.
- Watch mode: `go4wind -watch`, or `go4wind.Watch` from Go, updates the stylesheet each time a file is saved. It redoes only what changed, and gives the same result as a new build, byte for byte.
- `go4wind check`, and `go4wind.Check` for your tests: they find misspelled and unknown classes in your templates and code, and [suggest the right one](docs/check.md).
- [Common plugins](docs/config.md#plugins), without installing them. For both versions of Tailwind: `@tailwindcss/forms` 0.5.11, `@tailwindcss/typography` 0.5.20, `@tailwindcss/aspect-ratio` 0.4.2, `@tailwindcss/container-queries` 0.1.1, `tailwindcss-animate` 1.0.7, and `daisyui`, 4.12.24 for version 3 and 5.8.3 for version 4. For version 3 also `flowbite/plugin` 2.5.2, `tailwind-scrollbar` 3.1.0, `tailwindcss-rtl` 0.9.0 and `@tailwindcss/line-clamp` 0.4.4.
- `go4windjs`, an optional add-on for configs that run code and for other JavaScript plugins, for both versions of Tailwind. Its JavaScript engine is written in Go. It is a Go module of its own, so everything else has no dependencies.
- `go4windjs migrate`, which rewrites such a config for Tailwind 3 once, so that `go4wind` can read it.
- Package `go4windhttp`, which [serves the stylesheet from a Go web app](docs/go.md#serve-it-from-a-go-web-app): out of the binary in production, and following your edits in development.
- A guide for [Hugo sites](examples/hugo), with a small site: `go4wind` runs beside `hugo server`, so Tailwind 3 and 4 and most themes made with them need no Node.
- For a front end that is built with Node: a PostCSS plugin that takes the place of `tailwindcss` and gets the CSS from `go4wind`, with the same config. `go4wind -postcss-plugin` writes it.
- `twdiff`, a command that compares two stylesheets rule by rule.

It is under the Apache License 2.0, except the minifier in `internal/lightningcss/`, which stays under the Mozilla Public License 2.0.

### How it was checked

The tests compare its CSS with what the real tools write, byte for byte:

- every class and variant in the default themes of Tailwind 3 and 4, and tens of thousands of unusual ones;
- the stylesheets in Tailwind's own tests;
- small projects with all kinds of configs, imports and plugins, every class of daisyUI 4 and 5, and the themes in Hugo's list that are made with Tailwind;
- the minifier, with Bootstrap, Pico, Open Props, Bulma and the tests of lightningcss;
- every night, the stylesheets of 896 public Go projects, and new random projects, stylesheets and class names.

[The notes](NOTES.md#how-it-is-checked) have the numbers, and say what still differs.

`go4wind check` was tried on published projects, 12 with Tailwind 3 and 27 with Tailwind 4. It reported 97% of 16,058 typing errors put into them, one at a time, and no false alarm was found in these 39. Other projects can have some: on 835 public Go projects, over half of its reports were about classes that a project has from somewhere else, such as a second stylesheet, Tailwind's own script in a page, or a bundled script. `-css` names more stylesheets, and `-ignore` classes not to report.

### Before you use it

- `go4wind` stops with an error at a config or a plugin that runs code, such as `.map()`, and says where. The add-on `go4windjs` builds with it, or rewrites it for `go4wind`. [This page](docs/config.md#config-for-tailwind-3) says what works.
- With Tailwind 4, `cli` is the only pipeline, and Node builds can't use `go4wind` yet.
- The [known limits](docs/limits.md#known-limits) have the full list.
