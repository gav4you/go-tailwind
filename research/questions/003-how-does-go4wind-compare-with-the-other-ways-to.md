---
id: 3
question: How does go4wind compare with the other ways to build Tailwind, on correctness, speed and size?
status: closed
reach: 5
impact: 4
effort: 3
from: first list
opened: 2026-12-23
closed: 2026-12-24
because: answered
decision: build
outcome: go4wind is the most correct engine that isn't Tailwind's own, and since typography, forms, daisyUI, @config and the speed fixes are on main also the most complete and, for version 4, the fastest. Rocketwind, the next one, is faster for version 3 because it adds no prefixes. What go4wind lacks next to it is a function that builds from a text, and a release.
reopen: A new version of Rocketwind or of another engine, or a new engine.
---

## Measured

From [`data/engines-2026-12-24.md`](../data/engines-2026-12-24.md) (S59), on the stylesheets of all public Go projects that we know.

- **Correctness:** `go4windjs` has the same bytes as npm's Tailwind for all 420 stylesheets of version 4, `go4wind` for 415. Rocketwind is next with 320 of 330 the same after both were normalized. The other three get between 27% and 95% of the rules right on a typical stylesheet.
- **Breadth, version 4:** `go4windjs` builds 420 of 420, `go4wind` 419, Tailwind's standalone program 416, Rocketwind 330. What Rocketwind lacks is daisyUI, `@config` and other plugins.
- **Breadth, version 3:** `go4windjs` builds 550 of 550, `go4wind` 539. Rocketwind takes a config only as JSON, which fits 356 of 558, and 77 of these come out differently.
- **Speed:** half of the version 4 builds take at most 13 ms, against 173 ms with npm, 119 with the standalone program and 17 with Rocketwind. On two projects with thousands of files `go4wind` needs 242 and 109 ms, Rocketwind 345 and 141, the standalone program 510 and 287. For version 3 it is 23 ms, and 12 with Rocketwind, which adds no prefixes.
- **Size:** `go4wind` has 12.3 MB, Rocketwind 9.7, the standalone programs 43 and 109 MB.
- **Bytes:** the standalone program differs from npm in 408 of 416 stylesheets, by the quotes in the base styles. go4wind writes what npm writes. Who moves from npm to go4wind sees no change in their repository; who moves to the standalone program does.
- **Users:** no public package of anybody else imports Rocketwind, alexisbcz/tailwind, Galewind or dhamidi/tailwind-go.

## Reported

- Go developers use the standalone program, or a wrapper that downloads it (S43, the most starred of the tools that are kept up to date), and what they report as trouble comes from it: other downloads for Alpine (S23), Bun starting in place of Tailwind (S20), missing rules under emulation (S21), 210 MB of memory for each watcher (S38).
- A Tailwind in Go has been asked for since 2020 (S15, S16), and what came of it then is no longer worked on (S44).

## Opinion

- **Rocketwind is the one to watch.** It came out in November 2026 and has the same aim. When this question was first answered it was faster and more complete for version 4, and go4wind would have been second. Since then go4wind got the plugins, source maps, a minifier and the use of all cores, and is ahead. What Rocketwind still has and go4wind hasn't: a version that others can use, a stylesheet from a text inside an app (Q14), sorting of classes and functions for editors (Q7: not needed).
- What go4wind has and Rocketwind hasn't: the same bytes, JavaScript configs and plugins, daisyUI, component libraries from the module cache, a front end next to the Go code, `go4wind check`, and a class merger.
- "The same bytes as npm" can be said in public now, with the number of projects next to it.
- The other real competitor is not an engine but Tailwind's own program. It works for nearly everybody, and the reasons to leave it are size, memory, odd platforms, and a program that runs JavaScript.
