# Weaknesses that were reported in the packages go4wind is ported from

go4wind is a port of Tailwind and of what Tailwind needs: PostCSS and its parser for selectors, cssnano, SVGO, browserslist, the packages for file patterns, lightningcss and other crates. When somebody finds a weakness in one of them, it could be in the port too. So each report was tried on it. Measured on 2026-12-24 with main at 2f62ccb and 64e38a0, on 4 cores.

## What was reported

npm was asked about all versions of 109 packages (S277). 21 of them have reports, 109 in all, and Tailwind itself has none. RustSec has 1,084 crates with reports, and none of those that go4wind is ported from: cssparser, lightningcss, parcel_selectors, ignore, globset, walkdir and fast-glob (S278).

| Packages | Reports | What it is about | In go4wind |
|---|---:|---|---|
| vite | 31 | Its server for development gives out files, or runs what a website sends | Not ported |
| picomatch, micromatch, braces, brace-expansion, minimatch, glob-parent | 27 | A pattern for files takes forever, or all memory | **Here too**, see below |
| lodash, lodash.merge | 12 | An object changes what all others have, and code gets into a template | Not ported: `go4wind` has some of the functions, not `template`, and its objects end with the config |
| css-what, domutils, nth-check | 12 | Deep or long selectors and documents, in the SVG images that SVGO reads | Doesn't happen |
| postcss | 7 | Long comments, a carriage return in a comment, the end of a `<style>` element in the result, and reading other files as source maps | Doesn't happen, and gives the same CSS as PostCSS does today |
| nanoid | 5 | Random names that repeat, or never come | Not ported |
| svgo | 4 | Entities that stand for gigabytes, and scripts that stay in an image | The first doesn't happen. Tailwind doesn't ask for scripts to go |
| postcss-selector-parser | 3 | Deep or long selectors | Doesn't happen |
| browserslist | 3 | Long questions, a list that never forgets, and a file with statistics | Doesn't happen: `-browsers` only takes names with versions |
| yaml | 2 | Deep lists | Not ported |
| normalize-url, colord, source-map-js | 3 | Long addresses and colors, and source maps in parts | Doesn't happen. `go4wind` never reads a source map |

"Doesn't happen" was tried with texts up to a million characters. The time grows with the length, and not with its square. A million levels of `:not(` take one second with Tailwind 3, and with Tailwind 4 more than 1,000 are an error. The slowest was a stylesheet with 40,000 lines of `@import url(…)`, which takes 6 seconds with Tailwind 3.

## Texts that strangers send to an app

`go4wind.BuildText` promises to hold against those. 72 texts of 100 KB, one for each way that was reported and made for Tailwind 4, took 0.17 seconds and 69 MB at most. Patterns for files do nothing there.

## Patterns for files in a project

These stand in `content` for Tailwind 3 and in `@source` for Tailwind 4. The project had a file with a name of 200 letters.

| Pattern | `go4wind` | Tailwind from npm |
|---|---:|---:|
| Tailwind 3, `*a` 5 times, then `b.html` | 0.04 s | 22 s |
| Tailwind 3, `*?` 5 times, then `b.html` | 0.04 s | 17 s |
| Tailwind 3, `{a,b}` 16 times | 20 s | 6 s |
| Tailwind 3, `+(a\|aa)` 2 times, then `b.html` | more than 40 s | 0.4 s |
| Tailwind 4, `{a,b}` 16 times | 1.5 s | 0.8 s |
| Tailwind 4, `{1..1000000}` | 22 s | 10 s |
| Tailwind 4, `{1..100}` 3 times | 23 s | 10 s |
| Both versions, `{a,b}` 40 times | all memory | all memory |

So both can be stopped by a pattern, each by other ones. Only the fourth line is a report that npm's packages have dealt with and go4wind has not: picomatch 2.3.2 takes such a pattern as plain text ([GHSA-c2c7-rcm5-vvqj](https://github.com/advisories/GHSA-c2c7-rcm5-vvqj)).

Nobody writes these by mistake. Of the patterns in 1,022 stylesheets and configs of public projects, none takes long. The [page on limits](../../docs/limits.md#projects-you-dont-trust) says that a project can use up all time and memory, as it can with Tailwind, and that somebody who builds projects of strangers should set limits, such as those of a container.

## A small difference on the way

If the input CSS for Tailwind 3 ends with `/*# sourceMappingURL=input.css.map */` and that file is there, as after a build with Sass, PostCSS writes a new source map next to the result and puts its name into that line. `go4wind` leaves the line as it was. No style depends on it, and none of the public projects has it.

## What this doesn't show

- Weaknesses that nobody has reported. For those there are the [random tests](../../NOTES.md#random-input-every-night), which run each night.
- The add-on `go4windjs`, which runs JavaScript. Its limits are on [the same page](../../docs/limits.md#projects-you-dont-trust).
