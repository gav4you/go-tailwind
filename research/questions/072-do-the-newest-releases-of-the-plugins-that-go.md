---
id: 72
question: Do the newest releases of the plugins that Go projects use give the same CSS with go4wind?
status: closed
reach: 4
impact: 3
effort: 2
from: Q4: the plugins in the tests have fixed versions
opened: 2026-12-24
distinct: Q46 is about older versions of daisyUI, this is about the newest of all plugins
closed: 2026-12-24
because: answered
decision: drop
outcome: Yes. 19 plugins in versions up to this month, Flowbite 5, Basecoat 1.5, daisyUI 5.8 and Nuxt UI 4 among them, give the same bytes as with Tailwind, with every class and variant that they add. go4wind alone builds 18 of them, and go4windjs all 19.
reopen: A plugin that three or more Go projects use gets a new major version.
---

## Measured

[data/plugins-2026-12-24.md](../data/plugins-2026-12-24.md) (S249):

- Every class and variant that a plugin adds was built with Tailwind 4.3.5, `go4wind` and `go4windjs`, as it is and minified. All 92 MB of CSS are the same.
- `go4wind` can't read `fumadocs-ui`, which is for documentation in React. It says so and names `go4windjs`.
- The plugins that are part of go4wind are the newest versions that there are.
- Go projects use few: daisyUI, typography and forms are in most of those that use any.

## Opinion

**Drop:** there is nothing to repair. The nightly build of the public projects would show a plugin that breaks, but it has fixed versions of them. That is right, because a build that changes by itself shows nothing.
