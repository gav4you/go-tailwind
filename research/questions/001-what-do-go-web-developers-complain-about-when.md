---
id: 1
question: What do Go web developers complain about when they use Tailwind?
status: closed
reach: 5
impact: 5
effort: 3
from: first list
opened: 2026-12-23
closed: 2026-12-24
because: answered
decision: build
outcome: Node only for Tailwind, watchers that miss changes or get in each other's way, a standalone program that behaves differently on each platform, and classes that are missing without a word. go4wind solves the first three by what it is. The fourth needs a way to ask why a class is there or not, which is the next question.
reopen: A thread with more than 20 votes or comments by Go developers about something that isn't in this list. Reddit, Hacker News and the forums could not be read from here, so one from there counts double.
---

## Measured

From the survey (S10):

- 30% of the templ projects with Tailwind need Node for nothing else.
- 24% start two or more watchers next to each other in development.
- 20% have no build at all and load Tailwind in the browser, which Tailwind advises against (S22).

Tried with `go4wind` for this answer: it keeps watching when its input is closed. It also looks at the files itself in place of waiting for the system to report a change. That is what Tailwind's `--poll` does, the known way out for folders that are shared with a container (S73).

## Reported

The complaints, most often heard first, and what go4wind has for each today:

| Complaint | Where | go4wind |
|---|---|---|
| Node or npm only for Tailwind | S1, S2, S15, S16, S31, S77 | nothing but Go is needed |
| Several watchers, reloads that come too early or not at all | S4, S26, S32, S33, S66 | `go4winddev` builds and reloads inside the Go app |
| Watch mode stops with its input, hangs, or misses changes in containers | S19, S73, S74, S84 | does none of these |
| The standalone program: another file for each platform, CSS missing in emulated containers, a wrong program on Alpine | S20, S21, S23, S81 | one Go program |
| Moving from version 3 to 4: `@apply`, configs, plugins | S14, S18, S71, S80 | builds both versions, but doesn't move a project |
| A class isn't in the stylesheet, because a pattern is wrong, git ignores the file or it is in a Go module | S37, S72, S79, S82 | finds component libraries by itself; for the rest, nothing says so |
| Classes that contradict each other in components | S5, S64 | nothing, there is a package that people use |
| Hints and sorting in templ files | S6, S7, S8, S24, S25, S83 | nothing yet |
| daisyUI without npm | S78, S85 | not yet, it is being built |
| Memory: 210 MB for each watcher, up to 15 GB for a build in 2026 | S38, S76 | 15 MB for half of 80 projects, 44 MB at most |
| A new stylesheet that visitors' browsers don't fetch | S70 | `go4windhttp` puts a hash in its name |
| The theme's values can't be read by a program | S75 | nothing yet |

## Opinion

- The first four are the reason for go4wind to exist, and it answers them by being a Go program. Its README should say so in the words that people use.
- The sixth is the one where a small feature would help most: Tailwind can't say why a class is missing, and beginners lose hours to it.
- The votes for a problem on GitHub are mostly from people who don't use Go. Where only Go developers speak, it is about Node and watchers.
- The last sources added nothing new, so more reading on GitHub isn't worth it.
