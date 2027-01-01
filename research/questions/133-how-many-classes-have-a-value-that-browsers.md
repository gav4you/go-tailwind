---
id: 133
question: How many classes have a value that browsers ignore, and can go4wind check say what to write?
status: closed
reach: 3
impact: 3
effort: 2
from: Q87, where browsers leave out what is wrong in a stylesheet, and the scorecard, where people ask Tailwind for a warning
opened: 2026-12-30
distinct: Q87 is about mistakes in the stylesheets that people write, this one about values in class names, such as w-[500], which Tailwind copies into the CSS
closed: 2026-12-30
because: answered
decision: build
outcome: 37 of 847 public projects have such a class, in 66 places, and Tailwind says nothing about it. Mostly a number has no unit, a sum has no calc(), or a list has no commas. The check names the class, says why browsers ignore it, and mostly what to write (#279).
reopen: Somebody reports a class that the check names and that does something, or Tailwind begins to warn about such values.
---

## Measured

By the thread that built it, in the text of [#279](https://github.com/gav4you/go4wind/pull/279) (S416):

- **37 of 847 public projects have such a class,** in 66 places. There are 35 different ones, among them `w-[500]` and `h-[100vh-4rem]`. Chrome refuses all 35, and takes all 37 that the messages suggest.
- **It only names what it is sure of.** The values in 8,085 public stylesheets make 114,000 classes. Chrome refuses 15,227 of them, and the check reports 4,262. Chrome takes 24 of these, but they do nothing.
- **The check takes no longer** than before.

## Reported

- Somebody asked Tailwind to warn about a space in the brackets, because it "will just fail silently" and confuses new users (S417). That has one vote and no answer in four years, so it is no proof that many miss it.

## Opinion

**Build it.** The mistake is easy to make, most of all for those who know Tailwind 4's `w-125`, where a number has no unit. The element then looks as if the class weren't there, and in the stylesheet it is there. Few projects have it, but there the message saves the search, and it can hardly be wrong.
