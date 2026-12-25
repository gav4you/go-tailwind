# Do the stylesheets that Go projects publish fit their pages?

A Go project can keep the finished stylesheet in its repository, or build it when the program is built. Both can go wrong without a word. This counts how often. The projects are the 1,323 of the [survey](setup-2026-12-24.md), as the Go module proxy has them. 699 of them have a command in a script, README or Makefile that builds a stylesheet that is there.

    go run ./compare stale DIR

This builds each stylesheet again with `go4wind` and compares it with the one that the project publishes. A class counts as missing if a page has it in a `class` attribute, the new stylesheet has a rule for it, and no finished stylesheet in the project does.

## The stylesheet is in the repository: 381 projects

- **34 lack classes that their pages use, and 28 of them (7%) hold up by hand.** In the other six, a page also loads Tailwind in the browser, nothing in the project loads the stylesheet, or the page is a template for new projects. Of the 28, half lack 9 classes or fewer, and four lack more than 30. So a page looks a little wrong somewhere, and nobody notices.
- **28 projects check it.** They build again in CI or in a script, and stop if git sees a difference. 27 of them are on version 4.
- 152 of the 381 stylesheets are minified to a single line, so that two people who change different pages get a conflict that git can't solve.

Minifying hardly matters for the visitor, because servers send CSS compressed. The middle one of 431 version 4 stylesheets is 9.2 KB compressed as it is, and 8.5 KB minified. For version 3 it is 4.9 and 3.1 KB.

## The stylesheet is not in the repository: 318 projects

109 of them put it into the program with `//go:embed`. For whoever installs such a program with `go install`, imports the module, or clones it and runs `go build`:

- **28 don't compile:** "pattern static/app.css: no matching files found". Go itself says so (`go list`). Three more look like it, but leave the file out unless a build tag is set.
- **78 compile, and the program has no stylesheet.** The folder has other files, so Go doesn't complain.

Only 6 of the 109 tell people in their README to use `go install` or `go run`.

## When two people change the pages at the same time

Both build the stylesheet, and git has to merge the two files. I tried that with the class names of 150 public projects with Tailwind 4: one person adds some classes that the project doesn't have yet, another person adds others, both build with `go4wind`, and `git merge-file` puts the two stylesheets together. The classes are common ones, taken from the other projects.

| Each of the two adds | Merged without a conflict, as it is or with `-optimize` | With `-minify` |
|---|---:|---:|
| 1 class | 146 of 150 | 0 |
| 3 classes | 111 | 0 |
| 10 classes | 31 | 0 |

- **Whatever git merges without a conflict is right.** In all 288 cases the file has the same bytes as a new build from both people's pages.
- `merge=union` in `.gitattributes`, which takes the lines of both sides, isn't a way out. For 3 classes each it settles 39 conflicts, and in 29 of these a closing bracket is missing afterwards, so rules are broken. Git says nothing.
- After a conflict, building again is all it takes. Nothing in the file has to be read.

In one public Go project with templ, six pull requests of one week had a conflict in the minified stylesheet, and it was built again each time "rather than hand-merging" ([one of them](https://github.com/Koopa0/yomihon/pull/425)). AI assistants wrote these side by side, and that makes such conflicts common. In another project one merge brought ten open pull requests into conflict, until the stylesheets [were taken out of git](https://github.com/COx-ORG-H/UIx/pull/100).

## What this doesn't show

- Whether the 7% are looked at by anyone. Most of these projects are small.
- Stylesheets that lack rules for other reasons, such as another version of Tailwind.
- Projects whose build command isn't written down, or has variables in it.
