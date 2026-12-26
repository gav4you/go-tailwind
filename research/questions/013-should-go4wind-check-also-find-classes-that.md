---
id: 13
question: Should go4wind check also find classes that contradict each other, as IntelliSense does?
status: closed
reach: 3
impact: 3
effort: 2
from: Tailwind discussion 5698, 37 votes
opened: 2026-12-23
closed: 2026-12-26
because: answered
decision: build
outcome: Yes, where the order misleads. 1,114 of 395,759 lists have a class without any effect, and most do no harm. In 130 places of 44 from 949 projects it is the one that was written last, so the page looks different from what its author wrote. #203 reports these, and Chromium contradicts none of the 118 that were compared.
reopen: Somebody reports a finding that is wrong or does no harm, or asks for the other contradictions too.
---

## Measured

[Classes that contradict each other in one list](../data/contradictions-2026-12-25.md) (S339), over 1,020 stylesheets of 949 public Go projects with versions 3 and 4:

- **A rule for every contradiction would mostly report what does no harm:** `outline outline-2`, `flex hidden`, or two sizes of which the last one wins as meant.
- **A rule for those where the class written last loses finds 130 places in 44 projects,** one in twenty. All were read by hand, and none is wrong: gradient texts that stay white, colors and margins that never changed, text that is not in the middle.
- **It costs 3 to 5 milliseconds** for a typical project.

On 24 December, with the rule of the editor extension and only with version 4, the answer was to wait: 162 of 144,962 class attributes in 56 of 311 projects had classes that contradict each other, and at least a third of those were meant. Two things have changed since. `go4wind check` reads version 4 and has the stylesheet at hand, and going by the order tells the harmful ones from the others.

## Reported

- 37 votes for such warnings at build time (S35), not done by Tailwind in five years.
- The editor extension has the rule for every contradiction, and in templ files it only works with extra settings (S6, S7). It also warns about `flex` next to `hidden`, which people don't expect, and which its maintainer calls correct (S338).
- oxlint-tailwindcss has it on by default and names the winner (S337). The plugin for ESLint and tailwind-lint have it too (S321, S323). All of them need Node, and read JSX, Vue and the like.

## Opinion

**Build, but narrow.** The other tools are right that each contradiction is a small untidiness. Somebody who runs a check in CI wants to know what is broken. A class that was written last and does nothing is broken in all 130 cases. What comes together at run time stays with `Merge` (Q16).
