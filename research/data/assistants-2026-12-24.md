# What projects tell AI assistants about Tailwind

Measured on 2026-12-24 with go4wind from main at a5fcea5, on the 1,303 public Go projects from [the survey](setup-2026-12-24.md) that build a stylesheet with Tailwind.

Many projects have a file with instructions for AI assistants, such as `AGENTS.md`, `CLAUDE.md`, `.cursor/rules` or `.github/copilot-instructions.md`. An assistant reads it before it changes the project. I looked for these files, counted them, and read what they say about Tailwind and the stylesheet.

## Half of the active projects have one

| Newest version of the project from | Projects | With such a file | That names Tailwind |
|---|---:|---:|---:|
| 2024 or before | 590 | 1 | 0 |
| first half of 2025 | 146 | 2 (1%) | 1 |
| second half of 2025 | 102 | 12 (12%) | 11 (11%) |
| first half of 2026 | 138 | 52 (38%) | 29 (21%) |
| second half of 2026 | 327 | 168 (51%) | 100 (31%) |

So for a project that is worked on today, it is as likely as not that an assistant writes some of its pages.

## What they say

142 projects name Tailwind in these files. I read all of it by hand.

| | Projects |
|---|---:|
| The command that builds the stylesheet, such as `make css` or `npx tailwindcss -i …` | 81 |
| How to get the program that builds it: `npm install`, a download for each system, Nix | about 30 of the 81 |
| When to run it: after each change of a page | 27 |
| Not to edit the stylesheet that comes out | 14 |
| To write class names in full, because `"text-" + color` gives no CSS, or to list those that are not | 8 |

A rule in such a file is mostly there because something went wrong. These are the ones that several projects have, in my words:

- A class that no page has used before has no style until somebody builds the stylesheet again and commits it. The build and the tests pass, and only the page looks wrong. Two projects have a command of their own that builds it again and fails when the file differs. Three look for classes without CSS, with a test or a search of their own.
- The stylesheet in the repository conflicts whenever two branches change pages. Take either one and build again, never merge by hand.
- The classes of a component library are missing, because its folder in Go's module cache has the version in its name, and the stylesheet names another one.
- Don't start the command that watches, because it never ends. Three projects say so.
- The program for Tailwind is a different file on each system and isn't in the repository. One project has a chapter on how to find or load the right one.

## Would these projects build with go4wind?

Yes. In 75 of the 81 projects that give a command, `go4wind` writes the same bytes as Tailwind for all stylesheets. Two have nothing that can be built from the published module. In three it takes its own daisyUI in place of the older copy that they bring, and says so. One needs `go4windjs`.

For an assistant it is simpler than what the files describe today. There is nothing to install or to find, because `go tool go4wind` is in go.mod. A build takes a fraction of a second, so nothing has to watch. And `go4wind check` and `go4wind -diff` find the two mistakes that the rules are about: a class without CSS, and a stylesheet that is out of date.

But `go4wind` has no release yet, so no assistant can know it. Without a word in such a file, an assistant will use what it knows, such as `npx tailwindcss`.

## A text to copy

This is what the README could offer. I ran the commands in a new project, as they stand. `check` found a misspelled class and one that is put together, and `-diff` found the change of a page. The text itself adds nothing to the stylesheet.

```md
## Stylesheet

`static/app.css` is made by `go tool go4wind` from `app.css` and the class names in the pages. After a change of either, run:

    go tool go4wind -i app.css -o static/app.css -m

Commit the result, and don't edit it by hand. There is no Node here, and nothing to install.

- `go tool go4wind check` finds class names that give no CSS. Run it after you write a page.
- Write class names in full. `"text-" + color` gives no CSS.
- `go tool go4wind -i app.css -o static/app.css -m -diff` says whether the file is out of date.
```

## The instructions are scanned too

Tailwind 4 takes class names from all text files, so it finds those in the instructions as well, even in "never use `bg-zinc-900`". I built 200 stylesheets of these projects with and without the files. 170 are the same. 27 grow by less than 4 KB, minified. The other three have daisyUI's text for assistants in the project, and that makes them 68, 183 and 293 KB larger, up to 86% of the stylesheet. `go4wind check` finds these and gives the line that leaves the file out, since pull request 74.
