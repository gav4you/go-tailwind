---
id: 55
question: When is Tailwind's own program the better choice than go4wind?
status: closed
reach: 5
impact: 2
effort: 1
from: Q3: the README says what go4wind does better, but not when it is the wrong choice
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: In six cases, and the README names none of them as such. The strongest are a config that reads files or fetches something, thousands of files in watch mode, and a front end that is built with Node anyway. A short section that says so would cost nothing and make the rest of the page easier to believe. Built in PR 110.
reopen: One of the six is no longer true.
---

## Measured

| Tailwind's own program is better when … | Because | Evidence |
|---|---|---|
| a config or plugin reads files, fetches something or needs all of JavaScript | `go4wind` stops with an error in 10 of 970 stylesheets. The add-on `go4windjs` builds them all, but it is a second program | [progress](../data/progress.md) |
| you want a new release on the day it comes out | a port comes later | S227 |
| you watch thousands of files all day | with 6,655 files a change shows after 0.08 s in place of 0.59, for an eighth of the processor time. Below 500 files the difference is a twentieth of a second. 8 of 965 stylesheets read 2,000 files or more | S146 |
| the CSS belongs to a front end with Vite or Next.js, and no Go file has classes | Node is there already, and Tailwind's plugin is one line | S186 |
| you need a source map of the minified CSS, or a command that sorts class names | `go4wind` 1.1 has neither. Version 1.2 has both | S95, S100 |
| you want what many people have used for years | Tailwind is installed 110 million times a week. go4wind has no users yet, and one maintainer | S225 |

In everything else that we measured `go4wind` is as good or better: the same bytes, a ninth of the time for a build with version 4 and a 38th with version 3 (half of the time in the largest project), and a ninth of the size (S59).

## Reported

- ripgrep, one of the most used programs of its kind, has a section "Why shouldn't I use ripgrep?" in its README (S229). It sends people to grep when they need something that is on every system.

## Opinion

**Build** a section in the README, "When Tailwind's own program is the better choice", with these six in one line each, between "In place of Tailwind's command" and the options. People who have one of these cases find out anyway, after an hour. And who reads what a tool can't do believes the rest.
