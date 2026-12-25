---
id: 34
question: What else keeps Node in Go projects once go4wind builds the CSS?
status: closed
reach: 4
impact: 3
effort: 2
from: Q2: one in three has Node only for Tailwind
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: Nothing at all in 273 of 717 projects with a package.json. With the page's scripts as files and esbuild as a Go tool, two thirds could do without Node. The rest have a front-end framework, or checks and tests that run in Node. Everything needed is there, so only the README should say it.
reopen: Many ask for a package from npm that go4wind lacks.
---

## Measured

[data/node-2026-12-24.md](../data/node-2026-12-24.md) (S186), 717 projects with a `package.json`:

- 285 have nothing in it but packages for the CSS, and 273 of these need nothing that `go4wind` lacks. 210 of their stylesheets were built without any `node_modules`: all work, 206 have the same bytes, 4 have more classes on purpose.
- 213 of the projects without a framework have scripts for the page from npm, such as htmx. Most Go developers have these as a file in the project or from a CDN.
- 160 have a bundler. esbuild (S187) is written in Go and runs with `go tool esbuild`, without Node.
- 122 have a front-end framework, and 116 have only checks or tests left that need Node.

## Opinion

1. **Build: a short part of the README** under "Moving a project from Node", "What else Node did":

   | Node did | In Go |
   |---|---|
   | The stylesheet | `go4wind` |
   | Scripts for the page, such as htmx and Alpine | Download the file once into the folder that the app serves |
   | Bundling your own scripts or TypeScript | `go get -tool github.com/evanw/esbuild/cmd/esbuild`, then `go tool esbuild js/app.ts --bundle --minify --outfile=static/app.js` |
   | Running and reloading | `go4wind -watch` with `templ generate --watch` or air |

   Then `package.json`, the lock file and `node_modules` can go, and the Node stage in the Dockerfile (Q25). And one sentence for who hesitates: in a survey of 717 Go projects with a `package.json`, 273 had it for nothing else.
2. **Drop: the Catppuccin plugin,** the only one that more than two of these projects miss. 6 of 717 have it, and `go4windjs` runs it.
3. **Drop: a bundler of our own,** or a wrapper around esbuild. It is one line already.
