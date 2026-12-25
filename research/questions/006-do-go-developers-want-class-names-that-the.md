---
id: 6
question: Do Go developers want class names that the compiler checks?
status: closed
reach: 3
impact: 3
effort: 3
from: first list
opened: 2026-12-23
closed: 2026-12-24
because: answered
decision: drop
outcome: No sign of it. Three Go packages offer it, and no public package of anybody else uses them. What people miss is a warning about a wrong class, and go4wind check gives that without another way to write classes.
reopen: Someone who isn't its author builds on a typed class package in Go, or people ask for one here.
---

## Measured

Who imports the packages that offer class names as Go code, from pkg.go.dev on 2026-12-24:

| Package | Public packages that import it | … of other people |
|---|---:|---:|
| septagon-oss/tw, 4,397 lines (S61) | 3 | 0 |
| ahmed-com/typesafe-css (S67) | 0 | 0 |
| conneroisu/twerge, makes code from classes (S62) | 2 | 0 |
| For comparison: Oudwins/tailwind-merge-go, merges plain class names (S63) | 117 | 101 repositories |

pkg.go.dev knows only public code.

## Reported

- In the longest thread about Tailwind in templ (S5, 52 comments), people miss merging of classes that contradict each other. Nobody asks for typed ones.
- In TypeScript the idea is older and better known. Typewind has 2,300 stars, but its newest version is from June 2025 and its page doesn't mention Tailwind 4 (S68). typed.tw is archived (S69).

## Opinion

- Typed class names fix misspelling at a high price: other code than every example, component library and AI assistant writes, and editor hints for Tailwind stop working. `go4wind check` finds the same mistakes in the classes that people have.
- Stars show that the idea is liked, importers show that it isn't used.
