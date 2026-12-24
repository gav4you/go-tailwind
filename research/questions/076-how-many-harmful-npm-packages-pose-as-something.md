---
id: 76
question: How many harmful npm packages pose as something for Tailwind, and what does that mean for go4wind?
status: closed
reach: 3
impact: 4
effort: 1
from: Q72: the list of the most used Tailwind plugins on npm has names from a list of harmful packages
opened: 2026-12-24
distinct: Q19 is about what must hold to build a project of a stranger, this is about how many harmful packages there are and who meets them
closed: 2026-12-24
because: answered
decision: build
outcome: 421 have tailwind in their name. Of the 100 most downloaded packages that npm lists as Tailwind plugins, 16 are harmful ones, and npm still offers them two months after they were reported. gotw runs none of them. The README can say that in one sentence.
reopen: Such a package does harm in a project that is built with gotw.
---

## Measured

[data/trust-2026-12-24.md](../data/trust-2026-12-24.md#does-this-happen) (S117):

- npm lists 295 packages under the keyword `tailwindcss-plugin` (S248). 16 of the first 100 are in the list of the Open Source Security Foundation (S109).
- All 16 could still be fetched on 24 December 2026, and nothing on npm warns of them.

## Reported

Their code runs when Tailwind loads the config, not when they are installed. So `npm install --ignore-scripts` doesn't protect from them (S110).

## Opinion

**Build:** one sentence in the README's section about projects that you don't trust. "Of the 100 most downloaded packages that npm lists as Tailwind plugins, 16 are known to be harmful" says why it matters where plugins come from. Those that are part of go4wind come with Go's checksums, and `gotw` runs no others.

**Not worth it:** a list of such names in `gotw`. It would be out of date after a day, and `gotw` doesn't run their code anyway.
