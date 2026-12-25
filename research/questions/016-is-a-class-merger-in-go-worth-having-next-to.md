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
outcome: Yes, and it is small. The package that nearly everybody uses is made for version 3 but used with version 4, crashes on classes of daisyUI 5, and doesn't know a project's theme. A trial that reads the app's stylesheet knows it, and gets the page right more often than npm's own merger. The idea isn't new, but the one package that has it can't read version 4.
reopen: One of the two packages gets a release that works with version 4 and with the project's own theme before this is started.
---

## Measured

**Who uses one:** 117 public packages in 101 repositories import `tailwind-merge-go` (S63). 80 of the 411 templ projects on version 4 use a merger, 78 of them this one (S10).

**How good it is,** from [`data/merge-2026-12-24.md`](../data/merge-2026-12-24.md) (S92). 20,000 class lists, each made of two real class attributes of one project, as a component gets them. The project's own stylesheet says whether the page then looks as the last class for each property says:

| | Tailwind 4 | Tailwind 3 |
|---|---:|---:|
| No merger | 82.6% | 82.7% |
| npm's tailwind-merge | 96.8% | 96.6% |
| tailwind-merge-go | 96.8% | 96.5% |
| Our trial | 98.4% | 98.0% |

- tailwind-merge-go is a true copy of npm's merger for Tailwind 3. It crashes on `list-row`, `list-col-grow` and `list-col-wrap`, all from daisyUI 5, and returns the classes in another order after each start.
- `go-tailwind-merge` by tylantz has read the rules from the app's stylesheet since 2024 (S94). Two projects in the survey use it. In a stylesheet of version 4 it finds nothing.
- The trial, [`merge`](../merge), does the same for both versions: it notes which properties each class sets under which conditions, and drops a class when later ones set all of them. The first count took components of version 3 for utilities, and was corrected the same day.

## Reported

- The longest thread about Tailwind in templ is about this (S5): a component has classes, the page passes others, and they contradict each other. tailwind-merge-go was written because of it.
- tailwind-merge-go and Tailwind 4: "Not yet. I do plan on adding support but at the moment I am quite busy", wrote its author in April 2025 (S93). There was nothing since.
- templUI's successor, shadcn-templ, wraps tailwind-merge-go in 100 lines, because it doesn't know the syntax of version 4 and returns the classes in random order: "a merge that reorders turns the next merge over its own output into a silent loss" (S102).
- "TwMerge drops class names" (S64): it did what it should, and nobody could tell why.

**What was built from it:** `go4windmerge` gets 97.8% of the lists right with version 4 and 97.3% with version 3, npm's 96.7% and 96.0% of the same lists. The lists of the bench showed two mistakes in its first state, both fixed since.

## Opinion

- It is a feature that Go developers use already, and that is better in Go than in JavaScript: the server has the stylesheet, so a merger can see that `text-tiny` is a size and `text-brand` a colour. npm's needs a config for that.
- It belongs next to `go4windhttp`, which has the stylesheet in the program already.
- 7% of all templ projects with Tailwind use a merger today. That is not many, but more than for any other idea on the list about Go only.
