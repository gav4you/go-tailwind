# Tailwind 4 in Go: notes

This package is a port of the compiler of Tailwind CSS 4.3.5 (`packages/tailwindcss/src` in the Tailwind repository). It turns a stylesheet and a list of class names into the CSS that npm `tailwindcss` 4.3.5 gives for them. It uses only the Go standard library, and shares nothing with the Tailwind 3 engine in `tailwind/`: version 4 is a different program, configured in CSS.

## State

Works: everything in a stylesheet (`@import`, `@reference`, `@theme`, `@utility`, `@custom-variant`, `@variant`, `@apply`, `@source`, `@tailwind`, `--alpha()`, `--spacing()`, `--theme()`, `theme()`), every utility and variant, nesting, and the fallbacks for older browsers.

Not there yet:

- finding class names in files; `Sources` and `Root` say where a stylesheet wants them found
- a command, and a place in the `gotw` package
- minified output: Tailwind's command does that with Lightning CSS, after this step
- `@plugin` and `@config`, which load JavaScript, return an error
- source maps, and the class lists for editors

## How it is checked

The Go tests compare the output with recorded output of the npm package, byte for byte. There are no known differences in the CSS.

| Test | What it compares |
|---|---|
| `TestUpstream` | the 2,022 stylesheets in Tailwind's own unit tests that need no JavaScript, with their errors (299 others use plugins or config files) |
| `TestClasses` | the 23,286 utilities that Tailwind suggests in editors, alone and with every modifier (336,085 class names); the 398 suggested variants with 12 utilities each; 52,000 unusual class names, most of them not valid |
| `TestStylesheets` | examples and mistakes written by hand, and 2,300 unusual stylesheets |
| `TestThemePaths` | 14,807 paths into the theme of Tailwind 3, with five themes |

The scripts in `reference/tailwind4` make the recordings in `testdata/tailwind4`. They have larger sets too. Before the first commit the output was also the same for 290,000 unusual class names and for 80,000 unusual stylesheets. To try others:

    cd reference/tailwind4 && npm ci
    node stylesheets.mjs 20000 7 /tmp/stylesheets.json.gz
    TAILWIND4_STYLESHEETS=/tmp/stylesheets.json.gz go test -run TestStylesheets ../../tailwind4
    go test -run XXX -fuzz FuzzCompile ../../tailwind4      # looks for crashes and endless loops

`BenchmarkBuild` makes 1.2 MB of CSS for 4,658 class names in 75 ms. The npm package needs 250 ms for the same the first time, and 110 ms once it is warm.

## Mistakes of Tailwind that are kept

The goal is the same CSS, so these are the same as in 4.3.5. Each has an example in `reference/tailwind4/examples.mjs`.

- Of two equal at-rules next to each other, the second loses all but its first declaration: `@page { margin: 1cm; widows: 2; } @page { size: A4; orphans: 3; }` has no `orphans`.
- When no variable of a `@theme` inside a `@layer` is used, the whole layer goes, with any other rules in it.
- An empty `@keyframes` in `@theme` takes the last node of the stylesheet with it, such as the keyframes of another animation.
- A declaration outside any rule gets no fallback for `color-mix()`.

## Where it is not the same

- `@plugin` and `@config`: see above.
- A theme variable that refers to itself, such as `--color-a: theme(--color-a)`, is an error. Tailwind never ends.
- A rule without a selector that has nested rules is compiled. Tailwind crashes.
- With mistakes in several imported files, the error is about the first file. In Tailwind it depends on which file loads first.
- Tailwind's own stylesheets are built in, so `LoadStylesheet` is not asked for them.
- Tailwind prints a warning about a `@utility` with a type in `--value(…)` that does not exist. Here that value is left out without one.

## Reading the code

Most files are named after the one they are a port of, and the functions are in the same order, so that a change in Tailwind is easy to carry over. These are different:

| Go | Tailwind |
|---|---|
| `compiler.go`, `stylesheet.go` | `index.ts` |
| `optimize_ast.go`, `nesting.go` | `optimizeAst` in `ast.ts` |
| `css_utility.go` | `createCssUtility` in `utilities.ts` |
| `core_utilities.go`, `fixed_utilities.css` | `createUtilities` in `utilities.ts` |
| `arbitrary_value.go` | `decode-arbitrary-value.ts`, `math-operators.ts`, `is-valid-arbitrary.ts` |
| `data_type.go` | `infer-data-type.ts`, `is-color.ts`, `dimensions.ts` |
| `legacy_theme.go`, `default_theme.go` | what `theme()` uses of `compat/` |
| `js.go`, `ordered.go` | what JavaScript has and Go does not: `Number()`, `String()`, UTF-16 order, `Map` |

- `throw` and `catch` stand for JavaScript's: a mistake in the stylesheet is a panic that `Compile` and `Build` return as an error.
- A list of nodes is passed as `*[]*node` where Tailwind changes an array in place, because several places can hold the same array.
- Numbers go through `toNumber` and `numberString`, which read and print them as JavaScript does.

## A new version of Tailwind

1. Set the version in `reference/tailwind4/package.json` and `lib.mjs`, and `Version` in `compiler.go`; run `npm install`.
2. `node export-data.mjs` writes the CSS files and the data in this folder.
3. `git diff v4.3.5 <new tag> -- packages/tailwindcss/src` in a checkout of Tailwind shows what to port.
4. `node harvest-tests.mjs <checkout>` and `node make-fixtures.mjs` record the new output.
