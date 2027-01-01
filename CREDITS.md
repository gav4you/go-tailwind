# Credits

go4wind is a Go port. The code in `tailwind/` and `internal/` translates the following projects (JavaScript, and MIT, unless noted). Their licence texts are in `licenses/`. [NOTICE](NOTICE) has the projects and the texts in one file, for whoever passes on a program with this code in it; `go run ./tools/notice` makes it.

| Project | Version | Copyright | Ported into |
|---|---|---|---|
| [tailwindcss](https://github.com/tailwindlabs/tailwindcss) | 3.4.19 | Tailwind Labs, Inc. | the whole engine; `static_plugins.json` and `default_config.json` (exported data), `internal/culori/names.go` |
| [Preflight](https://github.com/tailwindlabs/tailwindcss/tree/v3.4.19/src/css), the base styles in tailwindcss | as shipped with it | Nicolas Gallagher, Jonathan Neal, Sindre Sorhus, Adam Wathan, Jonathan Reinink | `preflight.css` (verbatim); the one in `tailwind4/css/` is a later version of it |
| [postcss-selector-parser](https://github.com/postcss/postcss-selector-parser) | as shipped with that tailwindcss | Ben Briggs | `selector.go`, `selectorerrors.go`, `spparser.go`, `unesc`; `jsselector.go` (6.1.6 and 7.2.1, for plugins) |
| [cssesc](https://mths.be/cssesc) (vendored in postcss-selector-parser) | 3.0.0 | Mathias Bynens | `cssescIdentifier` in `util.go` |
| [postcss-js](https://github.com/postcss/postcss-js) | as shipped with that tailwindcss | Andrey Sitnik | `style.go` (object styles to CSS); `jsstyles.go` (4.1.0, for plugins) |
| [camelcase-css](https://github.com/stevenvachon/camelcase-css) (a dependency of postcss-js) | 2.0.1 | Steven Vachon | `camelCase` in `jsstyles.go` |
| [postcss-nested](https://github.com/postcss/postcss-nested) | as shipped with that tailwindcss | Andrey Sitnik | `style.go` (nesting) |
| [autoprefixer](https://github.com/postcss/autoprefixer) | bundled in that tailwindcss, `peers/index.js` (^10.4.20) | Andrey Sitnik | `autoprefixer.go`, `autoprefixer_gradient.go` |
| [browserslist](https://github.com/browserslist/browserslist) | bundled (^4.24.0) | Andrey Sitnik | `browserslist.go`; `autoprefixer_data.json` (selected browsers, exported by `reference/export-autoprefixer.cjs`) |
| [caniuse-lite](https://github.com/browserslist/caniuse-lite) (data **CC BY 4.0**, from caniuse.com by Alexis Deveria; this is a selection of it) | bundled | Ben Briggs | `autoprefixer_data.json` (agents, their versions and prefix data) |
| [fraction.js](https://github.com/rawify/Fraction.js) | bundled (4.x) | Robert Eisele | `frac` in `autoprefixer.go` |
| [postcss-value-parser](https://github.com/TrySound/postcss-value-parser) | 4.2.0 | Bogdan Chadkin | `vparser.go`; `vpUnit` and `vpWalk` in `cssnano_values.go` |
| [postcss](https://github.com/postcss/postcss) | 8.5.35 (tokenizer, parser, Stringifier, `list`, Container/Root normalize), also as they were in some versions before | Andrey Sitnik | `print.go`, `parse.go`, `css.go`, `vparser.go` (`listSplit`); `jscss.go`, `jspostcss.go` (its nodes and how it runs plugins, for configs) |
| [cssnano](https://github.com/cssnano/cssnano), with stylehacks and the plugins of its default preset that are not listed by themselves | bundled (^6.1.2) | Ben Briggs | `cssnano*.go`; `cssnano_data.json` (exported by `reference/export-cssnano.cjs`) |
| [postcss-minify-font-values](https://github.com/cssnano/cssnano/tree/master/packages/postcss-minify-font-values) | bundled with cssnano | Bogdan Chadkin | `cssnano_values.go` |
| [postcss-minify-params](https://github.com/cssnano/cssnano/tree/master/packages/postcss-minify-params) and postcss-normalize-charset | bundled with cssnano | Bogdan Chadkin | `cssnano.go` |
| [postcss-discard-overridden](https://github.com/cssnano/cssnano/tree/master/packages/postcss-discard-overridden) | bundled with cssnano | Justineo | `cssnano.go` |
| [postcss-calc](https://github.com/postcss/postcss-calc) | bundled (^9.0.1) | Andy Jansson, Maxime Thirouin | `cssnano_calc.go` |
| [normalize-url](https://github.com/sindresorhus/normalize-url) | as adapted in cssnano | Sindre Sorhus | `cssnano_url.go` |
| [is-color-stop](https://github.com/pigcan/is-color-stop) | as adapted in cssnano | pigcan | `isColorStop` in `cssnano_values.go` |
| [colord](https://github.com/omgovich/colord) | bundled (^2.9.3) | Vlad Shilov | `cssnano_color.go`; `cssnano_data.json` (the names of colours) |
| [caniuse-api](https://github.com/Nyalab/caniuse-api) | bundled (^3.0.0) | Sébastien Balayn | `browsersSupport` in `cssnano.go`; `cssnano_data.json` (which browsers know a feature, from caniuse-lite) |
| [SVGO](https://github.com/svg/svgo) | bundled (^3.2.0) | Kir Belevich | `internal/svgo/`; `internal/svgo/data.json` (exported by `reference/export-cssnano.cjs`) |
| [Snap.svg](https://github.com/adobe-webplatform/Snap.svg) (**Apache-2.0**) | as adapted in SVGO | Adobe Systems Incorporated | `arcToCurves` in `internal/svgo/merge.go` |
| [sax](https://github.com/svg/sax) (**ISC**) | bundled (^0.2.0) | Isaac Z. Schlueter and Contributors | `internal/svgo/parse.go` |
| [CSSO](https://github.com/css/csso) | bundled (^5.0.5) | Sergey Kryzhanovsky, Roman Dvornov | `internal/svgo/style.go` |
| [CSSTree](https://github.com/csstree/csstree) (`css-tree.txt`) | bundled (^2.2.1) | Roman Dvornov | how CSSO reads and prints a style, in `internal/svgo/style.go` |
| [MDN data](https://github.com/mdn/data) (**CC0-1.0**, which asks for no notice) | as adapted in cssnano | Mozilla Contributors | `cssnano_data.json` (the initial values) |
| [postcss-import](https://github.com/postcss/postcss-import) | 15.1.0 | Maxime Thirouin, Jason Campbell, Kevin Mårtensson | `import.go` |
| [resolve](https://github.com/browserify/resolve) | 1.22.14 | James Halliday | `cssResolver` in `import.go` |
| [fast-glob](https://github.com/mrmlnc/fast-glob) | 3.3.3 | Denis Malinochkin | `glob.go` (which folders to read, "!" patterns) |
| [picomatch](https://github.com/micromatch/picomatch) | 2.3.2 | Jon Schlinkert | `globseg.go` (matching a name) |
| [is-glob](https://github.com/micromatch/is-glob) | 4.0.3 | Jon Schlinkert | `startsGlob` in `globseg.go` |
| [glob-parent](https://github.com/gulpjs/glob-parent) (**ISC**) | 6.0.2 | Elan Shanker, Blaine Bublitz, Eric Schoffstall and other contributors | `startsGlob` in `globseg.go` |
| [tailwind-scrollbar](https://github.com/adoxography/tailwind-scrollbar) | 3.1.0 | Graham Still | `plugins.go` (ScrollbarPlugin) |
| [tailwindcss-rtl](https://github.com/20lives/tailwindcss-rtl) | 0.9.0 | 20lives | `plugins.go` (RTLPlugin) |
| [@tailwindcss/forms](https://github.com/tailwindlabs/tailwindcss-forms) | 0.5.11 | Tailwind Labs, Inc. | `forms.go` |
| [@tailwindcss/typography](https://github.com/tailwindlabs/tailwindcss-typography) | 0.5.20 | Tailwind Labs, Inc. | `typography.go`; `typography.json` (its styles, exported by `reference/export-typography.cjs`) |
| [@tailwindcss/line-clamp](https://github.com/tailwindlabs/tailwindcss-line-clamp) | 0.4.4 | Tailwind Labs | `lineClampPlugin` in `plugins.go` |
| [@tailwindcss/aspect-ratio](https://github.com/tailwindlabs/tailwindcss-aspect-ratio) | 0.4.2 | Tailwind Labs | `aspectratio.go` |
| [@tailwindcss/container-queries](https://github.com/tailwindlabs/tailwindcss-container-queries) (the npm package has no licence file; the text is from its repository) | 0.1.1 | Tailwind Labs | `containerqueries.go` |
| [@tailwindcss/language-service](https://github.com/tailwindlabs/tailwindcss-intellisense) | 0.16.0 | Tailwind Labs, Inc. | `internal/intellisense/`, for what an editor shows; its settings and its own requests in `go4wind/languageserver.go` |
| [@csstools/css-calc](https://github.com/csstools/postcss-plugins/tree/main/packages/css-calc) | 2.1.2 | Romain Menke, Antonio Laguna | `internal/intellisense/calc.go` |
| [tailwindcss-animate](https://github.com/jamiebuilds/tailwindcss-animate) | 1.0.7 | Jamie Kyle | `animate.go` |
| [Flowbite](https://github.com/themesberg/flowbite) | 2.5.2 | Bergside Inc. | `flowbite/plugin.js` (verbatim), `flowbite/classes.txt` (the classes in its scripts, listed by `reference/export-flowbite.cjs`) |
| [daisyUI](https://github.com/saadeghi/daisyui) | 4.12.24 | Pouya Saadeghi | `daisyui.go`; `daisyui/*.json` (its styles and themes, exported by `reference/export-daisyui.cjs`) |
| [culori](https://github.com/Evercoder/culori) | 3.3.0 | Dan Burzo | `internal/culori/culori.go`, `jsculori.go` |
| [css-selector-tokenizer](https://github.com/css-modules/css-selector-tokenizer) | 0.8.0 | Tobias Koppers | `daisyuiEscape` in `daisyui.go` |
| [lodash](https://github.com/lodash/lodash) | 4.18.1 | OpenJS Foundation and other contributors; Jeremy Ashkenas, DocumentCloud and Investigative Reporters & Editors | `lodash.go` (the functions that plugins use); its minified file in `testdata/random/programs.json.gz` |
| [mini-svg-data-uri](https://github.com/tigt/mini-svg-data-uri) | 1.4.4 | Taylor Hunt | `svgToDataURI` in `forms.go` |
| [fdlibm](https://www.netlib.org/fdlibm/) (its own permissive licence) | the angle functions, logarithms and `exp` of 5.3, as V8 has them | Sun Microsystems, Inc. | `internal/jsmath/angles.go`, `logs.go` |
| [Arm Optimized Routines](https://github.com/ARM-software/optimized-routines) (MIT OR Apache-2.0 WITH LLVM-exception; used under MIT), which glibc has | 25.01 (`pow.c`) | Arm Limited | `internal/jsmath/pow.go`, `powtables.go` |
| [msun](https://github.com/freebsd/freebsd-src/tree/main/lib/msun) of FreeBSD (the licence of fdlibm) | `s_cbrt.c` as V8 has it | Sun Microsystems, Inc.; optimized by Bruce D. Evans | `internal/jsmath/cbrt.go` |
| how [V8](https://github.com/v8/v8/blob/main/src/numbers/conversions.cc) writes a number with a base, and reads one (BSD-3-Clause) | as in Node 18 to 24 | the V8 project authors | `internal/jsmath/base.go`, `number.go` |
| the sort of [V8](https://github.com/v8/v8/blob/main/third_party/v8/builtins/array-sort.tq) (**Python's licence**, `python.txt`) | as in Node 24, with the sort of [Python](https://github.com/python/cpython/blob/main/Objects/listobject.c) in it | Python Software Foundation | `internal/jssort/jssort.go` |

## go4windjs/

The module `go4windjs/` uses these Go modules. None of their code is in this repository, but it is in a program that is built with `go4windjs`, which then has to carry their licences. A dash marks a part of the module above it that comes from somewhere else.

| Module | Licence | Copyright | For |
|---|---|---|---|
| [goja](https://github.com/dop251/goja) | MIT | Dmitry Panov; Robert Krimen (its parser) | running JavaScript |
| – its `ftoa/`, from Rhino | a permissive one (`LICENSE_LUCENE` there) | Lucent Technologies | numbers as text |
| – its `ftoa/internal/fast/`, from V8 | BSD-3-Clause | the V8 project authors | numbers as text |
| [esbuild](https://github.com/evanw/esbuild) | MIT | Evan Wallace | compiling TypeScript and ES modules |
| – its `internal/xxhash/` | MIT | Caleb Spare | used by esbuild |
| – its `internal/fs/filepath.go`, from Go | BSD-3-Clause | The Go Authors | used by esbuild |
| [golang.org/x/text](https://pkg.go.dev/golang.org/x/text) | BSD-3-Clause | The Go Authors | sorting text (`localeCompare`), Unicode |
| [sourcemap](https://github.com/go-sourcemap/sourcemap) | BSD-2-Clause | The github.com/go-sourcemap/sourcemap Contributors | lines and columns in errors |
| [regexp2](https://github.com/dlclark/regexp2) | MIT | Doug Clark | regular expressions, for goja |
| – most of it, from .NET (`ATTRIB` there) | MIT | Microsoft Corporation | |
| – a few functions, from Go (`ATTRIB` there) | BSD-3-Clause | The Go Authors | |
| – its `syntax/ecma_unicode_tables.go`, from the Unicode data | Unicode-3.0 | Unicode, Inc. | |
| [pprof](https://github.com/google/pprof) | Apache-2.0 | Google Inc. | used by goja |
| [golang.org/x/sys](https://pkg.go.dev/golang.org/x/sys) | BSD-3-Clause | The Go Authors | used by esbuild |

Its tests use three npm packages, unchanged in `go4windjs/testdata/node_modules/`: [tailwindcss-animate](https://github.com/jamiebuilds/tailwindcss-animate) 1.0.7 (MIT, Jamie Kyle), [@tailwindcss/container-queries](https://github.com/tailwindlabs/tailwindcss-container-queries) 0.1.1 (MIT, Tailwind Labs; the npm package has no licence file, the text is in `licenses/tailwindcss-container-queries.txt`) and [tailwindcss-view-transitions](https://github.com/ekafyi/tailwindcss-view-transitions) 0.1.1 (MIT, Eka). What `go4windjs migrate` makes of the last one is in `go4windjs/testdata/migrated/packages.js`. The package `postcss` in `go4windjs/testdata/config/installed-postcss/` was written for the tests.

## tailwind4/ (MIT)

The packages `tailwind4/` and `tailwind4/scanner/` are a Go port of the compiler and the scanner of Tailwind CSS 4, `go4wind/tailwind4.go` is one of its command, and `go4wind/stdio_tailwind4.go` with `go4wind/postcss.cjs`, `go4wind/vite.js`, `go4wind/webpack.cjs` and `go4wind/bun.js` one of its plugins for PostCSS, Vite and Bun and its loader for webpack. The licence texts are in `licenses/`.

| Project | Version | Copyright | Ported into |
|---|---|---|---|
| [tailwindcss](https://github.com/tailwindlabs/tailwindcss) | 4.3.5 | Tailwind Labs, Inc. | both packages, `go4wind/tailwind4.go`, `go4wind/stdio_tailwind4.go`, `go4wind/postcss.cjs`, `go4wind/vite.js`, `go4wind/webpack.cjs`, `go4wind/bun.js`; `css/` (verbatim), `fixed_utilities.css` and `default_theme.json` (exported data) |
| [daisyUI](https://github.com/saadeghi/daisyui) | 5.8.3 | Pouya Saadeghi | `daisyui.go`; `daisyui/*.json` (its styles and themes, exported by `reference/tailwind4/export-daisyui.mjs`) |
| [tw-animate-css](https://github.com/Wombosvideo/tw-animate-css) | 1.5.0 | Wombosvideo (Luca Bosin) | `css/tw-animate-css/` (its stylesheets, unchanged, copied by `reference/tailwind4/export-packages.mjs`) |
| [shadcn](https://github.com/shadcn-ui/ui) | 4.24.1 | shadcn | `css/shadcn/` (its stylesheet, unchanged, copied by `reference/tailwind4/export-packages.mjs`) |
| [@tailwindcss/typography](https://github.com/tailwindlabs/tailwindcss-typography) | 0.5.20 | Tailwind Labs, Inc. | `css/go4wind/typography.css` (its classes, variants and look, in rules of another form) |
| [postcss-import](https://github.com/postcss/postcss-import) | as adapted in tailwindcss 4.3.5 | Maxime Thirouin, Jason Campbell, Kevin Mårtensson | `parseImport` in `at_import.go` |
| [Vite](https://github.com/vitejs/vite) | as adapted in tailwindcss 4.3.5 | VoidZero Inc. and Vite contributors | `urls.go` |
| [enhanced-resolve](https://github.com/webpack/enhanced-resolve) | 5.27.3 | JS Foundation and other contributors | `resolve.go` |
| [ignore](https://github.com/BurntSushi/ripgrep/tree/master/crates/ignore) (MIT OR Unlicense; used under MIT) | as adapted in tailwindcss 4.3.5 | Andrew Gallant | `scanner/rules.go`, `scanner/walk.go` |
| [globset](https://github.com/BurntSushi/ripgrep/tree/master/crates/globset) (MIT OR Unlicense; used under MIT) | 0.4.20 | Andrew Gallant | `scanner/glob.go` |
| [walkdir](https://github.com/BurntSushi/walkdir) (MIT OR Unlicense; used under MIT) | 2.5.0 | Andrew Gallant | `scanner/walk.go` |
| [fast-glob](https://github.com/shulaoda/fast-glob) (the Rust library; `fast-glob-rust.txt`) | 0.4.3 | Devon Govett, shulaoda | `scanner/match.go` |

Its other plugins are those in `tailwind/`, see above.

`css/go4wind/extra.css` was written for go4wind. The names of its classes for the safe areas of a phone, such as `pb-safe-or-4`, are those of [tailwindcss-safe-area](https://github.com/mvllow/tailwindcss-safe-area) (MIT, mvllow), and `corner-*`, `content-visibility-*`, `interpolate-size-*`, `text-stable` and `standalone` are named as in open pull requests of tailwindcss. The CSS is not from there.

The idea of [base styles for a part of the page](docs/config.md#base-styles-for-a-part-of-the-page) is from [tailwindcss-scoped-preflight](https://github.com/Roman86/tailwindcss-scoped-preflight) (MIT, Roman Kozodoi). No code of it is here.

[A theme from a design program](docs/themes.md#colors-from-a-design-program), `internal/designtokens`, was written for go4wind. The formats are those of the [Design Tokens Community Group](https://www.designtokens.org/tr/2025.10/format/), of [Tokens Studio](https://github.com/tokens-studio/figma-plugin) and of [Style Dictionary](https://github.com/style-dictionary/style-dictionary) (Apache-2.0). Style Dictionary and [Terrazzo](https://github.com/terrazzoapp/terrazzo) (MIT) were run to compare the values. No code of them is here.

[The shades of a color](docs/themes.md#shades-of-a-color), `internal/shades`, were written for go4wind. The table in it has the colors of the theme of tailwindcss 4.3.5 (MIT, Tailwind Labs, Inc.), and the color space is [OKLCH](https://bottosson.github.io/posts/oklab/) by Björn Ottosson. That the difference of two numbers says whether a text can be read is the idea of the [magic number](https://designsystem.digital.gov/design-tokens/color/overview/) in the design system of the government of the United States, which is in the public domain. No code of it is here.

[The switch for the theme](docs/themes.md#a-switch-for-the-theme), `internal/themeswitch/switch.js`, was written for go4wind. The attribute `data-set-theme` is the one of [theme-change](https://github.com/saadeghi/theme-change) (MIT, Pouya Saadeghi). That a script in the head sets the theme before the page shows, and that all tabs follow, is as in [next-themes](https://github.com/pacocoursey/next-themes) (MIT, Paco Coursey).

Most of [the corrections](docs/fixes.md) behind `@import "go4wind/fixes.css"` are ported from pull requests of tailwindcss (MIT) that were open on 30 December 2026. They are in the files of the port, each with the number of its pull request, and `reference/tailwind4/fixes.patch` has them for Tailwind's own source. It also has six corrections for shorter class names that Tailwind has merged and not released. [The notes](tailwind4/NOTES.md#corrected-mistakes) say where go4wind goes further, and which corrections are its own. These are the authors, with the numbers of their pull requests:

- abdelrhmanahmed: 20521
- adityajai119: 20783, 20788
- Amiraslan Muradov: 20789
- Amirul Ikmal: 20859
- Archit Singh: 20861
- asssslay: 20825, 20826, 20827, 20828, 20829, 20830, 20832, 20833, 20834, 20835
- b84330808: 20630, 20664
- Brandon McConnell: 17945
- Faris Basha TM: 20872
- James Gore: 20394
- Jeshua Castro: 20887
- Johann Pinson: 20555
- Jordan Pittman: 19254
- konaito: 20797
- koreahghg: 20445, 20606
- Mantas Kantautas: 20598
- Margulan Baizhakyp: 20853
- Mufasil Iqbal: 20784
- Nick Kotte: 20886
- Otavio Rampinelli and Robin Malfait: 20609
- Ragib MRB: 20732
- Robin Malfait: 20735
- Robin Malfait and Ragib MRB: 20738
- Siyan Zhao: 20875
- Vitor Felicio: 20766
- Yarchik: 20604

Tailwind's scanner also uses the Rust library [bexpand](https://crates.io/crates/bexpand) (MPL-2.0) for patterns with braces. No code of it was read for this port: `scanner/braces.go` was written from what the scanner returns for such patterns.

## internal/lightningcss/ (MPL-2.0)

The package `internal/lightningcss/` is a Go port of the parts of the Rust crates below that Next.js's Turbopack runs on Postiz's stylesheet (PM decision 9a). These crates are under the Mozilla Public License 2.0, a file-level copyleft: the ported Go files stay under MPL-2.0 (each carries the MPL header and names its source) while the rest of go4wind is under the Apache License 2.0. Licence texts are in `licenses/`.

| Crate | Version | Copyright | Ported into |
|---|---|---|---|
| [lightningcss](https://github.com/parcel-bundler/lightningcss) | 1.0.0-alpha.72 (npm 1.33.0, git tag v1.33.0) | Devon Govett | the minifier, the property handlers and typed values (`handlers_*.go`, `background.go`, `color.go`, `colorspace.go`, `values.go`, `numeric.go`, `typed.go`, ...) and the printer; `data/compat.json`, `data/prefixes.json`, `data/properties.json`, `data/enums.json` (exported by `reference/export-lightningcss-tables.cjs`) |
| [cssparser](https://github.com/servo/rust-cssparser) | 0.37.0 | Simon Sapin and the Servo Project Developers | `tokenizer.go`, `parser.go`, `serialize.go` |
| [cssparser-color](https://github.com/servo/rust-cssparser) (`cssparser.txt`) | 0.5.0 | Emilio Cobos Álvarez and the Servo Project Developers | colour parsing in `color.go` |
| [parcel_selectors](https://github.com/parcel-bundler/lightningcss/tree/master/selectors) | 0.28.3 | The Servo Project Developers (fork maintained by Devon Govett) | selector parsing and printing |
| [dtoa-short](https://github.com/upsuper/dtoa-short) | 0.3.5 | Xidorn Quan | number printing in `serialize.go` |
| [dtoa](https://github.com/dtolnay/dtoa) (MIT OR Apache-2.0; used under MIT) | 1.0.9 | David Tolnay; for what it ports from [RapidJSON](https://github.com/Tencent/rapidjson) (MIT): THL A29 Limited, a Tencent company, and Milo Yip | the digits of numbers in `grisu.go`, and their layout in `serialize.go` |
| [Arm Optimized Routines](https://github.com/ARM-software/optimized-routines) (MIT OR Apache-2.0 WITH LLVM-exception; used under MIT), which glibc has | 25.01 | Arm Limited | sines, powers and logarithms in `libm.go` |

`testdata/lightningcss/upstream.json` holds the inputs of lightningcss's own unit tests (`src/lib.rs` at v1.33.0, MPL-2.0), taken by `reference/harvest-lightningcss-tests.cjs`, with npm lightningcss 1.33.0's output for each. `testdata/lightningcss/colors.json` holds cases written for this port, some with colour values from those tests, and the same oracle's output. `reference/compare-shipped.cjs`, `reference/make-shipped.cjs`, `reference/make-lightningcss-fixtures.cjs`, `reference/make-color-fixtures.cjs` and `reference/lcss-oracle.cjs` run lightningcss 1.33.0 from npm as the oracle for that port.

`reference/tailwind-tests/` contains two test files copied verbatim from tailwindcss v3.4.19 (`tests/default-extractor.test.js`, `tests/extractor-edge-cases.test.js`; MIT, Tailwind Labs, Inc.); `testdata/tailwind-extractor-tests.json` and `testdata/extractor-e2e/` are derived from them.

The autoprefixer fixtures (`testdata/autoprefixer/`), @apply fixtures (`testdata/apply/`), layer fixtures (`testdata/layers/`), import fixtures (`testdata/imports/`), parser fixtures (`testdata/parser/`), content fixtures (`testdata/glob.json`, `testdata/mixed/`) and the app in `examples/mixed/` are self-written or random inputs run through the real Tailwind 3, postcss-import 15.1.0 and postcss 8.5.26.

Part of the test data in `testdata/` is made from the Postiz (AGPL-3.0) frontend at tag v2.26.4, see [THIRD-PARTY.md](THIRD-PARTY.md). No Postiz code is copied into the Go code: Postiz's inline `child`/`child-hover` variant plugin is two `addVariant` calls, re-expressed in `plugins.go`.
