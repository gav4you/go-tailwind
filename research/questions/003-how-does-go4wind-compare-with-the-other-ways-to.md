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
outcome: go4wind is the most correct engine that isn't Tailwind's own, and the smallest step from npm. It is not the fastest, and for version 4 not the most complete, Rocketwind is both. Finish typography, forms, daisyUI and @config for version 4, and the speed fixes of Q5, before anything new.
reopen: A new version of Rocketwind or of another engine, or go4wind with those plugins on main.
---

## Measured

From [`data/engines-2026-12-24.md`](../data/engines-2026-12-24.md) (S59), on the stylesheets of all public Go projects that we know.

- **Correctness:** all 300 version 4 stylesheets that go4wind builds have the same bytes as npm's. Rocketwind is next with 320 of 330 the same after both were normalized. The other three get between 27% and 95% of the rules right on a typical stylesheet.
- **Breadth, version 4:** Rocketwind builds 330 of 420, go4wind 300. The difference is typography and forms. Tailwind's standalone program builds 416.
- **Breadth, version 3:** go4wind builds 547 of 550 with its add-on for JavaScript configs. Rocketwind takes a config only as JSON, which fits 351 of 558, and 77 of these come out differently.
- **Speed:** half of the version 4 builds take at most 27 ms, against 175 ms with npm, 125 with the standalone program and 18 with Rocketwind. On two projects with thousands of files go4wind is the slowest of them.
- **Size:** `go4wind` has 9.7 MB, like Rocketwind, the standalone programs 43 and 109 MB.
- **Bytes:** the standalone program differs from npm in 408 of 416 stylesheets, by the quotes in the base styles. go4wind writes what npm writes. Who moves from npm to go4wind sees no change in their repository; who moves to the standalone program does.
- **Users:** no public package of anybody else imports Rocketwind, alexisbcz/tailwind, Galewind or dhamidi/tailwind-go.

## Reported

- Go developers use the standalone program, or a wrapper that downloads it (S43, the most starred of the tools that are kept up to date), and what they report as trouble comes from it: other downloads for Alpine (S23), Bun starting in place of Tailwind (S20), missing rules under emulation (S21), 210 MB of memory for each watcher (S38).
- A Tailwind in Go has been asked for since 2020 (S15, S16), and what came of it then is no longer worked on (S44).

## Opinion

- **Rocketwind is the one to watch.** It came out in November 2026, has the same aim, is faster and has more around it: typography and forms for version 4, class sorting, source maps, functions for editors, building CSS while an app runs. If go4wind were only "Tailwind in Go", it would be second today.
- What go4wind has and Rocketwind hasn't: the same bytes, JavaScript configs and plugins, component libraries from the module cache, a front end next to the Go code, and `go4wind check`.
- "The same bytes as npm" is worth saying in public only next to what is missing. 71% of the real version 4 projects build today, and the others stop with an error, which is the right thing to do but still a no.
- The other real competitor is not an engine but Tailwind's own program. It works for nearly everybody, and the reasons to leave it are size, memory, odd platforms, and a program that runs JavaScript.
