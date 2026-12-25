---
id: 24
question: How many projects scan minified or generated files, and should go4wind warn about them?
status: closed
reach: 3
impact: 3
effort: 2
from: the profile of a slow project: half its time goes there
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: Nearly half of the version 4 projects do, and for most it costs a millisecond and a few hundred bytes. So a warning for each such file would only be noise. But for one project in 40, a single file that is no page makes a fifth or more of the stylesheet, up to 85%. It is mostly daisyUI's plugin, or its text for AI assistants. go4wind check can name that file and the line that leaves it out.
reopen: People report slow builds or large stylesheets for another reason, or Tailwind leaves such files out itself.
---

## Measured

[data/scanned-2026-12-24.md](../data/scanned-2026-12-24.md) (S138), 431 stylesheets for version 4 and 534 for version 3:

- 195 of the version 4 stylesheets read minified scripts. Half of these get at most 355 bytes from them, 9 of 10 at most 4.9 KB, and one 204 KB.
- Markdown and other texts add nothing to half of the stylesheets that read some, but 312 KB to one. 40% of the projects have files for AI assistants. daisyUI's text for them makes two stylesheets four and six times as large.
- 6 of 13 projects with a `daisyui.js` or `daisyui.mjs` let Tailwind read it, and 4 get 155 to 204 KB from that.
- Time matters in 5 projects, which spend 0.1 to 1.1 seconds on minified scripts.
- Version 3 names its files, so only 28 of 534 read minified scripts.

## Reported

- A project got 177 KB in place of 8 because of `daisyui.js`. Tailwind's answer was that the project has to leave it out itself (S139). daisyUI's instructions do that now (S140).
- Nothing was found on files for AI assistants. It seems that nobody has noticed.

## Opinion

1. **`go4wind check` should say where a large part of a stylesheet comes from,** when it is one file that is no page: "`.github/instructions/daisyui.instructions.md` alone asks for 312 of 369 KB. If that is not meant, add `@source not "../.github/instructions";`". One of the ten projects made such a list on purpose, so it is a remark and no error.
2. **The stylesheet stays as Tailwind's.** Leaving such files out without being asked would be smaller and wrong.
3. **No warning for minified scripts as such,** and none about time.
4. **A line for the README:** with `go4wind` nobody needs daisyUI's file, `@plugin "daisyui"` is enough.
