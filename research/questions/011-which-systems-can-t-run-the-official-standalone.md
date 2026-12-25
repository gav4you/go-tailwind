---
id: 11
question: Which systems can't run the official standalone program, and are people stuck there?
status: closed
reach: 2
impact: 3
effort: 1
from: S34, a FreeBSD thread with 52 comments
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: All but Linux, macOS and Windows x64. FreeBSD's users have been stuck for four years. go4wind builds for all 25 systems tried and writes the same stylesheets on six other kinds of processors. What is left to do is to add those systems to the release's list of files.
reopen: The first release has the files, and somebody reports a system where it doesn't run.
---

## Measured

From [`data/systems-2026-12-24.md`](../data/systems-2026-12-24.md) (S91):

- `go4wind` builds for 25 systems without any change, from FreeBSD to Plan 9, with 9 to 12 MB each.
- On six other processors, emulated, it writes the same bytes as on x64: 712 of 714 stylesheets on ARM64, where two took longer than a minute, and 99 of 99 on each of the others.

## Reported

- Tailwind has seven programs for version 4: Linux, macOS and Windows on x64, Linux and macOS on ARM64 (S46). The ones for Linux ARMv7 and Windows ARM64 went away with version 4.
- FreeBSD: 52 comments since 2022, and no answer from Tailwind. People compile their own or commit CSS that was built elsewhere. "So I guess that whole project is stuck in v3." (S34)
- POWER: "I doubt we'll be adding a ppc64 build anytime soon." (S48)
- Until February 2025 the program for version 4 crashed on processors without AVX, and in emulated containers (S47).

## Opinion

- These are few people, but nobody else serves them, and it costs a few lines in the release workflow. FreeBSD first.
- Whoever has Go there can already use `go install`. A file to download is for the others, and for build servers without Go.
- It is an argument for go4wind that needs no comparison of speed: "runs wherever Go runs".
