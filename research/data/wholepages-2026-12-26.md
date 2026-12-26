# Whole pages, put together from the components of templ

Measured on 26 December 2026, for Q130 and Q131, and used for [Q125](sticky-2026-12-26.md) and [Q126](phonewidth-2026-12-26.md). A file with a component doesn't say what is around it on the page, nor which classes it gets there. `go4wind check` looked at one file at a time, as the other tools for classes do that I know. This is about what one sees when the components are put together:

```templ
templ Button(class string) {
	<button class={ "rounded bg-zinc-900 text-white", class }>{ children... }</button>
}

templ Delete() {
	@Button("bg-red-600") { Delete }
}
```

`bg-red-600` has no effect, because `bg-zinc-900` comes later in Tailwind's CSS. The button is black. Each of the two components is right on its own.

**With whole pages, `go4wind check` finds 323 more places in 77 of 949 public Go projects. A browser was asked about all 321 different messages, and has no other opinion on any of them.** It needs no build for it and runs none of the project's code.

## How a page is put together

A reader for templ takes the elements, conditions, loops and calls out of a file, and Go's own parser reads the code between them. What depends on nothing but the code is worked out: constants, structs, maps, functions with a `switch`, `templ.KV`, `strings.Join`, `fmt.Sprintf`, the attributes in `{ attrs... }`, and components that are passed as children or parameters. What isn't known, such as the name of a user, stays open. A component that no other one calls is a page.

| In 973 folders of public Go projects | |
| --- | ---: |
| Projects with templ | 776 |
| Files | 19,709 |
| Components | 49,950 |
| Pieces of Go code in them, about | 358,000 |
| Of these, pieces that can't be read, all four broken in the file itself | 4 |
| Class attributes in all the pages | 785,663 |
| Of these, not wholly known | 153,180 (19.5%) |

One in five class attributes has a part that depends on data or on code outside of templ. The rules say nothing about an element then, unless they hold for each value.

For the two questions with a browser, a trial also put together what Go code does, as in `layouts.Base(pages.Home(user))`. With these there are 8,497 whole pages, from `<html>` to `</html>`, in 796 projects. The check itself doesn't do that yet.

## What the check finds with them

All 1,020 stylesheets of 949 projects, with the check before and after:

| The rule | More places | Projects |
| --- | ---: | ---: |
| A text with `truncate` or `line-clamp-*` that never gets cut off | 113 | 39 |
| **A class that a page gives to a component, and that has no effect there** | 85 | 12 |
| Two classes that contradict each other | 71 | 19 |
| An element that shows nothing when the keyboard is at it | 36 | 23 |
| A form field with a border or ring that isn't there | 9 | 3 |
| Something that only shows under a mouse, and that nobody can open on a phone | 9 | 7 |
| **All** | **323** | **77** |

- 56 of the 85 classes are in one project. Of the 77 projects, 34 have one more place, the middle one has two, and the most has 62.
- One message is gone, and rightly: the radio button that it was about is in a label that shows the focus.
- Of the 1,020 stylesheets 570 now have at least one problem, 552 did before.

## Is it right?

- **A browser:** 545 pages with the 321 different messages were laid out in Chromium 159, in a light and a dark theme, with the mouse over the element and with the keyboard at it. 165 classes change nothing when they are taken away, 111 texts are not cut off, 36 elements look the same with the focus, and 9 only show under a mouse. No other answer on any.
- **By eye:** I read 166 of them in the projects' code. Nine were wrong or of no use in an earlier state. Their causes are corrected.
- **Pages in pieces:** a test cuts random pages into components at random places, with classes as parameters, constants, fields and functions. The check has to say the same about them as about the page in plain HTML. It does in all of 48,000 comparisons, with 44,500 components and 14,300 problems. Before it was finished, this test found 11 differences in 800 pages.
- **Broken files:** about two million random files, made from pieces of templ, found four ways to crash the reader. They are corrected.

## Classes that a page gives to a component (Q130)

| | Elements | Projects |
| --- | ---: | ---: |
| Get classes from outside of their component | 7,618 | 201 |
| With a function such as `twMerge`, which takes away what loses | 4,274 | 77 |
| Without | 3,344 | 153 |
| Classes that have no effect there | 85 | 12 |

In three quarters of the projects with templ no page gives a class to a component. Of those where one does and nothing merges them, **one in 13 has a class that does nothing.** Typical ones: a badge that should be smaller (`px-1.5` next to `px-2`), a card with other corners (`rounded-[10px]` next to `rounded-xl`), a skeleton that should be round (`rounded-full` next to `rounded-md`), and an icon with another size (`h-16` next to `h-8`).

It is luck whether it works: `px-3` wins against `px-2`, and `px-1.5` loses, because Tailwind 4 sorts these classes by number. So a component can be fine for months, until a page asks for something smaller.

## Long texts (Q131)

`truncate` puts dots at the end of a text that is too long. In a flex row this often does nothing, because the text pushes the row wider. The browser found 386 such texts in the pages of 87 projects, with a long word in place of each text. How many of them does the check name?

| | Texts | Projects |
| --- | ---: | ---: |
| One file at a time | 58 | 29 |
| Whole pages | 137 | 49 |

34 of the other 249 are texts that never change, such as the word on a button. The check leaves them out on purpose. The other 215 mostly have something around them that it doesn't know for sure: a component from a library, a class from the project's own CSS, or one that depends on data.

## What it costs

| | Before | After |
| --- | ---: | ---: |
| Waiting time, the middle of 51 stylesheets | 0.106 s | 0.111 s |
| Time of the processor, Tailwind 3 | 1 | 1.04 |
| Time of the processor, Tailwind 4 | 1 | 1.07 |
| Waiting time in a project with 135 templ files | 2.6 s | 3.9 s |

## What is still missing

- **Pages that Go code puts together,** as in `layouts.Base(pages.Home(user))`. What is around the page isn't known then.
- **Projects that give Tailwind only the generated Go files.** The check looks at the files that Tailwind reads, and so it doesn't see the templ files there.
- **Go's own templates** (`html/template`), where pages are put together by name at run time, and gomponents.
