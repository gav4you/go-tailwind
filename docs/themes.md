# Themes and colors

[All pages](../README.md#documentation)

With Tailwind 4 the colors, sizes and fonts of a project are in its stylesheet, in `@theme { --color-brand: #0a7; }`. From version 1.2 on, go4wind can do more with such a theme:

- [Give a color one value for light and one for dark](#light-dark-and-other-themes), and more for other themes
- [Leave out classes that nobody should use](#leave-out-classes)
- [Take the colors, sizes and fonts from a design program](#colors-from-a-design-program) such as Figma
- [Make the shades of a color](#shades-of-a-color), and know which of them can be read on which
- [Put a button for light and dark on the page](#a-switch-for-the-theme) that remembers what somebody chose
- [Take the values of the theme into a program](#the-theme-in-a-program), for mails, images and charts

Tailwind has nothing for this. The last four work for Tailwind 3 as well. The first two are off until your stylesheet asks for them:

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
- **A button** that changes the theme needs a script. go4wind [has one](#a-switch-for-the-theme).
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

## Colors from a design program

Somebody has drawn your app in a program such as Figma, and its colors, sizes and fonts have names there. The program calls them variables or design tokens. From version 1.2 on, this command makes a theme of them:

    go4wind theme -tokens Light.tokens.json Dark.tokens.json -o tokens.css

In Figma, open the variables, click a collection with the right mouse button, and choose **Export modes**. That saves these files, one for each mode. Penpot, Tokens Studio, Style Dictionary and other programs with [the common format](https://www.designtokens.org/tr/2025.10/format/) work in the same way, and so does the `tokens.json` of a design system that Claude has made. You can also name a folder with all files, or a .zip file. Import what the command has written into your stylesheet:

```css
@import "tailwindcss";
@import "./tokens.css";
```

The classes have the names of the design:

| In the design | In a page |
|---|---|
| The colors `surface` and `brand/500` | `bg-surface`, `border-brand-500/20` |
| The colors `text/muted` and `bg/page` | `text-muted`, `bg-page` |
| The sizes `space/md` and `radius/card` | `p-md`, `gap-md`, `rounded-card` |
| The text style `heading/h1` | `text-heading-h1`, with its line height and its weight |
| The font `font/heading` and the shadow `shadow/card` | `font-heading`, `shadow-card` |

- **Light and dark:** the command sees by the name `Dark.tokens.json` what is for the dark, and also by the name of a group or a theme in a file. Then `bg-surface` alone is right in both. When it is dark, your stylesheet says, as [with every theme](#light-dark-and-other-themes).
- **Other themes** get their name in front of the file: `ocean=Ocean.tokens.json`, and `ocean:dark=…` for the dark one of these. They count where the variant with that name does, which the stylesheet has to have, as in `@custom-variant ocean (&:where([data-theme=ocean], [data-theme=ocean] *));`.
- **What belongs together stays together.** If the design says that `link` is the same as `brand/500`, the theme has `--color-link: var(--color-brand-500);`.
- **When the design changes,** save the files again, and run the command again. It writes the whole file anew, so put values of your own into another one. You can also have [`go generate`](#the-theme-in-a-program) do it: `//go:generate go tool go4wind theme -tokens design -o tokens.css`, where `design` is the folder with the files.
- **Numbers:** if the design has a size with the name `4`, and that is 4 pixels, then `p-4` is 4 pixels in your whole project, and no longer 16. The command says so. If you don't want that, leave out the file with the sizes.
- **What has no place in a theme** stays out, such as texts and borders with all that belongs to them. The command says how many there are, and which values it can't read.
- **Only what your pages use** gets into the stylesheet. A design with a thousand colors doesn't make it larger.
- **For Tailwind 3** write `-o tokens.json`, and take the file into the config: `theme: { extend: require("./tokens.json") }`. It has one value for each name, so those for the dark aren't in it.

The command loads nothing from the web and runs no scripts. So give it the JSON files for Style Dictionary, and not its config.

## Shades of a color

You have the color of your project, and need it lighter and darker too: for the background of a message, for a border, for a button under the mouse. From version 1.2 on, this command makes these shades:

    go4wind theme -shades brand=#3f3cbb -o brand.css

It writes a plain `@theme { … }`, which npm's Tailwind and every editor know as well. Import it into your stylesheet:

```css
@import "tailwindcss";
@import "./brand.css";
```

Now there are `bg-brand-50`, `text-brand-700` and all others up to 950, as with Tailwind's own colors. `bg-brand` is the color itself.

**The numbers say what can be read on what.** A shade is as light in one color as in all others, so you only have to count:

| Apart | Contrast | Good for | Such as |
|---|---|---|---|
| 500 or more | 4.5 : 1 or more | Text | `bg-brand-100 text-brand-600` |
| 400 or more | 3 : 1 or more | Large text, icons, the border of a field | `bg-brand-50 text-brand-500 text-3xl` |
| 700 or more | 7 : 1 or more | Text by the strictest rule | `bg-brand-50 text-brand-800` |

White counts as 0, and black as 1000. So a button with `bg-brand-500` or a darker one takes white text. The contrasts are those that [the rules for the web](https://www.w3.org/WAI/WCAG22/quickref/#contrast-minimum) ask for. With Tailwind's own colors you have to look up each pair: white text has 4.6 : 1 on `bg-indigo-500`, but 2.2 : 1 on `bg-green-500`, and on 17 of its 26 colors too little.

- **In the dark** count from the other end: `bg-brand-100 text-brand-700 dark:bg-brand-900 dark:text-brand-300`.
- **More than one color:** `go4wind theme -shades brand=#3f3cbb accent=#f59e0b gray=#64748b -o colors.css`. What goes for one goes between them too, as in `bg-gray-100 text-accent-600`. With a name of Tailwind's, such as `green=#00a63e`, you get your own shades in place of Tailwind's.
- **The color itself** has a number as well. The file says that this brand `counts as 746`, so white text is good on `bg-brand`, and `text-brand` is good on `bg-brand-200`.
- **They look like Tailwind's.** Each shade is as strong as in those of its colors that are next to yours, and a yellow gets brown in the dark ones and not green.
- **A color that you can see through,** such as `text-brand-600/70`, has less contrast.
- **From your theme:** if the color is there already, its name is enough, as in `go4wind theme -shades brand -o shades.css`. In a line for [`go generate`](#the-theme-in-a-program) it makes the shades again when you change the color.
- **For Tailwind 3** write `-o brand.json`, and take the file into the config: `theme: { extend: { colors: require("./brand.json") } }`.

### A color for each customer

If each customer of your app has a color, the app can make the shades while it runs, from version 1.2 on. One stylesheet is enough for all of them, because with Tailwind 4 the classes read their colors from variables:

```go
shades, err := go4windcolor.Shades("brand", customer.Color) // such as #1db954, from <input type="color">
```

```html
<html style="{{.Shades}}">
```

- **What can be read with your color can be read with each of theirs,** because a shade is as light in all of them.
- **In templ** it is `<html style={ templ.SafeCSS(shades) }>`.
- **The color in the stylesheet** is for pages without one of their own, such as the one for the login.
- **With a Content-Security-Policy** that allows no styles in a page, give a `<style nonce="…">:root { {{.Shades}} }</style>` the nonce of the page.

From version 1.2 on, [`go4windcolor`](https://pkg.go.dev/github.com/gav4you/go4wind/go4windcolor) is a small package of its own. It has nothing of the engine for CSS in it.

## A switch for the theme

A button for light and dark needs a script. It has to remember what somebody chose, and set it before the page shows, or else the page is white for a moment on each click in the dark. go4wind has such a script, from version 1.2 on, for Tailwind 3 and 4.

**In a web app in Go,** switch it on where the app [serves the stylesheet](go.md#serve-it-from-a-go-web-app). `styles.Tags()` in the head of your pages then has it:

```go
styles := go4windhttp.New("/styles/", appCSS)
styles.ThemeSwitch = true
```

**For all other pages** this command writes it into a file. Load that in the `<head>`, without `defer`:

    go4wind theme -switch -o static/theme.js

```html
<script src="/theme.js"></script>
```

Then let `dark:` go by the page, and not by the system. For Tailwind 4 this line in the stylesheet does it, and for Tailwind 3 `darkMode: "selector"` in the config. [`go4wind check`](check.md) says so when it is missing.

```css
@custom-variant dark (&:where(.dark, .dark *));
```

Now any element can change the theme, with `data-set-theme`. It needs no script of yours:

```html
<button data-set-theme="light,dark" aria-label="Dark">
  <span class="dark:hidden">☾</span>
  <span class="hidden dark:inline">☀</span>
</button>

<select data-set-theme aria-label="Theme">
  <option value="system">Like my device</option>
  <option value="light">Light</option>
  <option value="dark">Dark</option>
</select>
```

| What you write | What it does |
|---|---|
| `<button data-set-theme="light,dark">` | Goes from light to dark and back |
| `<button data-set-theme="system,light,dark">` | Goes from each to the next one |
| `<button data-set-theme="dark">` | Chooses dark. Two more, for `light` and `system`, make a row of three |
| `<select data-set-theme>` | Chooses the `value` of the option |
| `<input type="checkbox" data-set-theme value="dark">` | Is for a page that is dark while it is on |
| `<input type="radio" name="theme" data-set-theme value="dark">` | Chooses dark |

- **Until somebody chooses,** the page goes by the setting of the system, and changes with it in the evening. `<html class="dark">` makes it dark until somebody chooses.
- **Other tabs** change too, and so does what htmx brings into the page later. If a browser stores nothing, the choice is for as long as the page is open.
- **Screen readers** say which one is on, because the script sets `aria-pressed`. So `aria-pressed:font-bold` marks the button in a row. `<html>` has `data-theme-choice`, which is `system`, `light` or `dark`, for a button that goes through all three.
- **Scroll bars and fields,** which the browser draws, become dark as well.
- **[Themes with a name](#light-dark-and-other-themes)** get it in `data-theme`, so `data-set-theme="ocean"` is for `[data-theme=ocean]`. It stays light or dark as it was with `"ocean *"`, and `"night dark"` is a theme that is always dark. The other way round, `"* light,* dark"` leaves the name as it is.
- **daisyUI** goes by the same attribute: `data-set-theme="cupcake"`. If your light and dark have other names there, say so with `<html data-light-theme="cupcake" data-dark-theme="dracula">`.
- **A script of yours,** for a chart or a map, hears of each change: `document.addEventListener("themechange", (event) => draw(event.detail.dark))`.
- **A Content-Security-Policy** with `script-src 'self'` allows the script, because it is a file of your app. If yours has only nonces, leave out `styles.ThemeSwitch = true`, and write `<script nonce="…" src="/styles/theme.js"></script>` before `styles.Tags()`.
- **What it stores** is the choice, in `localStorage` as `theme`. It sets no cookie, and your server doesn't hear of it. `<html data-theme-key="shop">` gives it another name.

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
