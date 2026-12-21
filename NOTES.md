# Notes

## State: reference builds (real Tailwind 3.4.17 on Postiz v2.26.4 config = 121,322 bytes, 1790 rule-ish blocks); repo research in progress.
Next (was): build `reference/` (npm tailwindcss@3.4.17 + Postiz plugins), generate real CSS for the Postiz config; then evaluate candidate repos.

## Reference
`cd reference && npm install && git clone postiz-app v2.26.4 (sparse: apps/frontend, libraries) into reference/postiz-src && node generate.cjs` -> reference/out/postiz.css. Input is only the 3 `@tailwind` directives (Postiz's global.scss also has 38 `@apply`, a later step). Postiz source is AGPL: read-only, not copied here.
