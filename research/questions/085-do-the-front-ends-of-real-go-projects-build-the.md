---
id: 85
question: Do the front ends of real Go projects build the same with go4wind's plugin for Vite?
status: closed
reach: 4
impact: 3
effort: 4
from: Q80: four of five new Go projects with Tailwind have a front end in JavaScript, and most of these use Vite
opened: 2026-12-24
closed: 2026-12-25
because: answered
decision: build
outcome: Yes. 398 front ends of public Go projects were built with Tailwind's own plugin and with go4wind's. 321 build with both, and in 319 all CSS files are the same to the byte, in Vite, Next.js, SvelteKit, Astro, webpack and others. One of the other two showed a mistake, corrected in PR 167, and the other is different on purpose. 301 of 307 are also the same when they are changed in the way that go4wind init says. Whole builds take 4.6% less time.
reopen: A front end gets other CSS from go4wind's plugin than from Tailwind's own, or a new bundler comes into use.
---

## Measured

[data/front-ends-2026-12-25.md](../data/front-ends-2026-12-25.md) (S292):

- **The same CSS:** 1,181 files in 319 of 321 front ends. The two others are explained.
- **307 need only `go4wind`,** and 14 the add-on `go4windjs`.
- **`go4wind init` is right for 301 of 307 front ends** for which it names a plugin. Five of the others load Tailwind's package in a second place.
- **Time:** 4,014 s and not 4,206 s for all builds together. Tailwind is a small part of most of them.
- **77 build with neither,** mostly because files or packages are missing.

[data/front-ends-2026-12-26.md](../data/front-ends-2026-12-26.md) (S366), one day later:

- **In development too:** 261 of 277 have the same styles after each of eleven steps, such as a new class, a mistake in the stylesheet and a new start of the server. Two have better ones with `go4wind`, and none of the other 14 shows a fault in it.
- **Three more mistakes are corrected** (PRs 204, 208 and 211), and seven front ends less need `go4windjs`.
- **An edit of the stylesheet shows up in half the time,** 71 ms and not 152. A new class takes as long as with Tailwind's plugin.

[data/newfiles-2026-12-26.md](../data/newfiles-2026-12-26.md) (S404), on the same day:

- **A new file has its styles at once** in 126 of 137 front ends, and in one with Tailwind's own plugin for Vite, which waits for the next save of a file that it knows.
- **`vite build --watch`** brings each save in 41 of 50 front ends, a new file too. With Tailwind's own a new file arrives in four. The other nine have the same trouble with both.
- **39 apps with frameworks and tools that none of the front ends has** build the same CSS, and 25 other plugins for PostCSS next to `go4wind`'s change nothing.

## Opinion

**Build:** what these front ends showed is built already: the comment with the licence in PR 167, and what `go4wind init` says for `react-scripts` in PR 172.

Speed is no reason to change a front end that has Node anyway. The reason is one tool for the pages in Go and for the front end, with the same version of Tailwind and without its packages.
