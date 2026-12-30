---
id: 126
question: Which pages are wider than a phone because of a class with a fixed width, and can go4wind check find them?
status: closed
reach: 4
impact: 4
effort: 4
from: questions 114 and 115: mistakes that only show in a state that the author doesn't look at, here a phone
opened: 2026-12-26
distinct: Q114 is about long texts that nothing cuts off, this one about widths that are larger than a phone, such as w-[600px], so that the page moves sideways
closed: 2026-12-26
because: answered
decision: drop
outcome: Many pages are too wide, but not because of a fixed width. 163 of 716 projects with pages for phones have one that moves sideways at 390 pixels. In 96 of 150 projects the first cause is a row of links or buttons that doesn't wrap, and only in nine a class such as w-[1350px]. Whether a row fits depends on its texts, so go4wind check can't know it. A browser can, which is question 132.
reopen: go4wind check gets to know how wide a text is.
---

## Measured

[Pages that are wider than a phone](../data/phonewidth-2026-12-26.md) (S403). Chromium laid out 6,007 whole pages of 796 projects:

- **978 pages in 163 of 716 projects move sideways,** half of them by more than 122 pixels, and 205 by more than the width of the phone.
- 595 of them, in 117 projects, are complete, so nothing is missing that would help.
- **The first thing that sticks out,** in 232 places: a row that doesn't wrap 125, a table 36, a grid 15, a fixed width 15, `absolute` 5, others 36.
- The pages are [put together](../data/wholepages-2026-12-26.md) from the components (S401), so data such as long names is missing. With it there would be more.

## Reported

- The rules for accessible pages ask for it at the level AA: no scrolling in two directions on a screen 320 pixels wide (S408).
- A project in Go with templ checks its own pages with a browser at seven widths, and opened issues about settings that are 539 pixels too wide (S409) and a list with 1,612 (S410).
- 13,156 merged pull requests in projects in Go have the words "horizontal overflow" (S411).

## Opinion

**Drop it** as a rule of `go4wind check`. The sure part, a fixed width that is larger than a phone, would help nine projects of 949, and the others would think that all is well.

The problem itself is common: nearly one project in four has it. People who work on such a page have it open in a browser, and that is the place for a hint (question 132).
