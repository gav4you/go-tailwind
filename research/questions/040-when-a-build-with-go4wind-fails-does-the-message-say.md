---
id: 40
question: When a build with go4wind fails, does the message say what to do?
status: closed
reach: 5
impact: 3
effort: 2
from: Q31 and Q38: messages decide whether a newcomer goes on
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: Mostly, and more often than Tailwind's own. Of 40 typical mistakes go4wind explains the misspelled option, the config that nothing loads and the wrong version, where Tailwind is silent. But it repeats Tailwind's words when @apply names an unknown class, which people quote a lot, without saying that a color is missing or how to write a class of one's own. Built in PR 111.
reopen: People quote a message of go4wind and ask what it means.
---

## Measured

[data/messages-2026-12-24.md](../data/messages-2026-12-24.md) (S193), 40 small projects with one mistake each:

- go4wind says more than Tailwind about most of them, and Tailwind says more about one, the build without classes (Q39).
- Both only say that a class in `@apply` is unknown, that a plugin can't be resolved in version 4, and that the input isn't there.
- 564 issues and pull requests on GitHub quote `Cannot apply unknown utility class`, 12 of them in Go. In 273 the class can be read: 40% are Tailwind's own, 41% a color that the theme lacks, 17% a class of their own or a misspelled one, 4% daisyUI's.
- `go4wind check` says `0 problems` in three cases where no class works or the build stops.

## Reported

- "This never happened in v3", with 75 other comments (S194), and 192 votes for a complaint that `@apply` is broken in version 4 (S71).
- A class of one's own in `@apply` worked in version 3 and fails in version 4 (S195).
- `border-border` of shadcn/ui is the class that is quoted most (S196).

## Opinion

**Build,** in this order:

1. The warning from Q39, and in `go4wind check` no `0 problems` for a build that has no pages or stops.
2. A reason after the message about `@apply`, which `go4wind check` needs as well (Q32):
   - `bg-brand`: the theme has no color `brand`: add `--color-brand` to `@theme`
   - `btn`: it is a class in this stylesheet: write it as `@utility btn { … }`
   - `bg-blu-500`: did you mean `bg-blue-500`?
3. In version 4, the plugins that go4wind has when one isn't there, as in version 3.

**Drop:** a hint about another folder when the input isn't there. 92 reports on GitHub, none in Go, and `go4wind check` without options finds the stylesheet by itself.
