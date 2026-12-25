---
id: 87
question: How many mistakes are in the stylesheets of real projects that browsers leave out without a word, and can go4wind say so?
status: closed
reach: 4
impact: 3
effort: 2
from: Q86: a font import that comes too late has a warning with Tailwind 3, but not with Tailwind 4
opened: 2026-12-24
distinct: Q45 was about class names, and Q40 about builds that stop. This is about CSS that builds and that browsers then leave out
closed: 2026-12-24
because: answered
decision: build
outcome: 37 of 937 projects have one that loses a style or a font. 11 of them have the same one, the import of a font after Tailwind's, and #130 warns about that. The others are too different for a check of our own.
reopen: Somebody asks for a check of the CSS itself, or Tailwind's command starts to tell more without minifying.
---

**Measured** (S283)

- 37 of 937 public Go projects, 4 of 100, have a mistake in their own CSS that browsers skip. I looked for them with stylelint (S282) and with the minifier in Tailwind 4, and read each.
- 11 of them lose a font: `@import "tailwindcss";` stands before the `@import` of the font. In the file this looks right. But Tailwind puts its rules in the place of its own `@import`, and after rules the other one doesn't count (S281).
- Tailwind 4 says so only when it minifies, and Tailwind 3 never. `go4wind` said it with Tailwind 3 only. With #130 it says it with both, in 5 of 464 stylesheets for Tailwind 4, all of them rightly.
- The other 26 projects have mistakes of many kinds, 13 of them in a value. To find those takes the grammar of every CSS property.
- When it minifies, Tailwind prints a warning for 19 of 464 stylesheets. In 6 it is only text that looks like a class, and in 5 it is the font. `go4wind -minify` says nothing about the other 8.

**Reported**

- With Next.js 16 the same mistake stops the whole site: Turbopack takes it as an error, and each page answers with status 500 (S280). GitHub's search finds 341 issues and pull requests with the words of that error, Tailwind and font.

**Opinion**

- A check of all CSS isn't worth building. stylelint does that well, and the inspector of a browser shows each case. What is worth it is the one mistake that Tailwind itself leads to.
- `go4wind -minify` could say what it leaves out, as Tailwind does. That is a small thing: 8 of 464 stylesheets.
