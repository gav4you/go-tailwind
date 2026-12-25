---
id: 97
question: How long will Go projects stay with Tailwind 3, and what does it cost to keep it?
status: closed
reach: 4
impact: 3
effort: 2
from: Q93: the engine for Tailwind 3 is the largest part of go4wind, and Q80: new projects start with version 4
opened: 2026-12-25
distinct: Q80 counted what new projects start with, not how long the others stay with version 3
closed: 2026-12-25
because: answered
decision: drop
outcome: A third of the projects that had Tailwind 3 when version 4 came out still has it after two years, and one of seven living Go projects does. Two of three of those have no Node, so go4wind is made for them. The engine for version 3 stays. It costs next to nothing, because Tailwind changes nothing there any more and version 4 needs most of its code.
reopen: In December 2027, with the same count. Or a new version of Tailwind 3 comes out.
---

## Measured

[data/tailwind3-2026-12-25.md](../data/tailwind3-2026-12-25.md) (S297):

- **37 of 267 Go modules that changed in the second half of 2026** have Tailwind 3, and 11 of 103 in December. Of all 950 modules it is 543, but 458 of them have not changed since the middle of 2025.
- **27 projects had version 3 when version 4 came out and have published versions since.** 16 have moved to version 4, 10 of them in the first year. 9 have stayed, and 2 have no Tailwind now.
- **24 of the 37** have no `tailwindcss` in a `package.json`, and 26 have no plugin.
- **Tailwind 3** has had two new versions since version 4 came out, and none in the last twelve months (S266).
- **In the program** the engine for version 3 takes 0.6 MB of 15 that version 4 doesn't need too.

## Reported

In Ruby, version 3 has 9% of the downloads of the programs that came out in the last year (S298).

## Opinion

**Drop:** the thought of giving up version 3, or of moving it out of the program. The projects that stay with it are the ones that go4wind is for.

**What follows:** something new comes for version 4 first, and for version 3 only if it costs little. A tool that moves a project to version 4 (Q9) gets no more important by this: those who are at work on their project have mostly done it.
