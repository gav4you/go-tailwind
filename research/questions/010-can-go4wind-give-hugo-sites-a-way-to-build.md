---
id: 10
question: Can go4wind give Hugo sites a way to build Tailwind without Node again?
status: closed
reach: 4
impact: 5
effort: 2
from: Q1: Hugo's release notes
opened: 2026-12-23
closed: 2026-12-24
because: answered
decision: build
outcome: Yes. go4wind beside Hugo builds such a site today without Node, and our engine inside a copy of Hugo wrote the same CSS in 43 ms in place of 192. Write a guide for Hugo sites now; typography for version 4 has to be on main first for half of the themes. Offering the engine to Hugo's maintainers is a choice of the project's owner.
reopen: An answer from Hugo's maintainers, or typography for version 4 on main. Then build the 24 themes that call css.TailwindCSS again.
---

## Measured

From [`data/hugo-2026-12-24.md`](../data/hugo-2026-12-24.md) (S58).

- **12% of Hugo's themes use Tailwind**, 82 of the 660 that could be read, and 16% of those changed in 2026. Half are on version 4, and of the active ones 71%.
- **82% of these need Node.** 24 themes call Hugo's own function `css.TailwindCSS`, 16 PostCSS, and 42 ship a built stylesheet so that the people who use the theme don't need Node.
- **Half of them need typography**, because a Hugo site is mostly text. That is far more than among Go projects (18%).
- **It works today without Node:** `go4wind` writes the stylesheet in 10 ms, and `hugo server` shows a change after 290 to 470 ms.
- **Inside Hugo it is nearly free:** 43 ms for the whole site with a stylesheet, 39 ms without one, and 192 ms with Node. Same bytes on the four sites that could be compared. The program grows by 1.6 MB of 84.
- **The trial needed no change to go4wind**, and the function in Hugo got shorter.

## Reported

- Hugo dropped the standalone program in v0.161.0 (April 2026): "As of v0.161.0, Hugo no longer supports the Tailwind CSS standalone binary" (S9, S11, S12). Tailwind now has to come from npm.
- The reason is safety. Hugo runs what a theme brings, so it runs Node with limits. Tailwind needs more rights than these limits give, and 2026 brought four advisories about holes in it (S51 to S54). The one from September says that "users who do not use TailwindCSS, or who only build trusted sites, are not affected".
- In August 2026 Hugo's author took Tailwind off the list of programs that a site may start (S50, S57). A new site with `css.TailwindCSS` stops with `access denied` until its owner allows it.
- It is fragile in other ways too: a Tailwind that was installed with pnpm isn't found (S55), nor one that is started with `npx` (S56).
- People did use Tailwind with Hugo to stay away from Node: "I am using tailwindcss CLI which keeps me away from Node.js/npm" (S13).

## Opinion

- Of all places we looked at, this is where go4wind solves a problem that nobody else can solve now. Hugo is a Go program, wants no foreign code to run, and lost its way to use Tailwind without Node. An engine that runs none of the site's code has nothing to break out of. Tailwind's own program can't offer that, because it can load JavaScript.
- That is also a duty: go4wind must never read files outside a project because a stylesheet asks for it, if it is to run inside Hugo.
- 82 themes are not many. The guide is worth its hour for them; the bigger prize is `css.TailwindCSS` without Node for every Hugo site, and that is up to Hugo's maintainers.
- The Hugo forum couldn't be read from here, so what its users say is only known from the issue tracker.
