---
id: 7
question: What is missing in editors for class names in templ and Go files?
status: closed
reach: 4
impact: 4
effort: 3
from: first list
opened: 2026-12-23
closed: 2026-12-24
because: answered
decision: build
outcome: A page in our README, for now. Tailwind's own language server works in templ and gomponents after one setting, also in a project without npm packages, and rustywind sorts nearly all lists there. Since 27 December 2026 go4wind is to have all that Tailwind has. So there is go4wind sort now, which also sorts class names in Go code and in expressions of templ, and go4wind lsp, a language server. It does more than what was there: class names in plain Go strings, names that don't exist, and plugins without npm.
reopen: Tailwind's language server stops working for templ or without npm packages, or people who use go4wind ask for sorting.
---

## Measured

[data/editors-2026-12-24.md](../data/editors-2026-12-24.md) (S100):

- With `"tailwindCSS.includeLanguages": {"templ": "html"}`, Tailwind's language server completes 19,274 names in templ files, shows their CSS and warns of two classes for one property. Without it nothing happens. For gomponents it also takes a pattern. It needs no Tailwind in the project.
- It never finds class names in plain Go strings, and it doesn't report names that don't exist. `go4wind check` does both.
- **A gap that go4wind makes itself:** a project without `node_modules` has no hints for daisyUI, and with version 3 it loses its own theme in the editor too, without a word. With `@plugin "./daisyui.mjs"`, the file that daisyUI publishes for people without Node, both the hints and `go4wind` work. The stylesheet has to leave the file out with `@source not`, which this answer first forgot to say (Q24).
- 35 of 950 projects share these settings, all with the line for templ.
- 25 of 590 projects (4%) have nine of ten class lists in the order of Tailwind's plugin for Prettier.
- rustywind sorts without Node and gives Tailwind's order in 97% of 20,000 lists. It finds plain `class="…"` in templ, and that is 89% of the lists there. go4wind's stylesheet gives the right order for all 20,000.

## Reported

- Two threads about hints that didn't work in templ (S6, S7), both solved with a setting, and one question in the tracker of IntelliSense (S49). templ's documentation has the setting (S99), Neovim has it built in (S98).
- Four threads ask for sorting in templ files or without JavaScript (S8, S17, S24, S25), the largest with 19 votes. In another one people name rustywind (S83).

## Opinion

- **No language server of our own.** Tailwind's does all that is asked for. Ours would save Node outside Visual Studio Code and some memory, and nobody we found asks for that.
- **No command that sorts, for now.** It would be right more often than rustywind and could read Go code. But hardly any project sorts, and those that want to can.
- **Later,** with the new goal: [`go4wind sort`](../../docs/sort.md). It has Tailwind's order for all of 38,000 random lists and finds the lists in Go code too. "Sorted class names" in [NOTES.md](../../NOTES.md#sorted-class-names) has what was measured.
- **And a language server,** [`go4wind lsp`](../../docs/editors.md). It answers what Tailwind's does, but for a list of differences that are there on purpose, and needs no settings for templ and Go. It takes an eighth of the memory. It can also tell the editor which lists are long enough to hide, and give the parts of a name colors of their own, which [people ask Tailwind for](../scorecard/gaps.md#editors-and-ai-assistants). "The language server" in [NOTES.md](../../NOTES.md#the-language-server) has what was measured.
- **Write the page**: the setting for templ, the pattern for gomponents, the `daisyui.mjs` file for version 4 and the line that keeps Tailwind from reading it for class names, and that a version 3 config with somebody else's plugin needs that one package installed for the editor.
