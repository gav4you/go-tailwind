---
id: 67
question: Could go4wind run in the browser, for a page where people try it?
status: closed
reach: 3
impact: 2
effort: 3
from: Tailwind has a page to try it in the browser, and go4wind is pure Go
opened: 2026-12-24
closed: 2026-12-24
because: answered
decision: wait
outcome: Yes, it does already, without a change. It starts in a tenth of a second and makes the same rules as Tailwind's own script. But it is 3 MB to download, so it is only good for a page that shows go4wind to people. That page makes sense when 1.0.0 can be installed.
reopen: Version 1.0.0 is out, or somebody wants to build styles in Go code that runs in the browser.
---

## Measured

[data/browser-2026-12-24.md](../data/browser-2026-12-24.md#go4wind-itself-in-the-browser) (S103):

- A program of 25 lines runs `go4wind.BuildText` in Chromium. It has 3.1 MB with brotli, starts in 0.11 seconds and builds a page in 10 to 60 ms.
- For the classes of 24 projects it makes the same rules as Tailwind's script for the browser (S245), side by side in the same page.
- 15 of 950 projects have Go code for the browser.

## Reported

- Tailwind's scanner needs shared memory in the browser, which most pages don't have. A build without it is still open (S235). go4wind doesn't have that problem.

## Opinion

**Wait** for version 1.0.0. Then a page where people type a class or a theme and see that go4wind and Tailwind agree is the shortest proof there is, because nobody has to install anything. It is an hour of work, and somebody has to turn on GitHub Pages for the repository. For real use in a visitor's browser Tailwind's script is better: it is sixty times smaller.
