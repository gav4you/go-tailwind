---
id: 106
question: Do Go apps turn pages with Tailwind's classes into PDFs, and can those programs read its CSS?
status: closed
reach: 1
impact: 3
effort: 1
from: Q47: Tailwind 4 needs a browser from 2023, and programs that make PDFs often have an older one
opened: 2026-12-25
distinct: Q47 is about the browsers of visitors, Q22 about emails
closed: 2026-12-25
because: answered
decision: drop
outcome: Hardly any. 5 of 1,303 projects turn a page into a PDF, and one of them uses Tailwind's classes for it. That one has a current Chromium, which reads all of the CSS. Most that print leave it to the visitor's browser.
reopen: Somebody reports a PDF without its styles, or a PDF program with an older engine turns up in more Go projects with Tailwind.
---

## Measured

[data/pdfs-2026-12-25.md](../data/pdfs-2026-12-25.md) (S314): 3 projects use a current Chromium, one each WeasyPrint and wkhtmltopdf, and 16 draw their PDFs without a page. The two with another engine have rules of their own in the page. 12 projects call `window.print()`, and 23 use the variant `print:`.

## Opinion

**Drop.** Who needs PDFs with Tailwind's classes from an older engine can build a stylesheet for it with `-browsers`, or with Tailwind 3 (S208). That nobody asked for it is no wonder with one project in 1,303.
