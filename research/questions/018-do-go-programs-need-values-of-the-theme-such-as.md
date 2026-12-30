---
id: 18
question: Do Go programs need values of the theme, such as colours for emails and charts?
status: closed
reach: 2
impact: 2
effort: 1
from: Q1: Tailwind discussion 14764, 55 votes
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: Some do. 6% of the public projects have three or more of Tailwind's colours as numbers in Go files. They change so rarely that copying them works, and nobody in Go asks for more. Since 27 December 2026 go4wind is to have more than Tailwind, so there is a command that writes them into a file, go4wind theme -o.
reopen: A project needs them in another form.
---

## Measured

Tailwind's default palette has 241 colours, such as `#3b82f6`. Of 950 public Go projects with Tailwind, 160 (17%) have three or more of them as numbers in one kind of file: 58 in Go files, 53 in templ files, 42 in JavaScript, 29 in SVG.

## Reported

- 55 votes for a way to read the theme from a program in version 4 (S75). The answers are about JavaScript: charts, colour pickers, tailwind-merge. Tailwind won't add it.

## Opinion

- In version 4 the page can use `var(--color-blue-500)` everywhere, also in SVG and in charts. What is left are emails, images and PDF files that a Go program makes.
