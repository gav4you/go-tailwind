---
id: 29
question: Does go4wind serve projects with gomponents as well as those with templ?
status: closed
reach: 2
impact: 3
effort: 1
from: "Q28: 7 public stylesheets name a gomponents library in the module cache"
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: Nearly. All 32 public projects with gomponents and Tailwind 3 or 4 get the same stylesheet as from Tailwind. Only libraries of components that are made with gomponents aren't found when they are imported, and go4wind doesn't say so. It is a small repair for a small group.
reopen: Another way to write HTML in Go gets as many users.
---

## Measured

[data/libraries-2026-12-24.md](../data/libraries-2026-12-24.md) (S159):

- 230 public repositories import gomponents, and 2,882 templ. 35 of the 212 that could be read use Tailwind, 32 of them version 3 or 4. The stylesheets are all the same as Tailwind's.
- A page with a button from shadcn-gomponents gets no styles for the button, without a warning.

## Reported

- Seven repositories of gomponents' author have `@source "/go/pkg/mod/maragu.dev/glue*/html/**/*.go"` in their stylesheet, a folder that only exists in a container (S164).

## Opinion

1. **An imported package that uses gomponents should count as one with components,** as one that uses templ does (`hasComponents` in `go4wind/libraries.go`). Names like `maragu.dev/gomponents-htmx` that only bring attributes add nothing, so it costs nothing.
2. **The README's sentence that such a module isn't scanned** goes away, and gomponents gets a word next to templ where the README says which files are read.
