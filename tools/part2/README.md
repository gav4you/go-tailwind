# Part 2 experiments (not part of the library)

A separate Go module so the go-tailwind library stays standard-library only. Each tool was tried on 2026-12-21; results are in `NOTES.md` under "Part 2".

- `gojatw/`: bundles `tailwindcss` + `postcss` from `reference/node_modules` with esbuild's Go API and runs the bundle in goja (pure-Go JS engine), with small shims for the Node built-ins Tailwind touches (`fs` serves only preflight.css).
  `go run ./gojatw <reference dir> <input.css> <raw content | @file> <out.css>`; set `TWCFG` to a tailwind.config.cjs to bundle it too.
- `csstools/`: round-trips a stylesheet through the tdewolff/parse lexer and grammar parser, and through esbuild's public CSS `Transform`.
  `go run ./csstools <in.css> <tdewolff-out.css> <esbuild-out.css>`; compare with `go run ./cmd/twdiff` from the repo root.
- `regexp2cmp/re2cmp_test.go.txt`: the test used to compare dlclark/regexp2 (ECMAScript mode) with `tailwind/jsregex.go` on the 741 Postiz files. It needs the package's unexported `buildExtractorRegexps`, so it was run from a scratch copy of `tailwind/` (rename to `_test.go` there, add `github.com/dlclark/regexp2`, set `POSTIZ_FE`).
