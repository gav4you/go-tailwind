# How go4wind gets on with real projects

The same public Go projects, built again after each larger change on `main`. "The same" means the same bytes as npm's Tailwind. The projects and how they were chosen are described in [the first results](projects-2026-12-24.md).

    go run ./compare build -tool go4wind DIR && go run ./compare diff -got go4wind DIR

`go4windjs` is `go4wind` with a JavaScript engine in it, for configs and plugins that are programs. Both are single files without Node.

## Version 4: 420 stylesheets that npm's 4.3.5 builds

| main at | What was new | go4wind: the same | Differ | Not built | go4windjs: the same | Differ | Not built |
|---|---|---:|---:|---:|---:|---:|---:|
| f292d0e | first run | 300 | 0 | 120 | | | |
| 43806be | `@plugin` and `@config`; typography, forms and aspect-ratio in Go | 356 | 0 | 64 | | | |
| 4e081e5 | daisyUI 5 in Go | 414 | 4 | 2 | | | |
| 87a80ef | plugins and configs in go4windjs | 414 | 4 | 2 | **420** | 0 | 0 |

The four that differ bring their own copy of an older daisyUI, 5.5.18 or 5.5.19. `go4wind` uses its port of 5.8.3 for them and says so. `go4windjs` runs their copy. The two that `go4wind` doesn't build have plugins that are programs. 13 more stylesheets are built by `go4wind`, and 7 by `go4windjs`, that npm's Tailwind doesn't build here, because it misses packages of the project.

With the minify step (`internal/lightningcss.Optimize`), npm's own output for all 420 gives the same bytes as npm's `--minify`.

## Version 4, second set: 374 projects that were moved from version 3

[Tailwind's own upgrade tool](upgrade-2026-12-24.md) moved them. A third of them has a `@plugin` or `@config`.

| main at | What was new | go4wind: the same | Differ | Not built | go4windjs: the same | Differ | Not built |
|---|---|---:|---:|---:|---:|---:|---:|
| dc56a14 | first run | 250 | 1 | 123 | | | |
| 43806be | `@plugin` and `@config` | 361 | 1 | 12 | | | |
| 4e081e5 | daisyUI 5 in Go | 361 | 1 | 12 | | | |
| 87a80ef | plugins and configs in go4windjs, and a stylesheet taken for version 3 | 362 | 0 | 12 | **374** | 0 | 0 |

## Version 3: 550 stylesheets that npm's 3.4.17 or 3.4.19 builds

| main at | What was new | go4wind: the same | Differ | Not built | go4windjs: the same | Differ | Not built |
|---|---|---:|---:|---:|---:|---:|---:|
| f292d0e | first run | 401 | 8 | 141 | 537 | | |
| 13621f2 | `@config` in a stylesheet | 403 | 6 | 141 | 540 | 7 | 3 |
| 0fc9472 | more kinds of configs | 405 | 6 | 139 | 543 | 7 | 0 |
| dc56a14 | daisyUI 4 in Go, Tailwind 3.4.19 | 505 | 5 | 40 | 544 | 6 | 0 |
| 43806be | | 505 | 5 | 40 | 544 | 6 | 0 |
| 4e081e5 | prefixes for the project's own browsers | 508 | 2 | 40 | 547 | 3 | 0 |
| 87a80ef | | 508 | 2 | 40 | 547 | 3 | 0 |

The 40 that `go4wind` doesn't build have a config or a plugin that is a program. Of the three that differ, one names the old plugin line-clamp, which is being fixed. The other two are one project, whose templates npm's Tailwind doesn't find here and `go4wind` does.
