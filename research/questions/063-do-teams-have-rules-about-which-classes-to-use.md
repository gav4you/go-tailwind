---
id: 63
question: Do teams have rules about which classes to use, and should go4wind check hold them to it?
status: closed
reach: 4
impact: 3
effort: 2
from: Q35: projects tell AI assistants not to use free values or raw colors, and nothing checks it
opened: 2026-12-24
distinct: Q32 and Q45 are about classes that don't exist. These exist, but a team doesn't want them
closed: 2026-12-24
because: answered
decision: build
outcome: Yes, but few: 35 of 950 projects. Where nothing checks a rule it isn't kept. For colors one line in the theme and go4wind check are enough, and the README should say so. For free values a small option is missing, with the same patterns as -ignore.
reopen: A project asks for more than a list of forbidden patterns.
---

## Measured

[data/rules-2026-12-24.md](../data/rules-2026-12-24.md) (S238):

- 35 of 950 projects write down that only the colors of the theme may be used (30) or no free values such as `text-[11px]` (11).
- 12 of them check it with means of their own, 8 with a Go test. These tests search the text of the templates with regular expressions.
- Where nothing checks it, 8 of 23 projects have more than 20 raw colors in their templates. With a check it is 1 of 12.
- `--color-*: initial` in the theme takes Tailwind's own colors away, and `go4wind check` then reports each use with its place. 5 of 407 projects with version 4 do that.
- Free values can't be turned off in Tailwind, and nothing in `go4wind` reports them.

## Reported

- ESLint has a rule that forbids classes by patterns (S239). About 12% of the projects with that plugin use it, mostly against free values (S238). It can't read templ or Go.

## Opinion

**Build,** in two steps:

1. A paragraph in the README, at "Check class names": how to allow only the colors of the theme. It works today.
2. `go4wind check -forbid 'text-[*'`, and `Forbid` beside `Ignore` in `go4wind.CheckOptions`. It is small, since the classes and their places are there already. One line would take the place of tests with 10 to 440 lines, and find classes that these miss.

This is a small need, though. Nothing in 1.1.0 should wait for the option.
