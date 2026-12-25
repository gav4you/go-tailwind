# The template languages that Go projects write classes in

Measured on 2026-12-24 with go4wind from main at 2e1456d. The numbers from GitHub are those of its code search, for the word `items-center`, which hardly anything but Tailwind has.

## What is in use

| Language | Files on GitHub with classes | Packages that import it | In the 1,228 projects here |
|---|---:|---:|---:|
| templ | 22,848 | 7,591 | 1,110 |
| html/template in `.tmpl` | 5,368 | part of Go | 9 |
| html/template in `.gohtml` | 2,148 | part of Go | 8 |
| gsx | 916, three in four of them in its component library | 98 | 0 |
| gomponents, old and new path | 560 | 468 | 4 |
| jet | 207 | 391 | 1 |
| pongo2, also as `.django` | 286 | 185 | 0 |
| quicktemplate | 112 | 671 | 3 |
| go-app | 83 | 110 | 0 |
| htmgo | 57 | 14 | 0 |
| elem-go | 30 | 14 | 0 |
| amber, ace, vugu, ego, htmlgo, goht, vecty | 3 to 10 each | 5 to 270 each | 0 |

- The projects here were chosen because they import templ, gomponents or a web framework and have Tailwind, so templ is far ahead by choice. 164 of them have classes in `.html` files as well and 310 in Go files. For `.html`, GitHub's search can't tell Go projects from others.
- gsx is new, from 2026: components in Go with tags in the code, as in JSX. Its component library, gsxui, uses Tailwind, and so do about ten other repositories. No other public package imports the library yet.

## What go4wind does with them

I wrote the same page in 21 template languages and with eight ways to write HTML in Go code, each with a class that Tailwind has and one with a mistake in it:

- `go4wind` found the classes of all 29. It reads any text file, as Tailwind 4 does.
- `go4wind check` found the mistake in 24. The five others are ace, amber, HAML, Slim and Pug, where a class can be written as `div.flex.p-4`. It reads their `class="…"`, but not that short form. goht has it too. On GitHub four Go repositories use ace, amber or goht with Tailwind. For the other three, the search can't tell Go projects from others.
- `go4wind init` understood 19 of 19 kinds of files with a page that loads Tailwind in the browser. The config that it writes names the ending of the project's own templates, such as `.jet` or `.vugu`.

**Classes that depend on something,** such as `class={ "p-4", templ.KV("bg-red-500", failed) }`, written in 16 ways: `go4wind check` found the mistake in 11. It misses a condition in jet, a class that is handed to another template, one in a variable of a template, `Classes{…}` of gomponents and a short list in a Go variable. In the projects here these are rare: `Classes{…}` is in five, and the ones for templates in four.

**A false alarm:** `go4wind check` knows the classes that a page defines in its own `<style>`. But it looks for that only in files with a known ending. In `.gsx`, `.vugu`, `.goht`, `.pongo2`, `.template`, `.got` and `.ego` it reports such a class as unknown. With version 3 it doesn't say either when no pattern in `content` covers a page of these kinds. Both use the same list of endings, `IsCode` in `internal/filekind`.

## Imported components

`go4wind` looks for components in the packages that an app imports if they are made with templ or gomponents. Libraries with Tailwind classes in another language exist (gsxui), but no other public package imports one.
