---
id: 8
question: Does removing unused styles for each page make real sites faster?
status: closed
reach: 2
impact: 2
effort: 3
from: first list
opened: 2026-12-23
closed: 2026-12-24
because: answered
decision: drop
outcome: No. Half of the version 4 sites send 8.7 KB of CSS, version 3 sites less, and only on the first visit. Two thirds of them fit into what a server sends before it waits for the browser. One stylesheet for each page would save next to nothing there and lose the browser's cache.
reopen: A project whose compressed stylesheet is over 30 KB, not because of all of daisyUI's themes or icons, asks for it.
---

## Measured

From [`data/sizes-2026-12-24.md`](../data/sizes-2026-12-24.md) (S89).

- **The files are small.** Compressed, half of the 420 version 4 stylesheets have at most 8.7 KB, and 69% have at most 14 KB, which is what a server sends at once.
- **Large ones come from plugins**, daisyUI with typography first (half have 23.7 KB), not from pages that need different classes.
- **Little is there by accident.** Tailwind 4 reads tests, notes and data files too, and takes words in them for classes. Half of the stylesheets have at most 0.5% of such rules, 9 of 10 at most 6.1%.

## Opinion

- What helps a page more than fewer rules is to load the stylesheet without waiting, from the same server and with a name that lets browsers keep it for a year. `go4windhttp` does the second already.
- For the few with much accidental CSS, one line `@source not "docs"` is enough. A list of what each file brings, as in question 17, would show them where.
