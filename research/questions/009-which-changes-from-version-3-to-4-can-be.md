---
id: 9
question: Which changes from version 3 to 4 can be automated safely without Node?
status: closed
reach: 3
impact: 4
effort: 4
from: first list
opened: 2026-12-23
closed: 2026-12-24
because: answered
decision: build
outcome: Nearly all of it, and better than Tailwind's own tool does it, which fails for 3 in 10 Go projects. Few projects need it, because go4wind builds version 3 without Node, so nobody has to move. Since 27 December 2026 go4wind is to have all that Tailwind has, so `go4wind upgrade` is there now.
reopen: It turns out that a change is not safe for real projects, or that the tool can not name the classes that look different afterwards.
---

## Measured

From [`data/upgrade-2026-12-24.md`](../data/upgrade-2026-12-24.md) (S90), Tailwind's own upgrade tool on copies of 551 stylesheets of public Go projects:

- **It goes through for 69%.** Most of the others have daisyUI 4 in their config, which it can't load.
- **84% of the configs** that it could read moved into the stylesheet completely.
- **Seven renames are needed** for a page to look the same, first `outline-none` and `shadow-sm`. Three quarters of its 9,628 changes in templates are only another spelling.
- **It misses one.** `bg-opacity-50` and its relatives have no rules in version 4. 15% of the projects use them, and they are still there after the upgrade, without a word.

From [`data/upgrade-looks-2026-12-29.md`](../data/upgrade-looks-2026-12-29.md) (S452), after `go4wind upgrade` was there: 522 of 539 projects go through, 380 with Tailwind's own tool. Where both do, 295 of 330 look as before by their stylesheets, and 24 after Tailwind's. In a browser it is 172 of 334, and 3 after Tailwind's.

From the survey (S10), templ projects by the year of their last change:

| | Version 3 with a build | Version 3 in the browser | Version 4 |
|---|---:|---:|---:|
| 2025 | 103 | 37 | 98 |
| 2026 | 63 | 50 | 311 |
| … October to December | 32 | 13 | 176 |

## Reported

- The tool is only on npm. The advice to people who use the standalone program is to install npm, upgrade and delete npm again (S18).
- Rails projects use the standalone program as many Go projects do. Their thread about the upgrade has 107 comments and replies: a temporary `package.json` with version 3 and all plugins, and classes that were not renamed (S87).
- The loudest complaint about version 4 is about `@apply` in components of Vue, Svelte and Angular (S71). It doesn't touch Go templates.

## Opinion

- There is a real gap, and go4wind could fill it as nobody else can, because it has both versions: it could build a page's classes with each and show what looks different. That is worth more than renaming classes.
- It is a tool that each project needs once, and there are fewer such projects every month. What go4wind lacks for version 4 today concerns five times as many.
- `go4wind check` for version 4 will find `bg-opacity-50` anyway, as a class that doesn't exist.
