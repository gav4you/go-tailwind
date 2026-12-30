# Tailwind's mistakes, corrected

[All pages](../README.md#documentation)

`go4wind` writes the same CSS as Tailwind, and so it has Tailwind's mistakes too. People have reported many of them, and for most there is a correction that Tailwind hasn't taken yet. From version 1.2 on, one line in a stylesheet for Tailwind 4 corrects 43 of them:

```css
@import "tailwindcss";
@import "go4wind/fixes.css";
```

There is no file of that name. `go4wind` knows what the line means, also in [a Node build](front-ends.md#in-a-node-build) and for [a stylesheet that your app makes](go.md#build-it-inside-your-app). It can stand anywhere, also in a stylesheet that this one imports. If Vite runs the plugin for PostCSS, write `@reference` in place of this `@import`, because Vite looks for the file before the plugin does. Without the line the CSS stays Tailwind's, byte for byte.

## Should you turn it on?

**In a new project, yes.** You then don't meet these mistakes at all.

**In a project that is there already,** look at your pages afterwards. These things are on most pages, and look different at once:

| What | With the line | If you want it as before |
|---|---|---|
| Text fields and lists to select from | Have the browser's own color, which is white, also on a colored page | `@layer base { input, select, textarea { background-color: transparent; } }` |
| A `<dialog>`, and what has `popover` | Is in the middle of the page | `m-0` on the element |
| `hover:` | Works on each screen that is 1,200 pixels wide or more, also when the browser says that there is no mouse | `@custom-variant hover { &:hover { @media (hover: hover) { @slot; } } }` |
| Components of plugins, such as `btn` from daisyUI | Are in `@layer components`, so all of Tailwind's classes win against them | |

- **On a dark page,** give the `<html>` element `scheme-dark`, so that the browser's own colors are dark ones. Without it a field is white, and has the light text of the page.
- **A dialog or a popover that you put somewhere else,** as with `right-0` or next to its button, needs `m-0` too. With `position-area` it doesn't.
- **On a large tablet** the styles of `hover:` stay after a tap, until the next one. Phones and most tablets are smaller than that.
- **[Merging classes](go.md#merge-conflicting-classes)** goes by the new places too: a class that sets all that a component sets replaces it.

The other corrections change only what had no effect or a wrong one. Of 553 public projects with Tailwind 4, 6 have a page that looks different because of one of those mistakes.

## All corrections

"At Tailwind" has the number of the report or of the correction that waits there.

### Base styles

| What | Tailwind 4.3.5 | With the line | At Tailwind |
|---|---|---|---|
| `:host { margin: 1rem; border: 1px solid; }` in a web component | Does nothing on a page with Tailwind | Works, and so does `padding` | [15864](https://github.com/tailwindlabs/tailwindcss/issues/15864) |
| `<dialog>` and `popover` | In the upper left corner | In the middle | [17593](https://github.com/tailwindlabs/tailwindcss/issues/17593), [17945](https://github.com/tailwindlabs/tailwindcss/pull/17945) |
| Text fields on a colored page | See-through | The browser's own color, as with Tailwind 3 | [17646](https://github.com/tailwindlabs/tailwindcss/issues/17646) |
| `<caption class="sr-only">` in Firefox | Can be seen | Is only for screen readers | [20521](https://github.com/tailwindlabs/tailwindcss/pull/20521) |

An element with a name of your own, such as `<my-box>`, keeps what the browser and its own stylesheet give it. If your page's stylesheet only sets the `border-width` of one, it needs a `border-style` too.

### Order and layers

| What | Tailwind 4.3.5 | With the line | At Tailwind |
|---|---|---|---|
| `addComponents` and `matchComponents` in a plugin | Are sorted between Tailwind's own classes, so some of those lose against `btn` | Are in `@layer components`, as with Tailwind 3. Your own rules in that layer can change them | [15045](https://github.com/tailwindlabs/tailwindcss/issues/15045) |
| `hover:` on a laptop that can also be a tablet | Does nothing on some of them, because the browser says that there is no mouse | Works | [16531](https://github.com/tailwindlabs/tailwindcss/issues/16531) |
| `inline-8`, `block-8` and the like | Come after all other classes, such as `opacity-50` | Come with the other sizes | [20555](https://github.com/tailwindlabs/tailwindcss/pull/20555) |
| `@utility panel { border: 1px solid; }` next to `border-red-500` | `panel` wins, so the border isn't red | `border-red-500` wins. Also with `background`, `font`, `grid`, `container` and other properties that stand for several | [20833](https://github.com/tailwindlabs/tailwindcss/pull/20833) |
| Two `@layer { … }` without a name | Become one | Stay two | [20828](https://github.com/tailwindlabs/tailwindcss/pull/20828) |

### Variants and selectors

| What | Tailwind 4.3.5 | With the line | At Tailwind |
|---|---|---|---|
| `* > .item { &.active { … } }` | Becomes `.active` | Becomes `* > .item.active` | [20835](https://github.com/tailwindlabs/tailwindcss/pull/20835) |
| `group-hocus:` and `peer-hocus:`, where `hocus` is a `@custom-variant` made of `@variant hover` and `@variant focus` | Make no CSS | Work | [20827](https://github.com/tailwindlabs/tailwindcss/pull/20827) |
| `not-tablet:`, where `tablet` has two conditions with `and` | Has no effect, because no browser takes the condition | Works | [20664](https://github.com/tailwindlabs/tailwindcss/pull/20664) |

### Colors, shadows and gradients

| What | Tailwind 4.3.5 | With the line | At Tailwind |
|---|---|---|---|
| `shadow-[#0004_0_4px_8px]`, with the color first | Only sets a color, so there is no shadow | Is the shadow | [20886](https://github.com/tailwindlabs/tailwindcss/pull/20886) |
| `shadow-[0_2px_round(5px,2px)]` next to `shadow-red-500`, also with `abs()`, `hypot()`, `mod()` or `rem()` | Has no blur | Has it | [20875](https://github.com/tailwindlabs/tailwindcss/pull/20875) |
| `from-[45deg]`, `via-[90deg]` and `to-[180deg]` with `bg-conic` | Take the angle for a color, so there is no gradient | Say where the color is | [20861](https://github.com/tailwindlabs/tailwindcss/pull/20861) |
| `mask-conic-from-4` | Makes CSS that no browser takes | Is no class. `mask-conic-from-[45deg]` and `mask-conic-from-25%` are | [20859](https://github.com/tailwindlabs/tailwindcss/pull/20859) |
| `drop-shadow/50` | Has the whole color | Has half of it | [20445](https://github.com/tailwindlabs/tailwindcss/pull/20445) |
| `bg-red-500/150` | Makes CSS that no browser takes | Is no class, so `go4wind check` finds it | [20609](https://github.com/tailwindlabs/tailwindcss/pull/20609) |
| `bg-inherit/50` and `text-[unset]/50` | Make CSS that no browser takes | Are no classes | [20784](https://github.com/tailwindlabs/tailwindcss/pull/20784) |
| `bg-[linear-gradient(red,blue),_url(/a.png)]`, with a space after the comma | Takes the images for a color | Shows them | [20789](https://github.com/tailwindlabs/tailwindcss/pull/20789) |
| `bg-red-500/[0.07]` | Writes `7.000000000000001%` | Writes `7%` | [20788](https://github.com/tailwindlabs/tailwindcss/pull/20788) |
| `tw:bg-red-500/50`, with a prefix, in old browsers without `color-mix()` | Has no opacity | Has it | [20606](https://github.com/tailwindlabs/tailwindcss/pull/20606) |
| `bg-gray-1.5/50`, with a dot in the name of the color, in the same browsers | Has no opacity | Has it | [20735](https://github.com/tailwindlabs/tailwindcss/pull/20735) |

### The theme

| What | Tailwind 4.3.5 | With the line | At Tailwind |
|---|---|---|---|
| `--spacing-md: 1rem` in your theme | `max-w-md` is 1rem wide, and `--spacing-none` changes `leading-none` | `max-w-md` goes by `--container-md`, and `leading-none` stays as it is. `p-md` is 1rem | [20394](https://github.com/tailwindlabs/tailwindcss/pull/20394) |
| `--text-stroke-red` for a `@utility text-stroke-*` of your own | Also makes `text-stroke-red` a font size | Is only for your utility | [18102](https://github.com/tailwindlabs/tailwindcss/issues/18102) |
| `@keyframes pulse` of your own | Loses against the one in the theme | Wins | [20834](https://github.com/tailwindlabs/tailwindcss/pull/20834) |
| `@keyframes` in the theme that only an `animation-name` uses | Are left out | Are there | [20598](https://github.com/tailwindlabs/tailwindcss/pull/20598) |
| `@theme` below a `@reference` | Loses its variables | Keeps them | [20832](https://github.com/tailwindlabs/tailwindcss/pull/20832) |
| Rules next to a `@theme` in the same `@layer` | Can be left out when nothing uses the theme | Stay | [20829](https://github.com/tailwindlabs/tailwindcss/pull/20829) |
| `theme(width.1/2)` | Is the width of `1`, with an opacity of 2 | Is the width of `1/2` | [20604](https://github.com/tailwindlabs/tailwindcss/pull/20604) |
| `VAR(--color-red-500)`, in capital letters | The variable is left out of the stylesheet | It is there | [20887](https://github.com/tailwindlabs/tailwindcss/pull/20887) |

### Reading CSS and class names

| What | Tailwind 4.3.5 | With the line | At Tailwind |
|---|---|---|---|
| `w-[calc(2*var(--col_width))]` | Reads `--col width` | Reads `--col_width` | [20853](https://github.com/tailwindlabs/tailwindcss/pull/20853) |
| `@MEDIA`, `CALC()`, `2PX` and other CSS in capital letters | Isn't understood everywhere | Is the same as in small ones | [20738](https://github.com/tailwindlabs/tailwindcss/pull/20738) |
| `w-[{]` in a list of classes that a program builds | Makes CSS that takes the rules after it along | Is no class | [20766](https://github.com/tailwindlabs/tailwindcss/pull/20766) |
| A `)` too many in a value | The word in front of it is lost | It stays | [20783](https://github.com/tailwindlabs/tailwindcss/pull/20783) |
| Files with the line ends of an old Mac | Can be an error | Are read | [20630](https://github.com/tailwindlabs/tailwindcss/pull/20630) |
| `@import "./a.css" layer layer(a)` | One of them is passed over | Is an error, and so is a second `supports(…)` | [20732](https://github.com/tailwindlabs/tailwindcss/pull/20732) |
| `/*` without a `*/` | What was a comment gets into the stylesheet | Is an error with its line | [20797](https://github.com/tailwindlabs/tailwindcss/pull/20797) |

### Configs and plugins in JavaScript

| What | Tailwind 4.3.5 | With the line | At Tailwind |
|---|---|---|---|
| A color with a key `1`, as in `{ brand: { 1: { DEFAULT: '#111', dark: '#222' } } }` | `bg-brand-1` makes no CSS | It has its color | [19254](https://github.com/tailwindlabs/tailwindcss/pull/19254) |
| `DEFAULT` of `transitionDuration`, `ringColor`, `borderWidth` and the like | `transition`, `ring` and `divide-x` don't use it | They do | [20825](https://github.com/tailwindlabs/tailwindcss/pull/20825) |
| `container.screens` that begin with the largest | The `container` stays as narrow as on a small screen | It gets wider with the screen | [20872](https://github.com/tailwindlabs/tailwindcss/pull/20872) |
| `backgroundImage: ['none', 'url(a.png)']` in a plugin | Is written as `backgroundImage` | Is written as `background-image` | [20830](https://github.com/tailwindlabs/tailwindcss/pull/20830) |
| `important: '#app'` in the config, and `source(…)` at the `@import` | The selector is left out | It is there | [20826](https://github.com/tailwindlabs/tailwindcss/pull/20826) |

Two mistakes more need no line, because Tailwind stops there with a crash: a pattern in `@source` that isn't valid ([20773](https://github.com/tailwindlabs/tailwindcss/pull/20773)), and a list of fonts with settings in a config ([20869](https://github.com/tailwindlabs/tailwindcss/pull/20869)). `go4wind` names the pattern, and reads the list.

## Good to know

- **How they were checked:** Tailwind itself was built with these corrections, and `go4wind` writes the same as that one: for some 3,200 stylesheets and projects, and for all classes that Tailwind suggests. [The notes](../tailwind4/NOTES.md#corrected-mistakes) say what differs from the corrections that wait at Tailwind.
- **When Tailwind corrects one itself,** `go4wind` has that without the line too, from the version on that knows the new Tailwind. Your stylesheet can keep the line. What Tailwind has corrected already but not released, about fifty things, comes with its next version.
- **A newer version of `go4wind` can correct more.** The changelog says so. To see what an update changes, run [`go4wind -diff`](go.md#publish-the-stylesheet-or-not) before you write the stylesheet again.
- **Other tools:** npm's Tailwind stops at the line, and so does its plugin for Prettier. Give that one a stylesheet without the line, or sort with [`go4wind sort`](sort.md), which is also there from version 1.2 on. Tailwind's [extension for Visual Studio Code](editors.md#tailwinds-own-language-server) goes on without the file, and shows the CSS as Tailwind makes it. [`go4wind lsp`](editors.md) shows it as your stylesheet has it.
- **Tailwind 3** has no such line, and stops at it.
- **One of them has gone wrong for you, or you know a mistake that isn't here?** Please [say so](https://github.com/gav4you/go4wind/issues).
