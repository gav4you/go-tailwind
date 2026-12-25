# Does go4wind check suggest the right class for a wrong one?

Measured on 25 December 2026, for Q92. `go4wind check` names a class to write in place of a wrong one. Whether its reports are right was looked at before (Q32, Q45, Q88), but not whether these suggestions are. A wrong one does harm, because the message sounds sure: whoever takes it over gets a page that looks different from what they meant, and no further message.

**Of 707 different suggestions, 46 were for another thing than the name says. They are corrected, and none of the 717 suggestions that are left is known to be wrong.**

## What was read

`go4wind check` ran over 1,021 stylesheets of 949 Go projects and 225 stylesheets of [147 projects in Ruby, Rust, Elixir and Python](languages-outside-go-2026-12-25.md). It made 4,104 suggestions in 394 of the projects. The same name with the same suggestion was counted once, which leaves 707. Each was read by hand, and where the name alone did not say what was meant, the line it stands in too. "Wrong" means that no suggestion for the name does what the name says.

So the count is a judgement by one reader. What the authors themselves wrote in place of a wrong class says less than one would think, see [below](#what-the-authors-wrote).

## What was wrong

145 of the 4,104 suggestions, in 57 projects:

| | Suggested before | Names | Projects | Suggested now |
| --- | --- | ---: | ---: | --- |
| A size that only another utility has: `min-w-sm`, `max-w-screen` | `max-w-sm`, `max-h-screen` | 7 | 16 | `min-w-[24rem]`, `max-w-[100vw]` |
| A breakpoint that the theme lacks: `xs:block`, `3xl:flex` | `max-sm:block`, `2xl:flex` | 3 | 10 | nothing, but the reason: "the theme has no breakpoint "xs"" |
| A number that does not exist: `flex-0`, `scale-1`, `w-800` | `flex-1`, `scale-0`, `w-96` | 7 | 10 | `flex-none`, `scale-100`, `w-[800px]` |
| A fraction, cut off at its first digit: `py-1/2`, `min-h-1/2` | `py-1`, `min-h-1` | 8 | 7 | `py-0.5` or `py-[50%]`, `min-h-[50%]` |
| A word close to another one: `text-m`, `placeholder:black` | `text-sm`, `placeholder:block` | 8 | 7 | `text-base`, `placeholder:text-black` |
| A name of Bootstrap or Tachyons: `g-6`, `mv-4`, `col-md-6` | `h-6`, `m-4`, `md:col-6` | 7 | 6 | `gap-6`, `my-4`, `md:col-span-6` |
| A side or "none": `inset-r-0`, `border-x-none` | `inset-x-0`, `border-none` | 6 | 6 | `right-0`, `border-x-0` |

- **Two did the opposite of what was meant.** `min-w-sm` makes a box at least 24rem wide, and `max-w-sm` at most. `hidden xs:block` shows something from a small width up, and `hidden max-sm:block` only below it. Of 18 places in Go projects with `xs:`, 10 mean "from there up", 2 mean the smallest screens, and with the rest it makes no difference or can't be told. So there is no right class to suggest, and the message says what the theme lacks.
- **Most of them come from one idea:** the nearest name by its letters. It works for typing errors, which most mistakes are, and fails for names that somebody knows from another framework, or takes for granted because a sister of the class has the value.

## What else came out of it

- **A color with an opacity in Tailwind 3.** 211 reports were about names such as `bg-primary/90` in projects whose config has the color as `var(--primary)`. Tailwind 3 makes no CSS for those. The suggestion was `bg-primary`, which is right and does not say why. The message now names the reason, `has no CSS, because its color is "var(--primary)", without <alpha-value>`, and the documentation shows how to write the color.
- **A color without what it is for.** Eight names such as `dark:zinc-300` had no suggestion. They get `dark:text-zinc-300`, `dark:bg-zinc-300` and `dark:border-zinc-300` now.
- **13 false alarms are gone,** for texts that only look like classes, such as `openai:gpt-5.4`, `d-8841` and `@active,`. One is left in Go projects, in a script in Python.
- **14 mistakes are found that were not before,** such as `resize-vertical` and `col-lg-8`.

## What the authors wrote

For [another question](check-2026-12-24.md) 532 mistakes were followed through the later versions of the same projects. The authors put another class in the same place for 15 of them. 3 of these are what `go4wind check` suggests now, and 2 were before (`max-w-128` became `max-w-lg`). The other 12 are choices of another kind: a different color, another size, `top-full` for `botton-full`. So there are too few corrections to measure the suggestions with.

## What was checked

- The version before is commit `075e9b7`. All projects ran through both versions, and each of the 432 reports that differ was compared by hand. That showed two real mistakes that the new version had lost, `bg-gray-25` and `inset-shadow-xxs`, because the suggested class stands next to them. They are reported again.
- All suggestions whose class starts otherwise than the name were read once more, because most of the wrong ones were of that kind.
- 70 new cases in the tests, for Tailwind 3 and 4, and 40 seconds of random names, each with the check that a suggested class exists.
