# Fields at which an iPhone zooms in

Measured on 30 December 2026, for Q136, with [#296](https://github.com/gav4you/go4wind/pull/296). When someone taps a field to write in on an iPhone, Safari makes the whole page larger if the text of the field has less than 16 pixels, and it leaves the page like that. A page that fits the phone can then be moved to the side, until the person makes it smaller again with two fingers.

**194 of 482 public Go projects with such a field have one where that happens. No computer shows it, and no other phone. In development the page says so now, with the class that helps.**

## How often

The same 6,007 whole pages of 796 projects as for [the hint about the width](widehint-2026-12-30.md), put together from their templ components, with the CSS that `go4wind` builds. Chromium 159 showed them as a phone with 390 pixels does, with what the CSS has only for iPhones, and each field had the focus when its text was measured.

| | Fields | Pages | Projects |
| --- | ---: | ---: | ---: |
| To write in | 10,979 | 3,007 | 482 |
| **With less than 16 pixels, on a page that a phone may make larger** | **5,444** | **1,430** | **194** |
| Of these, more than 14.5 pixels, which newer iPhones will leave alone | 265 | 78 | 9 |
| On a page that forbids it | 17 | 12 | 5 |
| Kept at 16 pixels on purpose, mostly with `text-base md:text-sm` | 983 | | 59 |

- **In 95 of the 194 projects it is each field.**
- **The usual size is 14 pixels,** in 2,732 of the 5,444. Next are 13, the 13.3 that a browser has by itself, and 12.
- **121 projects** have `text-sm`, `text-xs` or the like on the field itself. The others have it from a class of their own, from daisyUI or from what is around the field.
- **Of the 59 projects that keep fields at 16 pixels, 20 have others that are smaller.** Most got the first ones with a component of templUI or shadcn/ui, and wrote the others by themselves.

## What Safari does

[A program](../phones/zoom/main.go) taps a field on each of 41 pages in the simulators of two iPhones with iOS 26.2, an iPhone SE and one with a wider screen, on GitHub's Macs. It does so with [WebDriverAgent](https://github.com/appium/WebDriverAgent), because with Safari's own driver no field gets the focus there. On each phone it missed one of the 41, and on the others both did the same:

| What is tapped | How much larger the page gets |
| --- | --- |
| `text`, `password`, `email`, `number`, `search`, `tel`, `url`, `<textarea>`, `contenteditable`, and also `readonly`, with 12 pixels | 1.33 times |
| Text with 10, 13, 14, 14.5, 15 and 15.2 pixels | 1.60, 1.23, 1.14, 1.10, 1.07 and 1.05 times |
| Text with 15.9, 16 and 18 pixels | It stays as it is |
| **A `<select>`, a `date` and a `time`, with 12 pixels** | It stays as it is |
| Text that has 16 pixels only while the field has the focus, on all phones or only on iPhones | It stays as it is |
| 12 pixels, on a page with `maximum-scale=1` or `user-scalable=no` | It stays as it is |
| 12 pixels, on a page without the line for phones | More than 3 times, from 0.38 or 0.40 to 1.33 |

Four seconds after the field had lost the focus the page was still as large. When a script gives a field the focus and nobody taps, nothing happens.

[WebKit](https://github.com/WebKit/WebKit/blob/main/Source/WebKit/UIProcess/API/ios/WKWebViewIOS.mm) has it in a few lines: it takes 16 for the "standard" size, divides it by the size of the text, and makes the page that much larger, as far as the page allows. For a list or a date no keyboard comes up, and then it leaves the page alone as long as the whole field is on the screen. It only does all of that on phones, not on an iPad. It goes back by itself when the address changes without a new page, as after signing in.

Since [November 2026](https://github.com/WebKit/WebKit/commit/b2bcd4fa11f8) it leaves out what would be less than a tenth, because "even a slight zoom causes horizontal overflow on responsive pages". iOS 26.2 doesn't have that yet. Later 15 pixels will do, and the 14 of `text-sm` will not.

## What people do about it

They repair it, one project after the other. [4,631 merged pull requests](https://github.com/search?q=iOS+zoom+in%3Atitle+is%3Apr+is%3Amerged&type=pullrequests) on GitHub have "iOS" and "zoom" in their title, 100 of them in repositories that are mostly Go. 1,927 are from the last three months. Of the 1,000 newest at least 552 are about fields, by the other words in the title, and the rest is about photos, maps and the like. For example:

- "On iOS Safari, focusing most text fields zooms the page in", and "it stays zoomed after the field loses focus" ([Pad](https://github.com/PerpetualSoftware/pad/issues/2508), November 2026).
- "iOS Safari zooms in on any text field whose font size is under 16px" ([Household](https://github.com/oandrz/Household/pull/119), December 2026).
- templUI, [shadcn/ui](https://github.com/shadcn-ui/ui/pull/6828), [Nuxt UI](https://github.com/nuxt/ui/pull/6040) and [daisyUI](https://github.com/saadeghi/daisyui/blob/master/packages/daisyui/src/components/input.css) have changed their fields for it. daisyUI has it for `input` and `textarea` and not for `select`, and that is right.
- Two projects wrote a rule for ESLint so that it doesn't come back ([one](https://github.com/hugoogb/f1-tracker/pull/48), [the other](https://github.com/rmartz/personal-budget/pull/1194)).
- Vercel's rules for interfaces have it as a must ([source](https://github.com/vercel-labs/web-interface-guidelines/blob/main/AGENTS.md)).

## What the page says

When someone taps such a field, in a window that is narrower than 640 pixels:

    On an iPhone the page gets larger when someone taps this field, and stays so, because its text has 14 pixels and not 16:

    <input name="email" class="w-full border text-sm">

    With "text-base md:text-sm" in place of "text-sm" it stays as it is.

It says so on each phone, and in Chrome on a computer while it acts as a phone. It says nothing if the page forbids zooming, or if the CSS has a size for the field that is only for iPhones. Every other browser passes over that, so the script looks for it in the stylesheets.

In the simulators it said so at all 22 fields at which a page made for phones got larger. It also said so at five others: two lists, a date, a time, and 15.9 pixels. That is corrected since, and the numbers above are without these.

## Why not in go4wind check

It would be the most frequent message by far: 5,444 fields in a quarter of all projects, many of them in tools for a desk that nobody opens on a phone. Of the rules that the check has, the largest finds something in one project of twelve. A build that fails for this would make people turn the check off. Those projects that keep other fields at 16 pixels have shown that they care, and for these it may be worth it (Q138).

Of other tools, the audit [squirrelscan](https://github.com/squirrelscan/squirrelscan/issues/708) has such a rule since October 2026. It opens the page in a browser. Lighthouse and axe have none.
