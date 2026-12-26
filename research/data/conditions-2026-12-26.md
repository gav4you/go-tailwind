# Classes under a condition that never show

Measured on 26 December 2026, for Q111. A class that is there under a condition has to win against those that are always there. This one doesn't, so the open tab looks like all others:

```templ
<a class={ "border-b-2 border-transparent", templ.KV("border-blue-600", isOpen) }>
```

**In 47 of 949 public Go projects a class under a condition never shows, in 128 places: the open tab, the current page in a menu, a field with an error. `go4wind check` now says so.**

## Why it loses

Of two classes for the same thing, the one that comes later in the stylesheet wins. Both versions of Tailwind sort such classes by property and then by name, and so the colors come in the order of the alphabet: `border-blue-600` before `border-transparent`, `text-foreground` before `text-muted-foreground`, `cursor-not-allowed` before `cursor-pointer`. The order in the list doesn't matter, and no error or warning tells the author.

## How often

All 1,020 stylesheets of the 949 projects, versions 3 and 4 together. 34 can't be built because of an error of their own.

| | |
| --- | ---: |
| Elements with a class under a condition | 5,490 |
| … that also have classes that are always there | 4,899 |
| Places where a class under a condition has no effect | 128, in 47 projects |
| … with version 4 | 101, in 36 projects |
| … with version 3 | 27, in 11 projects |

Moving to version 4 changes little here. Compiled with it, 17 elements in the projects with version 3 have such a class, where 21 have one now. Only one of the 17 is new, and some of these projects don't build with version 4 as they are. Most in one project are 18. 96 of the 128 places are in templ files, 12 in `.tsx`, 8 in Svelte and 7 in HTML.

| For | Places | Most frequent |
| --- | ---: | --- |
| The color of the text | 43 | `text-foreground` against `text-muted-foreground` (24, in 3 projects): the current page in a menu |
| The background | 27 | `bg-red-50` against `bg-white`: a field with an error |
| The color of the border | 20 | `border-blue-600` or `border-primary` against `border-transparent`: the open tab |
| The pointer | 10 | `cursor-not-allowed` against `cursor-pointer` (9, in 7 projects): a button that is off |
| Rings and shadows | 9 | `ring-red-500` against `ring-slate-300`: a field with an error |
| The weight of the text | 7 | `font-bold` against `font-medium` |
| Others | 12 | `gap-0` against `gap-2` (6, in one project), `inline-block` against `flex` |

I read all of them in the source, and none is wrong: the class can never have an effect there.

**Is it right?** 98 different elements were opened in Chromium with the CSS of the real Tailwind, with the class, without it, and without the classes that win. In none of the 98 does the class change anything that shows. In 93 it does once the winner is gone. In the other five the page can't tell: two colors come from another file, for two the browser's own style for a button is the same, and one is only for a checkbox.

**What it costs:** less than 1% more processor time for a check, on 79 stylesheets, every thirteenth, with the shortest of three runs.

## What is left out

- Functions that merge classes, such as `twMerge` and `cn`, and all functions of a project's own that can do so. In one project that leaves out six places that would be right.
- Components (`<Button class=…>`) and fields (`Class: "…"`), because they can merge what they get.
- A class that another condition adds or takes away, such as `{ "bg-white": !isOpen }`.
- Variables that something else than `class={ x }` uses.
- Two strings on one element that are both always there, as in `clsx("border-transparent", "border-blue-600")`. A trial with them found no other place in any of the projects.

## What others do

Tailwind's documentation says to put both classes under the condition: `gridLayout ? "grid" : "flex"`. No tool that I tried says so where it is missing. These are the usual ways to write it in JSX, with one that is always there for comparison:

| | go4wind check | oxlint-tailwindcss 1.18.0 | eslint-plugin-better-tailwindcss 4.12.0 | tailwind-lint 0.17.3, the rules of the editor extension |
| --- | --- | --- | --- | --- |
| `clsx("border-transparent", on && "border-blue-600")` | yes | no | no | no |
| `clsx("border-transparent", { "border-blue-600": on })` | yes | no | no | no |
| `` `border-transparent ${on ? "border-blue-600" : ""}` `` | yes | no | no | no |
| `"border-transparent border-blue-600"` | yes | yes | yes | yes |

Projects find it by eye, one at a time. One fixed its list of threads in December 2026: "A static transparent border stacked on the active one wins in the built CSS, and the active thread looks like every other." Another fixed the tabs of its whole app in November: "Tailwind orders same-property utilities itself, so the resting tokens won".
