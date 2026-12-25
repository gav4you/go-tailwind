---
id: 41
question: What do go4wind's packages add to a program: size, start time and memory?
status: closed
reach: 3
impact: 2
effort: 1
from: Q14 and Q33: apps import go4windhttp and BuildText
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: Little. Serving the stylesheet adds 0.4 MB to an app of 13 MB, merging classes 0.1 MB, and both start in under a millisecond. Building inside the app adds 10 MB, as the README says. What needs a change is the route in the README. Without GET it stops the app at its start in one of five projects with Go's own router.
reopen: Somebody says that the engine makes their program too large.
---

## Measured

[data/packages-2026-12-24.md](../data/packages-2026-12-24.md) (S197):

- An app of 13.4 MB gets 0.4 MB larger with `go4windhttp`, 0.1 MB with `go4windmerge`, 9.9 MB with `BuildText` and 11.8 MB with `go4winddev`. `tailwind-merge-go` adds 0.3 MB.
- None of them makes the start more than 0.7 ms longer. With the stylesheet of half of the projects, `go4windhttp.New` takes 4 ms and `go4windmerge.New` 2 ms.
- The module is 2.0 MB to download and needs no others. The engine adds 6 seconds to the first build of the app, and 0.1 to the later ones.
- `mux.Handle("/styles/", styles)`, as the README has it, makes the app panic beside a route such as `GET /`. 96 of 444 public projects with Go's own router have one.

## Reported

Nothing about go4wind, because there is no release yet.

## Opinion

**Build:** `mux.Handle("GET /styles/", styles)` in the README, the documentation of `go4windhttp` and `go4winddev`, and the examples. It works beside every route that the 444 projects have.

**Drop:** splitting the engine to make it smaller. Its largest parts are code that a build needs, and an app that only serves a stylesheet doesn't have them.
