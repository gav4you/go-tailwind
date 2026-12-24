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
outcome: Yes, and it is small. The package that nearly everybody uses is made for version 3 but used with version 4, crashes on classes of daisyUI 5, and doesn't know a project's theme. A trial of 170 lines that reads the app's stylesheet has none of these problems. The idea isn't new, but the one package that has it can't read version 4.
reopen: One of the two packages gets a release that works with version 4 and with the project's own theme before this is started.
---

## Measured

**Who uses one:** 117 public packages in 101 repositories import `tailwind-merge-go` (S63). 80 of the 411 templ projects on version 4 use a merger, 78 of them this one (S10).

**How good it is,** from [`data/merge-2026-12-24.md`](../data/merge-2026-12-24.md) (S92), on 20,000 class lists, each made of two real class attributes from templ files, as a component gets them:

- It leaves the same classes as npm's tailwind-merge for Tailwind 3 in 99.8% of the lists, and as npm's for Tailwind 4 in 98.9%.
- It crashes on `list-row`, `list-col-grow` and `list-col-wrap`, all from daisyUI 5, with a nil pointer.
- It returns the classes in random order. A list keeps its order while it is in a cache of 1,000, but after each start the page's HTML is another one.

**The other way:** `go-tailwind-merge` by tylantz has read the rules from the app's stylesheet since 2024 (S94). Two projects in the survey use it. In a stylesheet of version 4 it finds nothing.

**A trial** of the same idea for both versions, [`merge`](../merge): it reads the stylesheet that the app serves, notes which properties each class sets under which conditions, and drops a class when later ones set all of them. It has no list of Tailwind's classes.

- It leaves the same classes as npm's in 96.8% of the lists with only classes of Tailwind 4. In the others it is mostly right: it drops `p-4` before `px-2 py-1`, which npm's keeps for nothing, and keeps `leading-6` before `text-sm`, which still counts in version 4.
- It takes 3.5 µs for a list, tailwind-merge-go 42 µs. That hardly matters, because an app has some hundred lists, and they can be kept.

## Reported

- The longest thread about Tailwind in templ is about this (S5): a component has classes, the page passes others, and they contradict each other. tailwind-merge-go was written because of it.
- tailwind-merge-go and Tailwind 4: "Not yet. I do plan on adding support but at the moment I am quite busy", wrote its author in April 2025 (S93). There was nothing since.
- "TwMerge drops class names" (S64): it did what it should, and nobody could tell why.

## Opinion

- It is a feature that Go developers use already, and that is better in Go than in JavaScript: the server has the stylesheet, so a merger can see that `text-tiny` is a size and `text-brand` a colour. npm's needs a config for that.
- It belongs next to `gotwhttp`, which has the stylesheet in the program already.
- 7% of all templ projects with Tailwind use a merger today. That is not many, but more than for any other idea on the list about Go only.
