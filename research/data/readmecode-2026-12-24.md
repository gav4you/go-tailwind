# Every command and example in the README, run as written

Question: does somebody who copies from the README get what it says?

The README on main at `6f314f5` has 62 pieces of code: commands, Go and templ code, configs, a Dockerfile, a workflow, settings for editors, and messages that `go4wind` prints. Each was taken out of the file by a program, so nothing could be repaired on the way, and put into a new project. go4wind came from a folder that works like Go's module proxy, as version 1.1.0, because the module can't be fetched under its new name yet.

| What | Pieces | Result |
|---|---:|---|
| Installing, the command and its options | 16 | All work. The output that is shown is the same |
| Moving from Node: `go4wind init`, `go4windjs migrate`, the diffs, esbuild | 8 | All work. `migrate` writes the change that is shown |
| Messages of builds and of `go4wind check` | 8 | The same words. Only lines and columns depend on the file |
| Go code: building, watching, testing, serving | 13 | All compile and do what the text says |
| Merging classes, in Go, templ and html/template | 4 | `"bg-brand p-3"` each time |
| Dockerfile, workflow, downloading a program | 3 | The image and both actions exist, and the commands run. The archive has the name that the release workflow gives it, but there is no release yet |
| Hugo, Vite, PostCSS, a front end beside the app | 6 | All work, with Hugo 0.146 or later, Vite 8.4 and postcss-cli 12 |
| Visual Studio Code, Vim, the text for AI assistants | 4 | The settings are valid, Vim lists the problem at its place, and the commands run |

The table of routers was tried as well. Each line serves the stylesheet compressed, answers 304 the second time, and leaves the other files of the folder alone: with the standard library, chi 5, echo 4 and 5, fiber 2 and 3, gorilla/mux and gin.

All 245 links from one page of the documentation to another, or to a heading, lead somewhere. So do the links to 71 repositories on GitHub.

## What it leaves to guess

To leave the engine out of the program that is deployed, the README says to put the two calls into files with opposite build tags. Both files need a function that returns the same type, and the README doesn't name it. It is `*go4windhttp.Styles`, which the documentation of the package shows.

## Why it is right

`cmd/go4wind/readme_test.go` takes 12 of the 62 pieces out of the README and runs them with every change: the Go code for a web app, the Dockerfile, the workflow and the text for assistants. Hugo and Node builds have workflows of their own. The other pieces are only as right as on the day when somebody last tried them.

## One thing that `go4wind check` leaves out

The README's example of a class that is put together at run time names both colors, `"text-green-700" and "text-red-700"`. If the first color is where the variable is declared, and an `if` sets the other one later, only the later one is named:

```go
color := "red"
if ok {
	color = "green"
}
class := "text-" + color + "-700" // only text-green-700 is reported
```

This is on purpose, because the later one may replace the first one in each case. A build of `go4wind` without this rule was run on 937 stylesheets of public Go projects: two reports in one project get a better text, and there is no new one. So it can stay as it is.
