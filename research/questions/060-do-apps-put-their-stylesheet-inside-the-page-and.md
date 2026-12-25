---
id: 60
question: Do apps put their stylesheet inside the page, and should go4windhttp be able to?
status: closed
reach: 3
impact: 2
effort: 1
from: S179: a preview in one file needed the styles inside the page, and go4windhttp only gives a link
opened: 2026-12-24
distinct: Q22 is about emails, where each element needs its styles. This is about a style element in a page
closed: 2026-12-24
because: answered
decision: drop
outcome: 6 of 948 public Go projects put their finished stylesheet into the page. Each does it with one line of its own, because the CSS is a string in the app already. There is nothing for go4windhttp to add.
reopen: Somebody asks for it, or for a page in one file with its fonts in it.
---

## Measured

I looked for style elements that code fills in, in the templates and Go files of 948 public projects with Tailwind:

- 74 projects have one. Nearly all hold a few rules of their own: animations, colors that a user can choose, styles for code.
- 6 put the whole stylesheet from Tailwind there: a blog, a changelog that is part of other people's pages, a page that is one file on purpose, a widget, a small web interface and a demo. That takes one line, such as `@templ.Raw("<style>" + css + "</style>")`.

One danger of it is dealt with already. A class name can have `</style` in it and end the element. `BuildText`, which is for texts of strangers, writes that in another way, and Tailwind itself will leave out such class names in its next release (S230).

## Reported

- The landing page that was built with go4wind needed it once, for a preview without a server (S179).

## Opinion

**Drop.** Nobody asked for it, and a link is better for the second page that somebody opens, because the browser has the stylesheet then.
