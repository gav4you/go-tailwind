---
id: 111
question: Does a class that is there under a condition win against those that are always there, and can go4wind say when it does not?
status: closed
reach: 4
impact: 4
effort: 3
from: the trial for question 13: classes with code between them were left out there
opened: 2026-12-26
distinct: Q13 is about classes that are always on an element together, Q110 about scripts that hide something. This one is about a class that is there under a condition, next to classes that are always there
closed: 2026-12-26
because: answered
decision: build
outcome: Often not. In 128 places of 47 from 949 projects a class under a condition never shows, because one that is always there comes later in the stylesheet: the open tab, the current page in a menu, a field with an error. #206 reports them, and Chromium contradicts none of the 98 elements that were compared.
reopen: Somebody reports a finding that is wrong, or a way to write a condition that the check does not read.
---

## Measured

[Classes under a condition that never show](../data/conditions-2026-12-26.md) (S345), over 1,020 stylesheets of 949 public Go projects with versions 3 and 4:

- **4,899 elements have both kinds of classes, and in 128 places the one under the condition has no effect.** That is one project in twenty. All were read by hand, and none is wrong.
- **Mostly it is a color:** 43 times that of the text, 27 times the background, 20 times the border. Colors come in the order of the alphabet, so `border-blue-600` loses against `border-transparent` with both versions.
- **No other tool that I tried finds it.** The plugins for oxlint and ESLint and the rules of the editor extension compare the classes of one string.

## Reported

- Tailwind's documentation: "In general, you should just never add two conflicting classes to the same element", with a condition as its example (S340). A maintainer calls it an authoring error (S343).
- Projects notice it late. "A static transparent border stacked on the active one wins in the built CSS, and the active thread looks like every other" (S341). "Tailwind orders same-property utilities itself, so the resting tokens won" on every page with tabs (S342).

## Opinion

**Build.** It is the most useful of the three rules about classes without effect. Nobody writes such a class on purpose, the page looks nearly right, and no other tool says anything. Where a function or a component may merge the classes, the check stays silent, because there it can't know.
