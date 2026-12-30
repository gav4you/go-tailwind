---
id: 137
question: On how many dark pages can nobody read the list of a <select> or see the icon of a date field, because nothing tells the browser that the page is dark, and should go4wind check say so?
status: closed
reach: 3
impact: 3
effort: 3
from: Q124 is about the switch for the dark theme, this one about what the browser draws in it
opened: 2026-12-30
closed: 2026-12-30
because: answered
decision: build
outcome: In 13 of 907 public projects, with 21 lists and 13 date fields. 29 projects have such a field at all, and the other 16 say color-scheme: dark. The check names the line that is missing, or a class where that line would hide something else. For lists the line has a background for the options too, because color-scheme alone does nothing for them in Chrome before version 158.
reopen: Chrome 157 and older are so rare that the background for the options isn't needed any more, or somebody gets a report for a list that can be read.
---

## Measured

[Lists and icons that nobody can see on a dark page](../data/darkfields-2026-12-30.md) (S442):

- **13 of 907 public projects have such a field.** 114 have a dark theme and a field that the check can look at. Half of the lists there have a dark background of their own from the field. 29 need `color-scheme: dark`, and 16 of these have it, most of them from a library for themes.
- **The usual line isn't enough.** In eight versions of Chrome from 120 to 157 the list stays white with `color-scheme: dark`, and in 158 and 159 it is dark. The icon of a date field goes by it in all of them.
- **A background for the options is enough, and a color for their text does harm.** With one, an option that is disabled looks like any other.
- **Whoever works on a Mac or in Firefox doesn't see it.** On a Mac the system draws the list, and Firefox takes colors that one can read.

## Reported

- Two projects found out by themselves that `color-scheme` alone isn't enough (S448, S449), and three more had the white list and gave the field or its options a background (S447, S450) or have it still (S451). All of them name Windows, Linux or Chrome.
- Chrome 158 has a new flag that changes it (S443).
- Vercel's guidelines ask for both, the line on the page and a background and a color on each `<select>` (S444). shadcn/ui gives each option a background and a color (S445).
- Tailwind shows its classes for `color-scheme` with date fields and says nothing about lists (S446).

## Opinion

**Build it,** which is done. Few projects have the mistake, but in those a visitor with Windows chooses from a list that looks empty, and the developer with a Mac never sees that. The message has a line that corrects all fields at once.

It only says something when the colors are known for certain. That leaves out 715 lists with classes from elsewhere, so it won't find each of them.
