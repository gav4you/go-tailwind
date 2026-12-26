---
id: 116
question: Which elements lose the browser's focus outline and get nothing in its place, and should go4wind check say so?
status: closed
reach: 4
impact: 4
effort: 2
from: question 112, where one of 119 text fields showed nothing at all with the focus
opened: 2026-12-26
distinct: Q112 is about rings that never show because the plugin is missing. This one is about elements whose outline is taken away on purpose, with nothing in its place
closed: 2026-12-26
because: answered
decision: build
outcome: Buttons with focus:outline-none and nothing else for the focus: whoever works with the keyboard doesn't see where it is. #221 reports 177 places in 57 of 949 projects, and says to leave the class out, since a click shows no outline anyway. With Tailwind 4 outline-none also switches focus-visible:outline-2 off. A browser agrees with 176 of the 177.
reopen: Somebody reports a finding where something does show the focus, or a browser draws the outline after a click on a button again.
---

## Measured

[Buttons that look the same when the keyboard gets to them](../data/focus-2026-12-26.md) (S374), with Chromium and the CSS of the real Tailwind:

- **At 399 of 4,590 elements nothing changes** when the Tab key gets to them, in 125 of 354 projects. Without the text fields, which show a caret, it is 345 in 107 projects.
- **Most are oversights.** In 71 of the 107 projects other elements do show the focus.
- **The check reports 177 places in 57 projects,** and 176 look the same with and without the focus. Without the class all of them show it. After a click on a button, a link or a checkbox there is no outline then either.
- **Four other tools report none** of five such controls (S373 is one of them).
- Only 2 of 1,020 stylesheets have no other finding, so few checks start to fail.

## Reported

- The guidelines for accessible pages name exactly this as a failure (S380), and Tailwind's documentation asks for a style of one's own with this class (S382).
- The trap of version 4 is "a known breaking change" (S376), and projects still fall into it: "no focus indicator is drawn" (S375), "the ring never rendered" (S377), "field outlines are hidden - even when focus is applied" (S379).
- 5,312 issues and pull requests on GitHub have `outline-none` and "WCAG 2.4.7" in their text (S383).
- Browsers show no focus after a click on a button (S381), which is what the class was once for.

## Opinion

**Build it.** The author uses a mouse and never sees this. The correction is to delete a class, and nothing looks different to whoever uses a mouse.

About half of the elements where nothing shows are left out: those that a script moves the focus to, and those with another class for the focus that does nothing. A finding that is wrong costs more trust than one that is missing.

With the contrast themes of Windows a ring isn't drawn, and `outline-none` of version 4 takes the outline away there as well (S378). That is a question of its own.
