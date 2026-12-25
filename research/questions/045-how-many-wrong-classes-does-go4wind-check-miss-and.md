---
id: 45
question: How many wrong classes does go4wind check miss, and why?
status: closed
reach: 4
impact: 3
effort: 2
from: Q32 and Q42: it is right in 216 of 217 cases, but nobody looked at what it doesn't see
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: 5 of 100. It finds 4,589 of 4,817 mistakes that were put into real projects. Two looser rules and one mended mistake bring that to 98%, and all 38 reports that they add in real projects are right. The mistake is in go4wind: a stylesheet that Tailwind built, lying in the project, can hide all wrong classes that start with text- or size-. Built in PR 109.
reopen: Somebody shows a wrong class that the check doesn't report, in a kind of place that isn't on the page of this answer.
---

## Measured

[data/misses-2026-12-24.md](../data/misses-2026-12-24.md) (S207): one class in up to eight files of 800 projects was made wrong, then `go4wind check` looked at them.

- **Found:** 94% with Tailwind 4 and 97% with Tailwind 3. Colors that the theme lacks 97%, missing letters 95%.
- **Missed:** 228. A looser rule finds 126 of them. Of the other 102 most can't be told from right classes, or aren't classes.
- **A mistake in go4wind:** `[class*='text-']` in the project's CSS makes each class with `text-` a known one. shadcn's components bring that into the stylesheet that Tailwind builds, so `go4wind check` finds `text-smm` before the first build and not after it.
- **In real projects** the three changes add 38 reports in 16 projects to those of 1,020 stylesheets. All 38 are right.

## Opinion

**Build** all three, in this order:

1. Don't take part of a name, as in `[class*='text-']`, from a stylesheet with Tailwind's header (`/*! tailwindcss v4…`).
2. Report a word with a dash that is one letter from a class of Tailwind, wherever classes stand: alone, or when it is a word itself, such as `font-old`.
3. Take a string for a list of classes when half its words exist and one of them is Tailwind's, not two. Judge only its words with a dash, and leave out strings with a comma, which are CSS transitions.

**Drop:** slips of the project's own classes, words without a dash, and single words in Go code. They were tried, and nearly all of their reports are wrong.
