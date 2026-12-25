---
id: 82
question: What stands in the way of somebody who moves a real project to go4wind with nothing but the README?
status: closed
reach: 5
impact: 4
effort: 3
from: Q69: every command of the README works, but nobody has followed it from start to end on a stranger's project
opened: 2026-12-24
distinct: Q37 looked at go4wind init alone, and Q40 at made-up mistakes
closed: 2026-12-24
because: answered
decision: build
outcome: Little. 13 of 14 real projects build at the first try, after one to four changed lines. The pages must say that a Dockerfile needs Go 1.24, how to keep go4wind out of go.mod, and what to do with "npx @tailwindcss/cli" and PostCSS. The wrong advice about the project's own packages is corrected in pull request 130.
reopen: when somebody reports that a project couldn't be moved, or when the pages change a lot
---

## Measured

- 14 projects with a Makefile, justfile, Taskfile, air, package.json, GoReleaser, PostCSS or Parcel, for Tailwind 3 and 4, were moved with nothing but the README and its pages (S274). 13 built at the first try. The other one needs an icon set from npm, as the page on plugins says.
- Most had two or three lines to change. In 484 of 662 projects Tailwind's command stands in one file only.
- `go4wind check` then found 31 mistakes in 8 of the 13.
- Five things were in the way. The biggest is Go itself: the install line raises `go.mod` to Go 1.24, and 202 of the 426 projects that name a version of the Go image in a Dockerfile have an older one there. Go 1.22 only says `unknown directive: tool`. Most of these projects are at rest: of 166 that changed in 2026 it is 6 (Q53).
- 29 of 1,022 stylesheets had a warning that asked for `go get` of a package that the project itself has yet to write.

## Reported

- The official images for Go set `GOTOOLCHAIN=local`, so they never fetch the version that `go.mod` asks for (S272). GitHub's action `setup-go` does the same from version 6 on (S273).

## Opinion

The way to `go4wind` is short, and what was missing are sentences and not code. The one about the Dockerfile matters most, because it stops a deployment and not a build on somebody's desk, a day later.
