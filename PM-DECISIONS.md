# PM decisions for go-tailwind (Postiz PM, Handoff 15, 2026-12-21)

Relayed by the MSI manager. These follow the byte-identical milestone (c015247, fd0dc08).

1. **Autoprefixer: match the official reference.** Postiz ships prefixed CSS, and dropping the prefixes changes Safari (`-webkit-user-select`, for one). Reproduce autoprefixer's pass in pure Go from committed data, the same way as the static plugins: export the prefix rules once, from the autoprefixer, caniuse-lite and browserslist versions pinned in Postiz v2.26.4's `pnpm-lock.yaml`, with Postiz's browserslist targets. Write the export step down in NOTES. Target: 0 differences against the official reference. Keep the noprefix sheet as a second check.
2. **Config:** the committed one-time JSON export is accepted for Postiz, as long as a build never needs Node. A Go-native config format for other users comes later, not now.
3. **Static core plugins as exported data:** accepted. Keep the tailwindcss version, the export script and the licence in CREDITS.md and NOTES.
4. **"postiz-child":** find out what it is (probably a custom variant or plugin in `tailwind.config.cjs`), port it properly, and report what it does.
5. **The JS-semantics regex engine:** accepted, since it's pure Go. Add tests built from Tailwind's own extractor cases.
6. **@apply:** `global.scss` is SCSS. Write down how the SCSS part is handled without a JS engine or cgo: for example, a Go compiler for just the SCSS features `global.scss` uses, or a one-time compiled CSS committed with its step recorded. The finish line is 0 differences against the full sheet, Tailwind plus `global.scss`, as revision 4 said.

**Order:** @apply, then autoprefixer, then the Part 2 write-up. Report each milestone as before, with the commit and the difference count. The HANDOFF.md rules still apply.
