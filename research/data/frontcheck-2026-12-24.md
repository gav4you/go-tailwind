# `go4wind check` on pages in React, Vue, Svelte and Astro

Measured on 24 December 2026, for Q84. Four of five new Go projects with Tailwind have a front end in JavaScript ([growth](growth-2026-12-24.md)). `go4wind check` was made for templ, Go and HTML. Is it of use there too?

**Yes.** It finds mistakes in 4 of 10 such projects, nearly every report is right, and hardly any project has something else that would tell.

## What it finds

Of the 1,020 stylesheets of public Go projects, 102 belong to pages that are mostly React (78), Svelte (13), Astro (6) or Vue (5). 14 can't be checked here, because the packages from npm are missing. Of the other 88, from 69 projects, 47 have no report. The other 41, from 28 projects, have 1,009 places with 216 different names:

| What is wrong | Names | Places | Projects | Example |
| --- | ---: | ---: | ---: | --- |
| The theme lacks the color or shade | 128 | 696 | 16 | `text-black-500`, `bg-accent-hover` |
| Typing mistakes, and names from elsewhere | 36 | 165 | 14 | `text-md`, `spacey-6`, `py-0.2` |
| The plugin for animations isn't loaded | 29 | 96 | 8 | `animate-in` in components from shadcn |
| Tailwind 3 syntax that does nothing in Tailwind 4 | 17 | 29 | 6 | `w-[--sidebar-width]`, `bg-opacity-50` |
| Names from daisyUI 4 | 3 | 17 | 2 | `input-bordered` |
| Unknown variants | 3 | 6 | 2 | `data-[state=open]hover:flex` |

One project alone has 525 of the places. Its theme lacks the shades that its pages use.

I read 45 of the names, drawn at random, and later all 84 of the comparison below. One is wrong. The false alarm came from a type in TypeScript:

```ts
const VARIANT_CLASS: Record<Exclude<Variant, 'table-rows'>, string> = { card: 'h-24', … }
```

The check read the type and not the classes after it. #130 turns that around. In the 1,020 stylesheets this one report is gone, and nothing else changes.

## What such projects have instead

Hardly anything. 97 of the 102 stylesheets have a `package.json`. 41 of these name ESLint, and 2 (of the same project) name a plugin that can report unknown classes. In all of GitHub, about 4.8 million files called `package.json` name `tailwindcss`. 19,200 name `eslint-plugin-tailwindcss`, and 2,484 name the newer `eslint-plugin-better-tailwindcss`.

## Compared with the newer plugin

`eslint-plugin-better-tailwindcss` 4.12.0 has the rule `no-unknown-classes`, and it works with Tailwind 3 and 4 alike. I ran it on the same 88 projects, with the stylesheet as `entryPoint`, `detectComponentClasses` turned on, and the parsers for TypeScript, Svelte, Vue and Astro. 12 didn't run without their packages. 21 have several stylesheets with Tailwind, and there one has to set up the rule for each. For the 55 others:

| | `go4wind check` | The plugin |
| --- | ---: | ---: |
| Projects without a report | 34 | 10 |
| Different names, added up over the projects | 84 | 1,973 |
| … that both report | 69 | 69 |
| … that only one of them reports | 15 | 1,904 |
| Time for a project, in the middle | 0.13 s | 3.3 s |

- **The 1,904** are mostly right classes. 1,725 have CSS in the project: in the `<style>` of a component (825), in another CSS file (820) or in the stylesheet itself (80). I read each of the other 179. Most are names for scripts and tests, or parts of a group that `go4wind check` reports by its first name, as in `animate-in fade-in`. **Four names are mistakes that `go4wind check` keeps to itself**: `text-link` and `ring-border/50`, whose colors the theme lacks, `flMex`, and `origin-top-center`. The last one is a slip in shadcn's own navigation menu, so 10 of the 55 have it.
- **The 15** do get CSS, but with a value that browsers skip, as in `grid-cols-[280px,minmax(0,1fr)]` or `w-[--sidebar-width]` with Tailwind 4. The plugin doesn't look at that.
- **All 84** are right, as far as I can tell from reading them.

The plugin does more than this: it runs in the editor while one types, it sorts and shortens class lists, and it has [a rule against some classes](rules-2026-12-24.md). Who has ESLint set up and few classes of their own is well served with it.

## What this doesn't show

- **Front ends without Go.** All these projects have a `go.mod`.
- **Mistakes that neither of the two finds,** such as a class in a string that neither reads. For that, wrong classes were [put into 800 projects](misses-2026-12-24.md): of 389 in `.tsx` files, `go4wind check` found 383.
