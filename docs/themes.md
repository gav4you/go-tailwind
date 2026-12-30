# Themes and colors

[All pages](../README.md#documentation)

With Tailwind 4 the colors, sizes and fonts of a project are in its stylesheet, in `@theme { --color-brand: #0a7; }`. From version 1.2 on, go4wind can do more with such a theme:

- [Give a color one value for light and one for dark](#light-dark-and-other-themes), and more for other themes
- [Leave out classes that nobody should use](#leave-out-classes)
- [Take the values of the theme into a program](#the-theme-in-a-program), for mails, images and charts

Tailwind has nothing for this. The last one is a command, and it works for Tailwind 3 as well. The others are off until your stylesheet asks for them:

```css
@import "tailwindcss";
@import "go4wind/theme.css";
```

There is no file of that name. `go4wind` knows what the second line means, also in [a Node build](front-ends.md#in-a-node-build) and for [a stylesheet that your app makes](go.md#build-it-inside-your-app). By itself it changes nothing: the CSS stays the same until you use something on this page. If Vite runs the plugin for PostCSS, write `@reference` in place of this `@import`, because Vite looks for the file before the plugin does.

**Other tools:** npm's Tailwind stops at the line, and so does its plugin for Prettier. Give that one a stylesheet without the line, or sort with [`go4wind sort`](sort.md), from version 1.2 on. Tailwind's [extension for Visual Studio Code](editors.md#tailwinds-own-language-server) goes on without the file. It knows all names of your theme, and offers classes that you leave out as well.

## Light, dark and other themes

With Tailwind, dark mode is a second class at each place: `bg-white dark:bg-zinc-900`. Or you change the variables in rules of your own, and write into these once more what `dark:` goes by. After `@import "go4wind/theme.css"` the theme itself has both values:

```css
@theme {
  --color-surface: white;
  --color-ink: #1c1917;
}
@theme dark {
  --color-surface: #0b0b0f;
  --color-ink: #e7e5e4;
}
```

`bg-surface text-ink` is now right in light and dark, and so is everything else with these colors, such as `border-ink/20`. The variables get their other values where the classes with `dark:` count:

```css
:root, :host {
  --color-surface: white;
}
@media (prefers-color-scheme: dark) {
  :root, :host {
    --color-surface: #0b0b0f;
  }
}
```

- **What `dark` goes by** you say only once, as always with Tailwind. After `@custom-variant dark (&:where(.dark, .dark *));` the values are for `<html class="dark">`, and for a part of a page with that class. This also goes for a `@theme dark` in a stylesheet that you import, so a library can bring its colors, and your page decides when they are dark.
- **Other themes** work in the same way, as many as you like, and also in the dark:

  ```css
  @custom-variant ocean (&:where([data-theme=ocean], [data-theme=ocean] *));
  @theme ocean { --color-surface: #e0f2fe; }
  @theme ocean:dark { --color-surface: #082f49; }
  ```

  Any variant that is about the page or a part of it can be there: `@theme contrast-more` for people who ask for more contrast, `@theme md` for wide windows, `@theme data-[theme=ocean]` without a name for it. With `hover` or `first` there is an error.
- **All that a theme has** can change: sizes, fonts, `--radius-card`. Shadows too, which rules of your own can't change, because Tailwind writes the shadow itself into `shadow-card` and not the name of its variable. Breakpoints can't, because browsers read no variables there.
- **A file for each theme:** `@import "./dark.css" theme(dark);` makes `@theme { … }` in that file a `@theme dark { … }`.
- **A light part in a dark page** needs a variant of its own, `@custom-variant light (&:where(.light, .light *));`, and a `@theme light` with the light values. If they are in a file, import it twice: `@import "./light.css"; @import "./light.css" theme(light);`.
- **Scroll bars and fields** are the browser's. `<html class="scheme-light dark:scheme-dark">` tells it which ones to draw. Without that the list of a `<select>` can have white text on white, which [`go4wind check`](check.md) finds from version 1.2 on.
- **Mistakes:** a value for `dark` needs one without it, or there is a warning. And [`go4wind check`](check.md) says so when a script or a page switches to `dark`, but your theme goes by the setting of the system.
- **Your editor** shows both colors with [`go4wind lsp`](editors.md), from version 1.2 on. Tailwind's extension for Visual Studio Code shows one of them, the one that is last in your stylesheet.

## Leave out classes

Some classes have no place in a project: `float-left` where all is done with flex, or `container` because yours is another one. With Tailwind 3, `corePlugins` and `blocklist` in the config leave them out. With Tailwind 4 a theme can take out colors and sizes, as in `--color-red-*: initial`. After `@import "go4wind/theme.css"` it can take out classes in the same way:

```css
@theme {
  --utility-float-*: initial;
  --utility-clear-*: initial;
  --utility-container: initial;
}
```

These classes then have no CSS, also not with `md:` or `!`. `@apply` stops at them, and [`go4wind check`](check.md) says where your pages use them:

    views/home.templ:4:15: "float-left" has no CSS, because "--utility-float-*: initial" in the theme leaves it out

- **A `*` stands for any text.** `--utility-ring-*` is for `ring-2` and `ring-red-500`, and `--utility-ring` for `ring` alone. `--utility-text-xs` is only for that size, also as `text-xs/7`, and `--utility-m-*` for `-m-4` too. Write a `\` in front of brackets and slashes: `--utility-text-\[*` is for all sizes and colors of text that are not from the theme, such as `text-[11px]`.
- **Your own class** can have the name. What stands above in the stylesheet goes: Tailwind's own classes, those of plugins, and those of a stylesheet that you import before. A `@utility container { … }` below it stays.
- **There is a warning** when a line leaves nothing out, because the name is misspelled.
- **Your editor** doesn't suggest them, if it has [`go4wind lsp`](editors.md), which is there from version 1.2 on.
- **A property in brackets** such as `[color:red]` always works. To find these in your pages, use [`go4wind check -forbid`](check.md#rules-of-your-own).

## The theme in a program

A mail, an image, a PDF file or a chart needs the colors of your project too, but knows nothing of its stylesheet. [More than half of the mail programs](https://www.caniemail.com/features/css-variables/), with Gmail and Outlook among them, have no variables, and many have no `rem` and no `oklch()`. From version 1.2 on, this command writes the values of your theme as they need them, with Tailwind 3 and 4:

    go4wind theme -o theme/theme.go

Say your stylesheet has these:

```css
@import "tailwindcss";
@custom-variant dark (&:where(.dark, .dark *));

@theme {
  --color-brand: oklch(0.43 0.19 279);
  --color-line: --alpha(var(--color-brand) / 20%);
  --color-page: var(--page);
  --spacing-gutter: 1.125rem;
}

:root { --page: white; }
.dark { --page: #0b0b0f; }
```

Then the file has a constant for each value of your theme, and for those of Tailwind:

```go
const (
	ColorBrand = "#4135b3"
	ColorLine  = "#4135b333"
	ColorPage  = "#ffffff"
)

const (
	SpacingGutter = "18px"
)

const (
	DarkColorPage = "#0b0b0f"
)
```

- **Colors** are the ones that a browser shows, also with `color-mix()` or `oklch(from …)`. Those that you can see through have two more digits.
- **Sizes** are in pixels, with 16 for a `rem`. Only breakpoints stay as they are, because a script asks the browser about them, as in `matchMedia("(width >= 48rem)")`.
- **Another theme** has only the values that are different there. It can come from `@theme dark`, from a rule such as `.dark` or `[data-theme=ocean]`, from `@media (prefers-color-scheme: dark)` or from `light-dark()`.
- **For JavaScript** write `-o theme.json`. There the color is `theme.color.brand`, and `theme.themes.dark.color.page` is the one for dark. `-json` prints the same.
- **A part of it:** `go4wind theme colors -o colors.go` has only the colors. The [other parts](explain.md#what-the-theme-has) are `spacing`, `fonts` and so on.

To have it follow your stylesheet, put this line into a file in Go, and run `go generate ./...`:

```go
//go:generate go tool go4wind theme -o theme.go
```

The file is written again only when a value is another one. It gets the package of the other files in its folder.

In a page or a mail with `html/template`, a color or a size can go into `style="color: {{.}}"` as it is. A list of fonts can't, because of its quotes: make it a `template.CSS` first. For a package that wants numbers, take the color apart:

```go
c := color.RGBA{A: 255}
fmt.Sscanf(theme.ColorBrand, "#%02x%02x%02x", &c.R, &c.G, &c.B)
```

A program that should read the stylesheet itself, while it runs, gets the same values from [`go4wind.Theme`](https://pkg.go.dev/github.com/gav4you/go4wind/go4wind#Theme).
