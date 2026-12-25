---
id: 65
question: How many pages have text that is too faint to read, and could go4wind check say so?
status: closed
reach: 3
impact: 3
effort: 3
from: go4wind check knows the theme's colors, so it could compare a text with its background
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: drop
outcome: Many: a third of the projects have an element whose own two colors are too close. But go4wind check would only see those, and they are 5% of all faint texts. A browser with axe sees all of them.
reopen: Somebody asks for it, or go4wind check learns which elements are around a text.
---

## Measured

[data/faint-2026-12-24.md](../data/faint-2026-12-24.md) (S242):

- 310 of 906 projects have an element whose own text and background are below the limit of WCAG, 157 of them below 3 to 1, such as white on `bg-yellow-500`.
- On 249 whole pages 37 of 785 faint texts have the background on the element itself. For the rest it comes from further out.
- 16 of 950 projects wrote a test that works out the contrast of colors, and 13 use axe.

## Reported

- Faint text is the most common mistake on the web, on 83.9% of the million most visited home pages (S243).
- One program for npm and Composer checks the classes of an element. Nobody seems to use it (S244).

## Opinion

**Drop.** The problem is real, but a check of class names is the wrong place for it. It would see one faint text of twenty, and whoever reads "0 problems" would believe that the page is fine. The colors behind a text are only known in a browser.
