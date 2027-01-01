# Tailwind 4 in Go: notes

This package is a port of the compiler of Tailwind CSS 4.3.5 (`packages/tailwindcss/src` in the Tailwind repository). It turns a stylesheet and a list of class names into the CSS that npm `tailwindcss` 4.3.5 gives for them. The package `scanner` in it is a port of Tailwind's scanner (`crates/oxide`), which finds the class names in the files of a project. Both use only the Go standard library. Version 4 is a different program than version 3, configured in CSS, so they share little with the engine in `tailwind/`: the values of JavaScript, the reader for plugins and configs, and the plugins forms and typography.

The command `go4wind` and the package `go4wind` build with them, the way Tailwind's command does (npm `@tailwindcss/cli`):

    c, err := tailwind4.Compile(css, tailwind4.Options{Base: folder, LoadStylesheet: tailwind4.LoadFile, LoadModule: tailwind4.LoadModule})
    s, err := scanner.New(scanner.Sources(c, folder))
    css, err = c.Build(s.Scan())

In a program that goes on after the first build, `Build` adds to the names of the builds before, as Tailwind's does. `BuildOnly` takes only the names that it gets, and makes of them what a new `Compiler` makes. [Watch mode](../NOTES.md#watch-mode) in the main notes says how, and what stays loaded.

## State

Works:

- everything in a stylesheet (`@import`, `@reference`, `@theme`, `@utility`, `@custom-variant`, `@variant`, `@apply`, `@source`, `@tailwind`, `--alpha()`, `--spacing()`, `--theme()`, `theme()`), every utility and variant, nesting, and the fallbacks for older browsers
- finding class names in the files that a stylesheet names, or in the whole project without what git ignores, in all languages that Tailwind treats in a way of their own
- finding the stylesheets that `@import` names, in the project and in the packages in `node_modules`
- `@plugin` and `@config`: everything that Tailwind lets plugins and configs do, and finding their files. See [Plugins and configs](#plugins-and-configs) for what can be in them.
- building with the command, from a stylesheet to a file, minified or not, and again when a file changes
- source maps (`Compiler.SourceMap`), and messages that say in which file, line and column a mistake is. Both need `Options.From`
- the lists of class names and variants that editors suggest, and whether a class name has CSS (`classes.go`); `go4wind check` uses them

## Plugins and configs

A stylesheet can name a plugin or a config: `@plugin "@tailwindcss/typography" { className: wysiwyg; }`, `@config "./tailwind.config.ts"`. `Options.LoadModule` loads them, as Go values (`tailwind.PluginDef`, `tailwind.Obj`). The function `LoadModule` is one for that, and what `go4wind` uses. It has three ways:

- **Plugins in Go.** `@tailwindcss/typography`, `@tailwindcss/forms`, `@tailwindcss/aspect-ratio`, `@tailwindcss/container-queries`, `tailwindcss-animate` and daisyUI 5 (`daisyui` and `daisyui/theme`) are here. A project that has another version of one [gets that](../NOTES.md#config-without-node). `RegisterPlugin` gives others a name, and these go before an installed package. All of them work in a config too, and `PluginNames` lists them.
- **JavaScript and TypeScript** that the reader of the Tailwind 3 engine knows (`tailwind.JSReader`). That is enough for most plugins from npm, also for those that a compiler has written and those that read icons from files. [Config without Node](../NOTES.md#config-without-node) has the details. For more it returns a `*tailwind.UnsupportedError`.
- **JSON** for a config. The list `plugins` in it can have names, `"@tailwindcss/forms"` or `["@tailwindcss/typography", { "className": "wysiwyg" }]`, of plugins in Go. Tailwind has no such thing.

All but daisyUI are those of the Tailwind 3 engine. Typography has the colors of version 3 in its data. They are exchanged for those of version 4 in `plugins.go`.

**daisyUI 5** (`daisyui.go`, MIT) is mostly data: `daisyui/*.json` has its styles and themes (`node export-daisyui.mjs` in `reference/tailwind4`). What it does to them for each project is done in that script where it is the same for all, such as putting its layers inside the rules, and marks show where the option `prefix` goes. The script checks this with daisyUI's own functions. In Go there are the options and the themes. It adds 360 KB (2.4%) to the program.

- It is version 5.8.3. daisyUI changes styles in small releases too, so a project that has another one gets that. The reader can read all of them: every class of 212 versions on npm, in four stylesheets each, gave the same CSS as npm `@tailwindcss/cli`. One more, 5.7.5, lacks a file there, and `go4wind` takes the port.
- A stylesheet can also name one of the two files that daisyUI has for projects without Node, such as `@plugin "./daisyui.mjs"`. The version is in the file, and `LoadModule` returns the port for the same one, or else reads the file. When there is no such file, the port is used, with a warning: many projects download it when they build, and git ignores it.

**Flowbite** is not among them. Its plugin is one that `LoadModule` can read, when it is installed or a file of the project. 21 stylesheets with the plugins of Flowbite 2.5.2, 3.0.0, 3.1.2, 4.0.1 and 5.0.0, and with the themes of the last three, gave the same CSS as npm `@tailwindcss/cli`, and one the same error.

The module `go4windjs` has a `LoadModule` with a JavaScript engine (`go4windjs/tailwind4.go`). It runs every file that is not JSON. When a plugin that is here in Go is installed, or a project has the file `daisyui.mjs`, it runs that one, and otherwise it takes the one in Go. The command `go4windjs` uses it. "Configs that run code" in the main `NOTES.md` is about the engine.

### Files that import others

Tailwind imports a plugin or a config with Node, and if that throws, once more with the loader jiti (2.7.0). Tailwind 3 has jiti 1, with other rules. The two ways of Tailwind 4 differ, and so can the CSS:

| | Node | jiti |
|---|---|---|
| `import "./a"` finds | only a file with that name | also `a.js`, `a.mjs`, `a.ts` and others, and the same in a folder `a` |
| an import of JSON | needs `with { type: "json" }`, and has only a default export then | works, and what the file has gets itself as its `default` if it has none. A number, a text or `true` alone is an error |
| a name that the module does not export | an error, also for a type that TypeScript imports without `type` | `undefined` |
| the default of an ES module without one | an error | all of its exports |
| the default of a CommonJS module | all of `module.exports` | the same, but its `default` if jiti had to compile it, or if that is a function and the text of the file has `__esModule` |
| `require()` of an ES module | its exports, and `__esModule`. If it has the export `module.exports`: that one. All of a CommonJS module has this name since Node 23, and `export * from` passes it on | its exports, `__esModule`, and what its default export has |
| `export *` from two modules with the same name in both | leaves the name out, unless both have it from the same module | an error |
| TypeScript in `node_modules`, or with an `enum` | an error | works |

jiti leaves to Node what it can: a file in CommonJS, with everything that this one requires, and an ES module that an `import` asks for. So most packages give what they give in Node, also in a config in TypeScript. What is left for jiti to compile is TypeScript, files with `import` or `export` that Node takes for CommonJS, ES modules that `require()` asks for, and files that Node stops at. In a file that jiti has compiled, `require()` gives a proxy for the exports: it always has `__esModule`, its `default` is all of the exports if there is none, and it looks for other names in the default export too. An `import` gives the default without this proxy.

**When a file runs.** What a file imports runs before it, in the order of the statements, also when nothing uses the names. In a file in TypeScript jiti leaves out an import with names that nothing uses. `import x = require("./x")` is a call of `require()` in its place, after all other imports. The readers do this in `tailwind/jsimport.go` and `go4windjs/places.go`.

**What an import gives.** The names of an ES module have the values of the moment. If two files import each other, one can ask for a name before the other has run. That is a mistake in Node, unless the name is that of a function or a `var`, and `undefined` with jiti. The names of a CommonJS file keep the values that they had at the import. Node only knows the names that it sees in the text of the file. So without an engine a value that changes between the import and its first use is an `UnsupportedError`. With jiti the default export is the one at the import too, for all files.

**When Node stops,** it can have run some of the files. Before it runs any, it looks for all that import statements name, also in the files that these import (`internal/jslink`, for both readers). So when it stops at such a statement, nothing has run, and jiti begins anew. A mistake that comes later, such as a `require()` in an ES module, leaves the files that ran before it. Those in CommonJS and JSON stay as they are, and jiti gives the same ones to the files that it compiles. ES modules run once more, because Tailwind has names of its own for them the first time (`?id=`). A file that has stopped runs again for each `require()`. For an `import` Node keeps the mistake, and so it does for every ES module. And jiti lets Node try a plugin or a config once more before it compiles that, if it is no TypeScript.

In a `try` statement Node goes on without a file that it can't run, and then jiti never gets to it. So `LoadModule` returns an `UnsupportedError` when only jiti could run a file that a `try` statement is around.

`go4windjs/modules4.go` goes the same two ways. `internal/jsmodule` finds the files, for all three.

Without an engine, `LoadModule` goes them too (`tailwind/jsreader.go`). First it reads the files as Node runs them. If every version of Node throws, it reads them as jiti does. But Node's versions differ in what they run. Where only some of them throw, it goes on with what Node and jiti agree on. They don't agree on `__esModule`, for example, or on the `default` of exports without one, or on whether two `require()` of a file give the same object. For these, for the text of everything that a file exports, and for a package with different files for the two, it returns a `*tailwind.UnsupportedError`. With `import * as colors from "tailwindcss/colors"`, only jiti finds `colors.red`. `LoadModule` reads `colors.red[500]`, because Node throws there and jiti runs the file. `colors.red` alone is undefined in Node, and an `UnsupportedError` here.

## How it is checked

The Go tests compare the output with recorded output of the npm packages, byte for byte. There are no known differences in the CSS, in the class names found, or in the files that the command writes.

| Test | What it compares |
|---|---|
| `TestUpstream` | 2,316 of the 2,321 stylesheets in Tailwind's own unit tests, with their errors. 297 of them have plugins and configs. `go4windjs` builds three of the other five (`TestRecorded4`). Two need the functions of the test. |
| `TestPlugins` | the CSS of the four official plugins and `tailwindcss-animate`, with their options, a prefix, `important` and other themes |
| `TestPackages` in `go4windjs` | those with `tailwindcss-animate` or `@tailwindcss/container-queries` alone once more, with the npm packages, which the engine runs |
| `TestLoading`, here and in `go4windjs` | the CSS for 2,940 projects whose plugin or config imports other files: it shows what each import gives. 338 of them are random, 138 of these for the order in which the files run, and most of the others are a table of what a file can export and what is done with it. In 110 the presets, the plugins or the content are of a wrong kind. Without an engine 2,323 of them are read, and the others are an `UnsupportedError`. |
| `TestConfigs`, here and in `go4windjs` | the CSS for 1,401 projects, each with one of 22 values, such as `null`, a list or a number, in one of 88 places of a config for Tailwind 3 or of a plugin; and for 273 random ones with configs and plugins of their own, 28 of which change the theme, their values or the settings |
| `TestDaisyUI` | every class of daisyUI 5, with and without a prefix, and 70 stylesheets with its options, themes and variants |
| `TestShadowRoot` | all recorded stylesheets once more with [the import for a shadow root](#in-a-shadow-root): npm's CSS but for one block. `TestShadowRootInBrowser` in `go4wind` has Chrome compare the classes there with those on a page, if `CHROME` names it |
| `TestPackageStylesheets` | every class of `tw-animate-css` and of shadcn's stylesheet, and 22 more stylesheets that import them: with a prefix, variants, other values, a theme of shadcn/ui or in another order |
| `TestFixesRecorded` | what `@import "go4wind/fixes.css"` gives, next to a Tailwind with [the same corrections](#corrected-mistakes): the 2,387 stylesheets in the tests of Tailwind and of the corrections, 645 more, all classes that Tailwind suggests, and the lists of `TestClassList`, `TestThemePaths` and of the shorter class names. `TestConfigs` has 192 projects with configs for it |
| `TestExtra` | every class of `go4wind/extra.css`, and 18 more stylesheets that import it: with other values, variants, a prefix, other themes, next to Tailwind's own classes or in the wrong place |
| `TestTypography` | the same for the classes and variants of `go4wind/typography.css`, in 46 stylesheets, and with what a project adds to them |
| `TestClasses` | the 23,286 utilities that Tailwind suggests in editors, alone and with every modifier (336,085 class names); the 398 suggested variants with 12 utilities each; 52,000 unusual class names, most of them not valid |
| `TestClassList` | the class names and the variants that Tailwind suggests in editors, with the default stylesheet and nine unusual ones, and which of them have no CSS. One of the nine has a plugin, and one a config. |
| `TestHasClass` | which of the 52,000 unusual class names have CSS |
| `TestStylesheets` | examples and mistakes written by hand, and 2,300 unusual stylesheets |
| `TestSourceMaps` | the source maps of 6,475 stylesheets, for every build of them, and the place of each mistake in the syntax: those above, and the examples in lightningcss's own tests. For 6,017 of them also the source maps after `optimize()` of `@tailwindcss/node`, minified and not. |
| `TestThemePaths` | 14,807 paths into the theme of Tailwind 3, with five themes |
| `TestTexts` in `scanner` | the class names in the 1,731 strings of the source and the tests of Tailwind's scanner, each read as 16 languages, and in 40,000 random texts |
| `TestTrees` in `scanner` | the files that sources name, in 47 folders of the tests of Tailwind's scanner, and in 2,000 random ones with links, git repositories and ignore files |
| `TestPatterns` in `scanner` | the files that 4,000 random patterns name in one folder, in `@source` and in `.gitignore` files, valid or not |
| `TestFindFiles` | the files that 7,329 imports and 2,529 plugins find in 452 projects, most of them random, with packages and links; or the error |
| `TestTailwind4Projects` in `go4wind` | the file that the command writes for nineteen small projects, or its error. Two are web apps with templ files, and two have the options `--minify` and `--optimize`. |
| `TestBuilderEdits` in `go4wind` | what watch mode has after each of 200 random edits of a project, next to a new build |

The scripts in `reference/tailwind4` make the recordings in `testdata/tailwind4`. For the scanner and the imports they also have examples of what random input misses. These were found by changing the Go code in one place at a time, to see which changes no test noticed.

The scripts can make larger sets too. Before the first commit the output was also the same for 290,000 unusual class names and for 80,000 unusual stylesheets, and the scanner found the same in 2.6 million random texts, in 72,000 random folders, and in 267,000 files of real projects. 547,200 imports in 22,800 random projects found the same stylesheets, and the two commands wrote the same files for 1,350 random projects. 5,100 random stylesheets with the three plugins, half of them with a config that changes typography, gave the same CSS or the same error. So did 22,000 random projects with configs and plugins of their own, with both commands, but for some that take a colour function for a text: Tailwind writes the source of the function into the CSS, and `go4wind` and `go4windjs` stop. So did all but three of 11,800 random projects whose plugin or config imports files, with `go4windjs`, and all but three of 5,700 that show the order in which the files run. What is different in the six is below. To try others:

    cd reference/tailwind4 && npm ci
    node stylesheets.mjs 20000 7 /tmp/stylesheets.json.gz
    node texts.mjs 200000 7 /tmp/texts.json.gz
    node trees.mjs 5000 7 /tmp/trees.json.gz
    node patterns.mjs 5000 7 /tmp/patterns.json.gz
    node imports.mjs 1000 7 /tmp/imports.json.gz
    node loading.mjs 2000 7 /tmp/loading.json.gz
    node configs.mjs 3000 7 /tmp/configs.json.gz
    TAILWIND4_STYLESHEETS=/tmp/stylesheets.json.gz go test -run TestStylesheets ../../tailwind4
    TAILWIND4_TEXTS=/tmp/texts.json.gz go test -run TestTexts ../../tailwind4/scanner
    TAILWIND4_TREES=/tmp/trees.json.gz go test -run TestTrees ../../tailwind4/scanner
    TAILWIND4_PATTERNS=/tmp/patterns.json.gz go test -run TestPatterns ../../tailwind4/scanner
    TAILWIND4_IMPORTS=/tmp/imports.json.gz go test -run TestFindFiles ../../tailwind4
    TAILWIND4_LOADING=/tmp/loading.json.gz go test -run TestLoading ../../tailwind4
    TAILWIND4_LOADING=/tmp/loading.json.gz go -C ../../go4windjs test -run TestLoading
    TAILWIND4_CONFIGS=/tmp/configs.json.gz go test -run TestConfigs ../../tailwind4
    TAILWIND4_CONFIGS=/tmp/configs.json.gz go -C ../../go4windjs test -run TestConfigs

These look for crashes and endless loops:

    go test -run XXX -fuzz FuzzCompile ../../tailwind4
    go test -run XXX -fuzz FuzzExtract ../../tailwind4/scanner
    go test -run XXX -fuzz FuzzPattern ../../tailwind4/scanner

`BenchmarkBuild` makes 1.2 MB of CSS for 4,658 class names in 75 ms. The npm package needs 250 ms for the same the first time, and 110 ms once it is warm.

A scan takes about as long as with the npm package: 45 ms for the 549 files of the Tailwind repository. It takes 9 ms when no file has changed. For the 269 files of this repository (`BenchmarkScan`) it is 170 ms against 140 ms, because one of them has 14 MB, which the npm package reads with several threads.

For the project with templ files in `testdata/tailwind4/projects`, `go4wind` takes 9 ms and Tailwind's command 115 ms.

## Shorter class names

`Compiler.Canonicalizer` is a port of `canonicalize-candidates.ts`, which is behind `tailwindcss canonicalize`, the suggestions of Tailwind's extension for editors and a part of `@tailwindcss/upgrade`. [docs/canonicalize.md](../docs/canonicalize.md) says what it is for, and "Shorter class names in files" in the main `NOTES.md` what `go4wind` adds to it.

- **How it works:** two class names mean the same when the CSS of both is the same in a form of its own, their *signature* (`canonicalize_signatures.go`): with the values of the theme in place of its variables, shorthands written out, what can be calculated calculated, and sorted. For each name `canonicalize_candidates.go` tries steps such as `mt-[0.5rem]` to `mt-2`, and keeps what has the same signature. `canonicalize_collapse.go` looks for one name with the signature of several.
- **All names that it can suggest** (`allKnown`) are those that editors show, 23,815 with the default theme. Their signatures are made when the first list needs them, which takes most of the 0.4 seconds that the command needs. Tailwind's command needs 2.7 on the same computer. Three things make this quick:
  - Those names have only 3,132 different values in their CSS, so each is worked out once (`normalizeValue`).
  - What one of these names is made of is only needed once, so `designSystem.once` forgets it soon, which saves 100 MB. The search of `go4wind mcp` does the same.
  - A name that Tailwind suggests itself, such as `px-4`, has no shorter form with the same CSS. So a list of such names needs none of the signatures (`isSuggested`), unless two of them could be one, such as `px-4 py-4`.
- **It has seven changes that Tailwind made after 4.3.5:** #20697, #20698, #20715, #20719, #20720, #20737 and #20756. They were ported before the release that has them, so for now there is no npm package to compare with, only a checkout: `canonicalize.mjs` in `reference/tailwind4` says how to make it. After that release both scripts below take the release, and they belong into `engines.go` in `tools/releases` (`otherScripts` has them until then), so that each new version of Tailwind records them again.
- **Recordings:**

      node harvest-canonicalize.mjs CHECKOUT   # Tailwind's own tests: TestCanonicalizeUpstream
      node canonicalize.mjs CHECKOUT           # random lists with five stylesheets: TestCanonicalize
      node canonicalize.mjs CHECKOUT 7         # other lists, and more of them, see the script

- **Compared on real lists** (28 December 2026): 145,554 lists of class names from the files of 372 stylesheets of public Go projects, each with its own stylesheet. 54,767 of them have a shorter form. 32 are not as in Tailwind, all of them because its result depends on earlier lists: 30 have `translate-x-[-50%] translate-y-[-50%]`, for which Tailwind gives `translate-[-50%]` or `-translate-[50%]`. Another 56 stylesheets were left out, because they need an npm package that wasn't installed, or run code of the project.
- **All class names one by one:** the 80,062 that Tailwind suggests or that `class-lists.json.gz` has give the same.
- **Not done:** no browser has compared how elements look before and after. The signatures, and the CSS of whole lists in `LooksSame`, are what tells that they look the same.
- **What is different** is in `TestCanonicalizeBetter`:
  - *The result doesn't depend on earlier lists.* Tailwind keeps an index of all names that it came across, and looks there for one name in place of several. So `overflow-x-auto overflow-y-auto` stays in a new process, and becomes `overflow-auto` after `p-1`. Here the index has all names from the start, and forgets those of a list when it is done. Of 3,900 random lists 78 give another result in Tailwind when they are turned around. The script leaves these out, and those for which Tailwind finds something shorter when it gets its own result.
  - *`[&_&]:flex` stays.* Tailwind takes it for `in-[&]:flex`, which looks for another element around this one.
  - *`[&:nth-last-of-type(2)]` is `nth-last-of-type-2`.* Tailwind's table has `nth-of-last-type` there, so nothing happens.
  - *`[&[aria-foo~="true"]]` is `aria-[foo~="true"]`.* Tailwind writes `aria-[aria-foo~="true"]`, which looks for `aria-aria-foo`.
  - *`theme()` without anything in it* is an error in Tailwind, and ends the command.
  - *Many utilities of the project's own with the same properties* take time in Tailwind, which tries all combinations. Here only those are tried that can be one name together, and at most 12 names at once (`combinations`).
  - *Lists with more than 12 names* first lose each name that a later one in the CSS hides, such as `p-1` in `p-1 p-2 p-3` (`withoutHidden`), and stay as they are when the shorter list would look different. For `p-4 p-3 px-3 px-2` Tailwind gives `p-4`, although the element has `px-3`, and here such short lists give the same as there. Long ones are those with all names that a script uses. With 200 colors the command took 9.6 seconds, and with 3,000 names no end was in sight. Both take less than one now. Of 3,000 random long lists 5 look different afterwards, each with 12 names or less that belong together.

## Mistakes of Tailwind that are kept

The goal is the same CSS, so these are the same as in 4.3.5. Each but the last has an example in `reference/tailwind4/examples.mjs`, or in `trees.mjs` for the scanner.

- Of two equal at-rules next to each other, the second loses all but its first declaration: `@page { margin: 1cm; widows: 2; } @page { size: A4; orphans: 3; }` has no `orphans`.
- When no variable of a `@theme` inside a `@layer` is used, the whole layer goes, with any other rules in it. The [corrections](#corrected-mistakes) keep these rules.
- An empty `@keyframes` in `@theme` takes the last node of the stylesheet with it, such as the keyframes of another animation.
- A declaration outside any rule gets no fallback for `color-mix()`.
- With a `@custom-variant` that has two `@slot` next to each other, only the first gets the fallback for `color-mix()`.
- In a nested selector such as `*@a(b) &`, which no browser knows, the `*` is dropped. What is left starts with an `@` and is taken for an at-rule: `@a (b) .c`, with a space.
- In a source map, a rule has only the last of its places in the CSS. A variant such as `not-hover` can write one twice.
- The scanner takes a file in a pattern for a folder when the root of the file system has a folder of that name. If `src/etc` is a file, `@source "./src/etc"` searches all of `src`.
- The command also scans the file that it wrote before, unless git ignores it or the stylesheet has `@source not` for it. A variable of the theme that is in that file stays in it, also when nothing else uses it any more.

**Mistakes that people have reported to Tailwind,** 45 of them, are [on the scorecard](../research/scorecard/gaps.md#tailwinds-known-mistakes). They are kept too, until a stylesheet asks for [their corrections](#corrected-mistakes). To see who meets one, 819 stylesheets for Tailwind 4 of 553 public projects were built, and each mistake was looked for in the stylesheets, the configs, the class names and the CSS. What a search found was then looked at by hand, since most of it was something else.

- **In 6 projects a page looks different** because of one. In two, a `--spacing-md` of 16 pixels takes the place of the width behind `max-w-md`. In two, a utility of their own with `background` or `border` wins against `bg-background` or `border-border` on the same element. In one, a shadow that starts with its color is taken for a color. And in one, keyframes of its own named `pulse` lose against those of the theme.
- **In 3 more** only browsers without `color-mix()` show something else, and Tailwind 4 isn't made for these.
- **Not counted** are five that depend on the browser or the page. Four of them take [a line in the stylesheet](../docs/config.md#common-surprises-with-tailwind-4). These lines were tried in Chrome 159, on a computer and on a device that says it has no mouse. Of 349 dialogs in 78 projects at most 3 open in the corner, because everybody sees that at once. The fifth is a hidden caption of a table that shows in Firefox, which 40 projects could have.

Tailwind has corrected one of the reported ones already: until 4.3.3, [`group-has-*`](https://github.com/tailwindlabs/tailwindcss/issues/20741) had a `*` as the last part of its selector. When a paragraph was added to a group with 2,000 elements, Chrome worked out the styles of 2,007 again. With the selector since 4.3.4 it does so for 2.

## Corrected mistakes

`@import "go4wind/fixes.css"` corrects 43 mistakes that people have reported to Tailwind and that 4.3.5 has. [Its page](../docs/fixes.md) lists them, each with its number at Tailwind. Two more on the list are crashes, and `go4wind` never had those.

These notes said until 30 December 2026 that the mistakes stay, also behind a switch: about 40 places where the port differs from Tailwind would be too many for one project in a hundred. Two things have changed that. The five that were not counted then are on almost every page, or have the most votes of all: the base styles, `hover:` and the components of plugins. And the corrections are written for Tailwind as well now, so the port doesn't differ from it unchecked. There is a Tailwind to compare each of them with.

- **Why an import:** for the same reasons as [in a shadow root](#in-a-shadow-root). npm's Tailwind stops at it, so nobody gets one CSS here and another one there without knowing.
- **Why one for all:** 43 switches could be on and off in more ways than anybody can compare. What somebody may want back is a line of CSS, and the page has these lines.
- **How it works** (`fixes.go`): `fixes` is one value, yes or no, that is part of the theme, the readers of CSS and values, and all else that has something to correct. Each condition has the number of its correction beside it, such as `#20886`. Some have to be known before the first line is read, such as `@IMPORT` and a comment that nothing ends, but the import is in the stylesheet. So a stylesheet with that name anywhere in it is read with the corrections first, and any other one without them. If that was wrong, it is read once more. A stylesheet that doesn't have the import takes no more time than before.
- **How it was checked:** `reference/tailwind4/fixes.patch` has the corrections for the source of Tailwind, with their tests. It is for commit `e4b450a2`, the state of 9 December 2026, until the version after 4.3.5 is out. `fixes.mjs` builds Tailwind with them and records what that one writes. `TestFixes` has a small stylesheet for each correction, with and without the import. Before the first commit the output was also the same for 25,000 unusual stylesheets, 180,000 unusual class names, 4,053 random projects with configs, all suggested classes with every modifier (336,085), and 21,000 lists of class names to shorten. 1,509 corrected stylesheets came out of the minifier as they come out of `optimize()` of `@tailwindcss/node`.
- **In a browser:** `TestFixesInBrowser` in `go4wind` has Chrome compare the computed styles of each element that HTML has, with the corrected base styles and without. Only those change that the page names.

38 of the corrections are ported from open pull requests for Tailwind. [CREDITS.md](../CREDITS.md) names who wrote them. The others are for reports that nobody has a correction for, and some go further than the pull request:

- **Base styles** (15864, 17593, 17646). `*` in front of `margin: 0; padding: 0; border: 0 solid` is a list of the elements of HTML now, in a `:where()` with nothing to weigh. A rule of the page wins against `:host` in a component, also when it is for `*` and in the lowest layer, so there is no other way to leave web components alone. A `<x-card>` whose border has only a width has no line any more, because the browser's own `border-style` is `none`. The parts of a formula in MathML get back the room that they have in a browser. Pull request 17945 has a margin for `popover`, and here `<dialog>` has it too. Fields keep the browser's background as with version 3, whose base styles take it only from buttons.
- **`hover:`** (16531) is for `(hover: hover) or (device-width >= 1200px)`. Chromium on Windows says for some computers with a touch screen that nothing on them can hover. The width of the screen tells them from phones and most tablets: an iPad always gives that of its upright side, 1,032 pixels at most. A large Android tablet on its side has more than 1,200, and the styles stay there after a tap, as with version 3. `group-hover:`, `peer-hover:` and `not-hover:` go by the same condition.
- **Components of plugins** (15045, `components.go`) go into `@layer components` in front of the utilities, as with version 3, and not between them. If a stylesheet names its layers in an order in which components would win, they stay with the utilities and come first there. An important one, as in `btn!`, stays with the utilities as well: of two important rules the one in the first layer wins, and that has to be the utility. `important` at the import of Tailwind is for utilities alone.
- **Names of the theme** (18102, 20394). For a name such as `text-stroke-red`, only the utility with the longest name that fits looks into the theme, `text-stroke-*` and not `text-*`. And `max-w-md` looks for `--container-md` before `--spacing-md`. The pull request only keeps `--spacing-none` away from `leading-none`. Of 553 projects two have a `--spacing-md`, and both have the wrong width.
- **Order** (20833). `container`, `grid`, `grid-area`, `grid-template` and `font-variant` come in front of the properties that they stand for too, not only those of the pull request.
- **Names in capital letters** (20738). Two parts of it are not in Tailwind's core, so the patch lacks them: the addresses of an imported stylesheet, and which files the plugin for PostCSS leaves alone. They are in the Go code, with tests.

What else goes by the import: the first comment of the stylesheet names it, so that somebody who looks at the CSS knows, and `go4windmerge` reads there that `@layer components` has the components of plugins. `go4wind check` compares rules by their new places, and says what to write for a class that is none with the corrections, such as `mask-conic-from-4`. And the scanner also finds `VAR(--x)` in stylesheets, which means something only with the corrections.

**When Tailwind releases one of them,** its condition goes, and the code stays for everybody. [This is how](../research/tailwind-next.md#corrections-that-go4wind-has-already).

## In a shadow root

Tailwind has nothing for this ([issue 15005](https://github.com/tailwindlabs/tailwindcss/issues/15005)). A class such as `ring-2` sets one variable and uses four others in its `box-shadow`. These have their values from `@property`, which does nothing in the stylesheet of a shadow root. Without them the whole declaration is not valid. The specification [has changed since](https://github.com/w3c/css-houdini-drafts/pull/1085), so that such a rule counts for the whole page, but Chrome 159 still passes over it.

For browsers that don't know `@property`, Tailwind has the values a second time, in `@layer properties` behind a `@supports` that names these browsers. With `@import "go4wind/shadow-root.css"` in the stylesheet, or in one that it refers to, `addPropertyFallbacks` leaves the `@supports` out, and writes the rule for `:host` too, because `*` is not for the element that the shadow root belongs to. UnoCSS has an option for the same. All else in the CSS stays as it is, also the `@property` rules, so that the same stylesheet can be for the page as well.

- **Why an import.** Whether a stylesheet is for a shadow root is a thing of the stylesheet, not of the command that builds it. So the command, the Go package and the plugins for Node builds need no option for it. npm's Tailwind stops at the line, which is better than CSS without borders and shadows. By its source, the extension for editors goes on without a stylesheet that it doesn't find.
- **`@reference` does the same.** In Vite, the plugin for PostCSS gets a stylesheet after Vite has put the imported files into it, and Vite stops at one that it can't find. It leaves `@reference` alone.
- **Why not a file with all these values.** There are 126, and every element would get all of them, not only those that the project uses. It would have only Tailwind's own, not those of the project or of `tw-animate-css`.
- **How it was compared.** On a page and in a shadow root, Chrome 159 gives the same computed styles for all 23,286 classes that Tailwind suggests in editors, and for 5,000 random pieces of HTML with nine classes in three elements. Without the import, 7,286 of the classes look different, and 4,816 of the pieces. With Tailwind 3.4.19 none of 11,344 classes does, because its base styles have such values for `*`.

This is left:

- `::first-letter`, `::first-line`, `::marker`, `::file-selector-button` and `::details-content` get the values of their element and not the first ones. In `leading-5 marker:text-xs`, the marker has the line height of the element. Of the 827 class lists with a variant for one of these in the sources of 931 public projects, that changes 4. A rule for `::file-selector-button` would be there twice after `-minify`, because Lightning CSS doesn't leave it in a list with others, and one for `::first-letter` would give every paragraph such a part.
- When one component is in another, the outer stylesheet has a rule for `*` that wins against `:host` in the inner one, in any layer. So `:host { @apply shadow-lg; }` has no shadow there. The base styles of a page with Tailwind take the border away in the same way.
- A gradient doesn't fade, because the browser doesn't know that its variables are colors.

## A theme that can do more

Tailwind 4 has nothing for some things that people ask of a theme ([the scorecard](../research/scorecard/gaps.md#themes-and-design) has the list). After `@import "go4wind/theme.css"` a `@theme` can do them, and [their page](../docs/themes.md) says how. Without the import all of these forms mean what they mean in Tailwind, which is mostly nothing.

- **Why an import,** when each of these forms could be one that Tailwind stops at. That was the first idea, as in `@utility not float-*;`. But then Tailwind's language server, which most people have in Visual Studio Code, stops at it too: version 0.16.0 offers 19,227 classes for a stylesheet with `@import "tailwindcss"`, and none at all with such a line in it. It goes on without a stylesheet that it doesn't find, though, and passes over a form that is no mistake in Tailwind. So each form is one that Tailwind takes, and the import says that it means more. With `@theme dark { … }`, `--utility-float-*: initial` and the import, the server offers all classes, with the colors of the theme.
- **How it is checked:** `TestThemeSwitchAlone` builds the stylesheets of Tailwind's own tests and ours with the import, and all classes that Tailwind has. These 4,243 builds are the same as npm's. It passes over the few of Tailwind's tests that have a word such as `foo` in `@theme foo`, because the import gives it a meaning. `TestSwitchedOff` compares each form without the import with what npm's Tailwind makes of it (`reference/tailwind4/switched-off.mjs`).

**Values for a variant** (`theme_variants.go`), as in `@theme dark { --color-surface: black; }`. In [discussion 15083](https://github.com/tailwindlabs/tailwindcss/discussions/15083) people want to say the values of a theme apart from what dark mode goes by, so that a package can bring them too, and say that a `--shadow-*` can't be changed by hand.

- **Where they count.** A class with `dark:` is for all elements that its selector matches, and a variable has to be set on the outermost of these. So `themePlaces` puts the variant around an empty rule, as for a class, and finds out from the selector which parts of a page it is about: `&:where(.dark, .dark *)`, `&:is(.dark *)` and `.dark &` all mean `.dark`. With two variants at once, as in `ocean:dark`, either can be the outer one. One that is about single elements, such as `hover`, is an error.
- **Variables that use one of them.** A browser works out `--color-line: var(--color-ink)` where it is set. A `.dark` inside of a page has to set it again (`derived`), and the page itself has not.
- **Values that are in the classes,** as with shadows and in `@theme inline`. Such a class is built once more with the values for the variant, and what is different goes into its rule, in one for the variant (`compileFor`). A class that has only the names of variables is built once, so most take no more time than before.
- **The same values twice** are not taken for the same thing. `go4wind canonicalize` doesn't write `bg-surface` for `bg-[#fffffe]` if the color has another value in the dark.
- **Left as it is:** browsers without `color-mix()`, from before March 2023, show `bg-ink/50` in the color for light. Tailwind writes the color itself for them, and is not made for them.
- **How it is checked:** `TestThemeVariantInBrowser` compares it with `dark:` in Chrome. Random pages have parts inside each other, with the classes or attributes that `dark:` can go by, nine ways in all. On each element the colors by the variables have to be the one that `text-[…] dark:text-[…]` gives: the variable itself, one that uses it, and a shadow, also on `::before`. That was so on all 5,400 pages.

**Leaving utilities out** (`left_out.go`), as with `--utility-float-*: initial`. In [discussion 16132](https://github.com/tailwindlabs/tailwindcss/discussions/16132) people miss the `corePlugins` of version 3, mostly to have a `container` or a `ring` of their own. `@source not inline("container")` takes the name away for good, also from a `@utility container` of the project. Here the order counts, as for `--color-*: initial`: what is there already goes, and what comes after it stays. The line for a name is looked up when a class is built, so a stylesheet without one takes no more time than before.

## Base styles for a part of the page

`@scope (.app) to (.text) { @import "go4wind/preflight.css"; }` (`scoped_base.go`) puts more behind each selector of Tailwind's base styles, as in `h1:where(.app, .app *)`, and takes those for the whole page out. People do it by hand, or with [tailwindcss-scoped-preflight](https://github.com/Roman86/tailwindcss-scoped-preflight), which the idea is from ([discussion 7050](https://github.com/tailwindlabs/tailwindcss/discussions/7050) and [7436](https://github.com/tailwindlabs/tailwindcss/discussions/7436), 46 votes).

- **Why this form:** a browser and an editor know what a `@scope` is for, and npm's Tailwind stops at the name in it, so no stylesheet that it builds changes. `@import "go4wind/preflight.css" scope(.app)` is shorter, and [planned for CSS](https://github.com/w3c/csswg-drafts/issues/7348). But Visual Studio Code and Tailwind's own server for stylesheets mark it as a mistake. With the form in use they mark nothing, and Tailwind's extension offers all classes. Vite takes imports out of a stylesheet before its plugins see it, but not one in a `@scope`.
- **Why no `@scope` in the finished CSS,** which is what `@scope (.app) { @import "tailwindcss/preflight.css"; }` gives: Firefox knows it since December 2025, and Safari 26 passed over the rules for `<input>` and `<textarea>` in one until 26.4 ([MDN's data](https://github.com/mdn/browser-compat-data) of version 8.1.14). Tailwind is for browsers from 2023 on.
- **What is different from a browser's `@scope`:** the element with the class is a part of it, for which CSS wants a `:scope`. And the font and the line height that Tailwind gives to `html` go to the outermost element of the part, so the others inherit them, as on a page.
- **Parts in each other:** a `.app` in a `.text` in a `.app` counts again. One more `.text` in there has no effect. An element that is both, `class="app text"`, is a part when it is on its own, and none when it is in a `.app`.
- **How it is checked:** `TestScopedBaseInBrowser` writes the base styles into a `@scope` of Chrome, with `:scope` added, and compares every property of all elements and of `::before`, `::after`, `::placeholder`, `::file-selector-button` and `::backdrop`. All is the same on 330 random pages, in 11 forms with parts in each other, and with `-minify` too. So it is on 60 more with the base styles that `go4wind/fixes.css` corrects. `TestScopedBaseChangesNothingElse` shows with all of Tailwind's classes that the rest of the CSS stays as it is.
- **Its size:** 5.6 KB in place of 4.2 for the smallest page after `-minify`, and 10.8 with an end such as `.text`. After gzip these are 80 and 150 bytes more.

## Long texts

`css/go4wind/typography.css` has the classes, the variants and the look of Tailwind's [typography plugin](https://github.com/tailwindlabs/tailwindcss-typography) in Tailwind's own CSS, for `@import "go4wind/typography.css"`. [Its page](../docs/typography.md) says how to use it. The plugin is there as before.

- **Who needs it:** of 1,258 Go projects with Tailwind 178 have the plugin ([data](../research/data/setup-2026-12-24.md)), and of 82 Hugo themes 41. In [issue 329](https://github.com/tailwindlabs/tailwindcss-typography/issues/329) (37 votes) people want styles for code in a line that code blocks don't get. In [discussion 15305](https://github.com/tailwindlabs/tailwindcss/discussions/15305) (23 votes) they want a plugin that is made for version 4: the color of links is hard to change, and classes in the text do nothing. Adam Wathan thinks of CSS there that people copy and edit.
- **No selector counts.** All are in `:where()`, so a class on an element wins, wherever Tailwind puts it. The plugin's count as much as a class, so what comes last wins, and `my-3` comes before `prose`.
- **The first line of each class, `--tw-sort: container-type`,** puts it in front of all others, because no property comes earlier in Tailwind's order (4.0 to 4.3). So what a project adds in a `@utility prose` comes after it, whatever it is. One rule has to be further down: next to `container` a text keeps its own width, as with the plugin.
- **`prose-invert` is in nine pieces** with two lines each. Tailwind puts what has more lines first, so with all 18 in one it would come before a color that a project adds for light and for dark, and that would stay light in the dark.
- **Colors** are `--theme(--color-gray-700, #364153)`: the theme's, with its prefix, or Tailwind's own if the theme has none.
- **All sizes have the same selectors with the same properties,** so that `go4windmerge` and `go4wind check` see that `prose-lg` leaves nothing of `prose-sm`. For that, write `padding: 1em 2em` in all of them, and not `padding-block` in some.
- **How it is checked:** `TestTypographyLook` makes random texts, and works out each property of each element, and of `::before`, `::after` and `::marker`, once with the plugin and once with the stylesheet. That is the same for each of the 29 classes, alone and next to `prose`. `TestTypographyVariants` does it for the 33 variants. We took out each of the 804 declarations once. `TestTypographyLook` notices it for all but the 28 lines with `--tw-sort`, which `TestTypographyOrder` is for, two that say what an earlier one says, and the forms such as `[type="A"]` that others repeat. `TestTypographyInBrowser` compares 300 random texts in Chrome, and there classes on the elements count as if they were important:

      CHROME=google-chrome go test -count=1 -run TestTypographyInBrowser ./go4wind

- **When the plugin gets a new version,** export its styles again, and `TestTypographyLook` names what looks different. Then edit the stylesheet by hand.
- **In editors:** Tailwind's language server 0.16.0 goes on without the file, as with `extra.css`. With a copy next to the stylesheet it offers all classes and variants. We didn't choose `@plugin "go4wind/typography"`, because the server offers no classes at all if a `@plugin` with options isn't there.

## Next to another stylesheet

People ask Tailwind for CSS without layers, because an older stylesheet in no layer wins against all classes ([discussion 13188](https://github.com/tailwindlabs/tailwindcss/discussions/13188)). Its own options are enough, so go4wind has none for it, and [the documentation](../docs/config.md#next-to-another-stylesheet) says which to take.

Compared in Chrome 159: two classes of each kind, 762 in all, on a paragraph, a heading, a link, a button, a field, a list, a table and a `div` with paragraphs. This is how many of the 4,797 pairs of a class and an element have the effect that they have without the other stylesheet:

| | Bootstrap 5.3.9 | Pico 2.1.1 | Bulma 1.0.4 | Water 2.1.1 |
| --- | ---: | ---: | ---: | ---: |
| Both linked | 96.8% | 91% | 93.7% | 94.6% |
| The other one in a layer | 99.8% | 99.8% | 100% | 100% |
| `@import "tailwindcss" important` | 100% | 99.8% | 100% | 100% |
| Tailwind's classes in no layer | 99.7% | 98.9% | 99.8% | 100% |

- **What is left.** Bootstrap has a class `shadow-none` too, with `!important`. And Pico has rules for each `li`, so a `list-disc` on the list doesn't reach them.
- **Tailwind's classes in no layer** are what most people in that discussion do, with the three files of `tailwindcss` imported without `layer()`. The base styles then win against your own rules in `@layer base` and `@layer components`, and `space-y-4` and `divide-y` still lose against a rule such as `p { … }`, because their selectors count nothing.
- **The layer `properties`** is where Tailwind has the values for browsers without `@property`, first in its stylesheet and so the weakest. If the page names the other layers before that, `properties` is the last and wins against `shadow-lg`. That goes for Safari before 16.4 and Firefox before 128, and with [the import for a shadow root](#in-a-shadow-root) for all browsers.
- **The base styles:** with them, a list next to Bootstrap, Pico or Water has no points any more. Without them, none of 62 plain elements next to any of the four looks different than before.

## After a mistake

`Compile` stops at the first mistake, as Tailwind does, and returns the same error. For an editor that is not enough: while somebody writes `@apply flexx`, all that the stylesheet defines has to stay known. So since version 1.2 there is a Compiler along with the error if one can tell what the rest means. A build still ends there (`go4wind/tailwind4.go`), unless its `Builder` has `goesOn`.

- **`mistakes`** (`errors.go`) takes the errors of an `@apply`, of functions such as `theme()`, and of `@variant`. By then all themes, utilities and variants of the stylesheet are read, so nothing that comes later depends on the wrong part. Its `note` is deferred where one node is visited: the node stays as it is written, and the walk goes on. The first error is the one that is returned.
- **A class that `@apply` doesn't know** becomes a comment behind those that it knows. It can't stay an `@apply`, since the walk looks at what it has put in once more. And without anything in its place the utility around it would be empty, so the class of the project that has the mistake would not exist.
- **A declaration that somebody is still writing,** such as `col` or `--brand`, is an error of the parser. Such an error has `inDeclaration`. Then `Compile` reads the text again, with a parser that makes comments of these. With [the corrections](#corrected-mistakes) a comment without its end is a mistake too, and that parser goes on after it as Tailwind does, for which it is none.
- **What still ends all:** a bracket or a string without its end, a file that isn't there, `@theme { color: red }`, and more CSS than [`limits.go`](limits.go) allows. Nobody knows what the rest means there, or it would take too long to find out.
- **How it is checked:** `TestAfterMistakes` has each kind. And in every recorded stylesheet we planted a mistake, four kinds in turn, and compared the list of classes, the variants and which names are classes. In 11,183 of 11,234 cases (30 December 2026) all of these are the same as without the mistake. In the other 51 the project's own `@utility` has no CSS, or the mistake is a declaration in a `@custom-variant` which is then used as in `group-x:`.

## Where it is not the same

- A message about a mistake starts with its place, such as `app.css:3:10:`. In Tailwind only those about the syntax do.
- A source map names Tailwind's own stylesheets `tailwindcss/theme.css` and the like. In Tailwind that is their path in `node_modules`.
- Tailwind doesn't print what a variant with `@scope` gives inside of `@keyframes`, but its source map has places for it, which are those in the file and not in the CSS. Here the map leaves them out.
- An error in JavaScript has the words of Go and the place in the file: `config.js:3:9: cannot read "0" of theme() (undefined)`, where Tailwind has "Cannot read properties of undefined (reading '0')".
- When an installed plugin that is here in Go too stops with an error, or needs an engine, that in Go takes its place, with a warning.
- With a config that has `screens` or `containers`, `Variants` lists `max-tablet`, `@card` and the like. Tailwind suggests those of the theme as it was before the config, though the ones of the config work as well.
- daisyUI prints its name when it runs, and the option `logs` turns that off. Here it never does. For an option of the wrong kind, such as `themes: true`, the error says what is wrong with it, where daisyUI has "includes is not a function".
- A plugin that changes something inside of Tailwind's own theme, as in `theme('keyframes').spin.to = {}`, changes it in Node for all stylesheets that the same process builds afterwards. Here it is for the one stylesheet. And `__CSS_VALUES__`, which Tailwind puts into the colors for itself, is one object for all sections that are made of the colors.
- Tailwind crashes at some of the objects that stand for a module or a JSON file, when a config passes one on as a whole: "Cannot convert a Symbol value to a string", or "Maximum call stack size exceeded". Here they are like other objects.
- An `await` outside of a function is an error in `go4windjs`.
- A plugin or a config that was compiled to CommonJS, such as `daisyui.js`, is in `exports.default`. npm's Tailwind stops at such a plugin and finds no setting in such a config, because Node has all exports as the default. Tailwind's standalone program takes them, and so do `go4wind` and `go4windjs`. With `daisyui.js` of five releases (5.0.35 to 5.8.3) it gives the same styles as the program.
- `import { a }` from a CommonJS file is an error in Node if it does not see in the text of the file that `a` is exported, as in `module.exports = Object.assign({}, a)`. Tailwind goes on with jiti then. `go4windjs` finds `a`, and stays with Node's rules for the other imports.
- `export * from` two modules that have the same name is an error in jiti, and with Node 23 or newer always for two CommonJS modules. `go4windjs` takes what the first one has.
- A theme variable that refers to itself, such as `--color-a: theme(--color-a)`, is an error. Tailwind never ends.
- A class name can have 64 variants, 16 compound variants inside each other (`group-has-checked` has two), and selectors of 1,000,000 characters in the stylesheet. With more it makes no CSS. Without these limits one name in a file that is scanned can take all memory: each `[&_&]:` in `[&_&]:[&_&]:flex` makes the selectors twice as long. Tailwind has the same limits on its main branch since 4.3.5. A name can also have 100 brackets inside each other, more than the scanner finds.
- A stylesheet can have 1,000 brackets inside each other, and 1,000 utilities or custom variants that use one another in a row. It can make about 100 MB of CSS, or what `Options.MaxCSS` says, besides 100 times its own length. With more there is an error. Tailwind has none of these limits: it stops with "Maximum call stack size exceeded", or goes on until it has no memory left. In Go, a full stack or memory ends the whole program (`limits.go`). What is made or read on the way to the CSS counts too, such as copies of rules, each import of a stylesheet, values that are read again, what `theme()` goes through in the theme and each run of a plugin, so the limit is one on memory and time as well. Of 410 public projects none makes more than a tenth of it (`TestNesting`, `TestTooLarge`, `TestLongTexts`, `TestChains`).
- A custom variant that uses itself in a list or a stack, such as `@custom-variant a { @variant hover:a { @slot; } }`, is an error that says so. In Tailwind that is "Maximum call stack size exceeded" too.
- A rule without a selector that has nested rules is compiled. Tailwind crashes.
- Tailwind's own stylesheets are built in, so `LoadStylesheet` is not asked for them.
- `LoadFile` finds `tw-animate-css` and `shadcn/tailwind.css`, which themes of shadcn/ui import, also when they are not installed. `css/` has the files of versions 1.5.0 and 4.24.1, unchanged (`node export-packages.mjs` in `reference/tailwind4`). A source map names them `tw-animate-css/tw-animate.css` and `shadcn/tailwind.css`. A mistake that has to do with them is at the `@import`, as with Tailwind's own.
- `LoadFile` also finds `go4wind/extra.css`, with classes for CSS that Tailwind has none for, see "More classes" in the main `NOTES.md`. Without that import nothing is different (`TestExtraIsOff`). npm's Tailwind reads the file too, from a copy in the project. The same goes for `go4wind/typography.css`, see [below](#long-texts).
- Tailwind prints a warning about a `@utility` with a type in `--value(…)` that does not exist. Here that value is left out without one.
- The command also scans the templ component libraries that the project imports, see "Component libraries" in the main `NOTES.md`. `-no-libraries` leaves them out.
- Watch mode always has what a new build gives. Tailwind's command keeps classes that are no longer in any file, and does not see that `.gitignore` changed, until a stylesheet is saved.
- `LoadFile` can read a file with a `#` in its path. Tailwind's error for it is "The argument 'path' must be a string, Uint8Array, or URL without null bytes".
- When the main stylesheet of a folder is that of another folder, and so on in a circle, `LoadFile` goes on with `index.css`. Tailwind stops with "Recursion in resolving".
- A `package.json` that is not valid is an error for the imports that need it. In Tailwind it is one for all imports in the folders below it.
- `LoadFile` does not know `file:` URLs, packages that Yarn keeps in zip files (Plug'n'Play), or names in `NODE_PATH` that are not full paths. It leaves out the longer explanations in some errors about the `exports` of a package.
- `scanner.New` returns an error for a pattern that is not valid, such as `@source not "./{a"`. Tailwind crashes.
- A source without a folder starts from the current folder. Tailwind finds nothing for it.
- `Files` lists each file by the path at which it was found. For one behind a link, Tailwind lists the path without the link too.
- `Scan` reads a file again when its time or its size is another one. Tailwind looks only at the time.
- The scanner skips pipes and devices. Tailwind waits for something to read in them.
- The scanner does not go into this module in a `vendor` folder, or into the caches of the go command, unless a source starts there. It leaves compiled programs out as well, by their first bytes. All of these are full of class names that a project does not use, see "What Go puts into a project" in the main `NOTES.md`.
- The patterns for the files to watch are the same, but if a link leads to a folder, there are some for its real path too.
- What Tailwind's scanner has only for its Vite plugin is not there: reading only the files that a tool names (`scanFiles`).

## Reading the code

Most files are named after the one they are a port of, and the functions are in the same order, so that a change in Tailwind is easy to carry over. These are different:

| Go | Tailwind |
|---|---|
| `compiler.go`, `stylesheet.go` | `index.ts` |
| `optimize_ast.go`, `nesting.go` | `optimizeAst` in `ast.ts` |
| `css_utility.go` | `createCssUtility` in `utilities.ts` |
| `core_utilities.go`, `fixed_utilities.css` | `createUtilities` in `utilities.ts` |
| `classes.go` | `intellisense.ts` |
| `canonicalize_candidates.go`, `canonicalize_signatures.go`, `canonicalize_collapse.go` | `canonicalize-candidates.ts`, its steps in the order of the file, its caches, and `collapseCandidates` |
| `calc.go`, `expand_declaration.go`, `print_candidate.go` | `constant-fold-declaration.ts` and `canonicalize-calc-expressions.ts`, `expand-declaration.ts`, `printCandidate` and `printVariant` in `candidate.ts` |
| `class_order.go`, `../internal/cli/canonicalize.go` | `sort.ts` (see "Sorted class names" in the main `NOTES.md`), `packages/@tailwindcss-cli/src/commands/canonicalize/index.ts` |
| `suggestions.go`, `suggestions.txt` | the calls of `suggest` in `createUtilities`: the values that editors show |
| `arbitrary_value.go`, `is_valid_arbitrary.go` | `decode-arbitrary-value.ts`, `math-operators.ts`, `is-valid-arbitrary.ts` |
| `data_type.go` | `infer-data-type.ts`, `is-color.ts`, `dimensions.ts` |
| `compat.go` | `compat/apply-compat-hooks.ts` |
| `compat_config.go`, `default_theme.json` | `compat/config`, `compat/default-theme.ts`, `compat/colors.ts` |
| `compat_theme.go` | `compat/plugin-functions.ts`, `compat/apply-config-to-theme.ts` |
| `compat_plugin.go` | `compat/plugin-api.ts` |
| `compat_variants.go` | `compat/screens-config.ts`, `theme-variants.ts`, `dark-mode.ts` and `container.ts` |
| `modules.go`, `plugins.go` | what plugins and configs import from `tailwindcss`, and the official plugins |
| `fixes.go`, `components.go` | nothing, see [the corrected mistakes](#corrected-mistakes). `reference/tailwind4/fixes.patch` has the same for Tailwind's files |
| `daisyui.go`, `daisyui/` | `index.js`, `theme/index.js` and `functions/pluginOptionsHandler.js` of daisyUI, and its data |
| `js.go`, `ordered.go` | what JavaScript has and Go does not: `Number()`, `String()`, UTF-16 order, `Map` |
| `tree.go` | `ast.ts` and `postcss-fix-relative-paths/index.ts` in `packages/@tailwindcss-postcss/src` |
| `urls.go` | `packages/@tailwindcss-node/src/urls.ts` |
| `../go4wind/stdio_tailwind4.go`, `../go4wind/postcss.cjs`, `../go4wind/vite.js`, `../go4wind/webpack.cjs` | `packages/@tailwindcss-postcss/src/index.ts`, `packages/@tailwindcss-vite/src/index.ts`, `packages/@tailwindcss-webpack/src/index.ts` |
| `resolve.go` | `loadStylesheet` and `loadModule` in `packages/@tailwindcss-node/src/compile.ts`, and what they use of the npm package `enhanced-resolve` |
| `../go4wind/tailwind4.go` | `packages/@tailwindcss-cli/src/commands/build/index.ts` |
| `scanner/candidate.go` | `crates/oxide/src/extractor`, whose machines are functions here. `scanner/memo.go`, which keeps long lines fast, has no counterpart |
| `scanner/preprocess.go` | `crates/oxide/src/extractor/pre_processors` |
| `scanner/scanner.go`, `scanner/walk.go` | `crates/oxide/src/scanner/mod.rs`, and what it uses of the crates `ignore` and `walkdir` |
| `scanner/globs.go` | `detect_sources.rs` in `crates/oxide/src/scanner`, and `optimize_patterns` in `crates/oxide/src/glob.rs` |
| `scanner/sources.go`, `scanner/defaults.go` | `sources.rs`, `auto_source_detection.rs` and `fixtures` in `crates/oxide/src/scanner` |
| `scanner/rules.go`, `scanner/glob.go` | the crates `ignore` (as changed in `crates/ignore`) and `globset`: the lines of ignore files |
| `scanner/match.go` | the crate `fast-glob`: the patterns of `@source` |
| `scanner/braces.go` | the crate `bexpand`, written from what the scanner does with `{a,b}`, not from its source |

- `throw` and `catch` stand for JavaScript's: a mistake in the stylesheet is a panic that `Compile` and `Build` return as an error.
- A list of nodes is passed as `*[]*node` where Tailwind changes an array in place, because several places can hold the same array.
- Numbers go through `toNumber` and `numberString`, which read and print them as JavaScript does.

## A new version of Tailwind

`go run ./tools/releases update <version>` changes the version in the code, installs it, and writes the CSS files and the data in this folder and all recordings again. A daily run compares the engine with new versions and files an issue: it lists what changed in Tailwind's source, and which of the ported packages and crates came with another version. [tools/releases/README.md](../tools/releases/README.md) has the steps.
