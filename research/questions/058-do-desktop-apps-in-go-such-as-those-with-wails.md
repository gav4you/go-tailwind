---
id: 58
question: Do desktop apps in Go, such as those with Wails, use Tailwind, and can go4wind build for them?
status: closed
reach: 2
impact: 3
effort: 2
from: Q34: desktop apps with a web view were counted among those that need Node
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: drop
outcome: One in three desktop apps made with Wails uses Tailwind, but 86 of 88 have a front end in React, Vue or Svelte, which needs Node anyway. Tailwind's own plugin for Vite is the right thing there.
reopen: A Go toolkit for desktop apps with templ or html/template gets popular.
---

## Measured

[data/frameworks-2026-12-24.md](../data/frameworks-2026-12-24.md#desktop-apps-with-wails) (S137): 264 public apps made with Wails, taken at random. 88 use Tailwind. Only 2 of these have no JavaScript framework.

## Opinion

**Drop.** go4wind works in a Node build too, but these projects gain nothing from it.
