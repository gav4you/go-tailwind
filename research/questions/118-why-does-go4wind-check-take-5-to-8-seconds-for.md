---
id: 118
question: Why does go4wind check take 5 to 8 seconds for two real projects, and can it take less?
status: closed
reach: 2
impact: 3
effort: 2
from: question 114: measuring its rule showed two projects for which go4wind check takes 5 to 8 seconds, also without the rule
opened: 2026-12-26
distinct: Q5 is about the time of a build, Q94 about the memory
closed: 2026-12-26
because: answered
decision: build
outcome: Most checks take 0.1 to 0.3 seconds. With Tailwind 4 my own new rules had made them 24% longer than in 1.1.0, and a third of the time in the slowest projects went into regular expressions. Loops find the same in a 25th to a 50th of that time, so a typical check takes as long as in 1.1.0 again, and the seven slowest 36 seconds in all in place of 47 (#229).
reopen: Somebody waits for a check in a real project, or the sample of a later main takes more than a tenth longer than the last release.
---

## Measured

[How long go4wind check takes, and where the time goes](../data/checktime-2026-12-26.md) (S400):

- **For most it is short:** the middle one of 558 stylesheets with Tailwind 3 takes 0.10 seconds of a processor, and of 462 with Tailwind 4 0.33. 82 take more than a second.
- **The new rules since 1.1.0 cost 24% with Tailwind 4,** and nobody had measured it.
- **A third of the time in the 51 slowest was in regular expressions,** and a third of that in the one that finds names such as `class`.
- **Loops in place of seven expressions** find exactly the same in up to 34,000 real files. The check reports the same for all 1,020 stylesheets.
- A filter in front of all expressions saved only 3%, so it isn't in the program.

## Opinion

**Build it,** and stop there. What is left is a second build for three of the rules, which a sixth of the projects need, and files that are read several times. To change that would be a lot of work for eight projects of 949.

The lesson is for later rules: measure the time of a check on the sample before a rule goes in, not only what it finds.
