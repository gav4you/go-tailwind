---
id: 123
question: Should go4wind check say that a contrast theme of Windows shows no focus, where outline-none stands next to a ring?
status: closed
reach: 3
impact: 2
effort: 1
from: question 116, where a ring was the only sign of the focus
opened: 2026-12-26
distinct: Q116 is about elements that show nothing at all. These show a ring, which the contrast themes of Windows leave out
closed: 2026-12-26
because: answered
decision: drop
outcome: It would name 1,194 buttons and links in 102 of 407 projects with version 4, for the few who use such a theme and the keyboard. 482 of them are components of shadcn/ui, where the correction belongs. Three lines in the stylesheet correct it for a whole project, and the documentation of the check has them now.
reopen: Somebody who needs these themes asks for it, or a law or a customer of a Go project does.
---

## Measured

[With the contrast themes of Windows](../data/focus-2026-12-26.md#with-the-contrast-themes-of-windows) (S374), with Chromium:

- **`outline-none` next to a ring shows nothing there.** With version 3 it did, because `outline-none` was an outline without a color.
- **1,194 places in 102 of 407 projects** are like that, half of the projects have at most three, and 482 places are components of shadcn/ui.
- **Three lines correct all of them,** and change nothing without such a theme.

## Reported

- shadcn/ui has an open issue about 19 of its components since March (S393).
- A Go project with a front end corrected it in November, in the same way as here: "so nothing remains" (S394). Another one has it as an issue (S378).
- Tailwind's documentation names `outline-hidden` for this (S382).

## Opinion

**Not in the check.** A quarter of the projects with version 4 would get a message about something that only few of their users can see, and a check that says too much is switched off. I could not read a number for how many people use these themes, since the pages that have one are not reachable from here.

The mistake is real, though, and nobody is told: neither by Tailwind nor by the browser. So the page about the check says it, with the lines to copy.
