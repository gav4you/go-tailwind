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
outcome: 421 packages in the list of harmful ones have tailwind in their name. 26 were plugins for fake job interviews, published between July and October 2026. The harmful part was in two private packages, and npm has removed both. go4wind would have run nothing of it. The README can say that in one sentence, as an example of what a strange project's config can do.
reopen: Such a package does harm in a project that is built with go4wind.
---

**The danger is a project from a stranger, not a plugin that somebody finds on npm.** A first version of this answer said that 16 of the 100 most downloaded Tailwind plugins do harm. That was wrong in two ways: these packages have no harmful code themselves, and the most used plugins are not under the keyword that was searched.

## Measured

[data/trust-2026-12-24.md](../data/trust-2026-12-24.md#does-this-happen) (S117):

- The list of the Open Source Security Foundation names 25 packages of the campaign (S109). On the evening of 24 December 2026 npm still offered 12 of them, and had put an empty package in the place of 13. A few hours before, 16 were left (S248).
- The harmful part is gone. npm put empty packages in the place of the two private ones, on 29 October and 9 November 2026, and their old files can't be fetched any more (S268). All 12 plugins that are left ask for one of the two, so they can't be installed.
- typography, forms, daisyUI and tailwindcss-animate don't have the keyword `tailwindcss-plugin`. So a search for it doesn't show what people use (S248).

## Reported

- All 25 reports say that the package has no install script, and that it loads a private package. The key for that one is in the project that people get for the fake interview. There were two such private packages. Somebody read one of them: it asks a server for code, and runs what it gets (S110).
- The code runs when Tailwind loads the config, not when the package is installed. So `npm install --ignore-scripts` doesn't protect from it (S110).

## Opinion

**Build:** one sentence in the README's section about projects that you don't trust. This campaign is the best example of what that section is about: somebody opens a project of a stranger, starts the build, and the config does the rest. `go4wind` stops with an error there. The sentence has to say that it is over, and that the danger was the project, not the plugins alone.

**Not worth it:** a list of such names in `go4wind`. It would be out of date after a day, and `go4wind` doesn't run their code anyway.
