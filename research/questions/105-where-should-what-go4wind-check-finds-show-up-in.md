---
id: 105
question: Where should what go4wind check finds show up: in golangci-lint, in hooks of git, or in the pull request?
status: closed
reach: 3
impact: 3
effort: 2
from: While counting for Q103: 193 of 1,303 public Go projects have a config for golangci-lint, 70 have hooks of git, and 489 workflows on GitHub
opened: 2026-12-25
distinct: Q32, Q45 and Q64 are about what the check finds and how fast. This is about where people get to see it
closed: 2026-12-25
because: answered
decision: build
outcome: In the pull request, at the line. 380 of 1,303 projects run a workflow for pull requests, but GitHub marks only errors in Go files by itself, and 95% of what go4wind check finds is in templates. So the command has GitHub mark the rest, without a setting. A plugin for golangci-lint would see only Go files, and a hook of git needs nothing but the command.
reopen: Somebody asks for another place, such as GitLab, or the marks get in the way of a tool that reads what the command prints.
---

## Measured

[data/marks-2026-12-25.md](../data/marks-2026-12-25.md) (S316):

- `go4wind check` has 7,985 findings in 449 projects: 6,003 in templ files, 395 in Go files, and the rest in HTML and front ends.
- 326 projects set up Go in a workflow for pull requests, 118 use the action of golangci-lint, and 70 have hooks of git.
- 1 of the 193 projects with a config for golangci-lint builds it with plugins of others.
- Tried in a real workflow: GitHub shows each finding at its file and line, also when the step runs in another folder.

## Reported

- The action `setup-go` gives GitHub a pattern for `x.go:12:20: message`, for Go files alone (S317). GitHub shows ten errors for each step (S318).
- Vitest marks its failures in GitHub's workflows without a setting (S319).
- golangci-lint takes a linter from outside only in a build of one's own (S320).

## Opinion

**Build** the marks, as part of the command and switched on by itself, because nobody looks for an option that they don't know of. **Drop** the plugin for golangci-lint: it would find one in twenty mistakes. A hook of git can run the command as it is, in less than a quarter of a second for half of all projects (Q64).
