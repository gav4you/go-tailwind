# What Tailwind 4's CSS looks like in older browsers, and what our minifier could do about it

Measured on 2026-12-24 with go4wind from main at 0a607bd, and f16391d for the minifier, Tailwind 3.4.19 and 4.3.5, daisyUI 4.12.24 and 5.8.3, and headless Chromium 159, 109, 106, 92, 90 and 89. Old versions of Safari and Firefox couldn't be tried. What they know, and all shares, are from [caniuse-lite](https://www.npmjs.com/package/caniuse-lite) 1.0.30001835.

## How many page views it is about

| The browser | Share of page views | What is left of Tailwind 4 |
|---|---:|---|
| knows cascade layers, but not `oklch()`: Chrome and Edge 99 to 110, UC Browser | 1.7% (Chrome 109 alone: 0.5%) | everything but the colors of the theme |
| doesn't know cascade layers: Chrome before 99, Safari before 15.4, Internet Explorer, QQ Browser | 0.5% | nothing |

Chrome 109 is the last one for Windows 7 and 8. These counts come from public websites. They say little about screens that show one private app: televisions, signs, tablets on a wall, browsers inside phone apps.

## What breaks

4,000 elements with real class lists from public Go projects, drawn in an old and in a new Chromium. The number is how many of 100 look different. The first column shows how exact the comparison is, for Tailwind 3 needs nothing that these browsers lack.

| Chromium | Tailwind 3 | Tailwind 4 | with fallbacks for colors | with those and without layers |
|---|---:|---:|---:|---:|
| 109 | 0.3 | 13.5 | 0.8 | 0.8 |
| 106 | 0.4 | 13.8 | 1.1 | 1.1 |
| 92 | 0.4 | 100 | 100 | 1.6 |
| 90 | 0.4 | 100 | 100 | 1.7 |
| 89 | 0.4 | 100 | 100 | 1.7 |

- In Chromium 109, 529 of the 540 differences are colors. Text is black, and backgrounds and gradients are missing, so white text on a colored button can't be read. Only colors with an opacity, such as `bg-blue-500/50`, still work: Tailwind writes a fallback for them, but none for the colors themselves.
- 1,716 real daisyUI 5 components in Chromium 109: 60% look clearly different, and 424 have lost a background. With fallbacks 45% still do, but only 52 lack a background. The rest is darker than it should be, because there is no exact fallback for a mix with a color that is a variable. daisyUI 4 has the same trouble there, with 36%.
- With the fallbacks, 0 of 4,000 elements change in a new browser.

What the fallbacks don't mend:

- `bg-gradient-to-r`, the name from version 3, stays empty before Chrome 111. `bg-linear-to-r`, the new name, works. Tailwind has the fallback for the new name only.
- `translate-x-1/2`, `scale-95` and `rotate-45` do nothing before Chrome 104, `min-h-dvh` before 108.

## What the minifier can do already

Lightning CSS, which Tailwind uses to minify, writes such fallbacks when it is told to support older browsers. Tailwind's command has no option for that. Our port has the code too, and nothing in go4wind asks for it.

The original (1.33.0) and our port with Chrome 99, Safari 15.4 and Firefox 97 as the oldest browsers:

| | The same, byte for byte | Differ |
|---|---:|---:|
| 430 stylesheets of real projects | 428 | 2 |
| 5,120 test inputs, among them the original's own | 5,113 | 7 |

All nine lack the same thing: `-webkit-min-device-pixel-ratio` beside `min-resolution`, for Safari before 16.

The fallbacks add 516 bytes to the zipped stylesheet in the median (5.5%), and 1.5 KB or more in 1 of 10.

Taking the layers away as well helps the oldest browsers. But it changes which rule wins wherever a project's own CSS relies on layers, and daisyUI 5 does. Tailwind 3 works there as it is.

## Stylesheets that nobody minified

Tailwind 4 writes nested rules, and only `--minify` and `--optimize` take them apart. The oldest browsers that Tailwind supports, Chrome 111 and Safari 16.4, don't know nesting: Chrome does from 112 on, Safari from 16.5, Firefox from 117. There, classes such as `hover:underline` and `md:flex` do nothing in a stylesheet that is neither minified nor optimized. Most browsers without nesting lack the colors or the layers too. Those that only stumble over the nesting have 0.5% of page views.

Of 405 Go projects with Tailwind 4, 212 have the built stylesheet in their repository:

| | Projects |
|---|---:|
| minified | 112 |
| **nested, as Tailwind writes it without an option** | **83** |
| without nested rules | 17 |

68 of the 83 have no command with `--minify` in any script, Makefile or README, so the nested one is what they publish.

What the two options make of these 83, in the median:

| | Size | Zipped | Lines |
|---|---:|---:|---:|
| as it is | 64.8 KB | 9.6 KB | 2,218 |
| `-optimize` | the same | the same (21 bytes less) | 2,672 |
| `-minify` | 50.8 KB | 8.6 KB | 1 or 2 |

`-optimize` takes all nested rules apart and keeps the lines, so git can still merge the changes of two people. It was tried on 80 of the 83. The other three have a class with `&amp;` in its name, and can't be read again as a stylesheet.
