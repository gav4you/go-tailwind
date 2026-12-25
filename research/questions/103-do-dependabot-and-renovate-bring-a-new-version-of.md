---
id: 103
question: Do Dependabot and Renovate bring a new version of go4wind to a project?
status: closed
reach: 3
impact: 2
effort: 1
from: Q25: go4wind is a tool in go.mod, and Go marks a tool as indirect there
opened: 2026-12-25
distinct: Q90 asks what a new version changes in a project, this one how a project gets to it
closed: 2026-12-25
because: answered
decision: build
outcome: Yes, both, without any setting. Renovate has done it since April 2025 and Dependabot since 15 December 2026. One project in ten uses one of them.
reopen: One of them stops, or somebody doesn't get a new version.
---

## Measured

[data/updates-2026-12-25.md](../data/updates-2026-12-25.md) (S313): of 1,303 public Go projects with Tailwind, 98 have Dependabot for Go modules and 30 have Renovate, 126 together. 46 of these also have tools in `go.mod`.

## Reported

- Go calls a tool `// indirect` in `go.mod`, and both programs leave indirect modules out. Since the pull requests S312 and S311 they make an exception for tools.

## Opinion

One sentence in the README is enough: it is what somebody asks who sees `// indirect` behind `go4wind`. I read what the two do and didn't try it, because no version is published yet.
