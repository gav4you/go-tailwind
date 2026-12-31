---
id: 95
question: Would the tests notice a mistake in one of the engines?
status: closed
reach: 5
impact: 3
effort: 3
from: Q93: a statement that a test runs can still be wrong. Also a question of the lab
opened: 2026-12-25
distinct: Q93 asked which code never runs, not whether somebody would notice a mistake in the code that does
closed: 2026-12-25
because: answered
decision: build
outcome: Mostly. In the engines the tests noticed 247 of 280 small mistakes, and in the rest of go4wind 1,708 of 1,992. What was missed and changes something has a test now. The second round also led to four mistakes in go4wind itself.
reopen: A mistake that people run into turns out to be in code that the tests ran, or an engine is written anew.
---

## Measured

[data/mistakes-2026-12-25.md](../data/mistakes-2026-12-25.md) (S305):

- 300 changes at random places that a test runs, 100 in each engine. 280 compile, and the tests notice 247 of them, which is 88%.
- 17 of the other 33 change nothing that anyone could see. 14 got through because no example had that case, and two need what nobody writes.
- With each of the 33 in place, all 1,022 stylesheets of public Go projects were built again. Four of them change any, and at least one of the projects in question is compared on GitHub each night. The other ten that matter would have stayed unnoticed.

[data/mistakes-2026-12-30.md](../data/mistakes-2026-12-30.md) (S419) has a second round, in everything around the engines:

- 2,182 changes in 17 parts. 1,992 compile, and the tests notice 1,708 of them. 114 of the others change nothing, and 170 have a test now.
- Of those that change something the tests noticed 91%, and in the engines it was 94%.
- It led to four mistakes in go4wind itself: two in `go4wind init`, and two in `go4wind check`.
- Six tests passed over what go4wind refuses to read, so nobody would have noticed if it had begun to refuse more.

## Opinion

The new tests are worth having, since each took minutes: an example for the real tool, which then says what is right. I wrote here that a second round would find less, and that was wrong. Where there is no real tool to compare with, it found more. The comparison with the real tools on random input looks for the same gaps every night, and it also finds mistakes that code and tests share.
