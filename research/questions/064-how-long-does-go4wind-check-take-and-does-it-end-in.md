---
id: 64
question: How long does go4wind check take, and does it end in all real projects?
status: closed
reach: 3
impact: 2
effort: 1
from: Q45: the check was run on all projects, but nobody looked at the time
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: drop
outcome: Yes, it ends in all 934 real projects where it can run. Half take under a fifth of a second, 99 of 100 under three seconds, and the longest takes nine. That is about as quick as a build with Tailwind's own command, so nothing needs to be built.
reopen: Somebody finds the check too slow, or it is to run at each save.
---

## Measured

[data/check-2026-12-24.md](../data/check-2026-12-24.md#how-long-it-takes) (S191):

- 1,020 stylesheets of 948 projects, one after the other. Half of the checks take at most 218 ms for version 4 and 72 ms for version 3. The longest take 4.7 and 8.8 seconds.
- A check takes two to seven times as long as a build with `go4wind`.
- 45 stylesheets build without a word although their patterns match no page. `go4wind check` stops there and says which pattern it is.

## Opinion

**Drop.** It is quick enough for a workflow on GitHub and for a hook before each commit. A linter may take that long.
