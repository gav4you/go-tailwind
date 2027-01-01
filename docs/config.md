# Config and plugins

[All pages](../README.md#documentation)

## Tailwind 3 or 4

One `go4wind` builds for both. It works out which version a project uses, and says so:

    $ go4wind -i input.css -o static/app.css
    go4wind: Tailwind 4, because input.css has @import "tailwindcss"
    go4wind: 12 files, 345 candidates. Done in 24ms

The input CSS tells it, or a stylesheet that it imports. The first of these that is there counts:

| In the stylesheet | Tailwind |
|---|---|
| `@import "tailwindcss"`, or its `theme` or `preflight` | 4 |
| `@tailwind base`, or `@import "tailwindcss/base"` | 3 |
| Something else that only Tailwind 4 has, such as `@theme`, `@utility` or `@import "tailwindcss/utilities" layer(utilities)` | 4 |
| `@layer base`, `@layer components` or `@layer utilities`, but nothing that loads Tailwind: Tailwind 3 stops there | 4 |
| None of these, but the project's `package.json` asks for `tailwindcss` 4 (from version 1.2 on) | 4 |
| None of these | 3 |

Without an input CSS it is 3 if there is a [config](#config-for-tailwind-3), or a `package.json` that asks for `tailwindcss` 3, or if you use an option that is only for Tailwind 3, such as `-content`, or the pipeline `postcss` or `next`. Otherwise it is 4.

- To choose the version yourself, use `-tailwind 3` or `-tailwind 4` (`Version` in Go).
- [Watch mode](command.md#watch-mode), the [Go package](go.md#go-package), the [web server packages](go.md#serve-it-from-a-go-web-app) and [Node front ends](front-ends.md#a-go-back-end-with-a-node-front-end) work with both versions, and choose in the same way. When you move a project to Tailwind 4 while `go4wind -watch` runs, it changes over when you save the stylesheet.
- Tailwind 4 uses a `tailwind.config.js` only if the stylesheet names it, with `@config "./tailwind.config.js";`. `go4wind` warns about one that is still there from Tailwind 3 and not used.

## Tailwind 4

A stylesheet for Tailwind 4 has its config in it:

```css
@import "tailwindcss";

@theme {
  --color-brand: #663399;
}
```

    go4wind -i input.css -o static/app.css

- It scans all files in the current folder that git doesn't ignore, `.templ` and `.go` files too, and the [component libraries](go.md#component-libraries) that these import. `-cwd` names another folder. The stylesheet can add files with `@source "./node_modules/ui";` and leave files out with `@source not "./docs";`. What Go puts into a project is left out anyway: compiled programs, go4wind's own source in `vendor`, and Go's caches, which a CI job can have there. They are full of class names that no page uses.
- If git doesn't ignore the file that `go4wind` writes, leave it out too, with `@source not "./static/app.css";`. Otherwise the variables of the theme that are in it stay in it, also when nothing else uses them any more. A source map in a file of its own has to stay out as well, because the names of hundreds of classes are in it. Tailwind's own command reads both files too.
- `@import` finds files of the project, and packages in `node_modules`. From version 1.2 on, the two packages that themes of [shadcn/ui](https://ui.shadcn.com) import don't have to be there: `tw-animate-css` 1.5.0 and `shadcn/tailwind.css` 4.24.1 are part of go4wind. If your project has its own, it gets that. The stylesheet of any other package works without Node too: put the file next to yours, and import it by its path, such as `@import "./swiper.css";`. That of a Go module works [by its path in Go](go.md#the-stylesheet-of-a-library).
- `@plugin` knows Tailwind's own plugins `@tailwindcss/typography`, `@tailwindcss/forms`, `@tailwindcss/aspect-ratio` and `@tailwindcss/container-queries`, `tailwindcss-animate`, and [daisyUI](https://daisyui.com) 5.8.3 with `daisyui` and `daisyui/theme`, all with their options, and from version 1.2 on [`tailwindcss-rtl`](#right-to-left). They are written in Go and don't have to be installed. From version 1.2 on, a project that has [another version](#another-version-of-a-plugin) of one gets that. From Go, `tailwind4.RegisterPlugin` adds others.
- The files `daisyui.mjs` and `daisyui-theme.mjs`, which projects without Node download, work as well: `@plugin "./daisyui.mjs"` uses the daisyUI that is part of go4wind. From version 1.2 on, it uses the file if that has [another version](#another-version-of-a-plugin). The files don't even have to be there, but then there is a warning. If they are there, add `@source not "./daisyui{,*}.mjs";`. Otherwise all the class names in them count as used, as with Tailwind's own command, and a page with one button gets 355 KB of CSS in place of 22.
- `@plugin` and `@config` can also name a package, or a file in JavaScript, TypeScript or JSON, if it is [plain enough to read](#what-it-reads-in-a-javascript-or-typescript-config). The plugin of [Flowbite](https://flowbite.com) is: `@plugin "flowbite/plugin"` when it is installed, or `@plugin "./flowbite.js"` with a copy of its `plugin.js` in the project. One that runs more code stops with an error. [`go4windjs`](#configs-that-run-code) builds with those.
- From version 1.2 on, `@import "go4wind/extra.css";` below Tailwind's import switches on [more classes](extra-classes.md), for CSS that Tailwind has no class for: `rounded-inherit`, `pb-safe` for the bar of a phone, `spin-button-none` for a number field without arrows.
- From version 1.2 on, `@import "go4wind/typography.css";` has [a look for long texts](typography.md), with the classes of Tailwind's typography plugin and made for version 4.
- From version 1.2 on, `@import "go4wind/theme.css";` lets [the theme](themes.md) do more than Tailwind's, such as leave out classes that nobody should use.
- From version 1.2 on, `@import "go4wind/fixes.css";` [corrects 43 mistakes of Tailwind](fixes.md) that people have reported and that its newest release still has.
- From version 1.2 on, `@scope (.app) { @import "go4wind/preflight.css"; }` keeps Tailwind's base styles to [a part of the page](#base-styles-for-a-part-of-the-page).
- For production, `-minify` makes the file small. It also rewrites nesting and other new CSS for all browsers that Tailwind supports, with vendor prefixes. `-optimize` only does the rewriting, for a stylesheet that is [in git](go.md#publish-the-stylesheet-or-not). Both match the same options of Tailwind's own command.

## Config for Tailwind 3

Version 4 has its config [in the stylesheet](#tailwind-4), and can read these files too, with `@config`.

No Node is needed, neither to set a project up nor to build it. The config can be any of these:

- **The project's own file:** `tailwind.config.js`, `.cjs`, `.mjs`, `.ts`, `.cts` or `.mts`, unchanged. `go4wind` finds it in the current folder; `-c`, or `@config` in the input CSS, names another one.
- **JSON:** the same keys in `tailwind.config.json`, with plugins by name.

      {
        "content": ["./views/**/*.templ"],
        "theme": { "extend": { "colors": { "brand": "#0f766e" } } },
        "plugins": ["@tailwindcss/forms", ["@tailwindcss/typography", { "className": "wysiwyg" }]]
      }

- **A Go value:** `Options.Config`, with Go functions where a config file has functions ([example](../tailwind/example_test.go)).
- **Nothing:** Tailwind's default theme. It then scans all files in the current folder that git doesn't ignore, as with Tailwind 4, unless `-content "./**/*.templ,./**/*.go"` names others.

## What it reads in a JavaScript or TypeScript config

The file is read in Go. There is no JavaScript engine; the reader knows the part of JavaScript that configs are normally written with:

- values, variables, spreads, template strings, conditions, TypeScript types, and functions, for theme sections, colours and plugins written in the config;
- what makes values out of others: loops, regular expressions, `Map`, `Set` and `JSON`, and the functions of lists, objects, texts and numbers, such as `.map()`, `Object.fromEntries()`, `.replace()` and `.toFixed()`;
- presets, and `import` or `require` of other files, JSON, installed packages, `tailwindcss/colors`, `tailwindcss/defaultTheme` and `tailwindcss/plugin`;
- what plugins for icons and configs with design tokens need of Node: `readFileSync()`, `readdirSync()`, `existsSync()` and `statSync()` from `fs`, `path`, file URLs, `require.resolve()` and `import.meta`;
- from version 1.2 on, functions for the content: `content.transform`, for example to make HTML of Markdown first, `content.extract`, and the `extractors` of Tailwind 2;
- from version 1.2 on, plugins that change the theme, as in `theme('borderRadius').card = '12px'`, the values of their utilities, the safelist, the blocklist or the dark mode;
- from version 1.2 on, classes, constructor functions, generators and `Proxy`, and so the packages for colors that are made of them, such as [chroma-js](https://github.com/gka/chroma.js), [color](https://github.com/Qix-/color), [colord](https://github.com/omgovich/colord), [polished](https://github.com/styled-components/polished) and [tinycolor2](https://github.com/bgrins/TinyColor);
- most functions of [lodash](https://lodash.com) 4 that plugins use, such as `merge`, `mapValues` and `kebabCase`. They are in `go4wind`, so lodash doesn't have to be installed. From version 1.2 on, a plugin can also have lodash inside its own file, as in [Fumadocs](https://fumadocs.dev) 16.4 to 16.6;
- from version 1.2 on, the time as a number and random numbers, from `Date.now()`, `performance.now()` and `Math.random()`. A stylesheet with such a value in it is another one at each build, as with Node;
- from version 1.2 on, what plugins do with [PostCSS](https://postcss.org/api/) 8, [postcss-js](https://github.com/postcss/postcss-js) and [postcss-selector-parser](https://github.com/postcss/postcss-selector-parser) to change stylesheets and selectors, such as `walkRules()`, `append()`, `rule.nodes.filter()` and `processSync()`. A config can also run a plugin for PostCSS on styles of its own, with `postcss([plugin]).process(css).css`. These three don't have to be installed either;
- what compilers make of all that. Most plugins on npm are written by one, such as TypeScript, Babel, SWC, esbuild, Rollup or webpack.

Anything else stops with an error that says where, never with wrong CSS. That is code with other parts of Node, `await`, dates, and libraries that need these:

    go4wind: tailwind.config.js:7:19: new Date() can't be read without a JavaScript engine

Build it with [`go4windjs`](#configs-that-run-code), or have it [write those values out](moving.md#rewrite-a-config-that-runs-code).

A stylesheet is there for everyone to read, so a config doesn't get all that it asks for. Of the environment it is only `process.env.NODE_ENV`, because another variable could be a password. One that is set stops the build, also when `dotenv` has it from a file. From version 1.2 on, one that isn't set is `undefined`, as in Node, and a few that say how programs run, such as `CI` and `NO_COLOR`, are open too. And of files it is only the text of JSON, SVG and stylesheets.

## Configs that run code

`go4windjs` is `go4wind` with a JavaScript engine that is written in Go as well ([goja](https://github.com/dop251/goja), with [esbuild](https://github.com/evanw/esbuild) for TypeScript). It takes the same options, still needs no Node, and runs the whole config: all of JavaScript, the parts of Node below, and the plugins and other packages that it imports. With Tailwind 4 it does so for what `@plugin` and `@config` name.

    go get -tool github.com/gav4you/go4wind/go4windjs/cmd/go4windjs@latest
    go tool go4windjs -i input.css -o static/app.css

From Go, it is one option for each version of Tailwind:

    res, err := go4wind.Build(go4wind.Options{
        ReadConfig: go4windjs.ReadConfig, // for Tailwind 3
        LoadModule: go4windjs.LoadModule, // for Tailwind 4
        Input:      "input.css",
    })

It is a module of its own, so that go4wind itself has no dependencies. It needs Go 1.26 or later. An older `go` command gets that by itself, but not in Go's Docker images, so there it has to be `FROM golang:1.26` or later.

- **Packages** come from `node_modules`, however they got there; npm is not needed to build. `tailwindcss` and the plugins below don't have to be installed.
- **What a config can use of Node:** files, paths, URLs, the environment, `Buffer`, `events`, `assert` and hashes. Other parts of Node, such as starting programs or the network, are an error when they are used.
- **Checked against real Tailwind 3:** the CSS is the same, byte for byte, for every class of 43 popular plugins and for the configs of 143 public npm packages.
- **Checked against real Tailwind 4:** it is the same for every class of 52 plugins from npm, daisyUI 5, flowbite and iconify among them. 26 more stop with an error in both, because they are only for Tailwind 3. How all this was checked, and what differs from Node, is in [NOTES.md](../NOTES.md#configs-that-run-code).

## Plugins

These are part of go4wind and don't have to be installed. They are used when the config has them, or with `-plugins`:

| Plugin | Same as version |
|---|---|
| `@tailwindcss/aspect-ratio` | 0.4.2 |
| `@tailwindcss/container-queries` | 0.1.1 |
| `@tailwindcss/forms` | 0.5.11 |
| `@tailwindcss/line-clamp` | 0.4.4, but you can take it out of the config: Tailwind has had it built in since 3.3 |
| `@tailwindcss/typography` | 0.5.20. From version 1.2 on, Tailwind 4 can have [a stylesheet](typography.md) in its place |
| `daisyui` | 4.12.24, the one for Tailwind 3 ([Tailwind 4](#tailwind-4) has 5.8.3) |
| `flowbite/plugin` | 2.5.2, or whichever version is installed |
| `tailwind-scrollbar` | 3.1.0 |
| `tailwindcss-animate` | 1.0.7 |
| `tailwindcss-rtl` | 1.0.0, from version 1.2 on with Tailwind 4 too. Before that it was 0.9.0 ([what changes](#right-to-left)) |

Their options stay where they are: those of daisyUI are in the config under `daisyui`, also in JSON. There is a warning when daisyUI leaves out a theme because it doesn't know the name or can't read a colour.

A config for [Flowbite](https://flowbite.com) also has `./node_modules/flowbite/**/*.js` in its `content`, for the classes in Flowbite's scripts. `go4wind` knows these classes, so the page can load the script from somewhere else, and the package doesn't have to be there.

Plugins written in the config work too, and so do those installed from npm whose code [`go4wind` can read](#what-it-reads-in-a-javascript-or-typescript-config): 70 of the 109 for Tailwind 3 that we tried, and 100 from version 1.2 on. Those for icons are among them, such as `@iconify/tailwind`, `@iconify/tailwind4` and `@egoist/tailwindcss-icons` with the icon sets of [Iconify](https://iconify.design), and the plugin for Heroicons that Phoenix comes with. Others need [`go4windjs`](#configs-that-run-code). From Go, a plugin is a `tailwind.Plugin`.

### Plugins from npm

A plugin that isn't in the table has to be in `node_modules`, or from version 1.2 on where [Yarn without that folder](front-ends.md#in-a-node-build) has it. `npm install tailwindcss-animated` puts it there, and so do two lines without npm:

    mkdir -p node_modules/tailwindcss-animated
    curl -fsSL https://registry.npmjs.org/tailwindcss-animated/-/tailwindcss-animated-2.1.0.tgz | tar -xz --strip-components 1 -C node_modules/tailwindcss-animated

For a name with a `/` the file has only its second half: `https://registry.npmjs.org/@catppuccin/tailwindcss/-/tailwindcss-1.0.0.tgz`. If the plugin needs another package, the build names it, and you get that in the same way. Four in five need none. Keep these folders in your repository, so that every build has the same versions.

### Another version of a plugin

Plugins change their styles now and then, in small releases too. So from version 1.2 on, a project that has another version of one of these plugins gets the one that it has: the package in `node_modules`, or the file `daisyui.mjs`. Its pages look as they do with Tailwind's own command, and stay like that until you update the plugin.

For that, `go4wind` reads the plugin's code. We tried it with 214 versions of these plugins for Tailwind 3 and 342 for Tailwind 4. Where Tailwind's own command works with one, the CSS is the same, byte for byte. If `go4wind` can't read the code, such as after a change of yours, it uses its own version and says so, and [`go4windjs`](#configs-that-run-code) can run it.

A build with a daisyUI before 4.3 takes up to a second, because its code works out all colours each time. With Tailwind's own command it is one to three. In [watch mode](command.md#watch-mode) that is only the first build, and one after a change of the config.

`go4wind` still uses its own for a plugin that is in `package.json` and not installed, and for the names in a JSON config and in `-plugins`. Version 1.1 does so for all of them. There is a warning when `package.json` has another major version.

Let a plugin for icons draw only those that your pages have. `addDynamicIconSelectors()` of `@iconify/tailwind` does that for classes such as `icon-[mdi--home]`, and `dynamicIconsPlugin()` of `@egoist/tailwindcss-icons` for `i-[mdi--home]`. `addIconSelectors()` and `iconsPlugin()` draw whole sets when the config loads, and a set with more than ten thousand icons takes `go4wind` a second or two.

### Right to left

[`tailwindcss-rtl`](https://github.com/20lives/tailwindcss-rtl) is for pages in Hebrew, Arabic and other languages that are written from right to left. Its classes say `start` and `end` in place of left and right, so the same page works in both directions. All that it needs is `dir="rtl"` on the `<html>` element.

Tailwind has most of these classes itself by now, such as `ms-4`, `text-start` and `float-end`. The plugin adds those that it lacks:

| Classes | What they do |
|---|---|
| `origin-start`, `origin-top-end` | where a transform starts from |
| `bg-start`, `bg-bottom-end` | where the background image is |
| `translate-s-4`, `translate-e-full` | move an element towards the start or the end, such as the knob of a switch |
| `space-s-4`, `divide-s-2`, `rounded-ts-lg` | space and lines between elements in a row, and the round corner at the top where a line starts |

With the option `forms`, the arrow of a `<select>` from `@tailwindcss/forms` is on the left in these pages. The plugin has to come after that one: `@plugin "tailwindcss-rtl" { forms: true; }`, or `require('tailwindcss-rtl')({ forms: true })` in a config.

**Version 1.2 has the plugin's version 1.0.0 in place of 0.9.0, and the CSS of its classes is another one.** That is for projects that use the plugin without having it in `node_modules`. All of their classes are still there:

- The selectors no longer begin with `[dir="rtl"]` or `[dir="ltr"]`. So `md:text-center` now wins against `text-start`, which it did not, and a page from left to right needs no `dir` any more.
- Values in brackets and a minus work for all classes where they make sense, as in `space-s-[3px]` and `-space-s-4`.
- `origin-start` and the others that depend on `dir` need Chrome 120, Safari 16.4 or Firefox 49. In older browsers they do what they do in a page from left to right. With the pipeline `next` they go by the language, such as `lang="he"`, and not by `dir`, because that is what a build of Next makes of them.

A project that has 0.9.0 installed [keeps it](#another-version-of-a-plugin). To stay with it without npm, put it there:

    mkdir -p node_modules/tailwindcss-rtl
    curl -fsSL https://registry.npmjs.org/tailwindcss-rtl/-/tailwindcss-rtl-0.9.0.tgz | tar -xz --strip-components 1 -C node_modules/tailwindcss-rtl

That works for a config in JavaScript or TypeScript with Tailwind 3. For Tailwind 4 there is only 1.0.0.

### Base styles for a part of the page

Tailwind's base styles are for the whole page. Next to other styles, or in a page that isn't yours, they should often stay in one part of it. From version 1.2 on, a stylesheet for Tailwind 4 can say which part that is:

```css
@import "tailwindcss";
@scope (.app) {
  @import "go4wind/preflight.css";
}
```

An element with the class `app` and all that is in it gets the base styles. The rest of the page stays as it was, because `@import "tailwindcss"` leaves them out then. Tailwind's classes work everywhere, inside and outside.

| The base styles are for | What to write |
|---|---|
| One part of the page, or several | `@scope (.app)`, `@scope (.app, #menu)` |
| That, but not for a text from an editor in it | `@scope (.app) to (.text)` |
| All of the page but one part | `@scope to (.old)` |
| The same, and for something new in the old part | `@scope (:root, .app) to (.old)` |

- **All browsers that Tailwind is for** understand it. `go4wind` writes plain selectors, such as `h1:where(.app, .app *)`, which are no stronger than Tailwind's own. So a class still wins against them.
- **The font and the line height** of the page are on the element with the class `app` now. What is in it gets them from there, also the text in `.text`.
- **What a script puts at the end of the `<body>`,** such as a dialog or a menu, isn't in that part. Give it the class too.
- **With [the corrections of Tailwind's mistakes](fixes.md)** that part gets the corrected base styles.
- **`@tailwindcss/forms`** has base styles of its own. With `@plugin "@tailwindcss/forms" { strategy: "class"; }` only fields with a class such as `form-input` get them.
- **Other tools:** npm's Tailwind stops at the import, and so does its plugin for Prettier. Tailwind's extension for Visual Studio Code goes on offering all classes.

`go4wind` also builds with [tailwindcss-scoped-preflight](https://github.com/Roman86/tailwindcss-scoped-preflight), a plugin for this, with Tailwind 3 and 4. And with Tailwind 3, a plugin in the config can do it. The file with the base styles is a part of go4wind, so nothing has to be installed:

```js
const fs = require('fs')
const postcss = require('postcss')

const scope = (selector) => (['html', ':host', 'body'].includes(selector) ? '.app' : `.app ${selector}`)

module.exports = {
  content: ['./views/**/*.html'],
  corePlugins: { preflight: false },
  plugins: [
    ({ addBase }) => {
      const base = postcss.parse(fs.readFileSync(require.resolve('tailwindcss/lib/css/preflight.css'), 'utf8'))
      base.walkRules((rule) => { rule.selectors = rule.selectors.map(scope) })
      addBase(base)
    },
  ],
}
```

## Your own CSS

The input CSS can hold your own styles in `@layer base`, `@layer components` and `@layer utilities`. With Tailwind 3, classes in the last two work with variants (`md:btn`) and `@apply`, and only those you use come out. With Tailwind 4, that takes `@utility btn { … }`, and all that is in a `@layer` comes out.

**With Tailwind 4, put each rule into a layer.** All of Tailwind's classes are in one, and in every browser a rule in no layer wins against all rules in layers, wherever it stands and however short its selector is:

```css
@import "tailwindcss";

* { margin: 0; padding: 0; }     /* no p-4 and no mt-2 has an effect */
a { color: #0a7; }               /* no text-white on a link */
.card { padding: 1rem; }         /* no p-8 and no md:p-8 next to card */
```

In a layer, the classes win:

```css
@layer base {
  a { color: #0a7; }
}
@layer components {
  .card { padding: 1rem; }
}
```

Put rules for elements into `base` and those for your own classes into `components`. Do so with all of them at once, because `a { … }` in no layer also wins against `.button` in one. For a stylesheet that you import, write `@import "./more.css" layer(components);`. Tailwind already sets the margins and the padding of all elements to 0, so the rule for `*` can go.

If daisyUI has the class too, its own rule would win against yours in `components`. So write `@layer utilities.own { .card { padding: 1rem; } }`: there your rule wins against daisyUI's, and `p-8` still wins against yours. With [`@import "go4wind/fixes.css";`](fixes.md) from version 1.2 on you don't need that, because daisyUI's rules are in `components` then too, in front of yours.

From version 1.2 on, [`go4wind check`](check.md) names the rules in no layer that take the effect from a class on your pages, and the layer for each. A build warns when a rule for `*` does it. A stylesheet that your pages link besides this one wins in the same way, and the check doesn't look at that one. [This is what to do](#next-to-another-stylesheet).

When `@apply` names a class that doesn't exist, the message says what the class needs: a color in the theme, a plugin, another name, or `@utility`:

    input.css:7:10: Cannot apply unknown utility class `btn`. In Tailwind 4 `@apply` only takes utilities: write `.btn { … }` as `@utility btn { … }`

It can also `@import` other CSS files, and packages from `node_modules`. Their styles are in the output, as with the `tailwindcss` command. Only the pipelines `postcss` and `next` for Tailwind 3 leave the `@import` for a bundler and print a warning, unless there is `-inline-imports` (`InlineImports: true` in Go). That is like `postcss-import` before `tailwindcss` in a PostCSS config.

Put the `@import url("https://…")` of a font at the top, above `@import "tailwindcss"` or `@tailwind base`. Browsers pass over it when other rules come before it. `go4wind` warns about that, with Tailwind 4 from version 1.2 on.

End each `@import` with a semicolon. Without one, it goes on with the rule after it, and browsers pass over all that it imports. After `@import "tailwindcss"` that is all of Tailwind's CSS, so the page has no styles. From version 1.2 on, `go4wind` warns about that too, also with Tailwind 3.

## Common surprises with Tailwind 4

People have reported these to Tailwind. `go4wind` writes the same CSS, so they are the same here. One line in your stylesheet, below `@import "tailwindcss";`, turns each of them around, and the classes on an element still win against it:

| What you see | What to write |
|---|---|
| A `<dialog>` opens in the upper left corner | `@layer base { dialog { margin: auto; } }` |
| Text fields are see-through, so they aren't white on a colored page | `@layer base { input, select, textarea { background-color: revert; } }` |
| A web component, here `<my-box>`, has no margin, padding or border, although it sets them with `:host` | `@layer base { my-box { margin: revert-layer; padding: revert-layer; border: revert-layer; } }` |
| `hover:` does nothing on some laptops that can also be a tablet, although they have a mouse | `@custom-variant hover (&:hover);` |

- **Something with `popover`** opens in the corner too. Give it `m-auto` if it belongs in the middle.
- **`background-color: revert`** is the browser's own color for each kind of field, as with Tailwind 3. On a page with `color-scheme: dark` it is a dark one. An `<input type="submit">` gets the browser's gray, unless it has a class such as `bg-white`.
- **On a phone,** the styles of `hover:` stay after a tap with that last line, until the next one.

From version 1.2 on, one line does all of this: [`@import "go4wind/fixes.css";`](fixes.md) corrects these four and 39 more mistakes of Tailwind. Its `hover:` works on all large screens, and on phones it stays as it is.

[Tailwind's guide](https://tailwindcss.com/docs/upgrade-guide) has most of what else is different from version 3.

## Next to another stylesheet

Tailwind 4's classes are all in a layer, and every rule in no layer wins against them. So they lose against another stylesheet that your pages load, such as Bootstrap, Pico or an older one of your own: next to Pico, `text-white` has no effect on a link, and `mb-8` none on a paragraph. Load that stylesheet in a layer too, in place of its `<link>`:

```html
<style>
  @layer properties, theme, base, old, components, utilities;
  @import url("/static/old.css") layer(old);
</style>
<link rel="stylesheet" href="/static/app.css">
```

Then Tailwind's classes win, except against `!important`. `properties` has to be the first layer, or shadows, rings and gradients are lost in older browsers.

- **If you can't change the page,** as in a theme or an extension for a browser, write `@import "tailwindcss" important;` in place of `@import "tailwindcss";`. Then the classes win against all other rules, and against `style="display: none"` on an element with `flex` too. So a script that hides an element in this way needs `!important`, such as `x-show.important` in Alpine.
- **Tailwind's base styles** change what the other stylesheet leaves to the browser. Next to Bootstrap and Pico, lists lose their points. They can be [for a part of the page only](#base-styles-for-a-part-of-the-page). These lines in place of `@import "tailwindcss";` leave them out:

  ```css
  @layer theme, base, components, utilities;
  @import "tailwindcss/theme.css" layer(theme);
  @import "tailwindcss/utilities.css" layer(utilities);
  ```
- **If both have a class of the same name,** such as `p-4` in Bootstrap, give Tailwind's a prefix: with `@import "tailwindcss" prefix(tw);` it is `tw:p-4`.

Tailwind 3 has no layers in its output, so link its stylesheet after the other one. Its classes then win against rules for elements, such as `a { … }`. With `important: '#app'` in the config and `id="app"` on the `<body>` they win against longer selectors too, such as `.content a`.

## In a web component

A [shadow root](https://developer.mozilla.org/en-US/docs/Web/API/Web_components/Using_shadow_DOM) keeps the styles of a web component, a browser extension or a widget for other people's pages apart from those of the page. Almost a third of Tailwind 4's classes do nothing in there, such as `border`, `shadow-lg`, `ring-2`, `translate-x-4` and those for gradients. They start from values that the stylesheet defines with `@property`, and [browsers pass over that rule in a shadow root](https://github.com/tailwindlabs/tailwindcss/issues/15005). From version 1.2 on, a second line in the stylesheet gives them these values in another way:

```css
@import "tailwindcss";
@import "go4wind/shadow-root.css";
```

Each class then looks as it does on a page, also with [a Node build](front-ends.md#in-a-node-build) and in [a stylesheet that your app makes](go.md#build-it-inside-your-app). There is no file of that name. `go4wind` knows what the line means. npm's Tailwind stops at it, and so does its plugin for Prettier, so give that one a stylesheet without the line. If Vite runs the plugin for PostCSS, write `@reference` in place of this `@import`, because Vite looks for the file before the plugin does. With Tailwind 3, all classes work in a shadow root without the line.

A template can write a shadow root without any JavaScript:

```html
<my-card>
  <template shadowrootmode="open">
    <link rel="stylesheet" href="/static/card.css">
    <div class="rounded-lg border p-4 shadow-lg"><slot></slot></div>
  </template>
  The text in the card
</my-card>
```

Some things are different in there, with npm's Tailwind too:

- **Variables of your own** need `:root, :host { … }`. A `:root` alone is only for the page. Those in `@theme` are there already.
- **Dark mode with a class,** such as `<html class="dark">`, doesn't reach into a shadow root. The class can be on the component itself, with `@custom-variant dark (&:where(.dark, .dark *, :host(.dark) *));`. Without a `@custom-variant` for it, `dark:` goes by the settings of the device, and that works.
- **Sizes** such as `p-4` and `text-sm` are in `rem`, and that is the font size of the page. On one with `html { font-size: 62.5% }` a `p-4` has 10 pixels in place of 16. Sizes in pixels stay the same on every page: `@theme { --spacing: 4px; --text-sm: 14px; }`.
- **Fonts:** Chrome and Firefox don't load a font whose `@font-face` is in there. Put that rule into the page.
- **Gradients** change their colors at once, and don't fade with `transition`. They do fade if the page has the stylesheet too.
- **Classes on the component itself,** as in `:host { @apply border; }`, lose against the base styles of a page with Tailwind, and against this stylesheet when the component is in another one. Put them on an element inside.
