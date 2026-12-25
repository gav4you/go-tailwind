---
id: 50
question: What do pkg.go.dev and licence scanners make of go4wind's licences?
status: closed
reach: 5
impact: 5
effort: 2
from: Q27: pkg.go.dev shows no documentation for code whose licence it doesn't recognize
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: They accept it. pkg.go.dev shows every package, and most apps that use go4wind have nothing but Apache-2.0 in them. Only the notices of the projects that go4wind is ported from don't come along when an app has the builder inside. A file called NOTICE mends that, and is best there before 1.0.0. Built in PR 112.
reopen: A scanner of a company, such as Black Duck or FOSSA, reports something else.
---

## Measured

[data/licences-2026-12-24.md](../data/licences-2026-12-24.md) (S221), with pkg.go.dev's own code, go-licenses and Trivy:

- pkg.go.dev knows both licences and shows every package.
- An app with `go4windhttp` or `go4windmerge` has only Apache-2.0 in it. One that builds its styles by itself, with `go4wind` or `go4winddev`, also has MPL-2.0 for the minifier, and MIT. A project that only runs `go tool go4wind` has nothing to report.
- Of 457 public projects with rules for go-licenses, 1 in 3 don't allow MPL-2.0. They would stop at an app with the builder inside.
- go-licenses has a command that collects the notices a program has to come with (S222). From go4wind it misses 43 of them, because they are in a folder of their own, `licenses/`. With a file called `NOTICE` at the top it finds them all.

## Opinion

**Build** two small things, best before version 1.0.0:

1. A `NOTICE` file with `CREDITS.md` and the texts in `licenses/`, and a test that fails when the file is out of date.
2. Two sentences in the README's section on licences: which packages bring only Apache-2.0 into a program, and which bring MPL-2.0 as well.

**Drop** a build without the minifier for those who don't allow MPL-2.0. Nobody has asked for it, and such a project can build its styles with `go tool go4wind`.
