---
id: 38
question: Does go4wind work in a pipe, as Tailwind 4 does?
status: closed
reach: 1
impact: 3
effort: 1
from: Q37: a test of go4wind init let go4wind write to /dev/stdout and never ended
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: Only with -o -. With -o /dev/stdout it never ends, and with the stylesheet from a pipe it writes an empty one and says nothing. Tailwind 4 does all of this right. None of the surveyed Go projects does it, but each is a small fix.
reopen: One of these ways still fails after the fix.
---

## Measured

go4wind from main at 745b2f1 and the 1.0.0 branch at 417b8eb, Tailwind's standalone programs 4.3.5 and 3.4.19, on a page with two classes. The output goes to `wc -c`:

| | Tailwind 4 | Tailwind 3 | go4wind, for both |
|---|---|---|---|
| `-i input.css -o -` | right | an error | right |
| `-i input.css -o /dev/stdout` | right | never ends | **never ends** |
| `cat input.css \| … -i /dev/stdin -o -` | right | an error | **0 bytes, status 0** |
| `… -i <(cat input.css) -o -` | right | an error | **0 bytes, status 0** |
| `… -i /dev/stdin -o - < input.css` | right | an error | right |
| `cat input.css \| … -i - -o -` | right | an error | says that it has to be a file |

- It never ends because `internal/outfile` reads the output file first, to see whether it changed. A pipe has no end while `go4wind` itself holds it open.
- The stylesheet is empty because `go4wind` reads the input twice: once for the version of Tailwind, once for the build. A pipe gives its text only once.
- None of the 1,647 Tailwind commands in the surveyed Go projects does any of this.

## Reported

Tailwind had the first bug too. A user reported it in December 2025 (S184), and version 4.1.18 fixed it: it does not read from pipes and special files. Its changelog has more entries of the kind (S185), so there are people who use it like that.

## Opinion

**Build,** as two small fixes: read the output file only if it is a regular file, and read the input once. If the second one is too much for now, an input that is not a regular file should get the same error as `-i -`. An empty stylesheet without a word is the worst answer.
