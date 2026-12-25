---
id: 61
question: Does go4wind write the same CSS as Tailwind for files with Windows line ends, and in folders with spaces and brackets?
status: closed
reach: 4
impact: 4
effort: 1
from: S140: published stylesheets differ in line ends only, and Git for Windows writes CRLF into every file
opened: 2026-12-24
distinct: Q11 is about which systems go4wind runs on. This is about files as they look on Windows, and folders with unusual names
closed: 2026-12-24
because: answered
decision: drop
outcome: Yes. With CR and LF at the end of every line, all 969 real stylesheets match Tailwind's as well as before, byte for byte. In 35 folders with unusual names go4wind matches Tailwind or does better. There is nothing to build.
reopen: Somebody on Windows gets another stylesheet than on Linux.
---

## Measured

[data/systems-2026-12-24.md](../data/systems-2026-12-24.md#files-as-they-look-on-windows):

- 950 public projects were copied with the line ends that Git writes on Windows. Tailwind's own command builds 969 of their stylesheets. `go4windjs` writes every byte the same for 964 and `go4wind` for 950, and the rest are the ones that are known without these line ends too.
- `go4wind check` says the same with both line ends, and `go4wind -diff` calls a stylesheet up to date that Git has checked out with CR and LF.
- In 280 builds in folders such as `my project`, `copy (2)`, `[app]` and `a#b`, `go4wind` writes the same as Tailwind in 273. In the other seven Tailwind stops or misses a page, and `go4wind` doesn't.
- Files with a byte order mark work. Pages in UTF-16 are passed over without a word, by Tailwind and by `go4wind`. None of the 950 projects has one.

## Reported

- Somebody on Windows lost classes because some pages were saved in UTF-16 (S234).

## Opinion

**Drop.** All of this ran on Linux with files made to look like those on Windows. The project's own tests run on Windows after each change, so nothing is left to build. A sentence for pages in UTF-16 would be possible, but templ and `html/template` can't use such a page either.
