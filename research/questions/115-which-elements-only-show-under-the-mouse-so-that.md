---
id: 115
question: Which elements only show under the mouse, so that nobody on a phone sees them, and can go4wind check find them?
status: closed
reach: 5
impact: 4
effort: 3
from: questions 110 and 114: mistakes that only show in a state that the author doesn't look at, here a phone
opened: 2026-12-26
distinct: Q110 is about hidden next to another class, on every screen. This one is about elements that only the mouse brings out, since Tailwind 4 puts hover into @media (hover: hover)
closed: 2026-12-26
because: answered
decision: build
outcome: Buttons that delete, edit or copy something, with opacity-0 and group-hover:opacity-100. Tailwind 4 has hover only for devices with a mouse, and with version 3 a tap still showed them. #219 reports 81 places in 28 of 949 projects with the class that helps. On an emulated phone none of them shows, and with that class all of them do.
reopen: Somebody reports a finding that is wrong, or a reader of a page misses one of the texts that are left out.
---

## Measured

[Buttons that only a mouse brings out](../data/mouse-2026-12-26.md) (S367), over 1,020 stylesheets of 949 public Go projects:

- **81 places in 28 projects,** 27 of them with Tailwind 4, which is one in fifteen of the projects with that version. 50 places are missing for the keyboard as well.
- **75 more in 20 projects wait for version 4.** With version 3 a tap on the row shows them.
- **Chromium agrees in every case.** As a phone it shows none of the 94 findings, under a mouse all of them, and all of them on the phone with the class from the message.
- **Three of four other tools say nothing.** React Doctor has a rule for React that is off unless one asks for it (S373). It accepts a button that only the keyboard brings out, which is a third of the places in the React files here.

## Reported

- Tailwind's guide for version 4 warns that this "can create problems" and offers the old `hover` as a variant of one's own (S368).
- Projects find it one button at a time: "on touch screens group-hover never matches and the button stays hidden" (S369), a menu that never appears (S370), a button for files (S371).
- 9,513 merged pull requests on GitHub have the words `opacity-0`, `group-hover` and touch in their text (S372).

## Opinion

**Build it.** The author sits in front of a computer and never sees the mistake, and whoever has a phone doesn't know that there is a button. The upgrade from version 3 to 4 makes it from code that worked.

It is the first rule of the check that is about people and not about classes: `group-hover:opacity-100` does what Tailwind says. That is why it is silent about texts, and wherever something else could bring the element out. An app for computers only can turn it off with one option.
