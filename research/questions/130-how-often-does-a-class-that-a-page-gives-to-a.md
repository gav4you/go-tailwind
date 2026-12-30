---
id: 130
question: How often does a class that a page gives to a component of templ do nothing, because the component's own class wins, and can go4wind check say so where it is given?
status: closed
reach: 3
impact: 4
effort: 3
from: Q126: go4wind check, run over whole pages of 834 projects
opened: 2026-12-26
distinct: Q13 is about classes in one list; here they come together from the page and from the component
closed: 2026-12-26
because: answered
decision: build
outcome: In 201 of 776 projects with templ, pages give classes to components. 77 of them have a function that takes away what loses. 153 put the classes next to each other, and in 12 of these at least one has no effect, 85 classes in all. go4wind check now says so at the place in the page, with the class that wins and how to write it (#241).
reopen: Somebody shows a class that the check calls lost and that has an effect.
---

## Measured

[Whole pages, put together from the components of templ](../data/wholepages-2026-12-26.md) (S401):

- **7,618 elements get classes from outside of their component.** 4,274 of them go through a function such as `twMerge`, 3,344 don't.
- **85 classes in 12 projects have no effect there,** 56 of them in one project. Such as `rounded-[10px]` on a card that has `rounded-xl`, or `px-1.5` on a badge that has `px-2`.
- **A browser agrees:** none of these classes changes the page when it is taken away, neither under a mouse, nor with the focus, nor in the dark theme.
- It is luck whether it works, because Tailwind's order decides and not the order in the code: `px-3` wins against `px-2`, and `px-1.5` loses.

## Reported

- The longest thread about Tailwind in templ is about this, and tailwind-merge-go was written because of it (S5).
- The successor of templUI, the component library that most of these projects use after daisyUI, puts the classes of its components through a merger (S102).

## Opinion

**Build it,** which is done. Few projects have it: one in 13 of those that could. But who has it can't see why, because both the page and the component are right by themselves.

The check names both ways out: `px-1.5!` for one place, and a merger such as `go4windmerge` for a project that does this all over.
