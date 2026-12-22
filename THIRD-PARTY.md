# Third-party content in this repository

The repository is private. **Check these licences again before it is ever made public** (PM decision 7).

The Go code's own sources and licences are listed in `CREDITS.md` (Tailwind CSS, autoprefixer, postcss and the other MIT projects it ports; caniuse-lite data under CC BY 4.0). This file covers the third-party *content* committed as test data.

## testdata/ref/global.css (499,128 bytes)

Postiz's `apps/frontend/src/app/global.scss` (postiz-app v2.26.4) compiled with sass 1.97.3, `style: "expanded"` (step: `reference/compile-global.cjs`). It is a build input for the @apply/autoprefixer tests, committed under PM decision 7. It is made of:

| Part | Source in Postiz | Licence |
|---|---|---|
| Postiz styles (global.scss, colors.scss) | `apps/frontend/src/app/` | AGPL-3.0 (Postiz) |
| `polonto.css` (~414 KB, the bulk) | `apps/frontend/src/app/polonto.css` | See note below |
| `@uppy/core` 4.5.3 `dist/style.css` | npm, lockfile version | MIT (Transloadit) |
| `@uppy/dashboard` 4.4.3 `dist/style.css` | npm, lockfile version | MIT (Transloadit) |

**Note on polonto.css (open question for the PM).** Postiz names this file after Polotno, the editor it uses (`polotno ^3.0.0-beta.25`, whose npm licence field is "SEE LICENSE IN LICENSE.md", a proprietary licence). But the CSS itself contains no Polotno-specific class names: it is Blueprint 5 styles (`bp5-*` classes, `blueprint-icons-16/20` fonts). `@blueprintjs/core` 5.x is **Apache-2.0** (Palantir). So the likely licence is Apache-2.0 for Blueprint, as vendored by Postiz (AGPL-3.0). That is inferred from the content, not stated anywhere in the file, which has no licence header. Confirm before any public release.

## testdata/ref/global.min.css (437,243 bytes), postiz-pipeline.min.css (540,090 bytes)

The same as `global.css` and `postiz-pipeline.css`, with Sass in compressed style as Postiz's Turbopack build runs it (`reference/make-shipped.cjs`, PM decision 9a). Same parts and licences.

## testdata/ref/postiz-pipeline.css (615,840 bytes)

`global.css` above run through Postiz's PostCSS config (Tailwind CSS 3.4.17, MIT) by `reference/make-pipeline.cjs`, committed under PM decision 1 (clarified): the same parts and licences as `global.css`, plus Tailwind-generated CSS (preflight and utilities, MIT).

## testdata/ref/shipped/ (six stylesheets)

The CSS the pinned Postiz v2.26.4 image ships, copied unchanged by the PM (decision 8; see its README): Postiz's build output (AGPL-3.0) with Tailwind (MIT) and the bundled third-party CSS listed above, minified by Next.js (Turbopack/lightningcss). Used only as a comparison reference.

## testdata/ref/postiz.css, postiz-noprefix.css; testdata/postiz-resolved-config.json; testdata/candidates-*.txt

Output of Tailwind CSS 3.4.17 (MIT) run on the Postiz (AGPL-3.0) config and sources: Tailwind-generated CSS, Postiz theme values, and the class names Tailwind extracted from Postiz files. No Postiz code is copied.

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

## tailwind4/css/ (58 KB)

`index.css`, `theme.css`, `preflight.css` and `utilities.css` of npm `tailwindcss` 4.3.5, unchanged; MIT (Tailwind Labs, Inc.). They are what `@import "tailwindcss"` loads, so the package embeds them.

## testdata/tailwind4/

`upstream.json.gz` holds the stylesheets and class names in tailwindcss's own unit tests (git tag v4.3.5, `packages/tailwindcss/src/**/*.test.ts`; MIT, Tailwind Labs, Inc.), taken by `reference/tailwind4/harvest-tests.mjs`, with the output of npm tailwindcss 4.3.5 for each. `stylesheets.json.gz` holds examples written for this project, and stylesheets made by changing those tests at random (`reference/tailwind4/stylesheets.mjs`). `classes.json.gz` and `theme-paths.json.gz` hold names that tailwindcss lists, and its output for them (MIT).
