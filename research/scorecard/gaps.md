<!-- Made from gaps.json by go run ./scorecard write. Change it there. -->

# Beating Tailwind

What people need and Tailwind doesn't give them, and whether go4wind does. Made on 2026-12-28 from Tailwind's open reports and wishes, from tools that others have made because of a gap, from CSS that browsers have, and from [the questions](../README.md) about real Go projects. It can never be complete.

- **Counts** is 3 for a gap that is about many, 2 for some, and 1 for few or when nobody has counted. [The rule](README.md#how-the-scores-are-made).
- **Work** is for what is missing. **Switch** says that a solution changes the CSS that go4wind shares with Tailwind, so it has to be something that people switch on.

## New CSS without classes

**39.6%.** CSS that browsers have, and for which Tailwind 4.3.5 has no class. In both, most of it can be written out, as in [text-box:trim-both]. go4wind has classes for much of it [in a stylesheet of its own](../../docs/extra-classes.md). A project switches them on by importing that, because they are new CSS for names that Tailwind passes over.

### Movement: 80%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| Move an element along a path | No class | no | Classes for the path, the distance and the direction | 1 | small, switch | [offset-path](https://developer.mozilla.org/docs/Web/CSS/Reference/Properties/offset-path) |
| Let the usual transition cover visibility too | The list of transition leaves visibility out | partly | transition-fade is for opacity and visibility. The usual transition stays as it is | 2 | small, switch | [discussion 3572](https://github.com/tailwindlabs/tailwindcss/discussions/3572), 20 votes |
| Move smoothly from one page or state to the next (view transitions) | No class | yes | Classes for the name and the class of an element, and variants for the parts of the change | 3 |  | [discussion 11669](https://github.com/tailwindlabs/tailwindcss/discussions/11669), [view-transition-name](https://developer.mozilla.org/docs/Web/CSS/Reference/Properties/view-transition-name), 220 votes |
| Delay, repeat, reverse, hold and pause an animation | No class | yes | tw-animate-css has these classes and is part of go4wind, so one line imports it | 2 |  | [discussion 3654](https://github.com/tailwindlabs/tailwindcss/discussions/3654), [tw-animate-css](https://github.com/Wombosvideo/tw-animate-css), 44 votes, 829 stars |
| Let an animation run with the scroll position | No class | yes | Classes for the timeline and its range | 1 |  | [tailwindcss-intersect](https://github.com/heidkaemper/tailwindcss-intersect), [animation-timeline](https://developer.mozilla.org/docs/Web/CSS/Reference/Properties/animation-timeline), 221 stars |
| Animate to the height of the content | No class | yes | interpolate-size-allow | 1 |  | [pull 20518](https://github.com/tailwindlabs/tailwindcss/pull/20518), [interpolate-size](https://developer.mozilla.org/docs/Web/CSS/Reference/Properties/interpolate-size), 1 vote |

### Layout and position: 75%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| Use divide and space on the same element | The line is at the edge of the element, not in the middle of the space | no | Would need other CSS for one of the two | 2 | medium, switch | [discussion 2466](https://github.com/tailwindlabs/tailwindcss/discussions/2466), 42 votes |
| Let text flow around a shape | No class | no | Classes for the shape and its margin | 1 | small, switch | [shape-outside](https://developer.mozilla.org/docs/Web/CSS/Reference/Properties/shape-outside) |
| Fill, rule and span text columns | No class | partly | Classes for column-fill and column-span, and none for column-rule | 2 | small, switch | [discussion 8354](https://github.com/tailwindlabs/tailwindcss/discussions/8354), [column-span](https://developer.mozilla.org/docs/Web/CSS/Reference/Properties/column-span), 34 votes |
| Put a menu or a tooltip next to its button (anchor positioning) | No class | yes | Classes for the anchor, the side and the fallbacks | 3 |  | [discussion 13790](https://github.com/tailwindlabs/tailwindcss/discussions/13790), [anchors](https://github.com/toolwind/anchors), 63 votes, 308 stars |
| As many grid columns as fit | No class | yes | Classes for auto-fill and auto-fit with a smallest width | 2 |  | [discussion 8705](https://github.com/tailwindlabs/tailwindcss/discussions/8705), [pull 8812](https://github.com/tailwindlabs/tailwindcss/pull/8812), 24 votes |
| Keep clear of the notch and the bar of a phone (safe areas) | No class | yes | Classes for padding, margin and position, with a smallest value or with an addition | 2 |  | [pull 19921](https://github.com/tailwindlabs/tailwindcss/pull/19921), [tailwindcss-safe-area](https://github.com/mvllow/tailwindcss-safe-area), 36 votes, 262 stars |
| Let clipped content reach a little further | No class | yes | Classes for overflow-clip-margin | 2 |  | [discussion 11367](https://github.com/tailwindlabs/tailwindcss/discussions/11367), 47 votes |
| Name the areas of a grid | No class | yes | Areas in the theme, and classes for them | 1 |  | [tailwindcss-grid-areas](https://github.com/SavvyWombat/tailwindcss-grid-areas), [grid-template-areas](https://developer.mozilla.org/docs/Web/CSS/Reference/Properties/grid-template-areas), 142 stars |
| Skip the work for what is off the screen | No class | yes | Classes for content-visibility and its size | 1 |  | [pull 20520](https://github.com/tailwindlabs/tailwindcss/pull/20520), [content-visibility](https://developer.mozilla.org/docs/Web/CSS/Reference/Properties/content-visibility), 1 vote |

### Text: 76.3%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| Text and spacing that grow with the screen | No class | no | Values that go from one size to another between two screens | 2 | medium, switch | [fluid-tailwind](https://github.com/barvian/fluid-tailwind), [tailwindcss-fluid-type](https://github.com/davidhellmann/tailwindcss-fluid-type), 1,775 stars |
| What Chinese, Japanese and Korean pages need: marks, small readings and line breaks | No class | no | Classes for text-emphasis, ruby and line-break | 1 | medium, switch | [text-emphasis](https://developer.mozilla.org/docs/Web/CSS/Reference/Properties/text-emphasis), [hyphenate-character](https://developer.mozilla.org/docs/Web/CSS/Reference/Properties/hyphenate-character) |
| Numbered headings and quotation marks | No class | no | Classes for counters and quotes | 1 | small, switch | [counter-increment](https://developer.mozilla.org/docs/Web/CSS/Reference/Properties/counter-increment), [quotes](https://developer.mozilla.org/docs/Web/CSS/Reference/Properties/quotes) |
| Kerning, made-up bold and colored fonts | No class | partly | Classes for font-kerning, and none for font-synthesis and font-palette | 1 | small, switch | [font-kerning](https://developer.mozilla.org/docs/Web/CSS/Reference/Properties/font-kerning) |
| Trim the empty space above and below a text | No class | yes | Classes for text-box-trim and text-box-edge | 3 |  | [discussion 17634](https://github.com/tailwindlabs/tailwindcss/discussions/17634), [capsize](https://github.com/seek-oss/capsize), 68 votes, 1,741 stars |
| Small capitals and other letter forms | No class | yes | Classes for small and titling capitals and for ligatures | 2 |  | [discussion 3680](https://github.com/tailwindlabs/tailwindcss/discussions/3680), [font-variant-caps](https://developer.mozilla.org/docs/Web/CSS/Reference/Properties/font-variant-caps), 43 votes |
| Any weight of a variable font, such as font-450 | Only the nine named weights, and font-[450] | yes | Any number as the weight | 2 |  | [discussion 3225](https://github.com/tailwindlabs/tailwindcss/discussions/3225), [font-variation-settings](https://developer.mozilla.org/docs/Web/CSS/Reference/Properties/font-variation-settings), 40 votes |
| Text from top to bottom | No class | yes | Classes for writing-mode and text-orientation | 2 |  | [discussion 5237](https://github.com/tailwindlabs/tailwindcss/discussions/5237), 24 votes |
| Decide whether an underline skips letters, and where it is | No class | yes | Classes for skip-ink and the position | 2 |  | [discussion 12503](https://github.com/tailwindlabs/tailwindcss/discussions/12503), 25 votes |
| Outlined letters | No class | yes | Classes for the width, the color and the order of painting | 1 |  | [-webkit-text-stroke](https://developer.mozilla.org/docs/Web/CSS/Reference/Properties/-webkit-text-stroke), [paint-order](https://developer.mozilla.org/docs/Web/CSS/Reference/Properties/paint-order) |
| Space between words | No class | yes | Classes with the values of the theme | 1 |  | [word-spacing](https://developer.mozilla.org/docs/Web/CSS/Reference/Properties/word-spacing) |
| Keep a text from jumping while somebody edits it | No class | yes | text-stable | 1 |  | [pull 20519](https://github.com/tailwindlabs/tailwindcss/pull/20519), 1 vote |

### Drawing, borders and shadows: 72.7%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| A picture or a gradient as the border | No class | no | Classes for border-image | 2 | small, switch | [discussion 11009](https://github.com/tailwindlabs/tailwindcss/discussions/11009), 33 votes |
| A shadow that shows there is more to scroll | No class | partly | shadcn/tailwind.css has scroll-fade and is part of go4wind. The edge fades there, without a shadow | 2 | medium, switch | [discussion 10511](https://github.com/tailwindlabs/tailwindcss/discussions/10511), 33 votes |
| More for SVG: line ends, dashes, opacity, text anchors | No class | yes | Classes for eleven properties | 3 |  | [discussion 6089](https://github.com/tailwindlabs/tailwindcss/discussions/6089), 113 votes |
| A shadow on one side only | No class | yes | Tailwind's shadows in three more directions | 2 |  | [discussion 3590](https://github.com/tailwindlabs/tailwindcss/discussions/3590), 28 votes |
| Corners that are not round | No class | yes | Classes for corner-shape | 1 |  | [pull 19298](https://github.com/tailwindlabs/tailwindcss/pull/19298), [corner-shape](https://github.com/toolwind/corner-shape), 17 votes, 227 stars |
| Keep the pixels of a small picture sharp | No class | yes | image-rendering-pixelated | 1 |  | [image-rendering](https://developer.mozilla.org/docs/Web/CSS/Reference/Properties/image-rendering) |

### The browser's own behavior: 71.4%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| Own colors in fields that the browser filled in | No class | no | One utility for the field and its text | 2 | small, switch | [discussion 9621](https://github.com/tailwindlabs/tailwindcss/discussions/9621), 25 votes |
| Take any property from the parent (inherit) | Only for colors, and a few more | partly | Classes for the corners, the size, gaps, the font and the pointer. Others as in p-[inherit] | 3 | small, switch | [discussion 1361](https://github.com/tailwindlabs/tailwindcss/discussions/1361), 55 votes |
| Say what a printed page keeps: colors, page names | No class | partly | Classes for print-color-adjust, and none for page | 1 | small, switch | [print-color-adjust](https://developer.mozilla.org/docs/Web/CSS/Reference/Properties/print-color-adjust) |
| Stop a picture from being dragged | No class | yes | user-drag-none | 2 |  | [discussion 8733](https://github.com/tailwindlabs/tailwindcss/discussions/8733), 44 votes |
| Turn off the flash when a link is tapped | No class | yes | Classes for the tap color | 2 |  | [discussion 2984](https://github.com/tailwindlabs/tailwindcss/discussions/2984), 31 votes |
| Hide the arrows of a number field | No class | yes | spin-button-none | 2 |  | [discussion 3275](https://github.com/tailwindlabs/tailwindcss/discussions/3275), 21 votes |
| Stop the page from jumping when something loads above | No class | yes | Two classes | 1 |  | [overflow-anchor](https://developer.mozilla.org/docs/Web/CSS/Reference/Properties/overflow-anchor) |
| Set the direction of a text | No class | yes | Classes for direction and unicode-bidi | 1 |  | [direction](https://developer.mozilla.org/docs/Web/CSS/Reference/Properties/direction) |

### States and conditions: 14.2%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| Styles by the height of the screen or the container | Variants only for the width | no | Variants for heights | 1 | small, switch | [pull 13389](https://github.com/tailwindlabs/tailwindcss/pull/13389), 5 votes |
| Styles while a header sticks to the top | No class | no | Variants for scroll-state | 1 | medium, switch | [@container](https://developer.mozilla.org/docs/Web/CSS/Reference/At-rules/@container) |
| Styles for fullscreen and picture in picture | No class | no | Two variants | 1 | small, switch | [:fullscreen](https://developer.mozilla.org/docs/Web/CSS/Reference/Selectors/:fullscreen) |
| Styles by language | No class | no | One variant with a value | 1 | small, switch | [:lang](https://developer.mozilla.org/docs/Web/CSS/Reference/Selectors/:lang) |
| Styles for less transparency and for better screens | No class | no | Variants for the media features | 1 | small, switch | [prefers-reduced-transparency](https://developer.mozilla.org/docs/Web/CSS/Reference/At-rules/@media/prefers-reduced-transparency), [dynamic-range](https://developer.mozilla.org/docs/Web/CSS/Reference/At-rules/@media/dynamic-range) |
| Style the parts of a web component from outside | No class | no | Variants for part, slotted and host | 1 | small, switch | [::part](https://developer.mozilla.org/docs/Web/CSS/Reference/Selectors/::part) |
| Styles for an app that somebody installed | No class | yes | The variant standalone | 1 |  | [pull 20199](https://github.com/tailwindlabs/tailwindcss/pull/20199), 2 votes |

## Tailwind's known mistakes

**100%.** Open reports and corrections in Tailwind's repository that touch the CSS, each tried with Tailwind 4.3.5 and with go4wind. go4wind writes the same bytes, so it has the same mistakes, until a stylesheet has [one line that corrects them](../../docs/fixes.md). What the table says about go4wind is with that line. Only the two crashes need none. The number of projects says in how many of 553 public ones a page looks different because of a mistake.

### Colors, shadows and gradients: 100%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| The offsets of a shadow are lost when its color comes first | Reported, open | yes | The color can come first or last | 1 |  | [pull 20886](https://github.com/tailwindlabs/tailwindcss/pull/20886), 1 of 553 projects |
| abs(), round() and other functions in the lengths of a shadow break it when a color is set | Reported, open | yes | All functions that calculate are read as lengths | 1 |  | [pull 20875](https://github.com/tailwindlabs/tailwindcss/pull/20875), 0 of 553 projects |
| Angles in a conic gradient replace its colors | Reported, open | yes | An angle says where the color is, and the colors stay | 1 |  | [issue 20860](https://github.com/tailwindlabs/tailwindcss/issues/20860), [pull 20861](https://github.com/tailwindlabs/tailwindcss/pull/20861), 0 of 553 projects |
| A conic mask with a spacing value is not valid CSS | Reported, open | yes | Is no class, so `go4wind check` finds it. An angle and a percentage work | 1 |  | [pull 20859](https://github.com/tailwindlabs/tailwindcss/pull/20859), 0 of 553 projects |
| drop-shadow passes over its opacity when it has no size | Reported, open | yes | The opacity counts | 1 |  | [pull 20445](https://github.com/tailwindlabs/tailwindcss/pull/20445), 1 vote, 0 of 553 projects |
| An opacity above 100 is accepted | Reported, open | yes | Is no class, so `go4wind check` finds it | 1 |  | [pull 20609](https://github.com/tailwindlabs/tailwindcss/pull/20609), 1 vote, 0 of 553 projects |
| The fallback for color-mix() loses the opacity when the theme has a prefix | Reported, open | yes | Has the opacity, with a prefix too | 1 |  | [pull 20606](https://github.com/tailwindlabs/tailwindcss/pull/20606), 1 vote, 3 of 553 projects |
| The fallback for color-mix() misses keys with escaped characters | Reported, open | yes | Finds these keys too | 1 |  | [pull 20735](https://github.com/tailwindlabs/tailwindcss/pull/20735), 1 vote, 0 of 553 projects |
| Decimal opacities have rounding errors in them | Reported, open | yes | 7% is written as 7% | 1 |  | [pull 20788](https://github.com/tailwindlabs/tailwindcss/pull/20788), 0 of 553 projects |
| An opacity on a keyword such as inherit gives CSS that is not valid | Reported, open | yes | Is no class, so `go4wind check` finds it | 1 |  | [pull 20784](https://github.com/tailwindlabs/tailwindcss/pull/20784), 0 of 553 projects |
| Spaces in a list of images are read wrongly | Reported, open | yes | The images are found, with a space in front too | 1 |  | [pull 20789](https://github.com/tailwindlabs/tailwindcss/pull/20789), 0 of 553 projects |

### The theme: 100%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| Theme variables in var() with capital letters are left out | Reported, open | yes | They are in the stylesheet | 1 |  | [pull 20887](https://github.com/tailwindlabs/tailwindcss/pull/20887), 0 of 553 projects |
| A key such as spacing-none takes the place of a class like leading-none | Reported, open | yes | `leading-none` stays as it is, and `max-w-md` goes by `--container-md` | 1 |  | [issue 19722](https://github.com/tailwindlabs/tailwindcss/issues/19722), [pull 20394](https://github.com/tailwindlabs/tailwindcss/pull/20394), 1 vote, 2 of 553 projects |
| A theme that comes after @reference loses its variables | Reported, open | yes | The variables are there | 1 |  | [pull 20832](https://github.com/tailwindlabs/tailwindcss/pull/20832), 0 of 553 projects |
| Rules next to a theme that is not used are left out | Reported, open | yes | The rules stay | 1 |  | [pull 20829](https://github.com/tailwindlabs/tailwindcss/pull/20829), 0 of 553 projects |
| Keyframes of your own do not replace those of the theme | Reported, open | yes | Yours win | 1 |  | [pull 20834](https://github.com/tailwindlabs/tailwindcss/pull/20834), 1 of 553 projects |
| Keyframes that only animation-name uses are left out | Reported, open | yes | They are in the stylesheet | 1 |  | [pull 20598](https://github.com/tailwindlabs/tailwindcss/pull/20598), 1 vote, 0 of 553 projects |
| A slash in a key such as width.1/2 counts as an opacity | Reported, open | yes | The key is looked for first | 1 |  | [pull 20604](https://github.com/tailwindlabs/tailwindcss/pull/20604), 1 vote, 0 of 553 projects |
| A key such as text-stroke-red also makes text-* classes that nobody meant | Reported, open | yes | The key is only for the utility with the longest name that fits | 1 |  | [issue 18102](https://github.com/tailwindlabs/tailwindcss/issues/18102), 1 vote, 0 of 553 projects |

### Order, layers and selectors: 100%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| Styles that a plugin adds as components land in the utilities layer | Reported, open | yes | They are in `@layer components`, as with version 3. Your own rules there can change them, and all utilities win | 3 |  | [issue 15045](https://github.com/tailwindlabs/tailwindcss/issues/15045), 52 votes, 0 of 553 projects |
| hover: does nothing on some Windows computers, because Chromium says that they have no mouse | Reported, open | yes | It works on every screen from 1,200 pixels on, whatever the browser says about a mouse | 2 |  | [issue 16531](https://github.com/tailwindlabs/tailwindcss/issues/16531), 24 votes |
| Logical sizes are sorted after the others, so the wrong one wins | Reported, open | yes | They come with the other sizes | 1 |  | [pull 20555](https://github.com/tailwindlabs/tailwindcss/pull/20555), 2 votes, 0 of 553 projects |
| A utility of your own with a shorthand is sorted behind the single properties | Reported, open | yes | It comes in front of them, with `grid` and `container` too | 1 |  | [pull 20833](https://github.com/tailwindlabs/tailwindcss/pull/20833), 2 of 553 projects |
| Two layers without a name become one | Reported, open | yes | They stay two | 1 |  | [pull 20828](https://github.com/tailwindlabs/tailwindcss/pull/20828), 0 of 553 projects |
| Selectors that start with * are lost when rules are flattened | Reported, open | yes | The selector stays whole | 1 |  | [pull 20835](https://github.com/tailwindlabs/tailwindcss/pull/20835), 0 of 553 projects |
| group-* and peer-* do not work with a variant of your own that is made of others | Reported, open | yes | They work with it | 1 |  | [pull 20827](https://github.com/tailwindlabs/tailwindcss/pull/20827), 0 of 553 projects |
| not-* takes back only one of two conditions | Reported, open | yes | It takes back both | 1 |  | [pull 20664](https://github.com/tailwindlabs/tailwindcss/pull/20664), 1 vote, 0 of 553 projects |
| A layer or a condition that is there twice in an @import is not reported | Reported, open | yes | An error that says which part is there twice | 1 |  | [pull 20732](https://github.com/tailwindlabs/tailwindcss/pull/20732), 1 vote, 0 of 553 projects |

### Reading CSS and class names: 100%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| Underscores in the names of variables get lost behind an operator | Reported, open | yes | The names stay as they are | 1 |  | [pull 20853](https://github.com/tailwindlabs/tailwindcss/pull/20853), 0 of 553 projects |
| Words in front of a closing bracket that is too many are left out | Reported, open | yes | The words stay | 1 |  | [pull 20783](https://github.com/tailwindlabs/tailwindcss/pull/20783), 0 of 553 projects |
| Values with a curly bracket too many are accepted | Reported, open | yes | They are no classes | 1 |  | [pull 20766](https://github.com/tailwindlabs/tailwindcss/pull/20766), 0 of 553 projects |
| CSS that is written in capital letters is not understood | Reported, open | yes | It is read like CSS in small ones | 1 |  | [pull 20738](https://github.com/tailwindlabs/tailwindcss/pull/20738), 1 vote, 0 of 553 projects |
| Old line ends of a Mac are not taken for line ends | Reported, open | yes | They are line ends | 1 |  | [pull 20630](https://github.com/tailwindlabs/tailwindcss/pull/20630), 1 vote, 0 of 553 projects |

### Configs and plugins in JavaScript: 100%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| A key 1 in a config is lost | Reported, open | yes | It is a key like the others | 1 |  | [issue 19250](https://github.com/tailwindlabs/tailwindcss/issues/19250), [pull 19254](https://github.com/tailwindlabs/tailwindcss/pull/19254), 2 votes, 0 of 553 projects |
| Values named DEFAULT are not used by transition, by divide-x and for the color of ring | Reported, open | yes | They are used | 1 |  | [pull 20825](https://github.com/tailwindlabs/tailwindcss/pull/20825), 0 of 553 projects |
| Screens for the container are sorted from large to small | Reported, open | yes | They are sorted from small to large | 1 |  | [pull 20872](https://github.com/tailwindlabs/tailwindcss/pull/20872), 0 of 553 projects |
| Fallbacks in the styles of a plugin get wrong names | Reported, open | yes | The names are written as in CSS | 1 |  | [pull 20830](https://github.com/tailwindlabs/tailwindcss/pull/20830), 0 of 553 projects |
| important with a selector is lost when the import has source() | Reported, open | yes | The selector is there | 1 |  | [pull 20826](https://github.com/tailwindlabs/tailwindcss/pull/20826), 0 of 553 projects |

### Base styles: 100%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| Margins on web components are reset from outside | Reported, open | yes | The base styles only reset the elements of HTML | 1 |  | [issue 15864](https://github.com/tailwindlabs/tailwindcss/issues/15864), 17 votes |
| A popover is no longer in the middle | Reported, open | yes | Popovers and dialogs are in the middle | 1 |  | [pull 17945](https://github.com/tailwindlabs/tailwindcss/pull/17945), [17593](https://github.com/tailwindlabs/tailwindcss/issues/17593), 1 vote |
| A caption for screen readers shows in Firefox | Reported, open | yes | It is hidden there too | 1 |  | [pull 20521](https://github.com/tailwindlabs/tailwindcss/pull/20521), 1 vote |
| Fields have no background since version 4 | Reported, open | yes | They have the browser's own, as with version 3 | 1 |  | [issue 17646](https://github.com/tailwindlabs/tailwindcss/issues/17646), 10 votes |

### Crashes and unclear errors: 100%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| A wrong pattern in @source ends the program with a crash | Reported, open | yes | An error that names the pattern | 1 |  | [pull 20773](https://github.com/tailwindlabs/tailwindcss/pull/20773) |
| A list of fonts with settings in a config ends the program with a crash | Reported, open | yes | The CSS that was meant | 1 |  | [pull 20869](https://github.com/tailwindlabs/tailwindcss/pull/20869) |
| A comment without an end is taken as it is | Reported, open | yes | An error that names the line | 1 |  | [pull 20797](https://github.com/tailwindlabs/tailwindcss/pull/20797), 0 of 553 projects |

## Finding class names

**62.5%.** Which files are read, and what becomes of class names that no file has in full.

### Files that should not be read: 50%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| What git ignores on the whole computer is read | Reads only the .gitignore of the project | no | Same as Tailwind | 1 | small, switch | [issue 20509](https://github.com/tailwindlabs/tailwindcss/issues/20509), [pull 20524](https://github.com/tailwindlabs/tailwindcss/pull/20524), 1 vote |
| One file in node_modules brings in its whole folder | Reads the folder | no | Same as Tailwind | 1 | small, switch | [issue 20637](https://github.com/tailwindlabs/tailwindcss/issues/20637), [pull 20649](https://github.com/tailwindlabs/tailwindcss/pull/20649), [pull 20406](https://github.com/tailwindlabs/tailwindcss/pull/20406), 2 votes |
| Parts of a regular expression count as a class | Known, corrected for the next version | no | Same as Tailwind, until Tailwind releases it. Built in [#248](https://github.com/gav4you/go-tailwind/pull/248), not merged yet | 1 | small, switch | [issue 20654](https://github.com/tailwindlabs/tailwindcss/issues/20654), [pull 20656](https://github.com/tailwindlabs/tailwindcss/pull/20656), 1 vote |
| A compiled program in the folder adds the words in it to the CSS | Reads it like a page | yes | Leaves compiled programs out. After go build one lies in the folder of 6 in 10 projects | 1 |  | [Q36](../questions/036-what-does-a-compiled-go-program-in-the-project.md) |
| Go's caches and vendored tools are read too | Reads them | yes | Leaves them out | 1 |  | [Q25](../questions/025-what-does-a-go-developer-have-to-do-and-wait-for.md) |
| A file that is no page makes up a large part of the stylesheet | Says nothing | yes | The check names the file and the line that leaves it out | 1 |  | [Q24](../questions/024-how-many-projects-scan-minified-or-generated.md) |

### Files that are missed: 75%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| Ruby inside Haml, and Pug inside Vue | Misses some classes | no | Same as Tailwind | 1 | small, switch | [pull 20824](https://github.com/tailwindlabs/tailwindcss/pull/20824), [pull 20475](https://github.com/tailwindlabs/tailwindcss/pull/20475), 1 vote |
| Packages in a workspace with Yarn and no node_modules | Finds no classes there | yes | Reads the packages | 1 |  | [issue 17739](https://github.com/tailwindlabs/tailwindcss/issues/17739), [pull 20485](https://github.com/tailwindlabs/tailwindcss/pull/20485), 1 vote |
| Components in the Go modules that a project imports | Each project writes a script or copies the files | yes | Finds them by itself, for templ and gomponents | 1 |  | [Q28](../questions/028-do-the-component-libraries-for-templ-work-with.md), [Q29](../questions/029-does-go4wind-serve-projects-with-gomponents-as.md), [Q48](../questions/048-does-go4wind-find-the-classes-of-component-libraries.md) |
| Template languages of Go: jet, quicktemplate, pongo2, gsx and more | Reads them as text | yes | Reads them as text, and the check knows them too | 1 |  | [Q42](../questions/042-which-other-template-languages-do-go-projects.md) |

### Why a class has no CSS: 100%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| A page that no content pattern covers | Never says so | yes | The check names the page | 2 |  | [Q17](../questions/017-how-can-someone-find-out-why-a-class-is-missing.md), 42 of 534 projects |
| A stylesheet without a single class | Version 3 warns, version 4 does not | yes | Says why, and which line to change | 2 |  | [Q39](../questions/039-how-often-does-a-content-pattern-or-source-match.md), 44 of 970 projects |
| A class that is put together at run time | Never says so | yes | The check names the place and says what to write | 1 |  | [Q17](../questions/017-how-can-someone-find-out-why-a-class-is-missing.md) |

## Telling you what is wrong

**79.2%.** What somebody finds out about mistakes in the pages without looking at each one. Tailwind has a part of this in its extension for editors and nothing on the command line.

### Classes that do not exist: 100%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| Name the classes that daisyUI 5 has dropped | No | yes | With the new name | 3 |  | [Q68](../questions/068-which-mistakes-with-daisyui-does-daisyui-lint.md), 39 of 72 projects |
| Report unknown classes on the command line and in tests | Only in an editor, and not for unknown names | yes | go4wind check, also from Go | 2 |  | [discussion 5698](https://github.com/tailwindlabs/tailwindcss/discussions/5698), [eslint-plugin-better-tailwindcss](https://github.com/schoero/eslint-plugin-better-tailwindcss), [Q32](../questions/032-how-many-of-the-problems-that-go4wind-check-reports.md), 37 votes, 883 stars |
| Say which color, plugin or screen is missing | No | yes | Names it, and the line to add | 2 |  | [Q32](../questions/032-how-many-of-the-problems-that-go4wind-check-reports.md), [Q88](../questions/088-which-mistakes-in-real-projects-does-go4wind-check.md), 79 of 937 projects |
| Name the classes that version 4 has dropped | No | yes | With the new name | 1 |  | [Q9](../questions/009-which-changes-from-version-3-to-4-can-be.md), [Q32](../questions/032-how-many-of-the-problems-that-go4wind-check-reports.md) |
| Say that a config from version 3 is not read any more | No | yes | With the line that loads it | 1 |  | [Q121](../questions/121-how-many-projects-with-tailwind-4-still-have-a.md), 7 of 407 projects |

### Classes that have no effect: 89.4%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| A class that a script adds and that loses | No | no | Open question, needs a look into scripts | 1 | large | [Q120](../questions/120-does-a-class-that-a-script-adds-such-as-hidden.md) |
| Classes that do nothing and do no harm, such as w-4 on a text | No | no | Left out so far, because most do no harm. Could be asked for | 1 | small | [Q112](../questions/112-which-classes-do-nothing-because-the-one-that.md), [Q113](../questions/113-which-sizes-do-nothing-because-the-element-is-a.md), 22 of 949 projects |
| Two classes for the same thing | In an editor, for one list | yes | When the one that was written last loses | 2 |  | [Q13](../questions/013-should-go4wind-check-also-find-classes-that.md), 44 of 949 projects |
| A class under a condition that never wins | No | yes | Reads templates, clsx, Alpine and more | 2 |  | [Q111](../questions/111-does-a-class-that-is-there-under-a-condition-win.md), 47 of 949 projects |
| A rule of your own that switches Tailwind's classes off | No | yes | With the layer it belongs in | 2 |  | [Q109](../questions/109-which-rules-in-a-project-s-own-css-switch-the.md), 38 of 432 projects |
| Classes for fields that need the forms plugin | No | yes | With the classes that work without it | 2 |  | [Q112](../questions/112-which-classes-do-nothing-because-the-one-that.md), 75 of 949 projects |
| A long text that truncate does not cut | No | yes | With the element to change | 2 |  | [Q114](../questions/114-which-texts-with-truncate-are-not-cut-when-they.md), 47 of 949 projects |
| A value that no browser can read, such as w-[500] | No | yes | With the value to write | 2 |  | [discussion 8863](https://github.com/tailwindlabs/tailwindcss/discussions/8863), 1 vote, 37 of 847 projects |
| A switch for the dark theme that does nothing | No | yes | With the line for the stylesheet | 2 |  | [Q124](../questions/124-in-how-many-projects-does-the-switch-for-the-dark.md), 30 of 949 projects |
| Something with sticky that never sticks | No | yes | With the element around it to change | 2 |  | [Q125](../questions/125-which-elements-with-sticky-never-stick-and-can.md), 18 of 183 projects |
| hidden that does not hide next to inline-flex | No | yes | With what to write | 1 |  | [Q110](../questions/110-which-elements-does-hidden-no-longer-hide-with.md), 2 of 422 projects |

### Pages that some people cannot use: 71%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| Text that is too faint to read | No | no | Would need to know what is behind a text. The check can already put pages together | 3 | large | [Q65](../questions/065-how-many-pages-have-text-that-is-too-faint-to.md), 310 of 906 projects |
| A button without a name on a phone | No | no | Open question | 1 | medium | [Q127](../questions/127-which-buttons-have-no-name-on-a-phone-because-the.md) |
| A focus that is invisible in a contrast theme of Windows | No | partly | Three lines in the documentation. The check could name the places | 3 | small | [Q123](../questions/123-should-go4wind-check-say-that-a-contrast-theme-of.md), 102 of 407 projects |
| A page that is wider than a phone | No | yes | In the page itself, in the live preview: with the element, and a class that was tried | 3 |  | [Q126](../questions/126-which-pages-are-wider-than-a-phone-because-of-a.md), [Q132](../questions/132-can-the-live-preview-name-the-element-that-makes.md), 163 of 716 projects |
| A field at which an iPhone makes the whole page larger | No | yes | In the page itself, in the live preview, when somebody taps the field: with the class to write | 3 |  | [Q136](../questions/136-on-how-many-pages-does-an-iphone-zoom-in-when.md), 194 of 482 projects |
| A button without a focus outline | No | yes | With what to write | 2 |  | [Q116](../questions/116-which-elements-lose-the-browser-s-focus-outline.md), 57 of 949 projects |
| A page that a phone shows very small | No | yes | With the line to add, which an editor can write. The live preview says so on a phone too | 2 |  | [Q134](../questions/134-which-pages-lack-the-tag-viewport-so-that-a-phone.md), 45 of 948 projects |
| A button that only shows under the mouse | No | yes | With the class for phones and the keyboard | 1 |  | [Q115](../questions/115-which-elements-only-show-under-the-mouse-so-that.md), 28 of 949 projects |
| A list with white text on white, or a black icon in a date field, because a dark page does not say that it is dark | No | yes | With the line for the stylesheet that corrects all of them, or a class for one field | 1 |  | [Q137](../questions/137-on-how-many-dark-pages-can-nobody-read-the-list.md), 13 of 907 projects |

### From the finding to the repair: 88.8%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| Write the report of a wrong stylesheet by itself | No | no | A command that collects what is needed, without the texts of the pages | 1 | small | [Q73](../questions/073-what-does-somebody-need-to-report-a-wrong.md) |
| Show each finding at its line in a pull request | No | yes | By itself, in a workflow on GitHub | 3 |  | [Q105](../questions/105-where-should-what-go4wind-check-finds-show-up-in.md), 380 of 1,303 projects |
| Rules of a team, such as no free values | No | yes | -forbid | 2 |  | [Q63](../questions/063-do-teams-have-rules-about-which-classes-to-use.md), 35 of 950 projects |
| Repair what was found, all at once | Wished for the editor | yes | In an editor, `go4wind lsp` repairs all of a file at once, also at each save | 2 |  | [discussion 19323](https://github.com/tailwindlabs/tailwindcss/discussions/19323), [Q107](../questions/107-could-go4wind-check-correct-what-it-finds-by.md), 29 votes |
| Say which cause most findings have | No | yes | In the last lines | 1 |  | [Q108](../questions/108-does-somebody-with-hundreds-of-findings-from.md) |

## Building and watching

**44.2%.** What a build can write, and whether each save arrives.

### What a build can write: 16.6%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| The first styles inside the page | No | no | A list of the classes above the fold can only come from a browser. The rest is a small build | 3 | large | [critical](https://github.com/addyosmani/critical), [Q60](../questions/060-do-apps-put-their-stylesheet-inside-the-page-and.md), 10,322 stars, 6 of 948 projects |
| Leave out rules of your own that no page uses | No | no | The check already knows all classes of the pages | 3 | medium, switch | [purgecss](https://github.com/FullHuman/purgecss), [Q44](../questions/044-how-much-of-their-own-css-do-projects-ship-that.md), 8,047 stars, 195 of 965 projects |
| Short random class names for production | No | no | Has to change the pages too, which a build in Go could do with templ | 3 | large, switch | [discussion 10593](https://github.com/tailwindlabs/tailwindcss/discussions/10593), [tailwindcss-mangle](https://github.com/sonofmagic/tailwindcss-mangle), 53 votes, 214 stars |
| Several stylesheets with one command | One each | no | One each. Each more costs 20 to 30 ms | 2 | small | [discussion 7698](https://github.com/tailwindlabs/tailwindcss/discussions/7698), [Q12](../questions/012-do-people-need-several-stylesheets-from-one-go4wind.md), 31 votes, 12 of 738 projects |
| Input and output in a file, not on the command line | No | no | Only as a line for go generate | 2 | small | [discussion 5033](https://github.com/tailwindlabs/tailwindcss/discussions/5033), 30 votes |
| One file for each kind of screen | No | no | Would split the finished stylesheet | 2 | medium, switch | [discussion 6904](https://github.com/tailwindlabs/tailwindcss/discussions/6904), 27 votes |
| Put the CSS of two builds on one page | No | no | Needs an order that both builds share | 2 | medium, switch | [discussion 12801](https://github.com/tailwindlabs/tailwindcss/discussions/12801), 43 votes |
| Tell other tools which classes there are and what they do | Only through an interface that is marked unstable | partly | ClassList, Variants and HasClass. Not the CSS of one class, nor its order | 3 | medium | [discussion 10348](https://github.com/tailwindlabs/tailwindcss/discussions/10348), 77 votes |
| Only the CSS that one page needs | No | partly | BuildText makes a stylesheet from the text of one page. There is no command for it | 1 | medium | [Q8](../questions/008-does-removing-unused-styles-for-each-page-make.md), [Q14](../questions/014-do-go-apps-need-stylesheets-that-are-built-while.md) |
| Choose which fallbacks for older browsers are written | No | partly | -browsers adds them for the browsers that you name. None can be left out | 1 | small, switch | [issue 20038](https://github.com/tailwindlabs/tailwindcss/issues/20038), [pull 20036](https://github.com/tailwindlabs/tailwindcss/pull/20036), [pull 20444](https://github.com/tailwindlabs/tailwindcss/pull/20444), 3 votes |
| See what makes a stylesheet large | No | partly | The check names a file that asks for a large part of it. No list by class or theme | 1 | small | [Q24](../questions/024-how-many-projects-scan-minified-or-generated.md), [windicss-analysis](https://github.com/windicss/windicss-analysis), 128 stars |
| The same input always gives the same file | Its minifier loses a rule in one of 128 runs | yes | Every run gives the same bytes | 1 |  | [run.sh](https://github.com/gav4you/go-tailwind/blob/main/research/bench/run.sh) |

### Watching: 90.9%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| A page that loads during a save finds no styles | The stylesheet is empty for a moment while it is written | no | Same as Tailwind. Built in [#245](https://github.com/gav4you/go-tailwind/pull/245), not merged yet | 1 | small | [utils.ts](https://github.com/tailwindlabs/tailwindcss/blob/v4.3.5/packages/%40tailwindcss-cli/src/commands/build/utils.ts) |
| A stylesheet or config outside of the folder is saved | The command misses it | yes | Arrives | 1 |  | [pull 20876](https://github.com/tailwindlabs/tailwindcss/pull/20876) |
| A missing import is there again | Stays an error for seconds | yes | Arrives | 1 |  | [issue 20638](https://github.com/tailwindlabs/tailwindcss/issues/20638), [pull 20639](https://github.com/tailwindlabs/tailwindcss/pull/20639), 2 votes |
| A class that is gone from the pages | Stays in the stylesheet until a new build | yes | Goes at once | 1 |  | [14730](https://github.com/tailwindlabs/tailwindcss/issues/14730) |
| A new file shows its styles in vite build --watch | Waits for the next edit in most projects | yes | Arrives | 1 |  | [NOTES.md](https://github.com/gav4you/go-tailwind/blob/main/NOTES.md) |
| A new file shows its styles in Vite's dev server | Waits until another file is saved | yes | Arrives | 1 |  | [NOTES.md](https://github.com/gav4you/go-tailwind/blob/main/NOTES.md) |
| A page of Vite's dev server goes on when a mistake is corrected | Not if the mistake was there when the server started. Then someone has to load the page again | yes | Always | 1 |  | [NOTES.md](https://github.com/gav4you/go-tailwind/blob/main/NOTES.md) |
| vite build --watch notices saves after a change of the branch | With Vite 5 to 7 it never hears of a file again that git has changed | yes | Arrives | 1 |  | [NOTES.md](https://github.com/gav4you/go-tailwind/blob/main/NOTES.md) |
| A build of webpack or Rspack goes on when a missing stylesheet comes | Waits until another file is saved | yes | Arrives | 1 |  | [NOTES.md](https://github.com/gav4you/go-tailwind/blob/main/NOTES.md) |
| Folders on a network or in a container | Needs an option | yes | Finds saves by itself where the system does not report them | 1 |  | [command.md](https://github.com/gav4you/go-tailwind/blob/main/docs/command.md#watch-mode) |
| Memory that grows until the computer stops | Reported for the native module | yes | No native module | 1 |  | [issue 20464](https://github.com/tailwindlabs/tailwindcss/issues/20464) |

### With other tools: 80%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| A plugin for Parcel 3, which takes programs in Go | Parcel has one of its own | no | Open question | 1 | medium | [Q129](../questions/129-could-go4wind-be-a-plugin-of-parcel-3-which-takes.md) |
| A plugin for the bundler of Bun | Wished for, not merged. Bun has one, with Tailwind 4.1.14 inside | yes | A file that go4wind writes. It is a plugin for esbuild too | 3 |  | [pull 16295](https://github.com/tailwindlabs/tailwindcss/pull/16295), [front-ends.md](https://github.com/gav4you/go-tailwind/blob/main/docs/front-ends.md#in-a-node-build), 89 votes |
| In a program with esbuild | Only through others | yes | A plugin in Go | 1 |  | [front-ends.md](https://github.com/gav4you/go-tailwind/blob/main/docs/front-ends.md#with-esbuild) |

### Without Node: 100%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| Common plugins without npm: daisyUI, shadcn, typography, forms, icons | Tailwind's own plugins are in its standalone program, others have to be there | yes | Part of go4wind, or read from one file | 3 |  | [daisyui](https://github.com/saadeghi/daisyui), [ui](https://github.com/shadcn-ui/ui), [iconify](https://github.com/iconify/iconify), 131,761 stars |
| Plugins and configs in JavaScript without npm | Reported that its standalone program can not load tailwindcss/plugin | yes | Read in Go, or run by the add-on | 1 |  | [intellisense 1301](https://github.com/tailwindlabs/tailwindcss-intellisense/issues/1301), 6 votes |
| Errors because a native module is missing or the wrong one | Common in containers and on rare systems | yes | No native module | 1 |  | [issue 17958](https://github.com/tailwindlabs/tailwindcss/issues/17958), [issue 16364](https://github.com/tailwindlabs/tailwindcss/issues/16364), [issue 20628](https://github.com/tailwindlabs/tailwindcss/issues/20628), [issue 19136](https://github.com/tailwindlabs/tailwindcss/issues/19136), 17 votes |

## Writing and sharing classes

**42.3%.** How people write class names, keep them readable and change those of a component.

### Shorter to write: 27.2%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| Put several classes behind one variant | No | no | Known from UnoCSS as hover:(a b). The scanner and the check would have to read it | 3 | medium, switch | [discussion 8337](https://github.com/tailwindlabs/tailwindcss/discussions/8337), [unocss](https://github.com/unocss/unocss), 151 votes, 18,994 stars |
| Classes as attributes of their own | No | no | Known from UnoCSS | 3 | medium, switch | [discussion 5536](https://github.com/tailwindlabs/tailwindcss/discussions/5536), [unocss](https://github.com/unocss/unocss), 50 votes, 18,994 stars |
| Write a prefix of your own, or have it added | A prefix has to look like tw: | no | A build can add it, and a tool can write it into the pages | 2 | medium, switch | [discussion 16046](https://github.com/tailwindlabs/tailwindcss/discussions/16046), [discussion 2598](https://github.com/tailwindlabs/tailwindcss/discussions/2598), 25 votes |
| Break a long list into lines | No, its plugin for Prettier keeps one line | yes | `go4wind sort -wrap 100` does it in class attributes and in `@apply`, with a new line for each group of variants, and `go4wind lsp -wrap 100` when the editor sorts | 3 |  | [discussion 7763](https://github.com/tailwindlabs/tailwindcss/discussions/7763), [eslint-plugin-better-tailwindcss](https://github.com/schoero/eslint-plugin-better-tailwindcss), 170 votes, 883 stars |

### Classes of a component: 87.5%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| Class names that the compiler checks | No | no | Generated from the stylesheet. Three packages for Go have it, and no public project of others uses them | 1 | medium | [tailwindcss-classnames](https://github.com/muhammadsammy/tailwindcss-classnames), [Q6](../questions/006-do-go-developers-want-class-names-that-the.md), 708 stars |
| The classes of a page win against those of the component | No, needs a package | yes | Merge, which reads the project's own stylesheet | 3 |  | [tailwind-merge](https://github.com/dcastil/tailwind-merge), [discussion 1446](https://github.com/tailwindlabs/tailwindcss/discussions/1446), [discussion 14400](https://github.com/tailwindlabs/tailwindcss/discussions/14400), 56 votes, 5,710 stars |
| Sizes and colors of a component in one table | No, needs a package | yes | In plain Go: a type for each and a map with the classes, and `Merge` puts them together. The documentation has the example, and the build, the check and sorting know the classes in the maps | 3 |  | [cva](https://github.com/joe-bell/cva), [tailwind-variants](https://github.com/heroui-inc/tailwind-variants), [Q6](../questions/006-do-go-developers-want-class-names-that-the.md), 6,930 stars |
| Say when they do not win | No | yes | The check puts the components of a project together | 1 |  | [Q111](../questions/111-does-a-class-that-is-there-under-a-condition-win.md), 12 of 776 projects |

## Themes and design

**73.6%.** What a project needs around colors, sizes and themes.

### Themes: 75%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| Try a theme out and see it | No | no | go4wind runs in a browser already, in 3 MB | 3 | large | [tweakcn](https://github.com/jnsahaj/tweakcn), [Q67](../questions/067-could-go4wind-run-in-the-browser-for-a-page-where.md), 10,676 stars |
| A switch for the theme that remembers the choice and does not flash | By hand | yes | A script for the head of a page: `styles.ThemeSwitch = true` in a Go app, and `go4wind theme -switch` for all others. Any button, list or checkbox with `data-set-theme` then changes the theme. The check says when `dark:` does not go by it. [How](../../docs/themes.md#a-switch-for-the-theme) | 3 |  | [next-themes](https://github.com/pacocoursey/next-themes), 6,366 stars, 177 of 896 projects |
| One color with a value for light and one for dark | By hand, in two places | yes | With `@import "go4wind/theme.css"` in the stylesheet, `@theme dark { … }` has the values that count where `dark:` does, also for shadows. Any other variant about the page can be there too. The check, the language server and the server for assistants know it | 2 |  | [discussion 15083](https://github.com/tailwindlabs/tailwindcss/discussions/15083), [tw-colors](https://github.com/L-Blondy/tw-colors), 21 votes, 509 stars |
| Base styles in one part of the page only | By hand, or with a package | yes | `@scope (.app) { @import "go4wind/preflight.css"; }` keeps them to a part of the page, and `to (.text)` leaves something in there out. [How](../../docs/config.md#base-styles-for-a-part-of-the-page) | 2 |  | [discussion 7050](https://github.com/tailwindlabs/tailwindcss/discussions/7050), [discussion 7436](https://github.com/tailwindlabs/tailwindcss/discussions/7436), [tailwindcss-scoped-preflight](https://github.com/Roman86/tailwindcss-scoped-preflight), 46 votes, 203 stars |
| Leave out utilities that nobody should use | Version 3 could, version 4 can not | yes | With `@import "go4wind/theme.css"` in the stylesheet, `--utility-float-*: initial` in the theme leaves them out. The check and the language server know it | 2 |  | [discussion 16132](https://github.com/tailwindlabs/tailwindcss/discussions/16132), 29 votes |

### Colors and tokens: 66.6%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| Colors from a design program (design tokens) | No | no | Reads the common JSON format into a theme | 2 | medium | [style-dictionary](https://github.com/style-dictionary/style-dictionary), [figma-plugin](https://github.com/tokens-studio/figma-plugin), 4,965 stars |
| Values of the theme in a program, for charts and mails | Version 3 has a function for it, version 4 has none | yes | go4wind theme -o theme.go or theme.json writes them, and go4wind.Theme returns them, with the values for dark. Colors as #3f3cbb, as Chrome draws them | 2 |  | [Q18](../questions/018-do-go-programs-need-values-of-the-theme-such-as.md), 58 of 950 projects |
| Colors that are certain to be readable on each other | No | yes | `go4wind theme -shades brand=#3f3cbb` makes the shades 50 to 950 of a color. Text can be read on each one that is 500 away, for all 16.7 million colors, and between two of them as well. `go4windcolor.Shades` makes them while an app runs, for the color of a customer. [How](../../docs/themes.md#shades-of-a-color) | 2 |  | [leonardo](https://github.com/adobe/leonardo), [colors](https://github.com/radix-ui/colors), 2,230 stars |

### Long texts (typography): 100%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| Styles for code inside a line that leave code blocks alone | One class for both | yes | With `@import "go4wind/typography.css"` in the stylesheet, `prose-inline-code:` is for code in a line alone, and `prose-code:` is still for all code | 2 |  | [typography 329](https://github.com/tailwindlabs/tailwindcss-typography/issues/329), 37 votes |
| A typography plugin that is made for version 4 | Works, as a plugin in JavaScript | yes | With `@import "go4wind/typography.css"` in the stylesheet, its classes, variants and look are there as CSS for version 4. A class on an element in the text always counts, the colors are those of the theme, and a few lines change the look | 2 |  | [discussion 15305](https://github.com/tailwindlabs/tailwindcss/discussions/15305), 23 votes |

## Where the CSS is used

**33.3%.** Places other than one page in a new browser.

### Inside other pages: 100%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| Shadows, rings and gradients inside a web component | Do not work there, and neither does a border | yes | With `@import "go4wind/shadow-root.css"` in the stylesheet, all of Tailwind's classes look as they do on a page | 3 |  | [issue 15005](https://github.com/tailwindlabs/tailwindcss/issues/15005), [discussion 7217](https://github.com/tailwindlabs/tailwindcss/discussions/7217), [discussion 15556](https://github.com/tailwindlabs/tailwindcss/discussions/15556), 69 votes |

### Mails, pictures and terminals: 0%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| Mails, which need the styles on each element | No | no | Works out each class and writes it into the page | 3 | medium | [react-email](https://github.com/resend/react-email), [framework](https://github.com/maizzle/framework), [Q22](../questions/022-do-go-developers-want-to-write-emails-with.md), 20,102 stars |
| Pictures made of HTML, such as previews for links | No | no | Needs layout and drawing in Go | 3 | large | [satori](https://github.com/vercel/satori), 14,333 stars |
| Programs in a terminal | No | no | A small set of classes as colors and spaces | 2 | medium | [termwind](https://github.com/nunomaduro/termwind), 2,507 stars |

### Older browsers: 100%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| Nested CSS in browsers that can not read it | Only when it is minified | yes | -optimize | 3 |  | [Q52](../questions/052-how-many-go-projects-ship-the-nested-stylesheet.md), [issue 16418](https://github.com/tailwindlabs/tailwindcss/issues/16418), 83 of 212 projects |
| Browsers before Chrome 111 and Safari 16.4 | Lose every color of the theme | yes | -browsers writes what they need, back to Chrome 99 | 1 |  | [Q47](../questions/047-do-people-need-tailwind-4-to-work-in-older.md) |

## Safe and everywhere

**38.8%.** What a build may do on a computer, and which computers it runs on.

### Safety: 83.3%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| Read nothing outside of one folder | No | no | An option | 1 | small | [Q19](../questions/019-what-must-hold-so-that-go4wind-can-build-a.md) |
| Known weaknesses in the packages of a plugin | Reported, open | yes | No other modules | 3 |  | [typography 430](https://github.com/tailwindlabs/tailwindcss-typography/issues/430), [pull 20541](https://github.com/tailwindlabs/tailwindcss/pull/20541), 50 votes |
| Harmful code in a project or a plugin | Runs all code in a config and its packages | yes | Runs none of it | 1 |  | [Q19](../questions/019-what-must-hold-so-that-go4wind-can-build-a.md), [Q76](../questions/076-how-many-harmful-npm-packages-pose-as-something.md) |
| Stylesheets and class names from strangers | No limits | yes | BuildText has limits. Length and number of builds are up to the app | 1 |  | [Q19](../questions/019-what-must-hold-so-that-go4wind-can-build-a.md), [Q77](../questions/077-do-the-weaknesses-that-were-reported-in-the.md) |

### Small and old computers: 100%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| FreeBSD, OpenBSD, NetBSD and rare processors | Wished for, with a program for some | yes | Built and tried on 25 systems | 1 |  | [pull 20201](https://github.com/tailwindlabs/tailwindcss/pull/20201), [pull 20327](https://github.com/tailwindlabs/tailwindcss/pull/20327), [pull 20601](https://github.com/tailwindlabs/tailwindcss/pull/20601), [pull 20552](https://github.com/tailwindlabs/tailwindcss/pull/20552), [Q11](../questions/011-which-systems-can-t-run-the-official-standalone.md), 4 votes |
| A server with 64 MB for the build | Takes three times as much | yes | 95 of 100 real stylesheets fit | 1 |  | [Q94](../questions/094-how-much-memory-do-go4wind-and-go4wind-check-take-at.md) |
| A small program | The standalone program has 43 MB for version 3 and 109 for version 4 | yes | 12 MB, or 10 more inside an app | 1 |  | [Q3](../questions/003-how-does-go4wind-compare-with-the-other-ways-to.md), [Q41](../questions/041-what-do-go4wind-s-packages-add-to-a-program-size.md) |

### Getting it: 12.5%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| Install it with the package manager of the system | Not in Homebrew by Tailwind itself | no | Possible after the first release | 2 | small | [discussion 7385](https://github.com/tailwindlabs/tailwindcss/discussions/7385), 21 votes |
| A program that Windows does not stop | Unknown | no | Open question. May need a signature | 1 | medium | [Q119](../questions/119-do-windows-defender-smartscreen-or-smart-app.md) |
| A version that is fixed with the project and updated by a bot | Through npm, or by hand for the standalone program | partly | Through go.mod, which needs the first release | 1 | small | [Q25](../questions/025-what-does-a-go-developer-have-to-do-and-wait-for.md), [Q103](../questions/103-do-dependabot-and-renovate-bring-a-new-version-of.md) |

## Editors and AI assistants

**100%.** Wishes for the tools around Tailwind, beyond the ones that it has.

### Editors: 100%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| Hide or fold long class lists | No | yes | `go4wind lsp -fold 60` tells the editor which lists are long, and Zed, Sublime Text, Emacs and Neovim can hide them | 3 |  | [discussion 7922](https://github.com/tailwindlabs/tailwindcss/discussions/7922), [tailwind-fold](https://github.com/stivoat/tailwind-fold), 65 votes, 135 stars |
| Colors for the parts of a class name | No | yes | `go4wind lsp -colors`. A name that does not exist has no color | 2 |  | [discussion 10093](https://github.com/tailwindlabs/tailwindcss/discussions/10093), 25 votes |
| Suggestions for your own classes in @layer | No | yes | `go4wind lsp` suggests them, and all others that a stylesheet of the project has | 2 |  | [discussion 7259](https://github.com/tailwindlabs/tailwindcss/discussions/7259), 30 votes |
| A server that takes little memory | Up to 4 GB reported | yes | `go4wind lsp`: 90 MB in a small project, where Tailwind's takes 700, and 140 MB in one with 6,700 files | 1 |  | [intellisense 1553](https://github.com/tailwindlabs/tailwindcss-intellisense/issues/1553), 16 votes |
| Suggestions sorted by size, not by letters | By letters since version 4 | yes | `go4wind lsp`, with the names that projects use most before the others | 1 |  | [intellisense 1181](https://github.com/tailwindlabs/tailwindcss-intellisense/issues/1181), 13 votes |
| Problems in the pages in the editor, for templ and Go | After some settings, and fewer problems | yes | A task that lists what `go4wind check` finds. `go4wind lsp` shows them while somebody types, without settings | 1 |  | [Q7](../questions/007-what-is-missing-in-editors-for-class-names-in.md) |

### AI assistants: 100%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| The documentation in one file | Wished for | yes | A short text for AGENTS.md. `go4wind docs` prints all pages in one text, or the part that is asked for, as they are for the version in use | 3 |  | [discussion 14677](https://github.com/tailwindlabs/tailwindcss/discussions/14677), [discussion 18256](https://github.com/tailwindlabs/tailwindcss/discussions/18256), 121 votes |
| Skills or rules for assistants | Wished for | yes | The same short text, and a skill that they load by themselves, from `go4wind docs skill` | 3 |  | [general](https://github.com/tailwindlabs/tailwindcss/discussions/categories/general?discussions_q=is%3Aopen+sort%3Atop), [Q35](../questions/035-what-do-projects-tell-ai-assistants-about.md), 66 votes |
| An assistant finds its own mistakes with one command | No | yes | go4wind check and -diff | 3 |  | [Q35](../questions/035-what-do-projects-tell-ai-assistants-about.md), 75 of 81 projects |
| A server that assistants can ask about classes (MCP) | Wished for, for its paid components | yes | `go4wind mcp` says what a class does and whether it exists, finds classes for some CSS, shows the theme and checks files | 2 |  | [discussion 19737](https://github.com/tailwindlabs/tailwindcss/discussions/19737), 27 votes |

## Go apps

**89.2%.** Tailwind knows nothing of Go. This is what people do by hand today.

### Building with Go: 100%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| Say that a stylesheet in git is out of date | No | yes | -diff | 2 |  | [Q26](../questions/026-how-many-projects-publish-a-stylesheet-that-lacks.md), 28 of 381 projects |
| Build from Go code, without another program | Start the program from Go | yes | go4wind.Build, Watch and Builder | 1 |  | [Q21](../questions/021-what-do-go-frameworks-and-generators-that-start.md) |
| A stylesheet for pages from a database, or at the start of the app | Start the program from the app | yes | BuildText | 1 |  | [Q14](../questions/014-do-go-apps-need-stylesheets-that-are-built-while.md) |
| Hugo sites | Through Node | yes | A guide. One command beside Hugo | 1 |  | [Q10](../questions/010-can-go4wind-give-hugo-sites-a-way-to-build.md) |
| Import the stylesheet of a Go module by its name | No | yes | By its path in Go. `@source` takes one too | 1 |  | [Q28](../questions/028-do-the-component-libraries-for-templ-work-with.md) |

### Serving and working: 85.7%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| Show go4wind in the browser, for people who want to try it | Tailwind Play | no | Runs there already. Needs a page | 1 | small | [Q67](../questions/067-could-go4wind-run-in-the-browser-for-a-page-where.md) |
| Send the stylesheet small, and only once | Up to each app | yes | go4windhttp | 3 |  | [Q33](../questions/033-how-do-go-apps-serve-their-stylesheet-and-what.md), 257 of 397 projects |
| See a save in the browser at once, with build errors in the page | Through Vite | yes | go4winddev, also on a phone | 1 |  | [Q49](../questions/049-do-live-reload-and-the-page-with-build-errors.md), [Q99](../questions/099-does-go4winddev-work-with-tailwind-3-on-a-phone.md), [Q101](../questions/101-does-go4winddev-keep-up-with-pages-that-htmx.md) |
| Merge classes in a component of templ | A package for version 3 | yes | go4windmerge | 1 |  | [Q16](../questions/016-is-a-class-merger-in-go-worth-having-next-to.md) |
| Start a project with one command | No | yes | go4wind init, also from the script for the browser | 1 |  | [Q15](../questions/015-how-could-a-project-that-loads-tailwind-in-the.md), [Q37](../questions/037-what-does-go4wind-init-do-in-projects-that-have.md) |

## From one version to the next

**87.5%.** Where Tailwind's own upgrade tool stops or goes wrong, and what else people miss. The tool itself is counted under matching Tailwind.

### The step from 3 to 4: 83.3%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| An upgrade that ends well for every project | Fails for 171 of 551 stylesheets of Go projects | partly | `go4wind upgrade` goes through 522 of 539, and names what looks different then | 3 | small | [Q9](../questions/009-which-changes-from-version-3-to-4-can-be.md), [issue 20863](https://github.com/tailwindlabs/tailwindcss/issues/20863), 171 of 551 projects |
| Move daisyUI 4 to 5 along | No | yes | Themes, options and class names. Its components have a new design | 3 |  | [Q46](../questions/046-do-pages-with-daisyui-look-the-same-after-the.md), [Q68](../questions/068-which-mistakes-with-daisyui-does-daisyui-lint.md), 39 of 72 projects |
| Leave text alone that only looks like a class | Changes it | yes | It changes a word only in a list of classes | 1 |  | [issue 20769](https://github.com/tailwindlabs/tailwindcss/issues/20769), [pull 20770](https://github.com/tailwindlabs/tailwindcss/pull/20770) |
| Keep every setting of the config | Loses some | yes | They go into the stylesheet, or the config stays | 1 |  | [pull 20874](https://github.com/tailwindlabs/tailwindcss/pull/20874), [pull 20855](https://github.com/tailwindlabs/tailwindcss/pull/20855), [pull 20856](https://github.com/tailwindlabs/tailwindcss/pull/20856), [issue 20864](https://github.com/tailwindlabs/tailwindcss/issues/20864), [issue 19555](https://github.com/tailwindlabs/tailwindcss/issues/19555) |
| Say which classes look different afterwards | No | yes | `go4wind upgrade` compares each element, in each state, and lists the places | 1 |  | [Q43](../questions/043-do-pages-look-the-same-after-the-step-from-a.md) |

### Staying where you are: 100%

| What people need | Tailwind | go4wind | How | Counts | Work | Source |
|---|---|---|---|---:|---|---|
| Version 3 without Node, and with corrections | Only rare corrections | yes | Both versions in one command | 3 |  | [Q97](../questions/097-how-long-will-go-projects-stay-with-tailwind-3.md), 37 of 267 projects |
| @apply that says what it needs in version 4 | Stops with unknown utility class | yes | Says which color, plugin or @utility is missing | 3 |  | [general](https://github.com/tailwindlabs/tailwindcss/discussions/categories/general?discussions_q=is%3Aopen+sort%3Atop), [Q40](../questions/040-when-a-build-with-go4wind-fails-does-the-message-say.md), 110 votes |
| Keep a config in JavaScript in version 4 | Can be read, but is called legacy | yes | Read as it is, also without Node | 2 |  | [general](https://github.com/tailwindlabs/tailwindcss/discussions/categories/general?discussions_q=is%3Aopen+sort%3Atop), 35 votes |
| Get the look that an older daisyUI or plugin had | Whichever version is installed | yes | Reads the version that is installed | 1 |  | [Q46](../questions/046-do-pages-with-daisyui-look-the-same-after-the.md), [Q72](../questions/072-do-the-newest-releases-of-the-plugins-that-go.md) |

## Left out

These can't sensibly reach 100%, so they count for nothing:

- **Types for TypeScript, and class names in JavaScript tools such as Twin or classnames:** They belong to JavaScript. A project that needs them has Node and Tailwind there.
- **React Native and other apps without CSS:** They need a runtime for each system, not a stylesheet.
- **Tailwind's paid components, its website and its documentation:** They are not part of the program. go4wind has documentation of its own.
- **Wishes that Tailwind has met since, such as field-sizing, scrollbar classes or @starting-style, and mistakes that it has corrected, such as the slow selector of group-has-*:** go4wind has them too, because it writes the same CSS.
- **CSS without cascade layers, for pages that also have an old stylesheet:** Tailwind has three ways for it, and so has go4wind. [The documentation](../../docs/config.md#next-to-another-stylesheet) says which one to take, and the notes how each was measured.
- **Reports that are about the inside of the native module, such as two scanners in one process:** go4wind has no such module.
