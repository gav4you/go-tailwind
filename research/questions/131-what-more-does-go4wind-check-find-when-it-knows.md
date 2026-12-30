---
id: 131
question: What more does go4wind check find when it knows which elements a component of templ is in, and can it know that without running any code?
status: closed
reach: 3
impact: 3
effort: 3
from: Q125 and Q126: most elements around a text or a header are in another component
opened: 2026-12-26
distinct: Q114 to Q116 look at one file at a time
closed: 2026-12-26
because: answered
decision: build
outcome: Yes. It reads templ and the Go code in it, works out what depends on nothing but the code, and puts the components together to pages. With them the check finds 323 more places in 77 of 949 projects, and a browser has no other opinion on any of the 321 different messages. A check takes 4 to 7% more time in the middle project, and twice as much of the processor in one with 135 templ files (#241).
reopen: Somebody shows a page that the check puts together in another way than templ does.
---

## Measured

[Whole pages, put together from the components of templ](../data/wholepages-2026-12-26.md) (S401):

- **323 more places in 77 projects:** 113 long texts that nothing cuts off, 85 classes that a page gives to a component, 71 that contradict each other, 36 for the keyboard, 9 form fields and 9 for the mouse.
- **No code runs.** Of about 358,000 pieces of Go code in 19,709 files it can't read four, and those are broken themselves. 19.5% of the class attributes in the pages depend on data or on other code, and the rules are silent about these.
- **The same page in pieces gives the same answers:** 48,000 comparisons of random pages with the page in plain HTML, no difference.
- **For long texts** the check now names 137 of 386 that a browser finds, and 58 before.

## Opinion

**Build it,** which is done. It is the largest step for the check since the first rules, and it makes others possible: `sticky` (question 125), and boxes that grow in place of scrolling.

What was missing most is what Go code puts together, as in `Layout(Home(user))`. The trial for the browser could do that, and the check could not.

## Since then

[Pages that Go code puts together](../data/gopages-2026-12-30.md) (S412), in #255: 77% of all elements are in a whole page with them, in place of 62%. For the rules of today that brings only 22 more places, in 11 projects. The rules about `sticky` and about text that is too faint need it.
