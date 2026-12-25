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
outcome: Mostly. Of 280 small mistakes the tests noticed 247, and 17 of the rest change nothing. 14 have a test now. go4wind itself was right in all these places.
reopen: A mistake that people run into turns out to be in code that the tests ran, or an engine is written anew.
---

## Measured

[data/mistakes-2026-12-25.md](../data/mistakes-2026-12-25.md) (S305):

- 300 changes at random places that a test runs, 100 in each engine. 280 compile, and the tests notice 247 of them, which is 88%.
- 17 of the other 33 change nothing that anyone could see. 14 got through because no example had that case, and two need what nobody writes.
- With each of the 33 in place, all 1,022 stylesheets of public Go projects were built again. Four of them change any, and at least one of the projects in question is compared on GitHub each night. The other ten that matter would have stayed unnoticed.

## Opinion

The new tests are worth having, since each took minutes: an example for the real tool, which then says what is right. A second round would find less. The comparison with the real tools on random input looks for the same gaps every night, and it also finds mistakes that code and tests share.
