---
id: 77
question: Do the weaknesses that were reported in the packages go4wind is ported from exist in go4wind too?
status: closed
reach: 3
impact: 4
effort: 2
from: Q74: some npm packages that the tests compare with have known weaknesses, and go4wind is ported from them
opened: 2026-12-24
distinct: Q19 asked what a hostile project can do to go4wind, this asks about each weakness that was reported in the code it is ported from
closed: 2026-12-24
because: answered
decision: drop
outcome: Only one kind does. A pattern for files in a project can take forever or use all memory, as it can with Tailwind from npm. The page on limits says so already, and nobody writes such a pattern by mistake. For the texts that strangers send to an app, which go4wind promises to stand, none of the 109 reported weaknesses exists.
reopen: when a new report is about code that go4wind has a port of, or when somebody builds projects of strangers with go4wind and asks for it
---

## Measured

- 21 of 109 npm packages behind Tailwind have reports, 109 in all (S277). The crates that go4wind is ported from have none (S278).
- 72 texts of 100 KB, one for each way that was reported, take `go4wind.BuildText` 0.17 seconds and 69 MB at most (S279).
- In a project, five stars in a pattern take npm's Tailwind 3 22 seconds and `go4wind` 0.04. `+(a|aa)` twice takes npm's 0.4 seconds, since a fix in picomatch 2.3.2, and `go4wind` more than 40. Forty times `{a,b}` uses up all memory with both versions of both.
- `go4wind` never reads a source map that a stylesheet names, which is what three reports about PostCSS are about.

## Opinion

**Not worth building:** a limit for patterns. Whoever can write a pattern can also put a million files into the project. A container stops both.

**Worth doing now and then:** asking npm about the same packages again. It is one request, and most of the reports from 2026 would have been worth a look.
