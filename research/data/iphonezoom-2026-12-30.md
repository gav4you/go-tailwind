# Fields at which an iPhone zooms in

Measured on 30 December 2026, for Q136, with [#296](https://github.com/gav4you/go4wind/pull/296). When someone taps a field on an iPhone, Safari makes the whole page larger if the text of the field has less than 16 pixels, and it leaves the page like that. A page that fits the phone can then be moved to the side, until the person makes it smaller again with two fingers.

**225 of 492 public Go projects with a field have such a one. No computer shows it, and no other phone. In development the page says so now, with the class that helps.**

## How often

The same 6,007 whole pages of 796 projects as for [the hint about the width](widehint-2026-12-30.md), put together from their templ components, with the CSS that `go4wind` builds. Chromium 159 showed them as a phone with 390 pixels does, with what the CSS has only for iPhones, and each field had the focus when its text was measured.

| | Fields | Pages | Projects |
| --- | ---: | ---: | ---: |
| To write in or to choose from | 13,817 | 3,186 | 492 |
| **With less than 16 pixels, on a page that a phone may make larger** | **7,497** | **1,663** | **225** |
| Of these, between 14.6 and 16 pixels, which newer iPhones leave alone | 303 | 79 | 10 |
| On a page that forbids it | 17 | 12 | 5 |
| Kept at 16 pixels on purpose, mostly with `text-base md:text-sm` | 1,024 | | 59 |

- **In 99 of the 225 projects it is each field.**
- **The usual size is 14 pixels,** in 4,017 of the 7,497. Next are the 13.3 that a browser has by itself, 13 and 12.
- **138 projects** have `text-sm`, `text-xs` or the like on the field itself. The others have it from a class of their own, from daisyUI or from what is around the field.
- **Of the 59 projects that keep fields at 16 pixels, 28 have others that are smaller.** Most got the first ones with a component of templUI or shadcn/ui, and wrote the others by themselves.

## What Safari does

This part is from the source of WebKit and from what people report. [A program](../phones/zoom/main.go) that taps 40 kinds of fields in the simulator of an iPhone is ready, but GitHub had no free Mac for it on that day.

[WebKit](https://github.com/WebKit/WebKit/blob/main/Source/WebKit/UIProcess/API/ios/WKWebViewIOS.mm) has it in a few lines: it takes 16 for the "standard" size, divides it by the size of the text, and makes the page that much larger, as far as the page allows. It only does so on phones, not on an iPad. It goes back by itself when the address changes without a new page, as after signing in.

Since [November 2026](https://github.com/WebKit/WebKit/commit/b2bcd4fa11f8) it leaves out what would be less than a tenth, because "even a slight zoom causes horizontal overflow on responsive pages". So 15 pixels will do on newer iPhones. The 14 of `text-sm` will not.

## What people do about it

They repair it, one project after the other. [4,631 merged pull requests](https://github.com/search?q=iOS+zoom+in%3Atitle+is%3Apr+is%3Amerged&type=pullrequests) on GitHub have "iOS" and "zoom" in their title, 100 of them in repositories that are mostly Go. 1,927 are from the last three months. Of the 1,000 newest at least 552 are about fields, by the other words in the title, and the rest is about photos, maps and the like. For example:

- "On iOS Safari, focusing most text fields zooms the page in", and "it stays zoomed after the field loses focus" ([Pad](https://github.com/PerpetualSoftware/pad/issues/2508), November 2026).
- "iOS Safari zooms in on any text field whose font size is under 16px" ([Household](https://github.com/oandrz/Household/pull/119), December 2026).
- templUI, [shadcn/ui](https://github.com/shadcn-ui/ui/pull/6828), [Nuxt UI](https://github.com/nuxt/ui/pull/6040) and [daisyUI](https://github.com/saadeghi/daisyui/blob/master/packages/daisyui/src/components/input.css) have changed their fields for it. daisyUI has it for `input` and `textarea`, and not for `select`: 456 of the 7,497 fields are such, in 29 projects.
- Two projects wrote a rule for ESLint so that it doesn't come back ([one](https://github.com/hugoogb/f1-tracker/pull/48), [the other](https://github.com/rmartz/personal-budget/pull/1194)).
- Vercel's rules for interfaces have it as a must ([source](https://github.com/vercel-labs/web-interface-guidelines/blob/main/AGENTS.md)).

## What the page says

When someone taps such a field, in a window that is narrower than 640 pixels:

    On an iPhone the page gets larger when someone taps this field, and stays so, because its text has 14 pixels and not 16:

    <input name="email" class="w-full border text-sm">

    With "text-base md:text-sm" in place of "text-sm" it stays as it is.

It says so on each phone, and in Chrome on a computer while it acts as a phone. It says nothing if the page forbids zooming, or if the CSS has a size for the field that is only for iPhones. Every other browser passes over that, so the script looks for it in the stylesheets.

## Why not in go4wind check

It would be the most frequent message by far: 7,497 fields in more than a quarter of all projects, many of them in tools for a desk that nobody opens on a phone. Of the rules that the check has, the largest finds something in one project of twelve. A build that fails for this would make people turn the check off. Those projects that keep other fields at 16 pixels have shown that they care, and for these it may be worth it (Q138).

Of other tools, the audit [squirrelscan](https://github.com/squirrelscan/squirrelscan/issues/708) has such a rule since October 2026. It opens the page in a browser. Lighthouse and axe have none.
