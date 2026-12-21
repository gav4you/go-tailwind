# Notes

## State: **end-to-end pure Go = 0 differences, byte-identical** to `testdata/ref/postiz-noprefix.css` (Tailwind 3.4.17 alone, 1763 blocks / 120,117 bytes): `gotw` globs the config's content (741 files), extracts 75,851 candidates (identical set to Tailwind's) and generates the sheet in ~2.6 s. vs the official autoprefixer reference: 20 (all autoprefixer).
Next: (a) @apply for global.scss (38 lines); (b) the fixed autoprefixer pass (PM decision pending); (c) Part 2 write-up.
Run: `go run ./cmd/gotw -c testdata/postiz-resolved-config.json -cwd reference/postiz-src/apps/frontend -plugins tailwind-scrollbar,tailwindcss-rtl,postiz-child -o out.css`

## Diff metric (fixed)
`go run ./cmd/twdiff reference.css output.css` flattens both sheets into leaf blocks (key = at-rule context + selector, body = declarations in order) and reports
**total = missing + extra + changed + misordered** (misordered = shared blocks outside the longest common subsequence of the two orders), plus a byte-equal flag (a whitespace-only difference counts 1).
The reference has 1766 blocks / 121,322 bytes (no-autoprefixer: 1763 / 120,117).
Correction 2026-12-21: the first twdiff treated an escaped quote in a selector (`.content-\[\'\'\]`) as the start of a string and silently swallowed later blocks, so the step-1 counts (1367 blocks, 18, 1409, 2565) were low. Fixed with a regression test; all counts below are re-measured.

## Reference
- `cd reference && npm install && node generate.cjs` (needs reference/postiz-src, a sparse read-only clone of postiz-app v2.26.4: apps/frontend + libraries; kept out of git).
- Writes `out/postiz.css` (121,322 bytes, CLI defaults = autoprefixer ON: **the official reference**) and `out/postiz-noprefix.css` (120,117 bytes, `--no-autoprefixer`). Copies are committed in `testdata/ref/` so Go tests need no Node.
- Versions pinned EXACTLY in reference/package.json, taken from postiz-app v2.26.4 `pnpm-lock.yaml` (read-only): tailwindcss **3.4.17**, tailwind-scrollbar **3.1.0**, tailwindcss-rtl **0.9.0** (Postiz package.json has `^3.1.0`/`^0.9.0`; the lockfile resolves to exactly these). Tailwind 3.4.17 also confirmed by the PM from the pinned image (ghcr.io/gitroomhq/postiz-app@sha256:cf0d1bb5...d230). The image is not needed here and was not pulled.
- Content globs: generate.cjs runs the CLI with cwd = apps/frontend and `-c tailwind.config.cjs`, so the config's own globs are used unchanged: `./src/**/*.{ts,tsx,html}`, `../../libraries/**/*.{ts,tsx,html}` (741 files).
- `testdata/postiz-resolved-config.json` = `reference/export-config.cjs` output: Tailwind's resolveConfig of the Postiz config (functions dropped). It is derived from AGPL Postiz source (theme values only), used as test input; no Postiz code is copied.
- Autoprefixer output depends on caniuse-lite/browserslist from reference/package-lock.json (CLI prints "caniuse-lite is outdated"; that is fine, the lockfile pins it).

### Known gaps / scoping
1. **@apply not covered yet.** The 121,322 bytes cover only the three `@tailwind` directives. Postiz's real sheet also includes apps/frontend global.scss with 38 `@apply` lines. A zero diff is NOT full parity until @apply is done. After that, the V5 committed sheet becomes the reference.
2. **Autoprefixer (decision for the PM).** The CLI runs autoprefixer by default; Postiz's own `apps/frontend/postcss.config.mjs` runs only `tailwindcss` (no autoprefixer). The two references differ by 20 blocks (3 missing, 17 changed: `-moz-placeholder` rules, `-moz-column-gap`, `-webkit-user-select`, `-o-object-fit`, `-o-tab-size`, `-moz-fit-content`, `-webkit-backdrop-filter` in transition-property...). Plan: match the no-autoprefixer output first, then add a small fixed prefixing pass in Go to reach the official 121,322-byte file. If the PM prefers Tailwind-only parity (what Postiz ships), the prefix pass can be skipped.

## Candidate repos (checked 2026-12-21)
| Repo | Verdict (with evidence) |
|---|---|
| jackmerrill/tailwind-go (now tessamerrill; fork of gotailwindcss/tailwind) | MIT, last commit 2023-01-06. **Measured:** `tailwindgo build --purgescan postiz-src --purgeext ts,tsx,html input.css` -> 9,430 bytes, 61 blocks, minified, 0 class selectors. Its embedded Tailwind (npm ^3.2.4 dist) has preflight + base vars only; `@tailwind utilities` produces nothing because 3.x is JIT (no full utility sheet to purge), and it reads no config. twdiff vs official reference: total 1808 (missing 1746, extra 41, changed 20, misordered 1). Not usable as a base. |
| housecat-inc/galewind | MIT (Housecat Inc. 2025), pseudo-version v0.0.0-20251204200907-6aebb2e25bc7, fetched via the Go module proxy (GitHub API 404 = private repo, the proxy has it). **Not pure Go:** Tailwind **v4.1.17** JS in fastschema/qjs (QuickJS on wazero) + Oxide scanner as wasm. `loadModule` throws, so `@config` / JS plugins are impossible: with `@config "./tailwind.config.cjs"` it fails "External modules not supported". Its glob found 0 files on Windows (crash "Symbol.iterator of null"); run once on the 741 Postiz files concatenated: 12,869 candidates, 103,333 bytes, 1198 blocks, all under v4 `@layer`s, so twdiff total 3115 (missing 1762, extra 1348; almost no shared keys). Crude overlap ignoring context: 1074 of the reference's 1284 class selectors appear, but values are v4 (oklch, `calc(var(--spacing)*n)`), default theme, no Postiz colors/plugins. Comparison only, as the PM said; never ships. |
| livebud/tailwind | MIT, last push 2023-02-11. Runs Tailwind JS in V8 (cgo): reference only. |
| RichDom2185/go-tailwind | MIT, last push 2023-05-20, a copy of livebud's: reference only. |
| hookenz/gotailwind | MIT, pushed 2026-11-05. Wraps the Tailwind CLI: reference only. |
| breezecss (codeberg video-prize-ranch) | Unreachable: codeberg web and API both 404 (2026-12-21), Go proxy has no such module, GitHub repos named breezecss are unrelated CSS frameworks. Recorded, moved on. |
| paganotoni/tailo | Go, license NOASSERTION, last push 2025-03-15: downloads and runs the standalone Tailwind CLI binary. Not a reimplementation. |
| avencera/easywind | Rust (Apache-2.0), a quickstart CLI around the Tailwind CLI. Not Go, not a reimplementation. |

## Engine (tailwind/, stdlib only)
Port of tailwindcss 3.4.17 `src/` (MIT), file by file:
- `config.go` resolved-config JSON loader (`reference/export-config.cjs` writes it; functions dropped), `value.go` order-preserving JSON object with JS key order.
- `css.go`/`parse.go`/`print.go` postcss-like AST, parser, and the CLI's printer (postcss stringifier + formatNodes, incl. comment-raw inference).
- `selector.go` postcss-selector-parser subset (+ cssesc escaping in `util.go`), `style.go` postcss-js + postcss-nested for style objects.
- `engine.go` setupContextUtils (plugin API, registration order, NOT_ON_DEMAND), `offsets.go` offsets.js (BigInt variant bits via math/big, remapBitfield), `generate.go` generateRules.js, `variants.go` applyVariant/parseVariant/formatVariantSelector/finalizeSelector/pseudoElements, `pluginutils.go` pluginUtils.js, `build.go` expandTailwindAtRules + evaluateTailwindFunctions + resolveDefaultsAtRules + collapseAdjacentRules + collapseDuplicateDeclarations, `screens.go` normalizeScreens/buildMediaQuery.
- `coreplugins.go` + `static_plugins.json`: the 66 core plugins whose output is config-independent are exported once as data by `reference/export-static-plugins.cjs` (calls each plugin with a recording mock API); the other 113 are hand-ported. `variantplugins.go` the variant plugins.
- `plugins.go`: Go ports of tailwind-scrollbar 3.1.0 (MIT, Graham Still), tailwindcss-rtl 0.9.0 (MIT, 20lives) and Postiz's inline child/child-hover plugin. JS plugins cannot be loaded; a config's plugins are named on the CLI (`-plugins`).
- CLI: `go run ./cmd/gotw -c testdata/postiz-resolved-config.json -candidates FILE -plugins tailwind-scrollbar,tailwindcss-rtl,postiz-child -o out.css`.
- Test: `go test -p 4 ./...` (TestPostizGenerator is the byte-for-byte golden test).
- Extractor: `extractor.go` ports defaultExtractor/regex.js/getClassCandidates; its regex sources are kept verbatim and run on `jsregex.go`, a small backtracking engine with JS semantics (UTF-16 units, lookahead, backreferences, Annex-B class rules) because RE2 cannot express `((?=((...)+))\2)?`. `glob.go` is the fast-glob subset configs use (braces, `**`, no dotfiles). Oracles: `reference/dump-extractor.cjs` runs Tailwind's extractor on hand-written lines (`reference/extractor-lines.txt` -> `testdata/extractor-cases.json`, exact order and duplicates) and dumps fast-glob's file list (ignored `reference/out/`). `TestPostizExtractor` (skips without the read-only Postiz clone) requires the same 741 files and the identical candidate set. Custom `content.extract`/`content.transform` functions are not supported (JS).
- Candidate lists: `reference/dump-candidates.cjs` dumps Tailwind's own classCache/notClassCache to `testdata/candidates-{hit,miss}.txt`; this splits generator parity (done) from extractor parity (next).
- Not yet ported (not used by the Postiz config): min-*/max-* screen sort functions for simple screens, `important` selector strategy edge cases, prefix-specific paths beyond the basics, `@apply`, `@layer` user rules, theme()/screen() in user CSS beyond decl values/at-rule params.

## Decision
No existing repo reimplements Tailwind 3's config-to-CSS engine in pure Go (measured above: the one pure-Go project emits no utilities; the other config-capable ones embed JS). **Build fresh**, porting from tailwindcss 3.4.17 `src/` (MIT, shipped in node_modules). Reused: `tailwind/preflight.css` (verbatim copy of tailwindcss 3.4.17 src/css/preflight.css, MIT; license in `tailwind/LICENSE.tailwindcss`), `tailwind/static_plugins.json` (data exported from tailwindcss 3.4.17 corePlugins, MIT), `tailwind/colornames.go` (from tailwindcss colorNames.js, MIT). All Go code is a port of MIT sources (tailwindcss, postcss-selector-parser/cssesc, postcss-js, postcss-nested, tailwind-scrollbar, tailwindcss-rtl); see CREDITS.md.

## Part 2 tool candidates (metadata only so far)
tdewolff/parse + minify (MIT, active Dec 2026): good CSS parser/printer for the diff tool. esbuild (MIT): its CSS printer is internal. goja (MIT, active): can run Tailwind JS only in test tooling, never in the library. typescript-go is archived/staging (Apache-2.0). Not yet tried. Note: the diff tool ended up stdlib-only (own flattening scanner), so tdewolff is not needed there.
