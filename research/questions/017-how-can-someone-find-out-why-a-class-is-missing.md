---
id: 17
question: How can someone find out why a class is missing from the stylesheet, or why it is there?
status: closed
reach: 4
impact: 3
effort: 2
from: Q1: three threads where nothing said that no file was found
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: build
outcome: Today by guessing. 8% of the version 3 projects have pages with Tailwind classes that are in none of their stylesheets, because no content pattern covers the page, and Tailwind never says so. go4wind check should name such pages, and names that are put together while the app runs.
reopen: go4wind check has both, and people still ask why a class is missing.
---

## Measured

With `go run ./compare unseen -n 12 DIR`, on the published state of public Go projects:

| | Version 3 | Version 4 |
|---|---:|---:|
| Projects | 526 | 383 |
| Have a page or component that no stylesheet is built from, with Tailwind classes that are in none | 42 (8%) | 14 (4%) |
| Put class names together while the app runs, such as `"bg-" + color` | 13 | 26 |

- In version 3 it is mostly a content pattern that covers one folder and not the other. In version 4, which looks everywhere, about half of the 14 are examples, drafts, tests and emails.
- Of the names that are put together, about one in three is Tailwind's (`"bg-" + color + "-200"`), and has no rule unless it is written out elsewhere. The others are the project's own classes.
- These are finished projects. How often it happens while people work on one can't be measured here.
- The other way round is rare: at most 0.5% of the rules in a typical version 4 stylesheet are there because of words in tests, notes or data (S89).

## Reported

- Three threads by people who found no styles at all: a wrong folder in the pattern (S79), a missing star (S82), a folder that git ignores (S72). In none did Tailwind say that it found no file or left one out. The last one asks for a way to see which files it reads.
- Components in Go modules need a path that nobody can guess (S37). go4wind finds these by itself.

## Opinion

- Two messages are enough: "views/home.templ has 9 Tailwind classes, but no content pattern covers it" and "bg-…-200 is put together while the app runs, so Tailwind can't see it". `go4wind check` reads all of that already.
- It is a small thing that shows what a tool can do that knows Go: beginners meet this first, and Tailwind leaves them alone with it.
