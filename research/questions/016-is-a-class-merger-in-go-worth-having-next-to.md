---
id: 16
question: Is a class merger in Go worth having next to tailwind-merge-go?
status: closed
reach: 3
impact: 2
effort: 2
from: Q2: 19% of the templ projects on version 4 use a class merger
opened: 2026-12-23
closed: 2026-12-24
because: answered
decision: build
outcome: Yes, and it is small. The package that everybody uses doesn't know a project's theme or plugins, crashes on two classes of daisyUI 5 and returns classes in another order after each start. A trial that reads what each class sets from the stylesheet has 200 lines, none of these problems, and is 25 times faster.
reopen: tailwind-merge-go learns to read the project's stylesheet, or fixes both faults before this is started.
---

## Measured

**Who uses one:** 117 public packages in 101 repositories import `tailwind-merge-go` (S63), and 79 of the 411 templ projects on version 4 use one (S10).

**How good it is:** 19,642 class lists, each made of two real class attributes from templ files, as a component gets them. The reference is npm's tailwind-merge 3.7.3.

| tailwind-merge-go 0.2.3 | |
|---|---:|
| The same classes left as with npm's | 99.0% |
| Other classes left | 0.8% |
| Crashes | 36 lists |
| Time for one list it hasn't seen | 68 µs, npm's 19 µs |

- It crashes on `list-row` and `list-col-grow`, both from daisyUI 5, with a nil pointer.
- It returns the classes in random order. A list keeps its order while the program runs, thanks to a cache, but the page's HTML is another one after each start.

**A trial**, [`merge`](../merge): it reads the stylesheet that the app serves, notes which properties each class sets under which conditions, and drops a class when later ones set all of them. 200 lines, no list of Tailwind's classes.

| The trial, on the 3,502 lists with only classes of Tailwind 4 | |
|---|---:|
| The same classes left as with npm's | 96.8% |
| Drops a class that npm's keeps for nothing, such as `p-4` before `px-2 py-1` | 1.9% |
| Keeps a class that npm's drops, mostly `leading-6` before `text-sm` | 1.3% |
| Time for one list | 2.7 µs |

In version 4 `leading-6` still counts when `text-sm` comes after it, so keeping it is right. npm's also takes `bg-gradient-to-r` for a colour.

## Reported

- The longest thread about Tailwind in templ is about this (S5): a component has classes, the page passes others, and they contradict each other. tailwind-merge-go was written because of it.
- "TwMerge drops class names" (S64): it did what it should, and nobody could tell why.

## Opinion

- This is the feature that only a Go engine can have and that Go developers already use: a merger that knows `text-tiny` is a size and `text-brand` a colour, because it reads the project's own stylesheet. npm's needs a config for that.
- It belongs next to `gotwhttp`, which has the stylesheet in the program already.
- 7% of all templ projects with Tailwind use a merger today. That is not many, but more than for any other idea on the list about Go only.
