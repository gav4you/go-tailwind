---
id: 42
question: Which other template languages do Go projects write classes in, and does go4wind read them all?
status: closed
reach: 4
impact: 3
effort: 2
from: Q29: gomponents was missed at first
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: A dozen, and yes. templ is far ahead, then html/template, gomponents, jet and quicktemplate, and a new one called gsx. go4wind finds the classes in all 29 ways to write a page that I tried, and go4wind init in all kinds of files. Only go4wind check has a small gap. In the rarer kinds it doesn't see classes that a page defines itself, because their endings are not in one list. Built in PR 109.
reopen: A library of components in a language other than templ and gomponents gets users.
---

## Measured

[data/languages-2026-12-24.md](../data/languages-2026-12-24.md) (S198):

- `go4wind` finds the classes in 21 template languages and in eight ways to write HTML in Go code. `go4wind init` understands 19 of 19 kinds of files, and names their ending in the config that it writes.
- `go4wind check` finds a wrong class in 24 of the 29. The five others, ace, amber, HAML, Slim and Pug, have a short form such as `div.flex`. Four public Go repositories with Tailwind use one of the first two or goht.
- In `.gsx`, `.vugu`, `.goht`, `.pongo2`, `.template`, `.got` and `.ego` it reports a class as unknown that the page defines in its own `<style>`.
- templ has 22,848 files with classes on GitHub, html/template 7,516 in `.tmpl` and `.gohtml`, gsx 916, gomponents 560, and the others up to 286.

## Reported

gsx is new and says that it is used in production (S199). Nobody asks for Tailwind there.

## Opinion

**Build:** add these endings to `IsCode` in `internal/filekind`. It is one line.

**Drop:** the short form `div.flex`. Four repositories use it, and the build reads it anyway.

**Wait:** components from imported packages in other languages. The only library with Tailwind that I found has no importers yet.
