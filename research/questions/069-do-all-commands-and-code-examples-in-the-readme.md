---
id: 69
question: Do all commands and code examples in the README work as they stand?
status: closed
reach: 5
impact: 4
effort: 2
from: Q66: two claims of the README were wrong, and nobody had tried them again
opened: 2026-12-24
distinct: Q66 is about claims and numbers, this is about the commands and the code
closed: 2026-12-24
because: answered
decision: drop
outcome: Yes, all 62. Each was taken out of the README by a program and run in a new project, from go install to templ, Docker, Hugo, Vite and Vim. The lines for the routers work too, and all links inside the documentation lead somewhere. Tests run 12 of the 62 with every change.
reopen: Somebody copies something from the README and it doesn't work.
---

## Measured

[data/readmecode-2026-12-24.md](../data/readmecode-2026-12-24.md) (S246):

- All 62 pieces of code work as they stand, and print what the README shows.
- The table of routers holds for the standard library, chi 5, echo 4 and 5, fiber 2 and 3, gorilla/mux and gin.
- 245 links between the pages of the documentation were checked, and none is broken.
- One thing is left to guess: the type `*go4windhttp.Styles`, which both files with build tags need.
- `go4wind check` names only the second color when a variable is declared with one and an `if` sets another. In 937 real stylesheets this never hides a report.

## Opinion

**Drop:** there is nothing to repair. The type can be named the next time that somebody works on that paragraph.

More tests for the README would cost more than they find. The pieces that change most, the Go code and the deployment, have tests already.
