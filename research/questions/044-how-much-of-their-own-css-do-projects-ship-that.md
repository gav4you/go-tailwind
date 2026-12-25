---
id: 44
question: How much of their own CSS do projects ship that no page uses any more?
status: closed
reach: 3
impact: 2
effort: 2
from: Q35: a project has a test of its own for styles that no page uses
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: drop
outcome: Next to none. 1 of 5 stylesheets has such rules, and usually it is three of them with 217 bytes. 1 of 100 would be 1 KB smaller without them, once it is zipped. A part of these rules is for classes that a library gives to elements while a page runs, so a message about them would often be wrong.
reopen: Somebody asks for it with a stylesheet in which it is much.
---

## Measured

[data/unused-2026-12-24.md](../data/unused-2026-12-24.md) (S204), on 965 stylesheets of public Go projects. A rule counts as unused when no file of the repository but the stylesheets has the name of a class that it asks for.

- 462 stylesheets have own rules that Tailwind always keeps, usually 6 of them, which are 3% of the CSS.
- 195 have an unused one among them. Without those, 54 stylesheets would be 1 KB smaller or more, and 9 when they are zipped.
- All together it is 1% of the CSS, and two thirds of that are in three stylesheets that include a whole theme or component library.
- The name that comes up in most projects is `htmx-request`, in 30, which htmx sets itself.

## Reported

Nothing. No source of this log asks for it, and the one project of Q35 has its own test for it.

## Opinion

**Drop.** `go4wind check` could find these rules with what it knows already. But it would save next to nothing, and it would be wrong wherever a script from a server sets the class. What does help is Tailwind's own way, which works in go4wind: a class in an `@utility` is only in the CSS when a page has it.
