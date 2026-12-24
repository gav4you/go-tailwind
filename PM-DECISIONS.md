# PM decisions for go-tailwind (Postiz PM, Handoff 15, 2026-12-21)

The project was called go-tailwind when these were written. It is go4wind now.

Relayed by the MSI manager. These follow the byte-identical milestone (c015247, fd0dc08).

1. **Autoprefixer: match the official reference.** Postiz ships prefixed CSS, and dropping the prefixes changes Safari (`-webkit-user-select`, for one). Reproduce autoprefixer's pass in pure Go from committed data, the same way as the static plugins: export the prefix rules once, from the autoprefixer, caniuse-lite and browserslist versions pinned in Postiz v2.26.4's `pnpm-lock.yaml`, with Postiz's browserslist targets. Write the export step down in NOTES. Target: 0 differences against the official reference. Keep the noprefix sheet as a second check.
2. **Config:** the committed one-time JSON export is accepted for Postiz, as long as a build never needs Node. A Go-native config format for other users comes later, not now.
3. **Static core plugins as exported data:** accepted. Keep the tailwindcss version, the export script and the licence in CREDITS.md and NOTES.
4. **"postiz-child":** find out what it is (probably a custom variant or plugin in `tailwind.config.cjs`), port it properly, and report what it does.
5. **The JS-semantics regex engine:** accepted, since it's pure Go. Add tests built from Tailwind's own extractor cases.
6. **@apply:** `global.scss` is SCSS. Write down how the SCSS part is handled without a JS engine or cgo: for example, a Go compiler for just the SCSS features `global.scss` uses, or a one-time compiled CSS committed with its step recorded. The finish line is 0 differences against the full sheet, Tailwind plus `global.scss`, as revision 4 said.

**Order:** @apply, then autoprefixer, then the Part 2 write-up. Report each milestone as before, with the commit and the difference count. The HANDOFF.md rules still apply.

## Added after the @apply milestone (7ac9e8c)

7. **SCSS: option 1 now.**
   - Commit the compiled `global.css` as a build input under `testdata/ref/` (or `reference/`), with the step in `reference/compile-global.cjs` as it is.
   - Add a `THIRD-PARTY.md` naming each part's licence: Postiz AGPL-3.0, @uppy MIT, and Polotno's own licence for its CSS.
   - The repo stays private. Licences must be checked again before it's ever made public.
   - Option 2 (a Go compiler for that SCSS subset, with dart-sass's exact printing) is parked as an optional stretch goal after autoprefixer and the Part 2 write-up. The PM will ask Andy whether he wants it.
   - On Next's compressed output: keep byte-identity on the expanded sheet as the main check. Compare rule by rule against the CSS Postiz actually ships only if it can be had without Docker; otherwise record it as an open check.

**Order now:** autoprefixer (already under way), then the Part 2 write-up, then the extractor tests from Tailwind's own cases.

## Added after the autoprefixer milestone (33415ab, e32645f)

**Decision 1, clarified.**
- Decision 1 meant Postiz's real pipeline: Postiz's own `apps/frontend` PostCSS config, with the autoprefixer, caniuse-lite and browserslist versions pinned in Postiz's pnpm-lock, and Postiz's browserslist targets (package.json or `.browserslistrc`; Next's defaults if it has none).
- First check whether that pipeline already equals the Tailwind CLI's: same autoprefixer and caniuse-lite versions, same targets, same plugin order. If it does, record the evidence in NOTES, and one check covers both.
- If it doesn't, make a second reference once with Node:
  - the pinned versions, run through Postiz's PostCSS config, with the script under `reference/`;
  - commit it as `testdata/ref/postiz-pipeline.css`, and export its prefix data the same way;
  - make `gotw` match it with 0 differences, through a flag or config naming the data set, while keeping the CLI reference at 0.
- No build may need Node, as before.

**Order now:** this check first, since it closes decision 1. Then the Part 2 write-up, then the extractor tests, then revision 4 (the V5 committed sheet as the reference).

Optional, later: for a rule-by-rule check against the CSS Postiz really ships, the PM can supply the stylesheet files from the V2 static export built on the XPS (minified, so normalize first). Ask through the MSI manager when you reach that point.

## Added after the all-references milestone (fdb0470, 2082d51, 3346c14)

8. **Postiz ships unprefixed CSS: references and order.**
   - **There is no V5 committed sheet yet.** V5's CSS slice hasn't run (V2 and V3 come first), so revision 4 waits. Until that slice exists, the reference is the sheet generated from the pinned Postiz build (`-pipeline postcss`, `testdata/ref/postiz-pipeline.css`).
   - **Shipped-CSS check: yes, from the pinned image itself** rather than the V2 static export, which avoids V2's frontend patches. The PM will extract the stylesheet files that `ghcr.io/gitroomhq/postiz-app@sha256:cf0d1bb5be39…` ships. The PM will push them to a new branch `pm/shipped-css` of gav4you/go-tailwind under `testdata/ref/shipped/`, with a README naming the image digest, the upstream commit and the file paths inside the image. You merge that branch yourself; the PM won't touch `main`. Next minifies these files, so normalize before comparing rule by rule against `-pipeline postcss`.
   - **Order:**
     1. the shipped-CSS check, once `pm/shipped-css` lands (`git fetch` to see it);
     2. tidy NOTES: state "Postiz runs no autoprefixer" up front, and mark the CLI-with-autoprefixer reference as Tailwind's own output, not Postiz's (item 2 can be done while waiting for the branch);
     3. revision 4, when the V5 slice exists.

   **Update: `pm/shipped-css` has landed** at `66312eb`: one commit on top of `main` as of `3346c14`, adding only `testdata/ref/shipped/`.
   - **Contents:** the six stylesheets of the pinned image's build, byte for byte from `/app/apps/frontend/.next/static/chunks/*.css` (image `…@sha256:cf0d1bb5…`, v2.26.4, upstream commit `2174aebd`). Its README gives each file's size, SHA-256 and which pages load it.
   - **The sheet to compare is `0hyfa9l_9i0cn.css`** (471,559 bytes). It's the only file with Tailwind's `--tw-` variables (796), and all 29 app pages load it. The other five are bundled third-party CSS, or loaded on demand.
   - **Check:** that sheet holds 79 `-webkit-` strings although Postiz runs no autoprefixer. Find out whether they come from the sources (preflight, global.scss, the bundled CSS) or from Next 16's minifier, and record it.
   - Merge it yourself, normalize the minified sheet, compare rule by rule against `-pipeline postcss`, and report the difference count with causes.

## Added after the shipped-CSS milestone (01c4b46)

9. **The PM's default; Andy can redirect.**

   **9a, now: reproduce the shipped sheet byte for byte in standard Go.** That means porting the part of lightningcss Postiz's sheet needs. Target: `gotw`'s output for Postiz equals `testdata/ref/shipped/0hyfa9l_9i0cn.css`, with 0 of 5187 rules different.
   - Match the crate Turbopack really runs (`1.0.0-alpha.72` inside `@next/swc` for Next 16.4.6), including:
     - its effective targets: the 22 `@media` range-syntax rules;
     - its printing: `,0`, and `white` → `#fff`.
   - Make it data-driven where you can: export the browser and prefix tables from the crate's sources once into committed JSON, as you did for autoprefixer, and port the minifier and printer.
   - Add the mode as `gotw -pipeline next` (or a `-minify` flag). Keep all five current references at 0.
   - Write down how every new reference is made.
   - **Ask before installing a toolchain.** If a reference truly needs the crate built natively (Rust) rather than npm's lightningcss 1.33.0, stop and ask through the MSI manager; don't install it yourself.
   - Push at each milestone. If you're blocked for more than an hour, write BLOCKED in NOTES with the reason and stop.

   **9b, next:** make `gotw` usable from the port, for V5 and later:
   - a small Go package API (config path, content globs, write the sheet) that the port can call from `go:generate`;
   - content globs that cover `.templ` and `.go` files;
   - a test showing the default extractor finds classes in templ syntax the way Tailwind's CLI does over the same files.

   **Option 2** (the Go SCSS compiler) stays parked; the PM will ask Andy. No pull requests, and no repos beyond go-tailwind.
