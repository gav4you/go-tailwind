---
id: 31
question: Do the steps in the README work as they are written, for somebody who starts from nothing?
status: closed
reach: 5
impact: 4
effort: 2
from: the owner wants Go developers to use it, and nobody has tried the README from nothing
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: Nearly all do, from the first install to templ's proxy and a Node build. Six don't, in version 1.0.0 and on main. The worst is that both examples for Go code stop with Tailwind 4, the version that go4wind init sets up. They are easy to correct, and before the first release, because the package comments stay with each version.
reopen: The README gets a new way to start, or somebody new reports where they got stuck.
---

## Measured

[data/readme-2026-12-24.md](../data/readme-2026-12-24.md) (S178), each section done in new folders, for version 1.0.0 and for main:

- **They work:** installing, `go4wind init`, the way from the browser script, all plugins and options, component libraries, `go4wind check`, watch mode, the packages, the three examples, a build with Vite 8, and templ's own proxy.
- **They don't:** the examples with `go4wind.Next` stop with Tailwind 4, `go run …/cmd/go4wind` stops with a `vendor` folder, `go mod tidy` takes the add-on out of `go.mod` again, `migrate` needs it there first, the first block of 1.0.0 doesn't say what `input.css` holds, and `go4winddev` adds 10.6 MB to a program and not 5.

A landing page that was built with go4wind on the same day (S179) needed nothing changed in the repository, looked the same as before, and stumbled over the install commands, which fail until the repository is renamed.

## Opinion

1. **Build before 1.0.0:** correct the six places, in the README and in the package comments. All six have been tried in the form that works.
2. **Build:** write examples for Tailwind 4 first. Most new projects use it, and what works there with `-minify` works for Tailwind 3 as well.
3. **Build:** `go get -tool` and `go tool` in place of `go run` in all examples. It is the only form that works with a `vendor` folder and stays in `go.mod`.
4. **Drop:** styles inside the page, which the landing page's preview needed. The app has the stylesheet in a variable, and for emails the answer was already that hardly anybody asks (question 22).
