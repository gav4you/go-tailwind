---
id: 114
question: Which texts with truncate are not cut when they are long, and can go4wind check say so?
status: closed
reach: 4
impact: 4
effort: 4
from: the trial for question 113: it has the elements around each one, and laid out by a browser many long texts are not cut
opened: 2026-12-26
distinct: Q112 and Q113 are about classes that never do anything. truncate looks right with a short text, and only a long one shows that an element around it cannot be smaller than the text
closed: 2026-12-26
because: answered
decision: build
outcome: Those in a flex row without min-w-0, in a grid without columns, in a table, on an element that is as wide as its content, and on a span in a line of text. Of 4,004 such texts in 231 projects a browser does not cut off 237, in 56 projects. #214 reports 126 places in 47 of 949 projects with the class that helps, and Chromium contradicts none of the 96 texts that it shows.
reopen: Somebody reports a finding that is wrong, or many texts turn up that are not cut off and not reported.
---

## Measured

[Long texts that `truncate` does not cut off](../data/truncate-2026-12-26.md) (S357), in public Go projects:

- **237 of 4,004 texts in 56 of 231 projects are not cut off** in Chromium, on the screen of a phone or of a computer. For 648 others it depends on something that isn't in the same file.
- **`go4wind check` reports 126 places in 47 of 949 projects.** The browser cuts off none of the 96 texts that it shows, and 91 when the class is there that the message names.
- **It misses 55 texts in 22 projects,** because it says nothing when it isn't sure.
- **A rule of thumb doesn't do.** To report each `truncate` without `min-w-0` or `max-w-*` on the same element would be wrong in ten of eleven reports.
- **Three other tools report none** of six examples, with all of their rules turned on.

## Reported

- The standard makes the content of an item in a flex row or a grid its smallest width (S358). Tailwind's page about `truncate` doesn't mention it (S359).
- 28,507 merged pull requests on GitHub have both `min-w-0` and `truncate` in their text, and 1,367 of them are in repositories that are mostly Go (S365). A section grew out of its card (S360), titles out of their row (S361), tags out of a dialog (S362).
- Two projects have a lint rule of their own (S363, S364).

## Opinion

**Build it.** It is the kind of mistake that a check is good for: the page looks right with the names that the author has typed in, and breaks with the first long one. The message says which element to change, which is what people search for.

It is also the largest rule of the check by far, about 1,400 lines, because it has to know what CSS says about the layout of each element. That is worth it only as long as it stays right. If wrong reports come in, it is better to take causes out than to add exceptions.
