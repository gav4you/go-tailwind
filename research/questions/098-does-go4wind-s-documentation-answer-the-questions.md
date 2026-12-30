---
id: 98
question: Does go4wind's documentation answer the questions that Go developers ask about Tailwind?
status: closed
reach: 4
impact: 3
effort: 2
from: Q1 has the complaints and Q31 the steps in the README. Nobody has held the documentation against what people ask
opened: 2026-12-25
distinct: Q31 tried the steps in the README, and Q1 listed complaints without looking for an answer in go4wind's documentation
closed: 2026-12-25
because: answered
decision: build
outcome: Nearly all of them. Of 52 real questions 43 were answered by the docs or a message, and 7 are now: Neovim, Tailwind 3 in editors, GoLand, sorting, Alpine, and a stylesheet that doesn't load Tailwind. Two stay without an answer.
reopen: The same question comes up in our own tracker twice.
---

## Measured

[data/questions-2026-12-25.md](../data/questions-2026-12-25.md) (S300):

- **52 questions** of people who build a stylesheet with Tailwind in a Go project or a Hugo site, from 1,518 issues on GitHub and one forum, held against the README and the docs. Where these alone don't settle it, I tried it.
- **43 are answered.** Eight of them are about Hugo starting Tailwind's program, which falls away.
- **Six of the seven gaps were about editors and tools.** The docs were right on the stylesheet itself.
- **One gap was a day old.** Neovim's settings changed on 24 December, and Tailwind's hints stopped in Go projects without npm (S301). The lines that bring them back were tried with Neovim 0.13, for templ and for gomponents.
- **An editor shows nothing for Tailwind 3 without a `tailwind.config.js`,** also when there is a `tailwind.config.json`. `go4wind` builds with both, so this gap is of its own making.

## Reported

- GoLand has Tailwind's server in it, and wants Node and npm's `tailwindcss` (S302, S303). 28% of Go developers use it (S175). It can't be tried here.
- An `@source` for a folder that a Dockerfile didn't copy cost one project most of its styles, without an error (S304).

## Opinion

**Build:** the lines in the docs, and a first line that says when a stylesheet has nothing of Tailwind.

**Drop:** a warning for each `@source` that matches no file. One project of six would see it for nothing (S193). And a command that sorts class names, as in Q7: rustywind does that without Node. (Built later, for the goal of 27 December.)
