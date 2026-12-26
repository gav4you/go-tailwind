---
id: 108
question: Does somebody with hundreds of findings from go4wind check see what to do first?
status: closed
reach: 3
impact: 3
effort: 2
from: Q107: in the 80 of 449 projects with more than 20 findings, the first three causes make up three quarters of the lines, and nothing says so
opened: 2026-12-25
distinct: Q40 read the messages one by one, Q105 asked where they should show up. Neither looked at what somebody sees who gets hundreds at once
closed: 2026-12-25
because: answered
decision: build
outcome: No. 81 of 949 public projects have more than 20 problems, up to 525, and mostly they come from one place: the theme lacks some colors, or the names are those of an older daisyUI. With #196 the output ends with that, and in the median of these projects it explains 91% of the problems.
reopen: Somebody with many problems says that the last lines don't help, or that the cause they name is not the right one.
---

## Measured

[The classes that `go4wind check` suggests](../data/suggestions-2026-12-25.md#hundreds-at-once) (S291), over the 949 public Go projects with a stylesheet of their own, with the version on main after #192:

- **Most projects have few problems:** 449 have any, three in the median.
- **81 have more than 20,** 32 more than 50 and 15 more than 100.
- **They have few causes.** In 41 of the 81 the most frequent one is that the theme lacks some colors, and in 19 that the pages have class names of an older daisyUI. A plugin that isn't loaded, or names of Tailwind 3 with version 4, come first in 3 projects each. In 13 it is one wrong class that is everywhere, such as `shadow-outline` in 102 places.
- **One to three sentences are enough.** With a line for each cause that a fifth of the problems has, 69 projects get one line, 11 two and one three. They explain 91% of the problems in the median project, and more than 80% in 60 of the 81.

All lines for the 81 projects were read by hand, and each names what is to be corrected.

## Reported

- golangci-lint, which most Go teams know, shows three issues with the same text and 50 for each linter unless a setting says otherwise, and at the end how many each linter found (S325). So it counts by rule and not by cause, and leaves places out.

## Opinion

**Build:** the lines are cheap, because the check knows the cause of each problem already. No place is left out for them, because editors, tests and GitHub's marks need each. They stand where the reader ends up after 500 lines have gone by, and an assistant that only looks at the end of the output sees them too.
