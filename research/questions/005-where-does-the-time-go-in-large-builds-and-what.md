---
id: 5
question: Where does the time go in large builds, and what can be cached or run in parallel?
status: closed
reach: 3
impact: 3
effort: 3
from: first list
opened: 2026-12-23
closed: 2026-12-24
because: answered
decision: build
outcome: The time went into three places that were easy to fix, reading files one after another, asking Go for component libraries, and a slow search in the step for prefixes. All three are on main. Half of the version 4 projects build in 13 ms now, 27 before, and the largest one in 0.24 seconds, 1.0 before, where Tailwind's own program needs 0.51. A cache is not needed.
reopen: A project without icon plugins takes longer than with Tailwind's own program.
---

## Measured

From [`data/engines-2026-12-24.md`](../data/engines-2026-12-24.md) (S59), 160 stylesheets of public projects taken at random and the largest ones, before the three changes and after them:

| | Before | Now | Tailwind's standalone program | npm |
|---|---:|---:|---:|---:|
| Version 4, half take at most | 27 ms | 13 ms | 119 ms | 173 ms |
| Version 4, 9 of 10 take at most | 182 ms | 73 ms | 254 ms | 315 ms |
| Version 3, half take at most | 38 ms | 23 ms | 886 ms | 337 ms |
| 2,713 files | 1,016 ms | 242 ms | 510 ms | 629 ms |
| 4,279 files | 1,314 ms | 109 ms | 287 ms | 352 ms |
| 4.8 MB of CSS, version 3 | 8,194 ms | 1,000 ms | 10,708 ms | 4,568 ms |

Before the changes:

- **Reading and scanning the files, one after another**, is 70 to 85% of a large build. The same work with four workers took 257 ms in place of 713, and 284 in place of 817.
- **Asking Go for component libraries** (`go list`) adds 47 to 95 ms to small projects and 190 to 410 ms to large ones. If modules are missing in the cache, Go downloads them first, which took 17 seconds once.
- **In version 3, the step that adds prefixes** gets much slower with very large stylesheets: 6 of 8 seconds for 4.8 MB of CSS. The cause is a search through all neighbours for each rule.
- Starting the program takes 5 ms, and the compiler itself 2 to 3 ms in a small project. Nothing there is worth a cache.
- While it watches, go4wind answers a change in 2 to 3 ms already.

## Reported

- Go developers complain about slow reloads, but the slow part they name is compiling Go, not Tailwind (S4, S26).
- 210 MB for each watching Tailwind, so that nine projects fill a small server (S38). go4wind needs 15 MB for half of the projects.

## Opinion

- Speed is the promise that a Go tool is measured by first. "Faster than Tailwind" wasn't true for large projects, and now it is, for all of the 160 and the five largest. The exception is icon plugins, where Node's compiler wins (Q4).
- Beyond these fixes, nobody we read asks for more speed. A cache on disk would add ways to be wrong and save almost nothing.
