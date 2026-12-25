---
id: 68
question: Which mistakes with daisyUI does daisyui-lint find in real projects that go4wind check doesn't?
status: closed
reach: 3
impact: 3
effort: 2
from: Q63: daisyui-lint, a Go program from October, checks daisyUI classes in templ files
opened: 2026-12-24
distinct: Q32 and Q45 are about misspelled classes. This is about classes that exist, in a place where daisyUI doesn't want them
closed: 2026-12-24
because: answered
decision: build
outcome: Names of daisyUI 4 in a project with daisyUI 5. 39 of 72 projects have them, in 1,729 places, and go4wind check says nothing. The rest of what daisyui-lint reports is mostly wrong or a matter of taste. On the way: go4wind check -strict doubts names that daisyUI 5 does have.
reopen: daisyui-lint, or another program for Go, finds a kind of mistake that isn't in the list.
---

## Measured

[data/daisyui-2026-12-24.md](../data/daisyui-2026-12-24.md#names-of-version-4-in-projects-with-version-5) (S203):

- 39 of 72 projects with daisyUI 5 have names that it dropped, such as `form-control` and `input-bordered`. In 29 of them the loss shows.
- `go4wind check` doesn't report any of the 1,729 places. With `-strict` it does, without saying why.
- `-strict` also calls names unknown that daisyUI 5 has, such as `dropdown-content`: 653 of 15,413 reports in all projects with version 4. They only stand in the rule of another class.
- daisyui-lint finds the old names too (S241). Of its other reports a third or more are wrong.

## Reported

- daisyUI's guide lists the dropped names with what to write instead (S240).

## Opinion

**Build** both:

1. When a stylesheet loads daisyUI 5, `go4wind check` should report the names that it dropped and say what to write, as it does for Tailwind's own old names: `"form-control" is not in daisyUI 5, which has "fieldset"`. `online`, `offline` and `placeholder` only beside `avatar`, because they are ordinary words. This is the most common mistake of its kind in all projects so far.
2. With `-strict`, a class that stands in a selector of the stylesheet is known.

A check of parts and elements isn't worth it: components in templ are spread over files.
