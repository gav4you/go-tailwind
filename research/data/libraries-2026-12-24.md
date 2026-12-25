# Component libraries and gomponents

Do the libraries that Go projects take their components from work with `go4wind`, and what happens when a library comes as a Go module? Measured with main at 53daa82.

## The same stylesheet, library by library

The projects of [the survey](setup-2026-12-24.md) for which npm's Tailwind builds a stylesheet: 908 projects with 970 stylesheets. A project counts for a library when the library's name is in its pages, stylesheets, configs or `go.mod`. "The same" means the same bytes as npm's Tailwind.

| Library | Projects | Stylesheets | `go4wind`: the same | `go4windjs`: the same |
|---|---:|---:|---:|---:|
| daisyUI | 190 | 200 | 190 | 200 |
| templUI, copied or imported | 62 | 63 | 60 | 63 |
| tw-animate-css or tailwindcss-animate | 36 | 47 | 47 | 47 |
| Flowbite | 28 | 28 | 26 | 28 |
| gomponents | 24 | 26 | 25 | 26 |
| shadcn-templ, the successor of templUI | 19 | 27 | 27 | 27 |
| Preline | 10 | 11 | 11 | 11 |
| Basecoat | 9 | 10 | 10 | 10 |
| Franken UI | 5 | 5 | 2 | 5 |
| Penguin UI | 4 | 6 | 6 | 6 |
| templ-components | 4 | 4 | 4 | 4 |
| Pines | 3 | 3 | 3 | 3 |

## When the library is a Go module

Most projects copy the components of templUI into their own folders. Others import them, and then the files are in Go's module cache, where Tailwind doesn't look. templUI's guide has a step for this in the Taskfile: ask Go for the module's folder, write a stylesheet that names it, and start Tailwind. The same page with one button of templUI 1.13.4, built each way:

| | Size | The button has its styles |
|---|---:|---|
| Tailwind, with the guide's step | 77.1 KB | yes |
| `go4wind`, with the guide's step | 77.4 KB | yes |
| Tailwind, without the step | 7.4 KB | **no**, and nothing says so |
| `go4wind`, without the step | 17.5 KB | yes |

The guide's step brings the classes of all 43 components, `go4wind` only those of the ones that are imported. shadcn-templ 2.0.3 can be imported in the same way. There `go4wind` writes the same as Tailwind too (415 KB), and 318 KB without the lines that name the components. The guide also imports three stylesheets from the module, and for these the step stays.

**How projects deal with it:** of 1,303 projects for version 3 or 4, 11 ask Go for a module's folder in a Makefile, a Taskfile or a script, the longest of 101 lines. Five have the folder of one person's computer in their stylesheet, such as `@source "C:\Users\…\go/pkg/mod/…"`, which finds nothing anywhere else. GitHub's search shows 19 public repositories with such a line.

**What `go4wind` does with them:** of 26 projects that import such a library, 13 get its classes from `go4wind` without any step. In five nothing is missing, because they only take scripts from the module and have their own copies of the components. Three stop, because the stylesheet that their script writes isn't there, and two name no files to scan until their script has run. For the last three it can't be said, because something else is missing.

## gomponents

[gomponents](https://github.com/maragudk/gomponents) writes HTML in Go code. 230 public repositories import it, against 2,882 for templ. 212 of them could be read, and 35 use Tailwind. All 32 with version 3 or 4 get the same bytes from `go4wind` or `go4windjs`, one of them only from `go4windjs`.

A library made with gomponents isn't found, though. `go4wind` takes an imported package for one with components only if it uses templ. A page with one button of [shadcn-gomponents](https://github.com/rizome-dev/shadcn-gomponents) gets no styles for it, and nothing says so. Seven public repositories of gomponents' author name such a library in their stylesheet by its folder in the module cache of a container, `/go/pkg/mod/maragu.dev/glue*/html/**/*.go`.

## What this doesn't show

- The command that sets shadcn-templ up was not run, because it needs the library's website. What it writes was tested through the projects that have it.
- Only that the stylesheet is the same, and not what the components do with their scripts.
