---
id: 83
question: Can a first build with icon sets be as fast as with Tailwind's own command?
status: closed
reach: 1
impact: 3
effort: 2
from: Q77: of 1,022 real stylesheets go4wind takes longer than Tailwind's command for 7, and 6 of these have icon sets
opened: 2026-12-24
closed: 2026-12-25
because: answered
decision: drop
outcome: Not without a compiler for JavaScript, but since 30 December go4wind needs half the time that it did. With all 14,001 Material Design Icons it takes 2.8 s where Tailwind takes 3.2 s if the page uses them all, and 1.8 s where Tailwind takes 1.0 s if it uses one. It is about 5 of 937 projects and only their first build. The same plugins can draw just the icons in use, and then go4wind takes 0.07 s where Tailwind takes 0.44 s. The page on plugins should say so.
reopen: An icon plugin becomes common in Go projects, or another plugin takes go4wind longer than Tailwind.
---

## Measured

[data/icons-2026-12-25.md](../data/icons-2026-12-25.md) (S287):

- **Where it happens.** 4 of 968 real stylesheets take `go4wind` longer than Tailwind, 2.0 to 5.6 s against about 1 s. All 4 have a plugin that draws whole icon sets.
- **Why.** The plugin does the same for each icon, 19 replacements in a text among it. `go4wind` reads its code step by step, and Node makes machine code of it.
- **What helps.** Faster searching in texts and fewer allocations save 0% to 14%. `go4windjs` with its JavaScript engine in Go needs 2.9 s where `go4wind` needs 3.2 s.
- **What avoids it.** With `dynamicIconsPlugin()` or `addDynamicIconSelectors()` a page takes 0.07 s, and Tailwind 0.44 s.

## Measured again

On 30 December 2026, after a shorter way for simple replacements, for texts that get longer and for copies of small objects. All of them in turns on the same computer, version 1.1 and now, and Tailwind 3.4.19 in Node 24:

| Build | Version 1.1 | Now | Tailwind |
| --- | ---: | ---: | ---: |
| All 14,001 Material Design Icons as classes, one in use | 3.64 s | 1.79 s | 0.96 s |
| The same, all in use | 5.67 s | 2.79 s | 3.21 s |
| All of them as selectors, `addIconSelectors()` | 2.29 s | 0.86 s | 1.12 s |
| A project with two sets | 4.13 s | 1.90 s | 1.44 s |
| A project with two larger sets | 6.59 s | 3.00 s | 1.44 s |

3 of 539 projects for Tailwind 3 still take longer than with Tailwind. What is left has no place that stands out, so more would need a compiler.

## Opinion

**Drop it.** The functions of `@iconify/utils` could be written in Go, but they would have to keep up with each version of the package, for one project in 200 and a few seconds at the start. A sentence in the documentation does more: who minds the wait can switch to the other function of the same plugin.
