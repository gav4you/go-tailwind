---
name: go4wind
description: Write class names, themes and styles in a project whose Tailwind CSS stylesheet is made by go4wind, a command written in Go that needs no Node. Use it whenever you work on the look of pages, templ components or other templates in such a project, when a class has no effect, when the stylesheet is out of date or doesn't build, and when a project should build its Tailwind CSS without Node. A project has go4wind if go.mod, a Makefile, a script or a Dockerfile names it.
license: Apache-2.0
---

# Styles with go4wind

go4wind makes the stylesheet for the pages, such as `static/app.css`, from the class names in them and a stylesheet such as `input.css`. It writes what Tailwind CSS 3.4.19 and 4.3.5 write, so what you know about Tailwind is true here. It needs no Node: don't add `npx`, a `package.json` or Tailwind's own command.

## Before the first change

1. **The command** is `go tool go4wind` if `go.mod` has the line `tool github.com/gav4you/go4wind/cmd/go4wind`, and `go4wind` if not. `go4windjs` is the same, for configs that need an engine for JavaScript. If you are asked to add go4wind to a project, run `go get -tool github.com/gav4you/go4wind/cmd/go4wind@latest`.
2. **How the project calls it** is in a Makefile, a script, a line with `//go:generate`, a Dockerfile or a workflow. Search for `go4wind`, and use the same files and options. If there is nothing, `go tool go4wind init` says what to run, and writes an `input.css` if the project has none.
3. **The version of Tailwind:** `@import "tailwindcss"` in `input.css` is version 4, and `@tailwind utilities` is version 3. Each build says which one it is.

## After each change

Build, then check. If the project has other names for the files, take those:

    go tool go4wind -i input.css -o static/app.css -optimize
    go tool go4wind check -i input.css

- A class that no page had before has no style until you build. Tests and the compiler don't notice, and only the page looks wrong.
- `check` names classes that have no CSS or no effect, and mostly says what to write instead. Correct those that you wrote. With the names of files at the end, it only looks at these.
- If git has the stylesheet, commit it together with the pages. If the app has it inside, with `//go:embed`, build it before `go build`.
- Don't wait for `-watch`: it never ends.

## What goes wrong most often

These are the mistakes in public projects, the most common first. `check` finds most of them:

- **What Tailwind 4 does in another way** than 3: some names are gone, CSS of your own in no layer wins, and `hover:…` needs a mouse, see below.
- **Names that don't exist,** such as `text-md, items-left, …`.
- **Names that the theme lacks,** such as `bg-muted, text-primary-500, …` from another project. The theme is `@theme` in `input.css`, or with Tailwind 3 `theme` in the config. `@theme { --color-brand: #3f3cbb; }` adds a color.
- **Two classes for one thing,** such as `px-4,px-6` on one element. The one that is later in Tailwind's CSS wins, not the one that is later in the list. When a condition changes a color, let it choose between two classes, in place of adding a second one.
- **Names of a plugin that isn't loaded,** such as `animate-in, prose, …`. Plugins need no install: `@plugin "@tailwindcss/typography";` in `input.css` is enough. The same goes for `@tailwindcss/forms`, `tailwindcss-animate` and `daisyui`. With Tailwind 3, name them in the config.
- **Long texts that aren't cut off** in a row, because an item is never narrower than what is in it. The item around the text needs min-w-0.
- **A focus that nobody sees.** After focus:outline-none, a button needs something for the keyboard, such as `focus-visible:ring-…`.
- **Names put together from parts.** `"text-" + color` gives no CSS. Let the code choose between whole names, as `templ.KV` does.

## Good to know

- **Names that are in no file,** such as those from a database, go into the stylesheet: `@source inline("text-{green,red}-700");` with Tailwind 4. With Tailwind 3 it is `safelist` in the config.
- **Go modules with components** need no line in the stylesheet, if the code imports them.
- **Never edit the finished stylesheet.** If it has a conflict in git, solve those in the pages, and build again.

## Tailwind 4 is not Tailwind 3

In a project with Tailwind 4, write what is on the right of the arrow:

| Version 3→4 | What the old one does now |
|---|---|
| `bg-opacity-50→bg-black/50` | Nothing. The same goes for `text-opacity-…, border-opacity-…, ring-opacity-…` |
| `shadow-sm→shadow-xs` | It is one size larger. The same goes for `rounded-sm, blur-sm, backdrop-blur-sm, drop-shadow-sm, …` |
| `ring→ring-3` | It is thin, and has the color of the text. Name a color too |
| `outline-none→outline-hidden` | It hides the focus in the contrast themes of Windows too |
| `w-[--size]→w-(--size)` | Its CSS is broken |
| `grid-cols-[200px,1fr]→grid-cols-[200px_1fr]` | Its CSS is broken |

- **`tailwind.config.js`** isn't read by itself. The theme is in `@theme`, and `@config "./tailwind.config.js";` loads a config that is still there.
- **`dark:…`** goes by the setting of the system. For a switch on the page, which was `darkMode` in the config, add `@custom-variant dark (&:where(.dark, .dark *));`.
- **Your own CSS** belongs into a layer, such as `@layer components { … }`. A rule in no layer wins against all of Tailwind's classes.
- **Your own classes** only work with variants such as `hover:…` if they are made with `@utility cta { … }`.
- **Borders without a color** have the color of the text, and are no longer light gray.
- **`hover:…`** only works with a mouse, so on a phone nobody sees a button that waits for it.
- **daisyUI 5** has no `form-control, label-text, input-bordered, select-bordered, rounded-btn, …`. `check` says what it has instead.

These are newer than many examples, and save you CSS of your own:

- **4.0:** `inset-shadow-…`, `inset-ring-…`, `field-sizing-…`, `bg-radial-…`, `perspective-…`, and the variants `starting:…`, `not-hover:…`, `nth-3:…`, `inert:…`
- **4.1:** `text-shadow-…`, `mask-…`, `wrap-break-word, wrap-anywhere, items-center-safe, …`, and the variants `pointer-coarse:…`, `user-invalid:…`, `noscript:…`
- **4.2:** the colors `mauve-…`, `olive-…`, `mist-…` and `taupe-…`, and sizes that turn with the direction of the text: `pbs-…`, `mbe-…`, `inset-s-…`, `inline-…`, `max-block-…`
- **4.3:** `scrollbar-thin, scrollbar-none, …`, `scrollbar-thumb-…`, `scrollbar-track-…`, `scrollbar-gutter-…`, `zoom-…`, `tab-…`

## Look it up

If you have the tools `find_classes`, `explain_classes`, `show_theme` and `check_files`, ask them about the classes of this project. They come from `go4wind mcp`. These commands give the same answers as the first three:

    go tool go4wind find "padding: 18px"  # the class for some CSS, or for words
    go tool go4wind explain NAMES         # what classes do here, and which of them don't exist
    go tool go4wind theme                 # the colors, sizes and classes that only this project has

The documentation is in the command, for the version that the project has:

    go tool go4wind docs                 # its pages and their parts
    go tool go4wind docs config#plugins  # one of them

| About | Page |
|---|---|
| Options of the command | `command` |
| Plugins, also from npm | `config#plugins` |
| CSS of your own next to Tailwind's | `config#your-own-css` |
| Tailwind's base styles for a part of the page only | `config#base-styles-for-a-part-of-the-page` |
| Why no class is found | `command#when-no-classes-are-found` |
| Why a class is reported | `check` |
| Components from a Go module | `go#component-libraries` |
| Letting other classes win over those of a component | `go#merge-conflicting-classes` |
| The order of class names | `sort` |
| Dockerfile and GitHub workflow | `go#in-a-dockerfile-or-a-github-workflow` |
| Vite, Next.js and other front ends | `front-ends` |
| Moving a project away from Node | `moving` |
| More classes than Tailwind has | `extra-classes` |
| A look for articles and what comes out of Markdown | `typography` |
| One color with a value for light and one for dark | `themes` |
| A theme from the colors, sizes and fonts of a design in Figma, Penpot or a file with design tokens | `themes#colors-from-a-design-program` |
| Shades of a color, from 50 to 950, and which can be read on which | `themes#shades-of-a-color` |
| A button for light and dark that remembers what somebody chose | `themes#a-switch-for-the-theme` |
| The colors and sizes of the theme for a mail, an image or a chart | `themes#the-theme-in-a-program` |
| Correcting what Tailwind 4 gets wrong | `fixes` |

This text is for version 1.2 and later. `go tool go4wind -version` says which one the project has.
