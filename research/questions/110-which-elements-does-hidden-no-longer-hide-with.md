---
id: 110
question: Which elements does "hidden" no longer hide with Tailwind 4, and can go4wind find them?
status: closed
reach: 4
impact: 4
effort: 3
from: the trial for question 13: hidden lost against inline-flex in seven class lists
opened: 2026-12-25
distinct: Q13 is about classes that stand next to each other in one list, Q9 about what Tailwind's upgrade tool changes, Q56 about names in attributes of Alpine and others. None of them looked at a class that a script adds later
closed: 2026-12-26
because: answered
decision: build
outcome: Those with inline, inline-flex, inline-block, inline-grid, table or list-item. Next to block, flex and grid it still hides. It is a known trap and rare in Go projects: 2 of 422 with Tailwind 4 have it, and 3 of 551 with Tailwind 3 would get it when they move. #203 finds it where both classes are in one list.
reopen: Tailwind changes the order, or somebody reports a script that adds hidden to such an element.
---

## Measured

[What `hidden` no longer hides](../data/contradictions-2026-12-25.md#what-hidden-no-longer-hides) (S339), in Chromium and over 973 project folders:

- **Seven lists in three projects with Tailwind 4 have `hidden` next to a class that wins now,** five times `inline-flex` and twice `inline-block`. One of the projects works around it. In the other two a button shows for users who should not see it.
- **131 of 422 projects with Tailwind 4 have scripts that add or take away `hidden`,** in 1,581 places. Only one does so to an element with such a class, and there both are in the list too.
- **Three projects with Tailwind 3 would get it** when they move to version 4.
- The attribute `hidden` works with version 4 and not with version 3, where a class such as `inline-flex` wins against it.

## Reported

- The issue has 25 comments, and Tailwind keeps the order: one should not have two classes for `display` on an element at all (S334, S335). Several people ask for a line in the upgrade guide.
- For the attribute `hidden` version 4 has `!important` on purpose (S336).

## Opinion

**Build:** when `hidden` loses, the finding is always right, and what it means can be worse than a wrong color, because a button shows that somebody wanted to hide. It takes no rule of its own, only an exception in the one for Q13. To look for scripts that add the class isn't worth it: it would find one place in 422 projects, which the list already has.
