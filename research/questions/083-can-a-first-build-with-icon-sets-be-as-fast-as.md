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
outcome: Not without a compiler for JavaScript. The plugin draws all icons of its sets, 16,550 in one project, in 0.24 ms each, and nothing in that stands out. What I tried saves a tenth. It is about 5 of 937 projects and only their first build. The same plugins can draw just the icons in use, and then go4wind takes 0.07 s where Tailwind takes 0.44 s. The page on plugins should say so.
reopen: An icon plugin becomes common in Go projects, or another plugin takes go4wind longer than Tailwind.
---

## Measured

[data/icons-2026-12-25.md](../data/icons-2026-12-25.md) (S287):

- **Where it happens.** 4 of 968 real stylesheets take `go4wind` longer than Tailwind, 2.0 to 5.6 s against about 1 s. All 4 have a plugin that draws whole icon sets.
- **Why.** The plugin does the same for each icon, 19 replacements in a text among it. `go4wind` reads its code step by step, and Node makes machine code of it.
- **What helps.** Faster searching in texts and fewer allocations save 0% to 14%. `go4windjs` with its JavaScript engine in Go needs 2.9 s where `go4wind` needs 3.2 s.
- **What avoids it.** With `dynamicIconsPlugin()` or `addDynamicIconSelectors()` a page takes 0.07 s, and Tailwind 0.44 s.

## Opinion

**Drop it.** The functions of `@iconify/utils` could be written in Go, but they would have to keep up with each version of the package, for one project in 200 and a few seconds at the start. A sentence in the documentation does more: who minds the wait can switch to the other function of the same plugin.
