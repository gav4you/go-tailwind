# More classes

[All pages](../README.md#documentation)

Tailwind has no class for some CSS. For the rounded corners of the parent you write `rounded-[inherit]`, and for the room that a phone needs at the bottom `pb-[env(safe-area-inset-bottom)]`. From version 1.2 on, go4wind has classes for what people write out like that: `rounded-inherit` and `pb-safe`. They are off until your stylesheet for Tailwind 4 asks for them:

```css
@import "tailwindcss";
@import "go4wind/extra.css";
```

The second file is part of `go4wind`, so there is nothing to install, also not in [a Node build](front-ends.md#in-a-node-build) or for [a stylesheet that your app makes](go.md#build-it-inside-your-app). The finished stylesheet gets only the classes that your project uses. If Vite runs [the plugin for PostCSS](front-ends.md#in-a-node-build), write `@reference` in place of this `@import`, because Vite looks for the file before the plugin does. Without this line everything stays as with Tailwind's own command.

## Do you need them?

Most projects don't. Of 921 public projects that use Tailwind, 371 write out something by hand that has a class here, and 117 write out three things or more. These are the most common ones:

| What | Projects | By hand | Here |
|---|---|---|---|
| The rounded corners of the parent | 219 | `rounded-[inherit]` | `rounded-inherit` |
| Room for the notch and the bars of a phone | 85 | `pb-[env(safe-area-inset-bottom)]` | `pb-safe` |
| As many columns as fit | 76 | `grid-cols-[repeat(auto-fill,minmax(16rem,1fr))]` | `grid-cols-auto-fill-64` |
| A number field without arrows | 61 | `[appearance:textfield]`, and two more for Chrome and Safari | `spin-button-none` |
| A search field without the browser's x | 43 | `[&::-webkit-search-cancel-button]:hidden` | `clear-icon:hidden` |
| A shadow to the top or to the side | 43 | `shadow-[0_-4px_6px_rgb(0_0_0/0.1)]` | `shadow-up-md` |
| Styles for screens without a mouse | 38 | `[@media(hover:none)]:opacity-100` | `hover-none:opacity-100` |
| No work for what is not on the screen | 35 | `[content-visibility:auto]` | `content-visibility-auto` |

Of the others, each is in 30 projects or fewer, and some are in none: there is a class because somebody asked Tailwind for one.

From version 1.2 on, `go4wind canonicalize -files` [finds what is written by hand](canonicalize.md#in-your-files), and `-write` puts the class in its place:

    $ go4wind canonicalize -files
    views/layout.templ:9:16: pb-[env(safe-area-inset-bottom)] can be pb-safe
    views/layout.templ:12:16: rounded-[inherit] can be rounded-inherit
    go4wind: 2 places in 1 file; -write changes them

It changes only what means exactly the same. So it leaves the columns, the shadows and the arrows of number fields to you.

## All of them

`rounded-{t,b}-inherit` stands for `rounded-t-inherit` and `rounded-b-inherit`. Where a class has a number, it can be any that Tailwind has for `p-4`, and where it has a color, any of your theme, with an opacity too. Most take a value of your own as well: `pb-safe-or-[10px]`, or a variable as in `pb-safe-or-(--gap)`. Variants, `!`, `@apply` and a prefix work as with Tailwind's own classes.

### As the parent has it

| Class | What it is for |
|---|---|
| `rounded-inherit`, `rounded-{s,e,t,r,b,l,ss,se,ee,es,tl,tr,br,bl}-inherit` | Rounded corners, all of them or those that Tailwind's `rounded-t-lg` and the like are for |
| `{w,min-w,max-w,h,min-h,max-h,size}-inherit` | The size |
| `{gap,gap-x,gap-y}-inherit` | The room between flex and grid items |
| `{font,font-size,font-weight,leading,tracking}-inherit` | The font, its size and weight, the height of the lines, and the room between letters |
| `cursor-inherit` | The mouse pointer |

### Fields of a form

| Class | What it is for |
|---|---|
| `spin-button-none` | A number field without arrows |
| `clear-icon:hidden` | The x in a search field |
| `picker-icon:opacity-50` | The icon in a field for a date or a time, and the arrow of a `<select>` with `[appearance:base-select]` |
| `slider-thumb:size-4`, `slider-track:h-1`, `slider-fill:bg-blue-500` | The handle and the bar of an `<input type="range">`, and the bar of a `<progress>`. The element needs `appearance-none`, and the handle `slider-thumb:appearance-none` as well. Of a range, only Firefox has a `slider-fill:` |
| `color-swatch:rounded-full` | The color in an `<input type="color">` |
| `text-security-{none,disc,circle,square}` | Dots in place of the text, as in a field for a password |

The variants take any class, such as `slider-thumb:hover:bg-blue-500`.

### Phones, and pages that are installed as an app

| Class | What it is for |
|---|---|
| `{p,px,py,pt,pr,pb,pl}-safe`, `{m,mx,my,mt,mr,mb,ml}-safe`, `{inset,inset-x,inset-y,top,right,bottom,left}-safe` | Room for the notch and the bars of a phone, as padding, as margin, or as the place of the element |
| `{p,px,py,pt,pr,pb,pl}-safe-or-4`, `{m,mx,my,mt,mr,mb,ml}-safe-or-4`, `{inset,inset-x,inset-y,top,right,bottom,left}-safe-or-4` | That room, but at least as much as `pb-4` has |
| `{p,px,py,pt,pr,pb,pl}-safe-offset-4`, `{m,mx,my,mt,mr,mb,ml}-safe-offset-4`, `{inset,inset-x,inset-y,top,right,bottom,left}-safe-offset-4` | That room, and `pb-4` in addition |
| `hover-none:opacity-100` | Only on a screen without a mouse. `not-hover-none:` is the opposite |
| `standalone:pt-4` | Only when the page runs as an installed app |
| `touch-callout-{none,default}` | No menu when a finger stays on a link or a picture |
| `tap-highlight-transparent`, `tap-highlight-red-500/20` | The color that a link gets while a finger is on it |
| `user-drag-{none,auto,element}` | Whether somebody can drag a link or a picture away |

A phone only says how much room it needs to a page that asks for the whole screen, with `<meta name="viewport" content="width=device-width, viewport-fit=cover">`. Without that, `pb-safe` is 0.

### Layout

| Class | What it is for |
|---|---|
| `grid-cols-auto-fill-64`, `grid-cols-auto-fit-64`, `grid-cols-auto-fill-xs` | As many columns as fit. Each is at least as wide as `w-64` or `w-xs`, but not wider than the grid. When there are too few items for a whole row, `fit` makes them wider, and `fill` leaves the rest of the row empty |
| `grid-area-1/1`, `grid-area-auto`, `grid-area-[header]` | The row and the column. `*:grid-area-1/1` puts all items on top of each other |
| `grid-template-areas-none`, `grid-template-areas-['head_head'_'nav_main']` | Names for the parts of a grid. With `--grid-template-areas-page: "head head" "nav main"` in your `@theme` there is a class `grid-template-areas-page` |
| `content-visibility-{auto,hidden,visible}` | With `auto`, the browser saves the work for what is not on the screen, such as most of a long list |
| `contain-intrinsic-size-auto-40`, `contain-intrinsic-size-40`, `contain-intrinsic-size-none` | How large such a thing counts until then. With `auto`, that is its last real size, if there was one |
| `overflow-anchor-{auto,none}` | Whether the page stays where it is when something further up gets larger |
| `overflow-clip-margin-2` | How far something can stick out of `overflow-clip` |
| `column-span-{all,none}`, `column-fill-{auto,balance}` | With `columns-3`: a title over all columns, and whether they get equally long |

### A menu next to its button

| Class | What it is for |
|---|---|
| `anchor-name-[--menu]`, `anchor-name-none` | A name for the button |
| `position-anchor-[--menu]`, `position-anchor-auto` | The menu says which button it belongs to. A `popover` that the button opens knows that without names |
| `position-area-{none,top,right,bottom,left,center}`, `position-area-{top,bottom}-{left,right,span-left,span-right,span-all}`, `position-area-{left,right}-span-{top,bottom,all}` | Where the menu is. `bottom-span-right` is below the button, from its left edge on |
| `position-try-{none,flip-block,flip-inline,flip-start}` | The other side, if there is no room. `flip-block` is up or down |

### Movement

| Class | What it is for |
|---|---|
| `transition-fade` | For `opacity-0 invisible` and back. A thing that is also `invisible` can't be clicked or reached with the keyboard |
| `interpolate-size-{allow,numeric}` | With `allow` on the `<html>` element, `transition-all` works from `h-0` to `h-auto` too |
| `animation-timing-function-{linear,ease,in,out,in-out,step-start,step-end}` | What Tailwind's `ease-in` is for a transition, for an animation such as `animate-bounce` |
| `animation-timeline-{scroll,view,auto,none}` | An animation that follows the scrolling, of the page or of the element through the window |
| `animation-range-{normal,cover,contain,entry,exit,entry-crossing,exit-crossing}` | Which part of the way it takes |
| `view-transition-name-[header]`, `view-transition-name-{none,match-element}`, `view-transition-class-[card]`, `view-transition-class-none` | Names for what moves when one page becomes the next |
| `view-transition-old:animate-none`, `view-transition-new:duration-300`, `view-transition-group:z-10`, `view-transition-image-pair:isolate` | How it moves. These are for the `<html>` element |

### Text

| Class | What it is for |
|---|---|
| `font-450` | A weight for which Tailwind has no name |
| `{small-caps,all-small-caps,titling-caps,normal-caps}` | Small capital letters |
| `font-variant-ligatures-{normal,none,common-ligatures,no-common-ligatures,discretionary-ligatures,no-discretionary-ligatures,historical-ligatures,no-historical-ligatures,contextual,no-contextual}` | Whether letters grow together, such as the `->` in some fonts for code |
| `font-kerning-{auto,normal,none}` | Whether some pairs of letters come closer to each other |
| `text-box-trim-{both,start,end,none}`, `text-box-edge-{cap,ex,text}` | `text-box-trim-both text-box-edge-cap` takes away the room above and below the letters, so that a text is really in the middle of its button |
| `word-spacing-1`, `-word-spacing-1`, `word-spacing-normal` | The room between words |
| `text-stable` | While somebody writes a text, the lines above stay as they are |
| `decoration-skip-ink-{auto,none,all}`, `underline-position-{auto,under,from-font,left,right}` | Where a line under the text is, and whether it stops at letters such as g |
| `text-stroke-2`, `text-stroke-red-500`, `paint-order-{normal,fill,stroke,markers}` | A line around the letters. With `paint-order-stroke` it is behind them |
| `writing-mode-{horizontal-tb,vertical-rl,vertical-lr,sideways-rl,sideways-lr}`, `text-orientation-{mixed,upright,sideways}` | Text from top to bottom |
| `direction-{ltr,rtl}`, `unicode-bidi-{normal,embed,isolate,bidi-override,isolate-override,plaintext}` | Text from right to left, where HTML's `dir` is not enough |

### Shadows, corners, pictures and SVG

| Class | What it is for |
|---|---|
| `shadow-{up,left,right}-{2xs,xs,sm,md,lg,xl,2xl}` | Tailwind's shadows in another direction, such as up for a bar at the bottom |
| `corner-{round,squircle,square,bevel,scoop,notch}`, `corner-{s,e,t,r,b,l,ss,se,ee,es,tl,tr,br,bl}-{round,squircle,square,bevel,scoop,notch}` | The form of the corners that `rounded-xl` makes |
| `image-rendering-{auto,pixelated,crisp-edges}` | How the browser makes a small picture larger. `pixelated` is for a QR code |
| `print-color-adjust-{economy,exact}` | With `exact`, backgrounds are printed too |
| `stroke-linecap-{butt,round,square}`, `stroke-linejoin-{miter,round,bevel}`, `stroke-dasharray-4`, `stroke-dasharray-none`, `stroke-dashoffset-4`, `-stroke-dashoffset-4`, `stroke-opacity-50` | The lines of an SVG |
| `fill-opacity-50`, `fill-rule-{nonzero,evenodd}` | Its areas |
| `text-anchor-{start,middle,end}`, `dominant-baseline-{auto,alphabetic,central,hanging,ideographic,mathematical,middle}`, `alignment-baseline-{baseline,alphabetic,central,hanging,ideographic,mathematical,middle}` | Where the text in it is |
| `vector-effect-{none,non-scaling-stroke}` | With `non-scaling-stroke`, a line stays as wide as it is when the SVG gets larger |

## What works in which browser

Where a browser doesn't know something, the page looks as without the class. As of December 2026:

- **Not in Firefox:** `interpolate-size-*`, `corner-*`, `tap-highlight-*`, `user-drag-*` and `picker-icon:`. Its search fields have no x, so `clear-icon:` has nothing to do there.
- **Not in Safari:** `interpolate-size-*`, `overflow-clip-margin-*`, and `tap-highlight-*` on a Mac.
- **Only on iPhones and iPads:** `touch-callout-*`.
- **New in 2026,** so not in the browsers of people who don't update:
  - in Firefox the menu next to its button, `animation-timeline-*`, `animation-range-*`, `text-box-*`, `overflow-clip-margin-*` and `alignment-baseline-*`
  - in Safari `corner-*`, `overflow-anchor-*` and `picker-icon:` for a `<select>`
  - in Chrome `image-rendering-crisp-edges` and `decoration-skip-ink-all`

## What has no class here

- **CSS that only ever takes words of your own.** `[counter-reset:step]` is as short as a class would be, and so are `[clip-path:circle()]`, `[quotes:none]` and `[font-variation-settings:'slnt'_-10]`.
- **The delay, the direction and the end of an animation.** `@import "tw-animate-css";` has `animation-delay-150`, `direction-reverse`, `repeat-3` and more. It is [part of go4wind](config.md#tailwind-4) too, and works together with these.
- **Edges that fade while one scrolls,** and hidden scrollbars. `@import "shadcn/tailwind.css";` has `scroll-fade` and `no-scrollbar`, and is part of go4wind as well.
- **Low screens.** With `@custom-variant short (@media (height < 40rem));` in your stylesheet there is a `short:hidden`.
- **Sizes that grow with the screen.** `text-[clamp(1rem,4vw,2rem)]` has three numbers that are different in each project.

## Good to know

- **How they are called:** Most have the name of the CSS property and its value: `writing-mode: vertical-rl` is `writing-mode-vertical-rl`. If Tailwind plans a class, as for `corner-shape`, the name is the one from there. Those with `safe` are the ones of the plugin [tailwindcss-safe-area](https://github.com/mvllow/tailwindcss-safe-area).
- **When Tailwind gets such a class itself,** go4wind leaves its own out from the version on that knows the new Tailwind, and the changelog says so. A test compares the two lists.
- **Below Tailwind's import:** Write the line after `@import "tailwindcss";`. It can't have a layer or a media query, as in `@import "go4wind/extra.css" layer(utilities);`, because `@utility` has to be at the top.
- **`--spacing` has to be in your theme.** If you take it out, with `--spacing: initial` or `--*: initial`, Tailwind stops with "The --spacing(…) function requires that the `--spacing` theme variable exists". The classes with a number need it.
- **Merging classes:** [`go4windmerge`](go.md#merge-conflicting-classes) knows them, because it reads your stylesheet. The npm package `tailwind-merge` and the Go packages that are made after it don't: of `rounded-lg rounded-inherit` they keep both, and then `rounded-lg` counts.
- **Editors:** Tailwind's [extension for editors](check.md#in-an-editor) doesn't find the file, and offers Tailwind's own classes as before. To have these there too, put [a copy of it](../tailwind4/css/go4wind/extra.css) next to your stylesheet and write `@import "./extra.css";`. The file is in Tailwind's own CSS, so npm's Tailwind builds with the copy as well, and so does `go4wind`.
