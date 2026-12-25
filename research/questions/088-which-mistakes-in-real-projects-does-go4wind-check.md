---
id: 88
question: Which mistakes in real projects does go4wind check see and not report?
status: closed
reach: 4
impact: 3
effort: 2
from: Q84: a plugin for ESLint found four mistakes in 55 front ends that go4wind check keeps to itself, and for pages in Go nobody has looked
opened: 2026-12-24
distinct: Q45 put mistakes into projects. This asks which real ones are there and not reported
closed: 2026-12-25
because: answered
decision: build
outcome: About 180 names in 937 projects, mostly colors, sizes and fonts that the theme lacks, such as border-input from a copied component. The check knew what they need and did not say it. With one more rule and some more names from elsewhere it reports 150 of them in 79 projects, and none of these is a false alarm.
reopen: Somebody reports a false alarm of the new rule, or a mistake that the check keeps to itself.
---

## Measured

[data/silent-2026-12-25.md](../data/silent-2026-12-25.md) (S286):

- **5,558 names in 492 projects** have no rule, and only `-strict` reports them. Nearly all are right to stay silent: hooks for htmx and scripts, and what libraries for icons, dates and charts write.
- **150 are mistakes that are reported now,** at 560 places in 79 projects. 126 lack something in the theme, 24 are names from CSS, from an older Tailwind or made up. 15 projects had no report before.
- **28 more in 17 projects stay silent,** because they stand alone or nothing is close to them.
- **Of 120 others, drawn at random, none is a mistake.**

## Opinion

**Build** it, which is done and waits for its pull request. The gain is not more projects with a report but complete reports: who adds the missing colors once has all of them on the list.
