---
id: 28
question: Do the component libraries for templ work with go4wind when somebody follows their guides?
status: closed
reach: 4
impact: 4
effort: 3
from: Q2: 1 in 4 templ projects has one
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: Yes. All 12 libraries that were tried give the same stylesheet as with Tailwind, and go4wind finds imported components by itself, for which templUI's guide needs an extra step and projects write scripts of up to 101 lines. What is missing is small. A stylesheet in a Go module can't be imported by the module's name. And the guides are the best place to be found, because Tailwind is the only tool in them that Go can't install.
reopen: A library's author asks for something, or a guide of theirs doesn't work with go4wind.
---

## Measured

[data/libraries-2026-12-24.md](../data/libraries-2026-12-24.md) (S159), 908 projects and two guides:

- **The same bytes as npm's Tailwind** from `go4windjs` for every stylesheet of the 12 libraries. `go4wind` alone misses 10 of 200 for daisyUI, four of them because of an older copy of it, 3 of 63 for templUI, 2 of 28 for Flowbite and 3 of 5 for Franken UI. The others have a plugin or a config that is a program.
- **Imported components:** one button of templUI takes 17.5 KB with `go4wind` and no extra step. Tailwind needs the step and writes 77.1 KB. Without the step the button has no styles, and Tailwind says nothing.
- 11 of 1,303 projects have that step in a script or a Makefile, and five have a path of one person's computer in their stylesheet.

## Reported

- templUI's guide: Tailwind's program "is required: Download from GitHub Releases", then `go list -m` finds the module's folder (S160). templUI is deprecated since October 2026 and points to shadcn-templ.
- shadcn-templ's guide installs templ and its own command with `go get -tool`, so that `go.mod` fixes their versions. Tailwind is the only tool that people have to download by hand (S161). Its page for importing it as a module calls that "experimental" and imports three stylesheets from the module (S162).
- A project with templ-components has a stylesheet with placeholders. A script puts absolute paths in their place and imports the library's two stylesheets from the module cache (S163).

## Opinion

1. **`@import` should take a stylesheet from a Go module,** such as `@import "github.com/axadrn/shadcn-templ/v2/assets/css/shadcn-tailwind.css";`. `go4wind` knows already where modules are. Then a library's guide is `go get` and one line, and the scripts are gone. It is small, but only a few libraries need it, so it can wait until one of them is interested.
2. **After the release, offer the authors of shadcn-templ and templ-components two lines for their guides:** `go get -tool …/go4wind`, and `go tool go4wind` in place of `tailwindcss`. One in 15 projects here has components of templUI. No list or article reaches as many people at the moment when they choose a tool. That is for the project's owner to do.
3. **Say it in the README's section on component libraries:** what the step in templUI's guide is for, and that it can go.
