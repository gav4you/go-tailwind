---
id: 2
question: How are Go projects with Tailwind set up today: which version, installed how, with which plugins?
status: closed
reach: 5
impact: 5
effort: 3
from: first list
opened: 2026-12-23
closed: 2026-12-24
because: answered
decision: build
outcome: Projects have moved to version 4, and one in three has Node only for Tailwind. Version 4 has to work in the go4wind command with typography, forms and daisyUI and without Node; other plugins matter to 1 in 20.
reopen: A new survey half a year from now that shows another picture, or numbers for private code.
---

## Measured

Everything here is from the survey of public modules (S10), its tables are in [`data/setup-2026-12-24.md`](../data/setup-2026-12-24.md).

- **Tailwind is normal where Go writes the pages.** Of 2,551 modules with templ, 1,258 (49%) use it. In a random sample of Echo, Fiber and chi modules it is 103 of 1,324 (8%), because 71% of those have no page at all. Of the ones with pages, 27% use it.
- **Version 4 has won.** Of the templ projects changed in 2026, 72% are on version 4 and 26% on version 3. Those last changed before 2025 are nearly all on 3, as version 4 came out in January 2025.
- **Node is there for Tailwind alone in a third of them.** 52% get Tailwind through npm, npx, Vite or PostCSS, and more than half of these (30% of all) need Node for nothing else. In 2026 it is 20% of all. 20% use a program without Node, in 2026 27%.
- **One in five has no build at all** and loads Tailwind in the browser, which Tailwind says is "not intended for production" (S22). In 2026 it is 14%.
- **Plugins are few and always the same.** 70% use none, 18% one of Tailwind's own (typography, then forms), 15% daisyUI. Any other package: 5%, and 4% in 2026.
- **24% start two or more watchers** next to each other in development: templ, Tailwind and one that restarts the Go program.
- **45% commit the built stylesheet**, so that others can build the Go program without Tailwind.
- **Left-over settings are common.** Of 411 projects on version 4, 64 (16%) have a `tailwind.config` file that no stylesheet loads with `@config`. Version 4 ignores such a file without a word.
- **With a web framework it is another world.** Half of the 103 have a JavaScript front end next to the Go code, so Node stays there whatever go4wind does.

## Opinion

- The people that go4wind helps most are those with templ or Go templates: about half of them use Tailwind, and a third of these could delete `package.json`.
- What counts for them is version 4, typography, forms and daisyUI. Running any plugin at all is a feature for 1 in 20, so it should not hold up anything else.
- Who has a JavaScript front end won't switch to be rid of Node. go4wind can only win them with speed or with one stylesheet for both halves, and that is a smaller promise.
- A warning for a config file that version 4 ignores is cheap and would reach one in six projects on version 4.
