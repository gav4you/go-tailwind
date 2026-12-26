# Classes that contradict each other in one list

Measured on 25 December 2026, for Q13 and Q110. Of two classes for the same thing, the one that comes later in the stylesheet wins, wherever they are in the list. So this text is white, and shows no gradient:

```html
<h1 class="text-white bg-clip-text text-transparent">
```

**One list in 350 has a class without any effect, and most do no harm. In 44 of 949 public Go projects the class that was written last is the one that loses. There the page looks different from what its author wrote, and `go4wind check` now says so.**

## How often

All 1,020 stylesheets of the 949 projects, versions 3 and 4 together. 34 can't be built because of an error of their own. Counted are the classes that are always on an element together: those in one list, without code between them. What the order of the stylesheet decides comes from `go4windmerge`.

| | |
| --- | ---: |
| Lists with two classes or more | 395,759 |
| … with a class that has no effect because of others in it | 1,114, in 167 projects |
| … the same without copies of a file in two stylesheets | 1,050 |

90 of these are in 5 projects and have more than two such classes: lists of all colors or sizes, from which a script chooses, or that make Tailwind write them. In the others:

| Kind | Pairs | Projects | Most frequent |
| --- | ---: | ---: | --- |
| The wider name next to the exact one, both for the same | 162 | 41 | `outline` and `outline-2`, `shadow` and `shadow-lg` |
| With `hidden` or another class that scripts add and take away | 148 | 56 | `flex` and `hidden` |
| A component of a plugin and a class | 43 | 9 | `card-title` and `text-lg` |
| Others | 646 | 105 | `size-4` and `size-4.5` (256, in one project), `block` and `flex` |

So a rule that reports every contradiction is right each time and useful in few cases. This is what the editor extension and the plugins for ESLint and oxlint do.

## Which ones matter

An author expects that the last class wins, as in CSS itself. Where it does, the page looks as they meant it. So the check reports a class only when it was written after all of the classes that win against it, and when nothing is left of what it sets. `hidden` is reported in any place, because nobody writes it for no reason.

That leaves **130 places in 44 projects**. 26 are on one test page that shows every class. I read all of them, and none is wrong. Examples:

| In the list | What one sees |
| --- | --- |
| `text-white … bg-clip-text text-transparent`, 3 places | White text and no gradient |
| `bg-slate-900/80 … bg-emerald-950/10`, 8 places in one project | The old background |
| `mt-2 … -mt-4` | The element stands lower than it was moved to |
| `text-gray-500 text-amber-600` | Gray and not amber |
| `items-start … items-center` | At the top and not in the middle |
| `h-9 w-full … w-auto` | The full width |
| `text-lg … text-[2.15rem]`, version 3 | The small text |
| `inline-block hidden`, version 4 | A button that only some users should see shows for all |

**Is it right?** For 118 of them a page with the element was opened in Chromium, with and without the class. In none of the 118 does the class change anything that shows. 88 of the classes have an effect once the winner is gone. The other 30 need something that the test page does not have, such as a parent with a height.

**What it costs:** 5 milliseconds of processor time for the median project with version 3, where a check took 72, and 3 for one with version 4, where it took 297. That was measured on 79 stylesheets, every thirteenth, with the shortest of three runs.

## What `hidden` no longer hides

Tailwind 4 sorts the classes for `display` by the alphabet, and version 3 had `hidden` last. Computed in Chromium with the CSS of both versions:

| Class list | Tailwind 3 | Tailwind 4 |
| --- | --- | --- |
| `hidden` with `block`, `flex`, `grid`, `flow-root` or `contents` | hidden | hidden |
| `hidden` with `inline`, `inline-block`, `inline-flex`, `inline-grid`, `table`, `table-cell` or `list-item` | hidden | **shown** |
| `hidden!` with `inline-flex` | | hidden |
| The attribute `hidden` with `inline-flex` | shown | hidden |

So the attribute, which Tailwind's maintainers recommend, works in version 4 and not in version 3.

| Public Go projects | Tailwind 4 | Tailwind 3 |
| --- | ---: | ---: |
| Folders looked at | 422 | 551 |
| … where a script adds, takes away or toggles `hidden` | 131 | 83 |
| … the number of such places | 1,581 | 828 |
| … of which the element could not be found | 640 | 358 |
| Projects where an element with `hidden` shows, or would after moving to version 4 | 2 | 3 |

In the two projects with version 4 the classes are next to each other in the list, so the check finds them. A third one works around it with `[&.hidden]:hidden`. In the three with version 3, two have `hidden inline-flex` in a list, and in one a script toggles `hidden` on an element with `inline`.

It is a well-known trap, and rare in Go projects. The reason may be that `flex` and `grid`, with which it still works, are what most elements have.

## What it does not find

- **Classes that come together at run time,** such as those of a component and those that a page passes to it. That is what `Merge` is for (Q16).
- **Scripts that add a class.** 998 of the 2,409 places with `hidden` name no element that can be found by reading the code.
- **Lists with more than two classes without effect.** Those are lists to choose from.
