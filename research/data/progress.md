# How go4wind gets on with real projects

The same public Go projects, built again after each larger change on `main`. "The same" means the same bytes as npm's Tailwind. The projects and how they were chosen are described in [the first results](projects-2026-12-24.md).

    go run ./compare build -tool gotw DIR && go run ./compare diff -got gotw DIR

## Version 4: 420 stylesheets that npm's 4.3.5 builds

| main at | What was new | The same | Differ | Not built |
|---|---|---:|---:|---:|
| f292d0e | first run | 300 | 0 | 120 |
| dc56a14 | | 300 | 0 | 120 |

With the minify step (`lightningcss.Optimize`), npm's own output for all 420 gives the same bytes as npm's `--minify`.

## Version 3: 550 stylesheets that npm's 3.4.17 or 3.4.19 builds

| main at | What was new | gotw: the same | Differ | Not built | gotwjs: the same | Differ | Not built |
|---|---|---:|---:|---:|---:|---:|---:|
| f292d0e | first run | 401 | 8 | 141 | 537 | | |
| 13621f2 | `@config` in a stylesheet | 403 | 6 | 141 | 540 | 7 | 3 |
| 0fc9472 | more kinds of configs | 405 | 6 | 139 | 543 | 7 | 0 |
| dc56a14 | daisyUI 4 in Go, Tailwind 3.4.19 | 505 | 5 | 40 | JSROW |
