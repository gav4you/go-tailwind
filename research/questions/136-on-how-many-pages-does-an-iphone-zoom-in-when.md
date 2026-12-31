---
id: 136
question: On how many pages does an iPhone zoom in when somebody taps a field, because its text is smaller than 16 pixels, and should go4wind say so?
status: closed
reach: 4
impact: 3
effort: 2
from: Q134 and Q135: some pages forbid zooming so that an iPhone doesn't zoom in by itself, and 253 of 709 projects have a field with text smaller than 16 pixels
opened: 2026-12-30
distinct: Q112 is about fields without a border, and Q126 about pages that are too wide by themselves. Here the phone makes the page larger when somebody taps a field
closed: 2026-12-30
because: answered
decision: build
outcome: On 1,430 of 3,007 pages with a field to write in, in 194 of 482 public projects. The live preview says so when somebody taps such a field, with the class to write, such as text-base md:text-sm in place of text-sm (#296). go4wind check does not, because it would be its most frequent message by far.
reopen: An iPhone zooms in at a field about which the page says nothing, or doesn't at one that the page names.
---

## Measured

[Fields at which an iPhone zooms in](../data/iphonezoom-2026-12-30.md) (S441):

- **194 of 482 projects with a field to write in have such a one,** 5,444 fields in all. In 95 projects it is each field. The usual size is 14 pixels.
- **59 projects keep fields at 16 pixels,** mostly with a component of templUI or shadcn/ui, and 20 of these have others that are smaller.
- **In the simulators of two iPhones with iOS 26.2** the page gets larger by as much as the text lacks, at each kind of field to write in, and stays so. At a list, a date and a time it doesn't.

## Reported

- Safari divides 16 by the size of the text and makes the page that much larger (S428). Since November 2026 it leaves out what would be less than a tenth, because a zoomed page moves sideways (S429).
- People repair this all the time: 4,631 merged pull requests have "iOS" and "zoom" in their title, and more than half of the newest are about fields (S430). "it stays zoomed after the field loses focus" (S431), "zooms in on any text field whose font size is under 16px" (S432).
- shadcn/ui, Nuxt UI and daisyUI changed their fields for it (S433, S434, S435), and Vercel's rules for interfaces have it as a must (S436).
- One audit has a rule since October 2026 (S437), and two projects wrote one of their own for ESLint (S438).

## Opinion

**Build it,** in the live preview. Whoever develops on a computer can't see it, not even in Chrome while it acts as a phone, and whoever sees it on an iPhone doesn't know why. The page can say so at the very moment, because it knows the size that the text has in the end, whatever it comes from.

Not in `go4wind check`: a message for a quarter of all projects would be turned off, and with it the others. For the projects that keep other fields at 16 pixels it may be worth it. That is a question of its own.
