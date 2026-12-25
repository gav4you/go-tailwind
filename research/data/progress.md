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
| 6cfa746 | animate, container queries and Flowbite in Go, faster builds | 414 | 4 | 2 | **420** | 0 | 0 |
| 4bed0a4 | minified output, limits, the options of Tailwind's command | 414 | 4 | 2 | **420** | 0 | 0 |
| f9d4d78 | faster builds | 414 | 4 | 2 | **420** | 0 | 0 |
| 53daa82 | configs that compute their values, source maps, limits for nesting | 415 | 4 | 1 | **420** | 0 | 0 |
| a5fcea5 | compiled programs left out, on purpose | 412 | 7 | 1 | 417 | 3 | 0 |
| f16391d | plugins from npm that a compiler has written, read by `go4wind` itself | 412 | 7 | 1 | 417 | 3 | 0 |
| fb41ba0 | plugins for icons, configs that read files | 413 | 7 | 0 | 417 | 3 | 0 |

The four that differ bring their own copy of an older daisyUI, 5.5.18 or 5.5.19. `go4wind` uses its port of 5.8.3 for them and says so. `go4windjs` runs their copy. Since fb41ba0 `go4wind` builds all of them. 13 more stylesheets are built by `go4wind` and `go4windjs`, that npm's Tailwind doesn't build here, because it misses packages of the project.

Three more differ since a5fcea5, on purpose: a [compiled Go program](programs-2026-12-24.md) lies in these two projects. Tailwind takes words in it for class names, such as `truncate`, and `go4wind` leaves it out.

With the minify step (`internal/lightningcss.Optimize`), npm's own output for all 420 gives the same bytes as npm's `--minify`.

## Version 4, second set: 374 projects that were moved from version 3

[Tailwind's own upgrade tool](upgrade-2026-12-24.md) moved them. A third of them has a `@plugin` or `@config`.

| main at | What was new | go4wind: the same | Differ | Not built | go4windjs: the same | Differ | Not built |
|---|---|---:|---:|---:|---:|---:|---:|
| dc56a14 | first run | 250 | 1 | 123 | | | |
| 43806be | `@plugin` and `@config` | 361 | 1 | 12 | | | |
| 4e081e5 | daisyUI 5 in Go | 361 | 1 | 12 | | | |
| 87a80ef | plugins and configs in go4windjs, and a stylesheet taken for version 3 | 362 | 0 | 12 | **374** | 0 | 0 |
| 6cfa746 | animate, container queries, aspect ratio and Flowbite in Go | 368 | 0 | 6 | **374** | 0 | 0 |
| f9d4d78 | | 368 | 0 | 6 | **374** | 0 | 0 |
| 53daa82 | configs that compute their values | 371 | 0 | 3 | **374** | 0 | 0 |
| a5fcea5 | | 371 | 0 | 3 | **374** | 0 | 0 |
| f16391d | | 371 | 0 | 3 | **374** | 0 | 0 |
| fb41ba0 | plugins for icons, configs that read files | 372 | 0 | 2 | **374** | 0 | 0 |

The two that `go4wind` doesn't build at fb41ba0 have a config with its settings as named exports, `export const content = […]`. `go4wind` read them until 56ba39e. Since then it passes over such settings, and with others than `content` it doesn't even say so. At f16391d that went unnoticed here, because the count stayed the same: two others were built for the first time. So the names have to be compared, not the counts.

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
| 6cfa746 | the plugins above, the old plugin line-clamp, lists in a theme | 529 | 2 | 19 | **548** | 2 | 0 |
| 4bed0a4 | limits for class names | 529 | 2 | 19 | **548** | 2 | 0 |
| f9d4d78 | faster builds | 529 | 2 | 19 | **548** | 2 | 0 |
| 53daa82 | configs that compute their values | 537 | 2 | 11 | **548** | 2 | 0 |
| a5fcea5 | all files scanned when there is no config, on purpose | 534 | 5 | 11 | 545 | 5 | 0 |
| f16391d | plugins from npm that a compiler has written | 536 | 5 | 9 | 545 | 5 | 0 |
| e6ee741 | minified as Tailwind 3 does, **here with `--minify` on both sides** | 536 | 5 | 9 | 545 | 5 | 0 |
| fb41ba0 | plugins for icons, configs that read files | 538 | 5 | 7 | 545 | 5 | 0 |

The seven that `go4wind` doesn't build have a plugin that does more than `go4wind` can read. Three are franken-ui, two are for icons, one is HeroUI and one is for ripples. The two that differ are one project with three stars in its pattern, `domain/***/**/*.templ`. With that, npm's Tailwind finds no file when there is a dot anywhere in the project's path, as there is on this bench, and all files otherwise. `go4wind` always finds them, and that is better than the same. In a folder without a dot in its path, both write the same bytes. Three more differ since a5fcea5, on purpose: these projects have no config. Tailwind 3 then finds no class at all, and `go4wind` scans all files. So `go4windjs` writes what Tailwind writes for all 1,344 stylesheets of the three tables, but for the six where it does better on purpose.

## Well-known Go projects

The 24 stylesheets of 23 projects in the [first results](projects-2026-12-24.md), among them Gitea, Tailscale, Coder, Ollama, Memos and Woodpecker, with main at 53daa82:

| | Stylesheets | `go4windjs`: the same | `go4wind`: the same |
|---|---:|---:|---:|
| Version 3 | 7 | 7 | 4 |
| Version 4 | 17 | 17 | 15 |

None differs. `go4wind` alone doesn't build Gitea (its config reads files), autobrr (`tailwind-lerp-colors`), Hatchet's docs (`fumadocs-ui`), OpenUEM (`franken-ui`) and River's web interface (Headless UI's plugin). autobrr was the last to build with `go4windjs`: one of its packages brings a Tailwind 3 of its own, and got the colours of version 4 until 4bed0a4. [shadcn-templ](https://github.com/axadrn/shadcn-templ), the largest component library for templ, was added later: both of its stylesheets and the one of its predecessor templUI 1.13.4 are the same, with `go4wind` alone.

[Popular projects outside Go](popular-2026-12-24.md) have a page of their own.

## Component libraries

Since 85c8eee, `go4wind` finds the Go packages with templ components that a project imports without the go command, so it finds them on this bench too. These have classes that Tailwind doesn't look for: 5 of the 420 stylesheets for version 4 and 4 of the 550 for version 3 then have more rules than Tailwind's, for example the components of the same module outside the stylesheet's folder. That is what the feature is for. The counts above are with `-no-libraries` since then, to compare like with like.
