---
id: 35
question: What do projects tell AI assistants about Tailwind, and would these build with go4wind?
status: closed
reach: 5
impact: 2
effort: 1
from: Q27: what places ask about AI, and Q24: daisyUI's text for AI assistants in projects
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: Half of the projects that are worked on today have a file with instructions for AI assistants, and a third name Tailwind in it. They give the command that builds the stylesheet, and rules about mistakes that go4wind check and go4wind -diff find. go4wind writes the same bytes in 75 of 81. The README should have a short text about go4wind to copy into such a file, because no assistant knows go4wind yet. Since 27 December 2026 go4wind is to have more than Tailwind, so there is also a server that an assistant can ask, go4wind mcp, a skill that assistants load by themselves, and go4wind docs prints the documentation in one text.
reopen: Users say that assistants still use another command, or a common place for such instructions of a Go module appears.
---

## Measured

[data/assistants-2026-12-24.md](../data/assistants-2026-12-24.md) (S192):

- 327 of 1,303 projects have a version since July 2026. 168 of these (51%) have a file such as `AGENTS.md` or `CLAUDE.md`, and 100 (31%) name Tailwind in it. In the first half of 2025 it was 1%.
- 142 projects name Tailwind. 81 give the command that builds the stylesheet, about 30 of them also how to get the program for it, and 27 say when to run it.
- In 75 of the 81, `go4wind` writes the same bytes as Tailwind for all stylesheets.
- The instructions are scanned for class names with Tailwind 4. That matters only when daisyUI's text for assistants is in the project, in 3 of 200 stylesheets. `go4wind check` finds that already.

## Reported

The rules in these files are what went wrong before: a stylesheet that nobody built again, class names that are put together from parts, conflicts in the stylesheet between two branches, and the right program for each system.

## Opinion

**Build, documentation only.** A section "For AI assistants" in the README, with the text at the end of the page: the command, `go4wind check`, `go4wind -diff`, and that class names have to be whole. It is eight lines, tried as they stand. This is also the cheapest way to make `go4wind check` known, because an assistant runs it each time, and people seldom do.

**Drop:** an `llms.txt` or a skill for assistants. 15 of the 1,303 projects have an `llms.txt`, and a third of these are component libraries, which have much more to explain. go4wind has one command with few options. (Changed on 30 December, see below.)

**Later,** with the new goal: [`go4wind mcp`](../../docs/assistants.md). An assistant asks it which classes the project has for some CSS, what a class does, and what is wrong in the files that it wrote. The rules above are what assistants did wrong before, and it finds most of that. "The server for AI assistants" in [NOTES.md](../../NOTES.md#the-server-for-ai-assistants) says how it works and what was measured.

**Also later,** in place of an `llms.txt`: [`go4wind docs`](../../docs/assistants.md#the-documentation-in-one-text) prints the pages of the documentation, or all in one text. There are eight commands now, no assistant has learned about them, and people ask Tailwind for the same ([discussion 14677](https://github.com/tailwindlabs/tailwindcss/discussions/14677), 121 votes). The program has the text in it, so it is that of the version in use, and the repository needs no second copy.

**And a skill,** with the same goal: [`go4wind docs skill`](../../docs/assistants.md#a-skill). People ask Tailwind for skills or rules for assistants (66 votes). Assistants load a skill only for work on styles, so it can say more than a text in `AGENTS.md`: what goes wrong most often, counted with `go4wind check` in 364 public projects, and what Tailwind 4 does in another way than 3. "The skill for AI assistants" in [NOTES.md](../../NOTES.md#the-skill-for-ai-assistants) has the numbers.

**Drop:** that `go4wind init` writes such a file. It is the project's own text, and most projects have one already.
