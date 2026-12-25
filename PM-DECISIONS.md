# Decisions behind the port

These were made on 21 December 2026, while the engine for Tailwind 3 was written against the stylesheet of [Postiz](https://github.com/gitroomhq/postiz-app). `NOTES.md` and comments in the code name them by number, such as "PM decision 9a". Number 10 is only in `NOTES.md`, under "Hardening". They follow the byte-identical milestone (c015247, fd0dc08).

1. **Autoprefixer: match the official reference.** Postiz ships prefixed CSS, and dropping the prefixes changes Safari (`-webkit-user-select`, for one). Reproduce autoprefixer's pass in pure Go from committed data, the same way as the static plugins: export the prefix rules once, from the autoprefixer, caniuse-lite and browserslist versions pinned in Postiz v2.26.4's `pnpm-lock.yaml`, with Postiz's browserslist targets. Write the export step down in NOTES. Target: 0 differences against the official reference. Keep the noprefix sheet as a second check.
2. **Config:** the committed one-time JSON export is accepted for Postiz, as long as a build never needs Node. A Go-native config format for other users comes later, not now.
3. **Static core plugins as exported data:** accepted. Keep the tailwindcss version, the export script and the licence in CREDITS.md and NOTES.
4. **"postiz-child":** find out what it is (probably a custom variant or plugin in `tailwind.config.cjs`), port it properly, and report what it does.
5. **The JS-semantics regex engine:** accepted, since it's pure Go. Add tests built from Tailwind's own extractor cases.
6. **@apply:** `global.scss` is SCSS. Write down how the SCSS part is handled without a JS engine or cgo: for example, a Go compiler for just the SCSS features `global.scss` uses, or a one-time compiled CSS committed with its step recorded. The finish line is 0 differences against the full sheet, Tailwind plus `global.scss`.

**Order:** @apply, then autoprefixer, then the Part 2 write-up.

## Added after the @apply milestone (7ac9e8c)

7. **SCSS: option 1 now.**
   - Commit the compiled `global.css` as a build input under `testdata/ref/` (or `reference/`), with the step in `reference/compile-global.cjs` as it is.
   - Add a `THIRD-PARTY.md` naming each part's licence: Postiz AGPL-3.0, @uppy MIT, and Polotno's own licence for its CSS.
   - Licences must be checked again before the repository is made public. (They were, see `THIRD-PARTY.md`.)
   - Option 2 (a Go compiler for that SCSS subset, with dart-sass's exact printing) is parked as an optional stretch goal after autoprefixer and the Part 2 write-up.
   - On Next's compressed output: keep byte-identity on the expanded sheet as the main check. Compare rule by rule against the CSS Postiz actually ships only if it can be had without Docker; otherwise record it as an open check.

**Order now:** autoprefixer (already under way), then the Part 2 write-up, then the extractor tests from Tailwind's own cases.

## Added after the autoprefixer milestone (33415ab, e32645f)

**Decision 1, clarified.**
- Decision 1 meant Postiz's real pipeline: Postiz's own `apps/frontend` PostCSS config, with the autoprefixer, caniuse-lite and browserslist versions pinned in Postiz's pnpm-lock, and Postiz's browserslist targets (package.json or `.browserslistrc`; Next's defaults if it has none).
- First check whether that pipeline already equals the Tailwind CLI's: same autoprefixer and caniuse-lite versions, same targets, same plugin order. If it does, record the evidence in NOTES, and one check covers both.
- If it doesn't, make a second reference once with Node:
  - the pinned versions, run through Postiz's PostCSS config, with the script under `reference/`;
  - commit it as `testdata/ref/postiz-pipeline.css`, and export its prefix data the same way;
  - make `go4wind` match it with 0 differences, through a flag or config naming the data set, while keeping the CLI reference at 0.
- No build may need Node, as before.

**Order now:** this check first, since it closes decision 1. Then the Part 2 write-up, then the extractor tests.

## Added after the all-references milestone (fdb0470, 2082d51, 3346c14)

8. **Postiz ships unprefixed CSS: references and order.**
   - **The reference** is the sheet generated from the pinned Postiz build (`-pipeline postcss`, `testdata/ref/postiz-pipeline.css`).
   - **Shipped-CSS check: yes, from the pinned image itself.** The stylesheet files that `ghcr.io/gitroomhq/postiz-app@sha256:cf0d1bb5be39…` ships go in `testdata/ref/shipped/`, with a README naming the image digest, the upstream commit and the file paths inside the image. Next minifies these files, so normalize before comparing rule by rule against `-pipeline postcss`.
   - **Order:**
     1. the shipped-CSS check;
     2. tidy NOTES: state "Postiz runs no autoprefixer" up front, and mark the CLI-with-autoprefixer reference as Tailwind's own output, not Postiz's.

   **Update: the files are there** since `66312eb`.
   - **Contents:** the six stylesheets of the pinned image's build, byte for byte from `/app/apps/frontend/.next/static/chunks/*.css` (image `…@sha256:cf0d1bb5…`, v2.26.4, upstream commit `2174aebd`). Its README gives each file's size, SHA-256 and which pages load it.
   - **The sheet to compare is `0hyfa9l_9i0cn.css`** (471,559 bytes). It's the only file with Tailwind's `--tw-` variables (796), and all 29 app pages load it. The other five are bundled third-party CSS, or loaded on demand.
   - **Check:** that sheet holds 79 `-webkit-` strings although Postiz runs no autoprefixer. Find out whether they come from the sources (preflight, global.scss, the bundled CSS) or from Next 16's minifier, and record it.
   - Normalize the minified sheet, compare rule by rule against `-pipeline postcss`, and report the difference count with causes.

## Added after the shipped-CSS milestone (01c4b46)

9. **The shipped sheet, and a package for Go projects.**

   **9a, now: reproduce the shipped sheet byte for byte in standard Go.** That means porting the part of lightningcss Postiz's sheet needs. Target: `go4wind`'s output for Postiz equals `testdata/ref/shipped/0hyfa9l_9i0cn.css`, with 0 of 5187 rules different.
   - Match the crate Turbopack really runs (`1.0.0-alpha.72` inside `@next/swc` for Next 16.4.6), including:
     - its effective targets: the 22 `@media` range-syntax rules;
     - its printing: `,0`, and `white` → `#fff`.
   - Make it data-driven where possible: export the browser and prefix tables from the crate's sources once into committed JSON, as for autoprefixer, and port the minifier and printer.
   - Add the mode as `go4wind -pipeline next` (or a `-minify` flag). Keep all five current references at 0.
   - Write down how every new reference is made.
   - The references come from npm's lightningcss 1.33.0, not from the crate built natively (Rust).

   **9b, next:** make `go4wind` usable from Go projects:
   - a small Go package API (config path, content globs, write the sheet) that a project can call from `go:generate`;
   - content globs that cover `.templ` and `.go` files;
   - a test showing the default extractor finds classes in templ syntax the way Tailwind's CLI does over the same files.

   **Option 2** (the Go SCSS compiler) stays parked.
