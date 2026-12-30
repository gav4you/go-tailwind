# Pages that are wider than a phone

Measured on 26 December 2026, for Q126. On a phone one scrolls down. When something on the page is wider than the screen, the whole page also moves sideways, and text or buttons are off the screen. On the author's computer it looks right.

**163 of 716 public Go projects have such a page. Hardly ever is it a class with a fixed width, and mostly a row of links or buttons that doesn't wrap.** Whether such a row fits depends on the letters in it, so only a browser can tell.

## How often

The pages are [put together from the components](wholepages-2026-12-26.md) of 796 projects with templ, with the stylesheet that `go4wind` builds. Chromium 159 laid out 6,007 whole pages, 390 pixels wide. 5,617 of them, of 716 projects, have the tag `<meta name="viewport">`, so they are meant for phones:

| | Pages | Projects |
| --- | ---: | ---: |
| **The page moves sideways** | 978 | 163 (23%) |
| By more than 20 pixels | 812 | 142 |
| By more than the width of the phone | 205 | |
| Every component of the page is known, so nothing can be missing that would help | 595 | 117 |
| Something sticks out, but the page has `overflow-x-hidden` or the like, so nobody gets to it | 109 | 12 |

Half of the 978 are more than 122 pixels too wide.

## Why

The first element that sticks out, 232 places in 150 projects:

| It is in | Places | Projects |
| --- | ---: | ---: |
| A flex row that doesn't wrap, such as the links of a menu | 125 | 96 |
| A table | 36 | 19 |
| A grid, whose columns are as wide as the longest word | 15 | 14 |
| An element with a fixed width, such as `w-[1350px]` or `min-w-[40rem]` | 15 | 9 |
| An element with `absolute` | 5 | 5 |
| Something else, such as a long word in a heading | 36 | 30 |

## Can `go4wind check` find them?

**No.** It knows the classes and what is around them, but not how wide a text is. A rule for `w-[600px]` without `max-w-full` could be sure, and would help in nine projects of 949. For the other 154 it would have to guess, or to report each row without `flex-wrap`.

**A browser can,** and there is one while people develop: the page that is open on their phone, with [live reload](../../docs/go.md#serve-it-from-a-go-web-app). A script on it can compare the width of the page with that of the screen, and name the element. That is Q132.

## What others say

- The [rules for accessible pages](https://github.com/w3c/wcag/blob/main/guidelines/sc/21/reflow.html) ask for it at the level AA: no scrolling in two directions on a screen 320 pixels wide, except for what needs it, such as maps, games and tables.
- One of the projects with templ went through its own pages with a browser on seven widths and opened an issue for each find: its [settings](https://github.com/sydlexius/stillwater/issues/2408) are up to 539 pixels too wide on phones, because `align-items` isn't set back where the row becomes a column.
- On GitHub 13,156 merged pull requests in repositories that are mostly Go have the words "horizontal overflow".
