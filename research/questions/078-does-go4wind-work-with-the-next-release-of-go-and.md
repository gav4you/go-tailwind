---
id: 78
question: Does go4wind work with the next release of Go, and does it gain anything from it?
status: closed
reach: 5
impact: 3
effort: 1
from: Go releases a new version each February, and the first of its test versions come in December
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: It works. All 1,970 builds of public projects give the same bytes with the first test version of Go 1.28. One test would have failed on GitHub from the day of the release. It is fixed, and the weekly tests now try each new Go before it comes out (pull request 130). There is nothing to gain yet.
reopen: Go 1.28 is out and differs from its test version, or go4wind needs Go 1.28 itself.
---

## Measured

[data/next-go-2026-12-24.md](../data/next-go-2026-12-24.md) (S271), with go1.28rc1 (S270):

- Everything builds without a remark. All tests pass but one, which compares `go4wind`'s choice of Go files with that of the go command. Go 1.28 has a new processor, `wasm32`, and `go4wind` didn't know it.
- For 984 stylesheets with `go4wind` and 986 with `go4windjs`, the programs from both versions of Go write the same bytes.
- A build takes 3% longer than with Go 1.27, and the first compilation takes the same time. A version for the browser would be 7% smaller, or 17% with a new setting that needs a new browser.

## Reported

- Go 1.28 is expected in February 2027 (S269).
- Conversions such as `string(97)` no longer compile in modules that ask for Go 1.28 (S269). go4wind has none, and it asks for Go 1.24.
- With `GORESTRICTEDBUILD=1` the go command starts neither git nor a C compiler, for projects of strangers (S269).

## Opinion

**Built:** the missing word, and a weekly test on GitHub with the next version of Go. It costs nothing and gives two months to fix what it finds.

**In February:** half a sentence in the README's section on projects that you don't trust. `go4wind` starts `go list` there, and passes `GORESTRICTEDBUILD=1` on to it.

**Not worth it:** anything that is new in Go 1.28. It would shut out everybody with an older Go (Q53).
