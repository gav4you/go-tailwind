---
id: 125
question: Which elements with sticky never stick, and can go4wind check say so?
status: closed
reach: 3
impact: 3
effort: 2
from: questions 115 and 116: mistakes that only show in a state that the author doesn't look at, here a page that is longer than the screen
opened: 2026-12-26
distinct: Q112 is about classes that do nothing without another one on the element. sticky also needs a side, and something around it that scrolls
closed: 2026-12-26
because: answered
decision: build
outcome: 36 of 471 elements with sticky, in 18 of 183 projects, never stick although they should. In 23 of these places the box around them has overflow-hidden, mostly for its round corners: it counts as something that scrolls, but never does. overflow-clip looks the same and lets them stick. go4wind check says so for whole pages (#271).
reopen: Browsers follow the decision of March 2026, by which an element sticks to the nearest box that scrolls in the same direction.
---

## Measured

[Elements with sticky that never stick](../data/sticky-2026-12-26.md) (S402). A browser scrolled 471 elements in the pages of 183 public Go projects:

- **294 stick,** and 50 more have only a side to the left or right.
- **36 in 18 projects are real mistakes:** `overflow-hidden` or `overflow-x-hidden` around them 23, `overflow-auto` without a height 7, no side such as `top-0` 4, no room in their parent 2.
- 16 of the 36 are dialogs of one project.
- `overflow-clip` and `overflow-x-clip` let them stick, and Chrome has them since version 90, Firefox since 81 and Safari since 16 (S407).
- The box is mostly in another component than the element. That is why this needs [whole pages](../data/wholepages-2026-12-26.md) (S401).

## Reported

- The issue about it in the repository of the CSS standard has 351 thumbs up (S405): "Any overflow:hidden in the parent-path kills the sticky." In March 2026 the group decided that the direction counts. No browser that I know does so yet, and `overflow-hidden` still kills it then.
- MDN has a note about it (S406).

## Opinion

**Build it** after #241, which gives the rules whole pages. It is a small rule for a mistake that nobody sees while the page is short. The message has to name the box, because that is what has to change, not the header.

## Since then

- **Built** (#271). The check names 29 places in 13 of 949 projects, each at the element to change, and it takes no longer. In a browser none of the 34 elements behind them sticks, and 28 do with the change from the message.
- **What it leaves out:** of all 465 elements with `sticky` in the templ files of 182 projects, 88 never stick and get no message. 50 have only a side to the left or right, 26 are next to a list that scrolls by itself, such as those dialogs, and 3 have no room. For 9 it doesn't know what is around them.
- [NOTES.md](../../NOTES.md) has more, under "What never sticks".
