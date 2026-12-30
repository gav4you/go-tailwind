# Themes and colors

[All pages](../README.md#documentation)

With Tailwind 4 the colors, sizes and fonts of a project are in its stylesheet, in `@theme { --color-brand: #0a7; }`. From version 1.2 on, go4wind can do more with such a theme:

- [Leave out classes that nobody should use](#leave-out-classes)

Tailwind has nothing for this, so it is off until your stylesheet asks for it:

```css
@import "tailwindcss";
@import "go4wind/theme.css";
```

There is no file of that name. `go4wind` knows what the second line means, also in [a Node build](front-ends.md#in-a-node-build) and for [a stylesheet that your app makes](go.md#build-it-inside-your-app). By itself it changes nothing: the CSS stays the same until you use something on this page. If Vite runs the plugin for PostCSS, write `@reference` in place of this `@import`, because Vite looks for the file before the plugin does.

**Other tools:** npm's Tailwind stops at the line, and so does its plugin for Prettier. Give that one a stylesheet without the line, or sort with [`go4wind sort`](sort.md), from version 1.2 on. Tailwind's [extension for Visual Studio Code](editors.md#tailwinds-own-language-server) goes on without the file. It knows all names of your theme, and offers classes that you leave out as well.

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
