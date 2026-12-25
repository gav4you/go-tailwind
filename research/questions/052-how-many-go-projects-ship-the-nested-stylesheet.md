---
id: 52
question: How many Go projects ship the nested stylesheet that Tailwind 4 writes without minifying?
status: closed
reach: 4
impact: 3
effort: 1
from: Q47: nested styles need newer browsers still, and only -minify takes them apart
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: 1 in 3 of the projects that have the stylesheet in git publish the nested one. Browsers with 0.5% of page views stumble over that alone, and minified it would be 7% smaller once zipped. Our README tells people to leave -minify out there. It should name -optimize, which costs nothing. Built in PR 107.
reopen: Never: browsers without nesting only get fewer.
---

## Measured

[data/older-browsers-2026-12-24.md](../data/older-browsers-2026-12-24.md#stylesheets-that-nobody-minified) (S208):

- Of 405 projects with Tailwind 4, 212 have the built stylesheet in their repository. 83 of these are nested, and 68 of the 83 have no command that minifies.
- Tailwind says that it supports Chrome 111 and Safari 16.4. Neither knows nesting, so the stylesheet falls short of that unless it was minified or optimized.
- `-optimize` takes the nesting apart. The file has the same size, zipped or not, and keeps its lines.

## Opinion

**Build**, one sentence in the README, under "Publish the stylesheet or not?". It says "Leave out `-minify`, so that git can merge the changes of two people". It should say to take `-optimize` in place of `-minify`: the lines stay, and all browsers that Tailwind supports can read the file.

A warning from `go4wind` would be too much. Tailwind gives none, and for most visitors nothing is wrong.
