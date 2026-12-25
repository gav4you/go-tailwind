---
id: 75
question: Which numbers show whether people use go4wind, without asking their computers?
status: closed
reach: 2
impact: 3
effort: 1
from: Nobody knows yet how to tell whether the release reaches anybody
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: wait
outcome: A search for its name in all public files on GitHub. It finds each public project by name and shows how it calls go4wind. The other numbers mislead. pkg.go.dev counts no commands, and clones count the project's own machines. There is nothing to build, and nothing to see before 1.0.0 is out.
reopen: 1.0.0 has been out for a month.
---

**A search for the project's name in all public files on GitHub.** The usual numbers say little or nothing for a command.

## Measured

[data/use-2026-12-24.md](../data/use-2026-12-24.md) (S264):

- pkg.go.dev shows 1 package that imports `air`, and none for `gotailwind` (S265). GitHub finds `air` in 1,220 public `go.mod` files, 5,624 Dockerfiles and 2,600 Makefiles.
- GitHub counts each test that runs there as a clone, so that number only shows how much a project is worked on.
- A search for `gav4you/go4wind` finds nothing today.

## Opinion

**Wait** until 1.0.0 is out, and then look once a month. Each project that turns up is worth more than a number: it shows which options people use, and can be added to the projects that are built every night.

**Drop** any report from people's computers. The README promises that `go4wind` doesn't use the network with `-no-libraries`, and that promise is worth more than a statistic.

`gotailwind`, the closest thing to `go4wind` on GitHub, is in 14 public `go.mod` files. That is the scale to expect for the first months.
