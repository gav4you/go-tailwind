# Start here

For AI agents, and for everybody else who is new to this repository. It says what go4wind is for, how work is done and checked here, and where everything is. What another page says is not repeated.

**If you take over, read [STATUS.md](STATUS.md) next.** It says what is finished, which pull requests wait for what, what only the owner can do, and what comes next. What isn't in this repository, that page says too.

## What it is for

go4wind is Tailwind CSS 3 and 4 written in Go: no Node, no cgo, no dependencies. Projects with Node can use it too, through [thin packages for npm](NOTES.md#packages-for-npm). [The README](README.md) shows it to people who use it.

**The goal is everything that Tailwind has, and more.**

1. **Match Tailwind.** From the same input go4wind writes the same bytes as Tailwind's own command. What Tailwind corrects gets corrected here too, for both versions.
2. **Beat Tailwind.** What people miss in Tailwind, and what it does wrong, gets a solution here.
3. **Keep the two apart.** Each has its own scores in [the scorecard](research/scorecard/README.md).
4. **One area at a time.** Take one from the scorecard, and raise it as close to 100% as it goes before the next.
5. **Go does the work, everywhere.** In a Node project too, all of Tailwind is in Go, and what runs in Node only hands over: it starts the program, asks it, and gives back the answer. No part of Tailwind gets written in JavaScript. A project's own config and plugins are programs in JavaScript, so they may run in the project's Node, called from Go. The owner decided this on 29 December 2026: "so long as we stay full golang with adapters".
6. **Other CSS is something that people switch on.** Without the switch, the CSS stays Tailwind's to the byte. That is the one thing about go4wind that everybody can check, and all else rests on it.

## Where things are

| | |
|---|---|
| [STATUS.md](STATUS.md) | **Where things stand today:** open pull requests, what is in work, known mistakes, the next steps |
| [research/scorecard/](research/scorecard/README.md) | **What to do next:** the scores of each area, what is missing, how to pick, when a score may go up, and the decisions |
| [NOTES.md](NOTES.md) | How each part works, how it was checked, and what was tried. Long: search it for the part that you change |
| [research/](research/README.md) | 139 questions about real projects, with measurements and decisions. Look here before you find something out again |
| [docs/](docs) | For people who use go4wind. [Known limits](docs/limits.md#known-limits) says what is missing |
| [CHANGELOG.md](CHANGELOG.md) | What is new in each version |
| [RELEASING.md](RELEASING.md) | How a version comes out. A person does that |
| [.github/workflows/](.github/workflows/README.md) | What GitHub runs, and when |
| [research/tailwind-next.md](research/tailwind-next.md) | What to do on the day that Tailwind releases its next version |
| [CREDITS.md](CREDITS.md), [THIRD-PARTY.md](THIRD-PARTY.md) | What is ported from where, in which version, under which licence |
| [PM-DECISIONS.md](PM-DECISIONS.md) | Decisions of the first days, which the code names by number |

The code:

| | |
|---|---|
| `cmd/go4wind`, `internal/cli` | The command |
| `go4wind` | The package behind it: builds, watching, `check`, `init`, `-diff` and the plugins for Node builds |
| `tailwind`, `tailwind4`, `tailwind4/scanner` | The engines for version 3 and version 4, and what finds class names |
| `internal/lightningcss` | The minifier |
| `internal/jsread`, `internal/jsmodule`, `internal/jslink` | Read configs and plugins in JavaScript, without running them |
| `internal/classcheck`, `internal/templpages` | What `go4wind check` knows, and templ components put together to pages |
| `npm`, `tools/npm` | The packages for npm, and the program that puts them together. [How they work](NOTES.md#packages-for-npm) |
| `internal/nodejs`, `internal/jscompile` | The link to a config that runs in Node, and what makes its TypeScript and ES modules readable for every Node |
| `reference/npm` | Compares these packages with Tailwind's: apps, programs, answers, types |
| `go4windhttp`, `go4windmerge`, `go4windcolor` | Serving a stylesheet, merging classes, and shades of a color while an app runs |
| `go4windjs` | The add-on with an engine for JavaScript. A module of its own, because it has dependencies and the rest has none |
| `testdata` | What the real tools wrote. Recorded by the scripts in `reference/`, never edited by hand |
| `tools` | Small programs for releases, speed and licences |

## How work is done

- **Tailwind is right.** Before you write code for something that Tailwind has, run Tailwind's own on the same input and record what it writes. Where go4wind differs on purpose, `NOTES.md` says so with the reason.
- **Measure, don't guess.** A claim in the documentation has a number behind it, and a new feature starts with the question who needs it.
- **Port, then say so.** Code that is ported names its origin, and `CREDITS.md` and `NOTICE` get the project and its licence.
- **No new dependencies** in the root module, no cgo, and nothing in a project that is built is ever run. [Why](docs/limits.md#projects-you-dont-trust). The one exception is the package for npm: it sets the variable `GO4WIND_NODE`, and only then a config that can't be read runs in Node.
- **What version 1 promises stays.** [tools/api/v1.txt](tools/api/v1.txt) has every name and option, and a test keeps it.
- **Leave it so that somebody else can go on.** What was decided and why, what was tried, and what is left goes into the repository with the change, not into a chat or a comment.
- **The owner merges, releases and changes settings,** nobody else. [STATUS.md](STATUS.md#what-only-the-owner-can-do) has what waits for that.
- **Say it simply.** The documentation is in short, plain sentences, and so are comments and messages. Something that the last version doesn't have is marked, as in "From version 1.2 on".

## Before a pull request

    go vet ./... && go test ./...
    (cd go4windjs && go vet ./... && go test ./...)   # needs Go 1.26, and downloads the seven modules in its go.mod
    (cd research && go vet ./... && go test ./...)    # needs Go 1.26 too, if you changed something there

- The change has a test that fails without it.
- A test in the package `go4wind` that takes more than half a second has `t.Parallel()`. [Why, and what to look out for](NOTES.md#how-long-the-tests-take).
- `docs/`, `CHANGELOG.md` and `NOTES.md` say what is new, for whom, and how it was checked.
- The [scorecard](research/scorecard/README.md#how-to-go-on) and [STATUS.md](STATUS.md) are up to date.
- One thing in each pull request, with a title that says what it does in plain words.

None of these tests needs Node. Some run more if there is one, and [NOTES.md](NOTES.md#packages-for-npm) has the scripts to run after a change to the packages for npm. The scripts in `reference/`, which record what the real tools write, need Node 24 and `npm ci` in `reference/` and `reference/tailwind4/`. Older versions of Node calculate some numbers in another way.

What takes long runs on GitHub: 896 public projects and random input each night, other systems each week, and the newest Tailwind every day.
