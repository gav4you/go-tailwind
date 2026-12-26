---
id: 128
question: Which unknown classes does go4wind check keep to itself, because one page of the project loads Tailwind's script or a framework from a server?
status: closed
reach: 3
impact: 3
effort: 2
from: question 121: in one project the check says nothing about 12 classes without CSS, because a single page loads Tailwind's script with the same colors
opened: 2026-12-26
distinct: Q121 is about configs that nothing reads. This one is about pages that load something from a server, and about how much the check keeps to itself because of them
closed: 2026-12-26
because: answered
decision: build
outcome: In 36 of 1,020 stylesheets the check keeps 5,222 places to itself, because another stylesheet, Tailwind's script or a framework in the project has the class. In five of 32 projects that hides mistakes, since the page has nothing to do with the others. A page that stands alone now counts only for itself, which finds 16 places in three of them (#226).
reopen: Somebody shows a mistake that the check keeps to itself because of another page, or a page that is reported although a script brings it into a page with Tailwind's script.
---

## Measured

[What go4wind check keeps to itself](../data/silence-2026-12-26.md) (S399), with a trial version that prints each such class and the reason:

- **It is rare, and mostly right.** 984 of 1,020 stylesheets have nothing of the kind. 4,490 of the 5,222 places are classes of another stylesheet in the same project.
- **In five projects one page is wrong for all the others:** a `404.html`, an old start page, a saved page for a test, mock-ups, and a template with a config for a script that it no longer loads.
- **The new rule finds 16 places in three of them,** and the CSS of the real Tailwind has none of these classes. Nothing else changes on all stylesheets.
- The other two projects stay as they are, with 392 places. A rule for them would have to guess.
- **With a framework it is only half right:** 14 of 34 names aren't in the CSS that the page loads, such as `text-md`. 15 places in five projects stay unsaid, because the check would need the lists of 16 frameworks to know.

## Opinion

**Build it,** because nobody can notice it. A finding that is wrong gets a complaint, and one that is missing doesn't. The change is small, and it only makes the check speak where the page can't have the class.

The remaining two show the limit of the approach. To know which page loads what, the check would have to follow layouts and components, and most of the time the answer would be the same.
