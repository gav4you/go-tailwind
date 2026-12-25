---
id: 25
question: What does a Go developer have to do and wait for until go4wind runs, and which way fits a project best?
status: closed
reach: 5
impact: 4
effort: 2
from: the survey: each project installs Tailwind in its own way
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: One line and six seconds, once. go get -tool fits a project best. It pins the version, adds nothing else to go.mod, works in containers and with a vendor folder, and go4wind then starts in 50 ms and ends when it should. Two small things are missing. An example for Dockerfiles, because 28% of them have Node in it, and in a vendor folder go4wind takes the class names of its own source code, which adds 64 KB of CSS.
reopen: The release is out and somebody has trouble with installing it.
---

## Measured

[data/install-2026-12-24.md](../data/install-2026-12-24.md) (S166), with a trial version in a folder that served as Go's module proxy:

- `go install` takes 6 seconds on 4 cores, and 11 to 17 where nothing was compiled before or with 2 cores. templ, which most of these people compile already, takes 5.
- After that `go4wind` builds a small page in 7 ms, and in 50 through `go tool`. Tailwind's npm package needs 153 and its own program 94.
- npm is ready sooner the first time, after 2.6 seconds on a fast network.
- `go get -tool` adds the tool and go4wind to `go.mod` and nothing else, because go4wind has no dependencies.
- Of 1,298 projects, 42% use `go install` for their tools, mostly without a version. 14% have `tool` lines, and 5% the older `tools.go`.
- 166 of 588 projects with a Dockerfile have Node in it, 52 download Tailwind's program.
- In a project that keeps a `vendor` folder in git, go4wind finds its own source code there, and a page with two classes gets 69 KB of CSS in place of 5. Tailwind's program does the same with these files. 32 of 1,303 projects may have such a folder.

## Reported

- The guide of the largest component library for templ has its tools in `go.mod`, and people download Tailwind's program by hand (S160, S161).
- `go tool` passes on the signals that stop it, `go run` doesn't (S167), and leaves a watcher behind.

## Opinion

1. **Build: leave go4wind's own folder in `vendor` out of the scan.** Nobody wants class names from there, and it is one rule.
2. **Build: a section in the README for Dockerfiles and workflows,** with `go tool go4wind` in the stage that compiles the app, and the program from a release for those who don't want to compile it. It is the place where most people would notice that Node is gone.
3. **Put `go get -tool` first in the README** for a project, and `go install` for a quick try. It is what component libraries already do for templ.
4. Not worth more: making it compile faster. No part of the code stands out.
