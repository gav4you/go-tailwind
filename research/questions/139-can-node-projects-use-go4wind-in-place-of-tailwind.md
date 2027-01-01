---
id: 139
question: Can projects that are built with Node use go4wind in place of Tailwind's packages, and what do they gain?
status: active
reach: 5
impact: 4
effort: 5
from: the owner, on 29 December 2026: Node programs would give the best measure of go4wind, with all the work staying in Go
opened: 2026-12-29
distinct: Q80 and Q85 are about the front ends of Go projects, where Go is there and a plugin in one file is enough. A Node project gets its tools from npm
---

## Measured

[data/real-node-projects-2026-12-30.md](../data/real-node-projects-2026-12-30.md) (S453):

- **Eight of eight real projects get the same CSS,** 18 apps and websites with 202 CSS files, 12.6 MB, in builds with Vite, Next.js, SvelteKit, React Router and TanStack Start: Open WebUI, Documenso, Immich, Dify, Medusa, shadcn/ui, Supabase and cal.com. Three of them have linters or formatters that ask Tailwind, and these say the same.
- **Their builds take about as long as before,** because Tailwind is a second or two of one or two minutes. Tailwind's part alone is as fast or faster in all 24 measurements, of 12 stylesheets: about half the time for a first build, and a fifth less after an edit.
- **Tailwind's own 207 test builds pass** with go4wind's packages.
- **They showed four things that the small apps had not,** such as npm, which keeps Tailwind where it is installed already. All four are corrected.

[data/node-projects-2026-12-30.md](../data/node-projects-2026-12-30.md) (S452):

- **22 of 22 small apps get the same CSS,** one for each common tool, with nothing changed but `package.json`. 21 build faster, from next to nothing in Next.js and Nuxt to ten times with the command of version 3.
- **11 of 12 programs next to Tailwind say the same,** among them its plugin for Prettier, linters, its extension for editors, React Email and NativeWind. `twin.macro` doesn't work.
- **895 of 908 packages on npm find all that they load of Tailwind.**
- **A project's own config and plugins run in its own Node** when Go can't read them, with the same CSS in 5,735 recorded builds. Those that change the theme while they run give other CSS, in 59 builds that were made up for that.
- **23 packages in place of 41** in a new Vite app. But most apps take a few MB more on the disk.

## Opinion

**Build:** it is built, on the branch `claude/go4wind-for-node`, for review. [NOTES.md](../../NOTES.md#packages-for-npm) says how, and [docs/node.md](../../docs/node.md) how to use it.

The reason to change is one tool for Go and for Node, fewer packages, and no script or native module at the install. Speed is one only where Tailwind is most of a build: with its command, and in small apps with Vite. In a large project it is a second of a minute, and some hundredths of a second after an edit.

## Open

- **Is it worth it to be on npm?** Each release needs 28 packages more, and somebody who watches them.
