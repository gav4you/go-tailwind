---
id: 54
question: How much work is it to keep up with Tailwind, daisyUI and the plugins?
status: closed
reach: 5
impact: 4
effort: 3
from: Q3: the engine is a port, so each release of Tailwind makes work
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: wait
outcome: Less than it sounds. Tailwind 4 had 11 releases in 2026, and 5 of them changed the CSS of real projects. Being some weeks late hurts nobody, because next to nobody uses the newest classes yet. Being a year late loses 1 in 10 projects. The danger is only that nobody does it, and most other ports stopped there.
reopen: The first release that go4wind has to follow shows how long it takes, or Tailwind 5 is announced.
---

## Measured

[data/releases-2026-12-24.md](../data/releases-2026-12-24.md) (S227), with the 48 releases of version 4 and the class names of 200 real projects:

- 37 releases in 2025 and 11 in 2026. 24 and 5 of them change the CSS of at least one of the projects.
- Half of the releases change 315 lines or fewer in the code that go4wind ports. The next one is larger so far: 3,488 lines and 51 fixes, but no new classes.
- 2 of 92 projects that changed since May 2026 use a class that came with 4.3 in May. For 4.1, from April 2025, it's 21 of 183.
- Of three other Go engines that name their version, one is 4 days behind, one 6 months and one a year.

## Reported

- Tailwind Labs belongs to Shopify, and the same team goes on (S225). In January, before that, it had let three quarters of its engineers go (S228).

## Opinion

**Wait.** What a small project can do for this is there: a workflow that finds each release, builds everything with it and says what differs. The first real test comes with the next release of Tailwind.

Two things to say openly in the README, because they decide whether somebody can rely on go4wind: which versions it is at, and how long it took to follow the last release. The first is there.
