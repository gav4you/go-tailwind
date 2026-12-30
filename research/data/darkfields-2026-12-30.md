# Lists and icons that nobody can see on a dark page

Measured on 30 December 2026, for Q137. Browsers draw some parts of a page themselves, such as the list of a `<select>` and the icon of a date field. Chrome and Edge do so for a light page, as long as nothing says `color-scheme: dark`. The text in such a list has the color of the field. So on a dark page this list has white text on white:

```html
<body class="bg-gray-950 text-white">
  <select class="rounded-md border bg-transparent">
```

**Of 29 public projects with such a field, 16 have `color-scheme` and 13 don't. In these 13 nobody can read 21 lists or see the icon of 13 date fields. From version 1.2 on `go4wind check` says so, with the line that is missing.**

## What browsers do

Ten versions of Chrome on Linux, in open windows, because the picture that a test takes of a page doesn't have the list:

| | Versions | Behind the list | Icon of a date field |
| --- | --- | --- | --- |
| Nothing says that the page is dark | 120 to 159 | white | black |
| `color-scheme: dark` | 120, 131, 143, 147, 151, 155, 156, 157 | white | white |
| | 158, 159 | nearly black, `rgb(18 18 18)` | white |
| and `select * { background-color: canvas; }` | 120, 131, 143, 157, 159 | nearly black | white |

- **On top of that** is the background of the `<select>`, and then that of its group and of the option. A field with `bg-white/10` has a list on `rgb(42 42 42)` in 158. A field with a dark background that isn't transparent has a dark list in all versions.
- **Version 158** has a new flag for this, `SelectPopupBackground` ([source](https://github.com/chromium/chromium/blob/158.0.8127.107/third_party/blink/renderer/core/html/forms/internal_popup_menu.cc)). With it the list begins with the color `Canvas`, which goes by `color-scheme`.
- **Edge on Windows** shows the same as Chrome. **Firefox** 162 shows each list so that one can read it, and a light icon. On a **Mac** the system draws the list. So whoever makes a page there sees nothing of this.
- **The text needs no color.** An option with `disabled` is gray in all versions. With `color: canvastext` next to the background it looks like any other (photographed in 143, 157, 158 and 159).

## How often

| | Public projects |
| --- | ---: |
| All | 907 |
| With a `<select>` or a date field | 479 |
| The check knows all classes of at least one of these | 303 |
| Of these, with a dark theme that somebody can see | 114 |
| With a field that needs `color-scheme: dark` | 29 |
| Without it | **13** |

- **Most dark pages don't need it.** Half of the lists there have a dark background from their field, as with `dark:bg-gray-900`.
- **Libraries for themes set it:** next-themes, mode-watcher, remix-themes, svelte-themes, astro-themes, tanstack-theme-kit, Radix Themes, Mantine, Chakra UI 2, HeroUI, Starlight and daisyUI. `@nuxtjs/color-mode`, `@vueuse/core`, Nuxt UI, Flowbite, Preline and theme-change don't.
- **34 lists in 10 projects** have a color on each option in place of that.
- **What it can't look at:** 715 lists in 152 projects get classes from elsewhere, as in `className={cn("…", className)}`, so nobody knows their color.

## What the check names

34 fields in 13 projects, in 15 messages, because one line in the stylesheet corrects all fields of a project. I looked at all of them, and all are right. In four projects that line would hide something else, such as the list of a field that has dark text in the light theme. There the message has a class for the one field.

- **Random dark pages,** which Chrome judges in both themes: no wrong message among the last 10,200, and 11 for which the advice is not enough. The check finds 58% of the lists and icons there that nobody can see.
- **The rest of the output is the same** for all 1,425 stylesheets, and it takes 0.03 seconds more where it has something to say.

## What others have

- **Tailwind** has the classes `scheme-dark` and `scheme-light-dark` since version 4, and [shows them with date fields](https://tailwindcss.com/docs/color-scheme). It doesn't say what happens without them.
- **shadcn/ui** gives each option of its list [`bg-[Canvas] text-[CanvasText]`](https://github.com/shadcn-ui/ui/blob/main/apps/v4/registry/new-york-v4/ui/native-select.tsx).
- **[Vercel's guidelines for interfaces](https://github.com/vercel-labs/web-interface-guidelines)** have two rules about it, for people and for AI assistants: `color-scheme: dark` on `<html>`, and a background and a color on each `<select>`, because of Windows.
- **Several projects** found it by themselves, and two of them only on the second try, because `color-scheme: dark` alone wasn't enough ([one](https://github.com/etn-zephyrprime/ETNSubdomainService/pull/322), [the other](https://github.com/hazarduz/budgie/pull/19)). That was in September, when Chrome 158 wasn't out yet.
- I found no tool that looks for it in the source of a page.
