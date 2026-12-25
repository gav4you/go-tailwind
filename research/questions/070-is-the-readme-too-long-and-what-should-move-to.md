---
id: 70
question: Is the README too long, and what should move to pages of its own?
status: closed
reach: 5
impact: 3
effort: 2
from: Q66: the README has 1,080 lines and 12,000 words
opened: 2026-12-24
distinct: Q27 is about places where people find the project, this is about the page that they land on
closed: 2026-12-24
because: answered
decision: build
outcome: Yes. It has 11,362 words, and half of the 200 most popular Go projects have fewer than 784. Only five have more. The first 66 lines are what a visitor needs, and the rest is a manual, which can move to seven pages in a folder docs as it is.
reopen: People say that they can't find something in the documentation.
---

## Measured

[data/readme-2026-12-24.md](../data/readme-2026-12-24.md#how-long-it-is) (S178):

- go4wind's README has 11,362 words without code. Nine of ten popular Go projects have fewer than 3,345, and even those without a website have a median of 1,354.
- What it is, how to install it and how to start a project take 757 words of it. Everything after line 66 is reference.
- 98 of 199 popular projects link from the README to more pages in the repository.

## Reported

GitHub says that a README should only have what is needed to get started, and that longer documentation belongs elsewhere (S247).

## Opinion

**Build,** as one change that only moves text. Seven pages, each about one job:

| Page | From the README |
|---|---|
| `docs/config.md` | Tailwind 3 or 4, configs, configs that run code, plugins, your own CSS, component libraries |
| `docs/from-node.md` | Moving a project from Node, in place of Tailwind's command, in place of the browser script |
| `docs/command.md` | The options, when no classes are found, watching, older browsers |
| `docs/go.md` | The Go package, serving, publishing, Docker and GitHub, building inside the app, merging classes |
| `docs/front-ends.md` | Hugo, a front end with Node, Node builds |
| `docs/check.md` | Checking class names, editors, AI assistants |
| `docs/limits.md` | Projects you don't trust, known limits |

The README keeps its first 66 lines, a short list of what else there is with a link for each, and versions and licence. That is about 1,300 words.

- **The heading "In a Node build" stays in the README,** with a link. `go4wind` writes that address into other people's projects.
- **The tests come along:** `cmd/go4wind/readme_test.go` takes its code from the README, and the changelog links to 27 headings.
- **When:** at a moment when no other change of the README is open, and best before 1.1.0. After that, people link to headings.
