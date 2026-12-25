---
id: 22
question: Do Go developers want to write emails with Tailwind's classes, which need inline styles?
status: closed
reach: 3
impact: 3
effort: 2
from: Q21: Andurel once had a compiler for it
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: drop
outcome: No sign of it. Of 65 projects with HTML for their mails, none uses Tailwind's classes in it. The one framework that had a compiler for it took it out again. Who wants it can do it today with version 3, three settings and go-premailer.
reopen: Someone asks for it, or a project with Tailwind's classes in its mails turns up.
---

## Measured

[data/emails-2026-12-24.md](../data/emails-2026-12-24.md) (S141):

- 134 of 1,323 public Go projects with Tailwind send mail. 65 have HTML for it, 40 of those with styles, and none with Tailwind's classes.
- `go4wind`'s stylesheet for version 3 works with go-premailer as it is. With three settings in the config every colour is a hex value and nothing in the elements needs variables, but for shadows.
- The one for version 4 doesn't: go-premailer skips layers, and the values are variables, `calc()`, `oklch()` and `padding-inline`.

## Reported

- Andurel had a compiler of 1,491 lines from [August](https://github.com/mbvlabs/andurel/pull/708) (S142) to November 2026. Its emails are React Email now, "no Tailwind", because version 4 writes logical properties and `oklch()` (S143).
- In templ's longest discussion about styles, two of 46 comments mention mails. Both want `style` attributes that take Go values, not Tailwind (S1).
- An npm package writes Go templates from React Email with Tailwind (S145). It is seven months old and has four versions.

## Opinion

- Nothing to build. A mail is one table with five styles, and people write those by hand or let React Email do it.
- If somebody asks, the answer is six lines for the guide: version 3, the three settings, go-premailer.
