---
id: 48
question: Does go4wind find the classes of component libraries in a vendor folder and in a go.work workspace?
status: closed
reach: 3
impact: 3
effort: 1
from: Q28: the component libraries were tried from the module cache only
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: drop
outcome: Yes, in both, and with replace as well, for libraries made with templ or gomponents. There is nothing to build.
reopen: Somebody has a library whose classes are missing.
distinct: Q25 and Q31 are about how go4wind itself gets into a project, not about the libraries whose classes it reads
---

## Measured

An app and a component library of one button in gomponents, as two modules, with go4wind from main at 0a607bd (S206). The stylesheet had the button's classes each time:

- with `replace` to the other folder,
- with `go mod vendor` and the `vendor` folder in `.gitignore`,
- with a `go.work` workspace, with Tailwind 4 and with Tailwind 3.

The README promises this, and go4wind's own tests cover it too (`TestLibraries`).

A package from another module that has only strings with classes, and no components, is not scanned, as with a design system in Go constants. The README says so: it follows packages made with templ or gomponents. `@source` with the folder of the other module adds it.

## Opinion

**Drop.** It works, and nobody in this log had trouble with it.
