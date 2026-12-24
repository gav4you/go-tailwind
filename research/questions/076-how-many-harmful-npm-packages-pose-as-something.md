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
outcome: 421 packages in the list of harmful ones have tailwind in their name. 26 are plugins for fake job interviews, and npm still offers about half of these. They do no harm alone, because only the project of the interview has the key to the harmful part. gotw runs nothing of either. The README can say that in one sentence.
reopen: Such a package does harm in a project that is built with gotw.
---

**The danger is a project from a stranger, not a plugin that somebody finds on npm.** A first version of this answer said that 16 of the 100 most downloaded Tailwind plugins do harm. That was wrong in two ways: these packages have no harmful code themselves, and the most used plugins are not under the keyword that was searched.

## Measured

[data/trust-2026-12-24.md](../data/trust-2026-12-24.md#does-this-happen) (S117):

- The list of the Open Source Security Foundation names 25 packages of the campaign (S109). On the evening of 24 December 2026 npm still offered 12 of them, and had put an empty package in the place of 13. A few hours before, 16 were left (S248).
- typography, forms, daisyUI and tailwindcss-animate don't have the keyword `tailwindcss-plugin`. So a search for it doesn't show what people use (S248).

## Reported

- All 25 reports say that the package has no install script, and that it loads a private package. The key for that one is in the project that people get for the fake interview. One of the private packages was read by somebody: it asks a server for code, and runs what it gets (S110).
- The code runs when Tailwind loads the config, not when the package is installed. So `npm install --ignore-scripts` doesn't protect from it (S110).

## Opinion

**Build:** one sentence in the README's section about projects that you don't trust. This campaign is the best example of what that section is about: somebody opens a project of a stranger, starts the build, and the config does the rest. `gotw` stops with an error there.

**Not worth it:** a list of such names in `gotw`. It would be out of date after a day, and `gotw` doesn't run their code anyway.
