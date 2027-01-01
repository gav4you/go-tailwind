# Third-party content in this repository

The Go code's own sources and licences are listed in `CREDITS.md` (Tailwind CSS, autoprefixer, postcss and the other MIT projects it ports; caniuse-lite data under CC BY 4.0). This file covers the third-party *content* committed as test data.

None of it is in the released Go module, because `testdata/` has a `go.mod` of its own. The licence texts are in `testdata/licenses/` and `testdata/sheets/licenses/`.

## Postiz (AGPL-3.0)

The files in the sections below, up to "Not committed", are made from [Postiz](https://github.com/gitroomhq/postiz-app/tree/v2.26.4) v2.26.4, commit `2174aebd2a17663f7617c6e84d481e81a67130d0`. Postiz is Copyright (C) 2025 Nevo David and under the GNU Affero General Public License v3.0 ([text](testdata/licenses/AGPL-3.0.txt)). The first link leads to its source code. The files were made on 2026-12-21, each in the way its section says, and stay under that licence. The parts that come from other projects are named with their own licences.

## testdata/ref/global.css (499,128 bytes)

Postiz's `apps/frontend/src/app/global.scss` (postiz-app v2.26.4) compiled with sass 1.97.3, `style: "expanded"` (step: `reference/compile-global.cjs`). It is a build input for the @apply/autoprefixer tests, committed under PM decision 7. It is made of:

| Part | Source in Postiz | Licence |
|---|---|---|
| Postiz styles (global.scss, colors.scss) | `apps/frontend/src/app/` | AGPL-3.0 (Postiz) |
| `polonto.css` (~414 KB, the bulk) | `apps/frontend/src/app/polonto.css` | [Apache-2.0](testdata/licenses/blueprintjs-core-5.10.5-LICENSE) (Blueprint, Palantir), see note below |
| `@uppy/core` 4.5.3 `dist/style.css` | npm, lockfile version | [MIT](testdata/licenses/uppy-core-4.5.3-LICENSE) (Transloadit) |
| `@uppy/dashboard` 4.4.3 `dist/style.css` | npm, lockfile version | MIT (Transloadit), the same text |

**Note on polonto.css.** Postiz names this file after Polotno, the editor it uses, but it is the stylesheet of `@blueprintjs/core` 5.10.5 (`lib/css/blueprint.css`), which is Apache-2.0. Compiled with the same Sass version and compared with `cmd/twdiff`, 3,454 of its 3,455 rule blocks are identical to Blueprint's and in the same order. The edits are 14 page-wide rules left out (`html`, `body`, `p`, `a` and similar) and `:focus` narrowed to `.polonto :focus`. The file itself has no licence header.

## testdata/ref/global.min.css (437,243 bytes), postiz-pipeline.min.css (540,090 bytes)

The same as `global.css` and `postiz-pipeline.css`, with Sass in compressed style as Postiz's Turbopack build runs it (`reference/make-shipped.cjs`, PM decision 9a). Same parts and licences.

## testdata/ref/postiz-pipeline.css (615,840 bytes)

`global.css` above run through Postiz's PostCSS config (Tailwind CSS 3.4.17, MIT) by `reference/make-pipeline.cjs`, committed under PM decision 1 (clarified): the same parts and licences as `global.css`, plus Tailwind-generated CSS (preflight and utilities, MIT).

These files are made from the same sheets, so they have the same parts and licences: `postiz-pipeline.next.css` (minified by npm lightningcss 1.33.0), and in `testdata/lightningcss/`, `decls.json`, `rules.json` and part of `classes.json.gz` (every declaration and rule of `postiz-pipeline.min.css`, one by one).

## testdata/ref/shipped/0hyfa9l_9i0cn.css (471,559 bytes)

The main stylesheet the pinned Postiz v2.26.4 image ships, copied unchanged by the PM (decision 8; see its README), minified by Next.js (Turbopack/lightningcss). Used only as a comparison reference. It is made of the parts of `global.css` above, with their licences, plus Tailwind-generated CSS (MIT).

## testdata/ref/postiz.css, postiz-noprefix.css; testdata/postiz-resolved-config.json; testdata/candidates-*.txt

Output of Tailwind CSS 3.4.17 (MIT) run on the Postiz (AGPL-3.0) config and sources, with the version in the first line brought to the engine's, here and in the files above: Tailwind-generated CSS, Postiz theme values, and the class names Tailwind extracted from Postiz files. `candidates-miss.txt` holds the 74,192 other strings its extractor found in those files, such as import paths, URLs and SVG path data.

## testdata/postiz/

`node_modules/tailwindcss-rtl` is [tailwindcss-rtl](https://github.com/20lives/tailwindcss-rtl) 0.9.0 (MIT, 20lives) from npm, which Postiz installs, without its readme and the settings of its authors. Its licence is next to it. The config was written for this project, and has the two variants that Postiz's own config adds.

## Not committed

`reference/out/global-tw.css` and `global-tw-noprefix.css` (the Tailwind CLI's output for global.css) stay in the ignored `reference/out/`. The tests pin them by size and sha256 instead.

## testdata/sheets/ (PM decision 10c)

Real-world stylesheets and Tailwind's own test fixtures, committed (gzipped) as inputs for the differential test of the lightningcss port, with npm lightningcss 1.33.0's output for each. Made by `reference/make-sheets.cjs`, which fetches each npm tarball by exact version, checks its sha256 and copies the package's own LICENSE file into `testdata/sheets/licenses/`. `testdata/sheets/SOURCES.json` lists each file with its tarball and file sha256.

| File | Source | Licence |
|---|---|---|
| `bootstrap.css` | npm `bootstrap` 5.3.9, `dist/css/bootstrap.css` | MIT (The Bootstrap Authors) |
| `pico.css` | npm `@picocss/pico` 2.1.1, `css/pico.css` | MIT (Pico) |
| `open-props.css`, `open-props-normalize.css` | npm `open-props` 1.7.23, `open-props.min.css`, `normalize.min.css` | MIT (Adam Argyle) |
| `bulma.css` | npm `bulma` 1.0.4, `css/bulma.css` | MIT (Jeremy Thomas) |
| `tailwind-*.css`, `twtests.json.gz` | tailwindcss git tag v3.4.17: `tests/*.test.css`, and the `css` template literals of `tests/*.test.js` | MIT (Tailwind Labs, Inc.) |

## testdata/tailwind3/

`tests.json.gz` holds the stylesheets in tailwindcss's own tests, with their configs (git tag v3.4.19, `tests/**/*.test.js`; MIT, Tailwind Labs, Inc.), taken by `reference/harvest-tailwind-tests.cjs`, with the output of npm tailwindcss 3.4.19 for each. `classes.json.gz` holds class names written for this project (`reference/make-class-fixtures.cjs`), with the same.

## testdata/config/, testdata/plugins.json, testdata/daisyui-*.json, testdata/random/

The projects in `testdata/config/` were written for this project. Their `expected.css` and `expected.json` are what npm tailwindcss 3.4.19 makes of them, so they have styles of Tailwind CSS and of the plugins that the projects use: @tailwindcss/forms, @tailwindcss/typography, @tailwindcss/line-clamp, @tailwindcss/container-queries, @tailwindcss/aspect-ratio, tailwindcss-animate, tailwindcss-rtl, tailwind-scrollbar, daisyUI and Flowbite. `plugins.json` has the same of configs written for this project, and `random/` of random projects (`reference/fuzz/tailwind3.mjs`). `daisyui-classes.json` holds the class names of daisyUI. All of these are MIT, and their texts are in `licenses/`.

## testdata/merge/

`tailwind3.txt` and `tailwind4.txt` are lists of class names of Tailwind CSS, chosen for this project. `tailwind3.json.gz` and `tailwind4.json.gz` say for each pair of them whether npm `tailwind-merge` 2.6.2 or 3.7.3 (MIT, Dany Castillo) leaves out the first one (`reference/make-merge-fixtures.cjs`). They have none of its code.

## testdata/class-order/

`tailwind3.json.gz` holds random lists of class names, with the order that npm tailwindcss 3.4.19 gives them (`reference/make-order-fixtures.cjs`). `files.json.gz` holds random files written for this project, and what npm prettier 3.10.3 with prettier-plugin-tailwindcss 0.8.1 makes of them (`reference/make-prettier-fixtures.mjs`). `lines.json.gz` holds more such files, and what npm eslint 10.17.0 with eslint-plugin-better-tailwindcss 4.12.0 makes of them (`reference/tailwind4/make-line-fixtures.mjs`). All of these are MIT, and the files have none of their code.

## testdata/editors.json.gz, testdata/calc.json.gz

`editors.json.gz` holds small projects written for this project, with what npm `@tailwindcss/language-server` 0.16.0 (MIT, Tailwind Labs, Inc.) tells an editor about their files (`reference/make-editor-fixtures.mjs`). So it has styles of Tailwind CSS and of the plugins that the projects use. `calc.json.gz` holds calculations written for this project, with what npm `@csstools/css-calc` 2.1.2 (MIT, Romain Menke and Antonio Laguna) makes of them (`reference/make-calc-fixtures.mjs`). Neither has code of these packages.

## testdata/mcp.json.gz

Dialogues written for this project, with what npm `@modelcontextprotocol/server` 2.6.0 answers, and what npm `@modelcontextprotocol/client` 2.6.0 (both Apache-2.0, Anthropic, PBC) asks (`reference/make-mcp-fixtures.mjs`). It has none of their code.

## tailwind4/css/ (58 KB)

`index.css`, `theme.css`, `preflight.css` and `utilities.css` of npm `tailwindcss` 4.3.5, unchanged; MIT (Tailwind Labs, Inc.). They are what `@import "tailwindcss"` loads, so the package embeds them.

## testdata/tailwind4/

`upstream.json.gz` holds the stylesheets and class names in tailwindcss's own unit tests (git tag v4.3.5, `packages/tailwindcss/src/**/*.test.ts`; MIT, Tailwind Labs, Inc.), taken by `reference/tailwind4/harvest-tests.mjs`, with the output of npm tailwindcss 4.3.5 for each. `stylesheets.json.gz` holds examples written for this project, and stylesheets made by changing those tests at random (`reference/tailwind4/stylesheets.mjs`). `classes.json.gz` and `theme-paths.json.gz` hold names that tailwindcss lists, and its output for them (MIT).

`texts.json.gz` holds the strings in the source and the tests of tailwindcss's scanner (git tag v4.3.5, `crates/oxide`; MIT, Tailwind Labs, Inc.), and examples and random texts (`reference/tailwind4/texts.mjs`), with the class names that npm @tailwindcss/oxide 4.3.5 finds in each. `trees.json.gz` holds the folders that the scanner's tests make, and examples and random ones (`reference/tailwind4/trees.mjs`), with the files that it finds. `patterns.json.gz` holds examples of patterns and random ones (`reference/tailwind4/patterns.mjs`), with the files that it finds for each.

`plugins.json.gz` holds stylesheets written for this project (`reference/tailwind4/plugins.mjs`), with the CSS that npm tailwindcss 4.3.5 makes of them. It has styles of Tailwind CSS and of the plugins @tailwindcss/typography, @tailwindcss/forms, @tailwindcss/aspect-ratio, @tailwindcss/container-queries and tailwindcss-animate. All of these are MIT. `loading.json.gz` holds small projects written for this project and random ones (`reference/tailwind4/loading.mjs`), with the CSS that npm @tailwindcss/node 4.3.5 makes of each.

`imports.json.gz` holds small projects written for this project and random ones (`reference/tailwind4/imports.mjs`), with the stylesheet that npm @tailwindcss/node 4.3.5 loads for each `@import` in them. `projects/` holds projects written for this project, with the file that npm @tailwindcss/cli 4.3.5 makes of each (`reference/tailwind4/make-cli-fixtures.mjs`); that of `daisyui.txtar` has styles of daisyUI (MIT, Pouya Saadeghi). The Go files in `templ.txtar` were generated by [templ](https://github.com/a-h/templ) v0.3.1118 ([MIT](testdata/licenses/templ-0.3.1118-LICENSE), Adrian Hesketh) from the `.templ` files next to them.

`postcss.json.gz` holds stylesheets written for this project, and those in the tests of tailwindcss's PostCSS plugin (git tag v4.3.5, `packages/@tailwindcss-postcss`; MIT, Tailwind Labs, Inc.), with the output of npm @tailwindcss/postcss 4.3.5 for each (`reference/tailwind4/make-postcss-fixtures.mjs`). `vite.json.gz` holds most of these and more that were written for this project, with the output of npm @tailwindcss/vite 4.3.5 for each (`reference/tailwind4/make-vite-fixtures.mjs`), `webpack.json.gz` with that of npm @tailwindcss/webpack 4.3.5 (`reference/tailwind4/make-webpack-fixtures.mjs`), and `bun.json.gz` with that of a copy of what npm bun-plugin-tailwind 0.1.2 does (MIT, Tailwind Labs, Inc.), with npm @tailwindcss/node 4.3.5 (`reference/tailwind4/make-bun-fixtures.mjs`). `urls.json.gz` holds examples and random values of declarations, with what npm @tailwindcss/node 4.3.5 makes of the addresses in them (`reference/tailwind4/urls.mjs`).

`daisyui.json.gz` holds stylesheets written for this project that use daisyUI 5.8.3, and the class names of daisyUI, with the output of npm tailwindcss 4.3.5 for each (`reference/tailwind4/daisyui.mjs`). It has the styles of daisyUI (MIT, Pouya Saadeghi). `packages.json.gz` holds the same for the stylesheets of tw-animate-css 1.5.0 (MIT, Wombosvideo) and shadcn 4.24.1 (MIT, shadcn), which are in `tailwind4/css/` (`reference/tailwind4/packages.mjs`), and `extra.json.gz` and `typography.json.gz` for go4wind's own stylesheets there (`reference/tailwind4/extra.mjs`, `typography.mjs`). The second has the look of @tailwindcss/typography 0.5.20 (MIT, Tailwind Labs, Inc.). `switched-off.json.gz` has what npm tailwindcss makes of the forms in a theme that go4wind gives a meaning to after `@import "go4wind/theme.css"` (`reference/tailwind4/switched-off.mjs`).

`fixes.json.gz` holds the stylesheets and class names in the unit tests of tailwindcss (git tag v4.3.5) and of the pull requests that [the corrections](CREDITS.md#tailwind4-mit) are from (MIT, Tailwind Labs, Inc.), and stylesheets, projects and lists of class names written for this project. With each is the output of tailwindcss 4.3.5 with `reference/tailwind4/fixes.patch` (`reference/tailwind4/fixes.mjs`). That patch has code and tests of these pull requests, and a few lines around each from the source of tailwindcss.
