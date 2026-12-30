---
id: 132
question: Can the live preview name the element that makes a page wider than the phone it is open on, without a word when nothing is wrong?
status: closed
reach: 3
impact: 3
effort: 2
from: Q126: 193 of 793 projects have a page that has to be moved sideways on a phone
opened: 2026-12-26
distinct: Q126 counts them; this is about what a developer would see while working on the page
closed: 2026-12-30
because: answered
decision: build
outcome: Yes, with a class that helps. A script in the live preview takes parts of the page away until it has the smallest one that is too wide by itself, and then tries classes on it, before the browser draws anything. Of 6,007 public pages 976, in 163 projects, move sideways on a phone. It says why for each of them, for 967 with a class that it has tried, and nothing for the 4,527 that fit (#276).
reopen: Somebody gets a hint in a page that fits, or a class that doesn't help.
---

## Measured

[A page that says why it is wider than the phone](../data/widehint-2026-12-30.md) (S415):

- **All 976 pages in 163 projects that move sideways on a phone get a hint,** and 967 of them a class that helps. In 475 it is `flex-wrap`. None of the 4,527 pages that fit gets one.
- **Random pages in four browsers:** in Chrome, Edge, Firefox and Safari a test did what 16,213 hints said, on 2,600 pages. None was wrong, and none left the page other than it was.
- **On a phone** the message was there after 2.4 seconds (iPhone, Safari 26.2) and 2.5 (Android, Chrome 133), both emulated.
- **It takes 0.04 seconds** in the middle, 0.19 on a processor that is four times slower, and never much more than half a second. After that everything is where it was, also in Firefox and Safari, which keep some of what was tried.

## Reported

- Firefox marks the elements that make a box scroll in its developer tools, and says nothing about what helps (S413). Lighthouse compared the two widths until version 11 and named no element. Its newer versions don't look any more (S414).
- 13,156 merged pull requests in projects in Go have the words "horizontal overflow" (S411). A page that has to be moved sideways fails the rules for accessible pages at the level AA (S408).

## Opinion

**Build it,** which is done. Nearly one project in four has such a page, and its author doesn't see it on a computer. Whoever opens the page on a phone sees that something is off. The hint saves the search for the element, which can be any of some hundred, and a phone has no developer tools of its own.

It only helps those who use the live preview and look at the page on a phone or in a narrow window. For the others there is nothing yet: `go4wind check` runs without a browser, and can't know how wide a text is.
