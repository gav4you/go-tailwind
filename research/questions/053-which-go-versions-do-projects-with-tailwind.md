---
id: 53
question: Which Go versions do projects with Tailwind declare, and is 1.24 too new for them?
status: closed
reach: 4
impact: 3
effort: 1
from: Q25: go get -tool puts go4wind's Go version into the project's go.mod
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: drop
outcome: 1.24 is not too new. 91% of the projects that changed in 2026 declare it or a later one, and templ itself needs 1.26. In an older project, go get -tool raises the version by itself.
reopen: People report that they can't move to Go 1.24.
---

## Measured

[data/go-versions-2026-12-24.md](../data/go-versions-2026-12-24.md) (S226):

- Of 928 public projects with Tailwind, 167 changed in 2026, and 152 of these declare Go 1.24 or later. In projects from 2024 nobody does.
- templ, templUI, Echo 4 and Fiber 3 need Go 1.26 by now, Gin 1.25.
- `go get -tool` works in a project that says `go 1.22`, and changes that to 1.24.
- 126 of 926 projects also have a Docker image older than 1.24, and Go's images don't fetch a newer Go. Their build stops. The message is `unknown directive: tool`, which doesn't say why (Q82). Among the projects that changed in 2026 it's 6 of 166.

## Opinion

**Drop** support for older versions. `go tool` needs 1.24 anyway, and it is the best way to install go4wind. The other way round, there is no reason to ask for more than 1.24 either, as long as nothing in the code needs it.
