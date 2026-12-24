# Tailwind 4 in Go: notes

This package is a port of the compiler of Tailwind CSS 4.3.5 (`packages/tailwindcss/src` in the Tailwind repository). It turns a stylesheet and a list of class names into the CSS that npm `tailwindcss` 4.3.5 gives for them. The package `scanner` in it is a port of Tailwind's scanner (`crates/oxide`), which finds the class names in the files of a project. Both use only the Go standard library, and share nothing with the Tailwind 3 engine in `tailwind/`: version 4 is a different program, configured in CSS.

The command `gotw` and the package `gotw` build with them, the way Tailwind's command does (npm `@tailwindcss/cli`):

    c, err := tailwind4.Compile(css, tailwind4.Options{Base: folder, LoadStylesheet: tailwind4.LoadFile})
    s, err := scanner.New(scanner.Sources(c, folder))
    css, err = c.Build(s.Scan())

## State

Works:

- everything in a stylesheet (`@import`, `@reference`, `@theme`, `@utility`, `@custom-variant`, `@variant`, `@apply`, `@source`, `@tailwind`, `--alpha()`, `--spacing()`, `--theme()`, `theme()`), every utility and variant, nesting, and the fallbacks for older browsers
- finding class names in the files that a stylesheet names, or in the whole project without what git ignores, in all languages that Tailwind treats in a way of their own
- finding the stylesheets that `@import` names, in the project and in the packages in `node_modules`
- building with the command, from a stylesheet to a file, and again when a file changes
- the lists of class names and variants that editors suggest, and whether a class name has CSS (`classes.go`); `gotw check` uses them

Not there yet:

- minified output: Tailwind's command does that with Lightning CSS, after this step
- `@plugin` and `@config`, which load JavaScript, return an error
- source maps

## How it is checked

The Go tests compare the output with recorded output of the npm packages, byte for byte. There are no known differences in the CSS, in the class names found, or in the files that the command writes.

| Test | What it compares |
|---|---|
| `TestUpstream` | the 2,022 stylesheets in Tailwind's own unit tests that need no JavaScript, with their errors (299 others use plugins or config files) |
| `TestClasses` | the 23,286 utilities that Tailwind suggests in editors, alone and with every modifier (336,085 class names); the 398 suggested variants with 12 utilities each; 52,000 unusual class names, most of them not valid |
| `TestClassList` | the class names and the variants that Tailwind suggests in editors, with the default stylesheet and seven unusual ones, and which of them have no CSS |
| `TestHasClass` | which of the 52,000 unusual class names have CSS |
| `TestStylesheets` | examples and mistakes written by hand, and 2,300 unusual stylesheets |
| `TestThemePaths` | 14,807 paths into the theme of Tailwind 3, with five themes |
| `TestTexts` in `scanner` | the class names in the 1,731 strings of the source and the tests of Tailwind's scanner, each read as 16 languages, and in 40,000 random texts |
| `TestTrees` in `scanner` | the files that sources name, in 47 folders of the tests of Tailwind's scanner, and in 2,000 random ones with links, git repositories and ignore files |
| `TestPatterns` in `scanner` | the files that 4,000 random patterns name in one folder, in `@source` and in `.gitignore` files, valid or not |
| `TestLoadFile` | the stylesheets that 7,329 imports find in 326 projects, most of them random, with packages and links; or the error |
| `TestTailwind4Projects` in `gotw` | the file that the command writes for eight small projects, or its error. One is a web app with templ files. |
| `TestBuilderEdits` in `gotw` | what watch mode has after each of 200 random edits of a project, next to a new build |

The scripts in `reference/tailwind4` make the recordings in `testdata/tailwind4`. For the scanner and the imports they also have examples of what random input misses. These were found by changing the Go code in one place at a time, to see which changes no test noticed.

The scripts can make larger sets too. Before the first commit the output was also the same for 290,000 unusual class names and for 80,000 unusual stylesheets, and the scanner found the same in 2.6 million random texts, in 72,000 random folders, and in 267,000 files of real projects. 547,200 imports in 22,800 random projects found the same stylesheets, and the two commands wrote the same files for 1,350 random projects. To try others:

    cd reference/tailwind4 && npm ci
    node stylesheets.mjs 20000 7 /tmp/stylesheets.json.gz
    node texts.mjs 200000 7 /tmp/texts.json.gz
    node trees.mjs 5000 7 /tmp/trees.json.gz
    node patterns.mjs 5000 7 /tmp/patterns.json.gz
    node imports.mjs 1000 7 /tmp/imports.json.gz
    TAILWIND4_STYLESHEETS=/tmp/stylesheets.json.gz go test -run TestStylesheets ../../tailwind4
    TAILWIND4_TEXTS=/tmp/texts.json.gz go test -run TestTexts ../../tailwind4/scanner
    TAILWIND4_TREES=/tmp/trees.json.gz go test -run TestTrees ../../tailwind4/scanner
    TAILWIND4_PATTERNS=/tmp/patterns.json.gz go test -run TestPatterns ../../tailwind4/scanner
    TAILWIND4_IMPORTS=/tmp/imports.json.gz go test -run TestLoadFile ../../tailwind4

These look for crashes and endless loops:

    go test -run XXX -fuzz FuzzCompile ../../tailwind4
    go test -run XXX -fuzz FuzzExtract ../../tailwind4/scanner
    go test -run XXX -fuzz FuzzPattern ../../tailwind4/scanner

`BenchmarkBuild` makes 1.2 MB of CSS for 4,658 class names in 75 ms. The npm package needs 250 ms for the same the first time, and 110 ms once it is warm.

A scan takes about as long as with the npm package: 45 ms for the 549 files of the Tailwind repository. It takes 9 ms when no file has changed. For the 269 files of this repository (`BenchmarkScan`) it is 170 ms against 140 ms, because one of them has 14 MB, which the npm package reads with several threads.

For the project with templ files in `testdata/tailwind4/projects`, `gotw` takes 9 ms and Tailwind's command 115 ms.

## Mistakes of Tailwind that are kept

The goal is the same CSS, so these are the same as in 4.3.5. Each but the last has an example in `reference/tailwind4/examples.mjs`, or in `trees.mjs` for the scanner.

- Of two equal at-rules next to each other, the second loses all but its first declaration: `@page { margin: 1cm; widows: 2; } @page { size: A4; orphans: 3; }` has no `orphans`.
- When no variable of a `@theme` inside a `@layer` is used, the whole layer goes, with any other rules in it.
- An empty `@keyframes` in `@theme` takes the last node of the stylesheet with it, such as the keyframes of another animation.
- A declaration outside any rule gets no fallback for `color-mix()`.
- The scanner takes a file in a pattern for a folder when the root of the file system has a folder of that name. If `src/etc` is a file, `@source "./src/etc"` searches all of `src`.
- The command also scans the file that it wrote before, unless git ignores it or the stylesheet has `@source not` for it. A variable of the theme that is in that file stays in it, also when nothing else uses it any more.

## Where it is not the same

- `@plugin` and `@config`: see above.
- A theme variable that refers to itself, such as `--color-a: theme(--color-a)`, is an error. Tailwind never ends.
- A rule without a selector that has nested rules is compiled. Tailwind crashes.
- With mistakes in several imported files, the error is about the first file. In Tailwind it depends on which file loads first.
- Tailwind's own stylesheets are built in, so `LoadStylesheet` is not asked for them.
- Tailwind prints a warning about a `@utility` with a type in `--value(…)` that does not exist. Here that value is left out without one.
- The command also scans the templ component libraries that the project imports, see "Component libraries" in the main `NOTES.md`. `-no-libraries` leaves them out.
- With the command, a path in `-i` starts from the current folder, as for Tailwind 3. In Tailwind's command it starts from `--cwd`.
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
- What Tailwind's scanner has only for tools such as Vite is not there: patterns for the files to watch (`globs`, `normalizedSources`), and reading only the files that a tool names (`scanFiles`).

## Reading the code

Most files are named after the one they are a port of, and the functions are in the same order, so that a change in Tailwind is easy to carry over. These are different:

| Go | Tailwind |
|---|---|
| `compiler.go`, `stylesheet.go` | `index.ts` |
| `optimize_ast.go`, `nesting.go` | `optimizeAst` in `ast.ts` |
| `css_utility.go` | `createCssUtility` in `utilities.ts` |
| `core_utilities.go`, `fixed_utilities.css` | `createUtilities` in `utilities.ts` |
| `classes.go` | `intellisense.ts`, without the modifiers |
| `suggestions.go`, `suggestions.txt` | the calls of `suggest` in `createUtilities`: the values that editors show |
| `arbitrary_value.go` | `decode-arbitrary-value.ts`, `math-operators.ts`, `is-valid-arbitrary.ts` |
| `data_type.go` | `infer-data-type.ts`, `is-color.ts`, `dimensions.ts` |
| `legacy_theme.go`, `default_theme.go` | what `theme()` uses of `compat/` |
| `js.go`, `ordered.go` | what JavaScript has and Go does not: `Number()`, `String()`, UTF-16 order, `Map` |
| `resolve.go` | `loadStylesheet` in `packages/@tailwindcss-node/src/compile.ts`, and what it uses of the npm package `enhanced-resolve` |
| `../gotw/tailwind4.go` | `packages/@tailwindcss-cli/src/commands/build/index.ts` |
| `scanner/candidate.go` | `crates/oxide/src/extractor`, whose machines are functions here |
| `scanner/preprocess.go` | `crates/oxide/src/extractor/pre_processors` |
| `scanner/scanner.go`, `scanner/walk.go` | `crates/oxide/src/scanner/mod.rs`, and what it uses of the crates `ignore` and `walkdir` |
| `scanner/sources.go`, `scanner/defaults.go` | `sources.rs`, `auto_source_detection.rs` and `fixtures` in `crates/oxide/src/scanner` |
| `scanner/rules.go`, `scanner/glob.go` | the crates `ignore` (as changed in `crates/ignore`) and `globset`: the lines of ignore files |
| `scanner/match.go` | the crate `fast-glob`: the patterns of `@source` |
| `scanner/braces.go` | the crate `bexpand`, written from what the scanner does with `{a,b}`, not from its source |

- `throw` and `catch` stand for JavaScript's: a mistake in the stylesheet is a panic that `Compile` and `Build` return as an error.
- A list of nodes is passed as `*[]*node` where Tailwind changes an array in place, because several places can hold the same array.
- Numbers go through `toNumber` and `numberString`, which read and print them as JavaScript does.

## A new version of Tailwind

`go run ./tools/releases update <version>` changes the version in the code, installs it, and writes the CSS files and the data in this folder and all recordings again. A daily run compares the engine with new versions and files an issue: it lists what changed in Tailwind's source, and which of the ported packages and crates came with another version. [tools/releases/README.md](../tools/releases/README.md) has the steps.
