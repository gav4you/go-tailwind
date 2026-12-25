---
id: 94
question: How much memory do go4wind and go4wind check take at most, and is it enough on a small server?
status: closed
reach: 3
impact: 3
effort: 1
from: Q92: go4wind check took 750 MB for an app made with Phoenix. S38: people build on servers with 512 MB, where Tailwind needs a lot of memory
opened: 2026-12-25
distinct: Q3 measured the memory of 80 builds, Q23 that of watch mode, Q41 that of a program with go4wind in it. go4wind check and the largest builds were not looked at
closed: 2026-12-25
because: answered
decision: build
outcome: Half of 984 real stylesheets are built with less than 31 MB and checked with less than 28, and 95% with less than 64. Tailwind's own programs take three times as much. Only compiling go4wind is too much for a server with 512 MB, unless GOGC=25 is set, and docs/go.md says so now.
reopen: Somebody's build or check stops for lack of memory, or one package of go4wind needs more than 700 MB to be compiled.
---

## Measured

[data/memory-2026-12-25.md](../data/memory-2026-12-25.md) (S294):

- **Building:** half of the 984 stylesheets need less than 31 MB, 937 less than 64 and 975 less than 128. The most is 467 MB, for a stylesheet of 20.7 MB.
- **Checking:** half of 941 need less than 28 MB, and the most is 754. The 750 MB that led to this question were for a repository with 132 complete Phoenix apps. One of them alone takes 34 MB.
- **Tailwind's own programs** take three times as much for the same 216 stylesheets. In two, both with icon sets, `go4wind` takes more.
- **Compiling:** 680 MB on one core. With 512 MB Go stops with `signal: killed`, and with `GOGC=25` it gets by with 384. SQLite without C, which 211 of 1,278 Go projects with Tailwind use, needs more than `go4wind`.

## Reported

Go programs that can't be compiled are nothing new on a server with 512 MB (S295) or a Raspberry Pi (S296). The message doesn't name the reason. Somebody counts 210 MB for each watch command of Tailwind 3 (S38).

## Opinion

**Build:** a sentence in `docs/go.md` with the setting, and with the way around it: the program from a release (issue 158).

**Drop:** two packages in place of `tailwind`. The next largest needs 344 MB, so the setting would still be needed. Also a smaller table of words for projects that scan bundled JavaScript: there are four of them, and Tailwind takes twice as much there.
