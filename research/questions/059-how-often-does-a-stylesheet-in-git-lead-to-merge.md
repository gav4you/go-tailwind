---
id: 59
question: How often does a stylesheet in git lead to merge conflicts, and what helps?
status: closed
reach: 3
impact: 2
effort: 2
from: Q26: 40 of 100 projects have the stylesheet in git
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: Always when it is minified. Otherwise git merges 97 of 100 by itself when two people add a class each, 74 with three classes each and 21 with ten, and what it merges is right to the byte. For the rest there is one simple answer that people write to each other in pull requests, and the README should have: don't merge the stylesheet by hand, build it again.
reopen: Somebody loses work in such a conflict.
---

## Measured

[data/published-2026-12-24.md](../data/published-2026-12-24.md#when-two-people-change-the-pages-at-the-same-time) (S150), with the class names of 150 public projects:

- Two people who add 1, 3 or 10 classes each: git merges the two stylesheets without a conflict in 146, 111 and 31 of 150 projects, and each time the result is what a new build writes. `-optimize` changes nothing about that.
- Minified: 0 of 150.
- `merge=union` in `.gitattributes` leaves broken rules behind, without a word.

## Reported

- A Go project with templ had it in six pull requests of one week. The maintainer: "regenerate output.css through the pinned Tailwind CLI rather than hand-merging" (S231).
- ruby-lang.org wants its built stylesheet out of git, first of all because "contributors working on different style changes will frequently encounter merge conflicts" (S232).
- UIx took its stylesheets out of git after one merge had brought ten open pull requests into conflict: "Each bundle is a single minified line, so two branches that both rebuilt it conflict whatever they changed" (S233).

## Opinion

**Build** one sentence in the README, under "Publish the stylesheet or not?", next to the one about `-optimize` (Q52): when git can't merge the stylesheet, merge the pages, run the command again and add the file.

**Drop** a merge driver that builds the stylesheet. Each person would have to set it up, GitHub wouldn't use it, and it would run before all pages are merged.
