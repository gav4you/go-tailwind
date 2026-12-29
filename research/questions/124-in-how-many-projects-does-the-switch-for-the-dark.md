---
id: 124
question: In how many projects does the switch for the dark theme not reach the classes with dark:, and should go4wind check say so?
status: closed
reach: 4
impact: 4
effort: 2
from: question 117, where a dark class was set and dark: went by the system
opened: 2026-12-26
distinct: Q117 is about what variants need and nobody sets. Here the page does have a switch for the dark theme, and dark: doesn't go by it
closed: 2026-12-26
because: answered
decision: build
outcome: The classes with dark: go by the setting of the system until a line in the stylesheet (Tailwind 4) or the config (3) says otherwise. 30 of 949 projects lack that line and have a switch or a fixed theme in the page, which then does nothing for these classes. That is one in five of those where dark: goes by the system. The check names the place and the line, and a browser confirms it in all 28 projects that I could build again (#224).
reopen: Somebody reports a finding where the switch does reach the classes, or Tailwind changes what dark: means without a word about it.
---

## Measured

[Switches for a dark theme that do nothing for the classes with `dark:`](../data/dark-2026-12-26.md) (S391), with Chromium and the CSS of the real Tailwind:

- **In 146 of 949 projects `dark:` goes by the system, and in 30 of these the page chooses the theme itself.** 17 of them have a real switch, 13 a fixed theme.
- **The switch changes none of 321 classes** in 28 projects. With the line from the message it changes the 295 that the system changed before, and the system changes none.
- **In six projects it is about one class only,** in the median about seven or eight.
- Two of the 16 projects with version 4 still have `darkMode: "class"` in a config that nothing reads.
- **Two of four other tools call the class `dark` unknown,** one of them only as long as the line is missing. None names the cause, and none says anything about a script (S321, S322, S323, S373).

## Reported

- "with the OS in dark mode and the app set to light, or the reverse, those elements use the other theme's colors" (S384), "The appearance setting does nothing: dark mode only follows the OS" (S386), "Toggling the dark class has no effect" (S387). With version 3 it was the same (S388).
- Such reports name the same line as the message (S385), and 505 issues on GitHub have it in their text next to a toggle (S390).
- Tailwind's page about the dark theme has the line, and its upgrade guide doesn't mention `darkMode` (S389, S368).

## Opinion

**Build it.** The author has one of the two settings and sees a page that looks right. The switch even works in part, because the project's own colors follow it, and only the classes with `dark:` stay behind. One line corrects it, and the message has it.

The other way round, `dark:` for a class that nothing sets, is not worth a word: these projects have no dark theme.
