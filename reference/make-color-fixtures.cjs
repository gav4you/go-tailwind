// Test data for modern colours in the Go port of lightningcss (package
// internal/lightningcss/; "Modern colours" in NOTES.md). The oracle and its options
// are those of make-lightningcss-fixtures.cjs: npm lightningcss 1.33.0, as
// Next 16.4.6's Turbopack runs it.
// Run: node make-color-fixtures.cjs
//   writes ../testdata/lightningcss/colors.json:
//     {gap: [[input, output], ...]}
//   and ../testdata/templ-colors/expected.json, what Tailwind 3 as a
//   PostCSS plugin makes of the page.templ and input.css there, before and
//   after lightningcss: {css, nextCss}
// Lightningcss takes powf, atan2f, sinf and cosf from the platform's C
// library, so on another system than Linux with glibc the last printed digit
// of a few colours can differ from the committed file. It aborts on some
// colours, such as currentcolor beside one that needs a fallback: leave them
// out.
const fs = require('fs'), path = require('path');
const postcss = require('postcss'), tailwind = require('tailwindcss');
const { transform, browserslistToTargets, Features } = require('lightningcss');
const browserslist = require('browserslist');
const targets = browserslistToTargets(browserslist('chrome 111, edge 111, firefox 111, safari 16.4'));
const run = (css) => transform({
  filename: 'input.css', code: Buffer.from(css), minify: true, errorRecovery: true,
  targets, include: Features.MediaRangeSyntax | Features.Nesting,
}).code.toString();

const gaps = {};
const add = (gap, ...inputs) => {
  gaps[gap] = gaps[gap] || new Map();
  for (const css of inputs) gaps[gap].set(css, run(css));
};
// accent-color prints a colour as it was computed, and color its fallbacks.
const addColors = (gap, ...colors) => add(gap, ...colors.map((c) => `a{accent-color:${c};color:${c}}`));

// ---- the colour functions ----

addColors('colour spaces',
  // One colour of each function, then its other forms.
  'lab(40% 56.6 39)', 'lab(40 56.6 39)', 'lab(40% 45% -31%)', 'LAB(40% 56.6 39 / 50%)',
  'lch(50.998% 135.363 338)', 'lch(51 90% 338deg)', 'lch(51% 30 .25turn / .5)', 'lch(51% 30 100grad)', 'lch(51% 30 1.5rad)',
  'oklab(59.686% 0.1009 0.1192)', 'oklab(.6 25% -30%)', 'oklab(54% -0.1 -0.02 / .3)',
  'oklch(0.7 0.1 200)', 'oklch(70% 25% 200deg)', 'oklch(40% 0.1268735435 34.568626 / 40%)', 'OKLCH(0.7 0.1 200)',
  'hwb(194 0% 0%)', 'hwb(194 20% 30% / .5)', 'hwb(194 60% 80%)', 'hwb(.5turn 10 20)',
  'hsl(120deg 60% 50%)', 'hsl(120 60 50 / 25%)', 'hsl(120, 60%, 50%, .25)', 'hsl(-30 100% 50%)',
  'rgb(10% 20% 30%)', 'rgb(1.6 254.5 300 / 1.2)',
  'color(srgb 0.41587 0.503670 0.36664)', 'color(srgb 41% 50% 36% / .5)', 'color(srgb 1.4 -0.2 0.5)',
  'color(srgb-linear 0.5 1 0.25)', 'color(display-p3 0 1 0)', 'color(display-p3 1 0.5 0 / 80%)', 'color(a98-rgb 0.44091 0.49971 0.37408)',
  'color(prophoto-rgb 0.36589 0.41717 0.31333)', 'color(rec2020 0.42210 0.47580 0.35605)',
  'color(xyz 0.3 0.5 0.4)', 'color(xyz-d50 0.2005 0.14089 0.4472)', 'color(xyz-d65 0.21661 0.14602 0.59452)', 'COLOR(DISPLAY-P3 1 0 0)',
  // Outside sRGB, and beyond the ends of the lightness.
  'oklch(0.7 0.4 150)', 'oklch(0.9 0.3 20)', 'lab(50% 120 -120)', 'lch(0% 50 90)', 'lch(100% 50 90)', 'lab(150% 10 10)', 'lab(-10% 20 20)', 'oklch(1.2 0.2 40)',
  // Achromatic colours.
  'lab(50% 0 0)', 'lch(50% 0 120)', 'oklab(0.5 0 0)', 'oklch(0.5 0 120)',
  // Missing components.
  'lab(none 20 20)', 'lab(50% none none)', 'lch(50% 30 none)', 'oklab(0.6 0.1 none / none)', 'oklch(0.7 0.1 none)', 'oklch(none none none)',
  'rgb(none 128 64)', 'rgb(255 128 64 / none)', 'hsl(none 50% 50%)', 'hsl(120 none 50%)', 'hwb(none 20% 30%)', 'color(display-p3 none 0.5 0)', 'color(srgb none none none / none)');

addColors('maths in colours',
  'rgb(calc(100 + 20) calc(4 / 2) 0)', 'rgb(calc(100 + 20) calc(1px / 1px) 0)', 'rgb(calc(10% * 3) 20% 30% / calc(1 / 3))', 'rgb(max(10, 20, 5) min(3, 4) clamp(0, 300, 255))',
  'hsl(calc(60deg * 2) calc(30% * 2) 50%)', 'hsl(calc(1turn / 3) 60% 50%)', 'hwb(calc(100 + 94) 0% 0%)',
  'lab(calc(20% * 2) calc(50 + 6.6) 39)', 'lch(calc(50 + 1) 30 calc(90deg + 0.25turn))',
  'oklab(calc(1 / 2) calc(-1 * 0.1) abs(-0.05))', 'oklch(calc(0.5 + 0.2) round(0.12, 0.1) mod(560, 360))',
  'oklch(0.7 0.1 atan2(1, -1))', 'oklch(0.7 0.1 asin(0.5))', 'oklch(sqrt(0.49) pow(10, -1) 200)', 'color(display-p3 sin(90deg) cos(0) calc(pi - 3))');

addColors('relative colours',
  ...['rgb(from #40b1b7 b g r)', 'rgb(from #40b1b7 calc(r / 2) g 0 / 50%)', 'rgb(from oklch(0.7 0.4 150) r g b)', 'rgba(from hsl(120deg 20% 50% / .5) r g b / alpha)',
    'hsl(from #40b1b7 h s l)', 'hsl(from #40b1b7 calc(h + 180deg) s 30%)', 'hsl(from #40b1b7 calc(h + 180) s 30%)', 'hsla(from red h s l / calc(alpha - 0.3))', 'hwb(from #40b1b7 h w calc(b + 10))',
    'lab(from #40b1b7 l a b)', 'lab(from #40b1b7 calc(l * 0.8) a b)', 'lch(from #40b1b7 l c h)', 'lch(from #40b1b7 75% c calc(h - 90deg))', 'lch(from lch(50% 30 500) l c h)',
    'oklab(from #40b1b7 l a b)', 'oklab(from #40b1b7 calc(l + 0.1) b a / .8)', 'oklch(from #40b1b7 l c h)', 'oklch(from red 0.5 c h / alpha)', 'oklch(from #40b1b7 l calc(c * 2) h)',
    'color(from #40b1b7 srgb r g b)', 'color(from oklch(0.7 0.1 200) display-p3 r g b)', 'color(from red xyz x y z / .5)', 'color(from color(display-p3 1 0 0) srgb r g b)', 'color(from #40b1b7 rec2020 calc(r * 2) g b)',
    'rgb(from none r g b)', 'rgb(from red none g b)', 'oklch(from oklch(none 0.1 200) l c h)', 'rgb(from rebeccapurple 20% g b)', 'hsl(from red h s calc(l - 20))',
    'oklch(from light-dark(red, blue) l c h)', 'rgb(from light-dark(#123, #456) b g r / 50%)',
    'oklch(from oklch(from red l c h) l c calc(h + 60deg))', 'rgb(from color-mix(in srgb, red, blue) r g b)']);

const mixPairs = [['red', 'blue'], ['oklch(0.7 0.1 200) 30%', '#fff'], ['rgb(255 0 0 / 40%)', 'lab(40% 56.6 39)']];
for (const space of ['srgb', 'srgb-linear', 'lab', 'oklab', 'xyz', 'xyz-d50', 'xyz-d65', 'hsl', 'hwb', 'lch', 'oklch']) {
  addColors('color-mix()', ...mixPairs.map(([a, b]) => `color-mix(in ${space}, ${a}, ${b})`));
}
for (const method of ['shorter', 'longer', 'increasing', 'decreasing']) {
  addColors('color-mix()', ...['hsl(40 50% 50%), hsl(330 50% 50%)', 'hsl(330 50% 50%), hsl(40 50% 50%)', 'hsl(40 50% 50%), hsl(60 50% 50%)', 'hsl(60 50% 50%), hsl(40 50% 50%)']
    .map((pair) => `color-mix(in hsl ${method} hue, ${pair})`), `color-mix(in oklch ${method} hue, oklch(0.7 0.1 40), oklch(0.6 0.12 330))`);
}
addColors('color-mix()',
  'color-mix(in oklab, red 25%, blue)', 'color-mix(in oklab, red, 25% blue)', 'color-mix(in oklab, 25% red, blue 50%)', 'color-mix(in oklab, red 80%, blue 60%)', 'color-mix(in oklab, red 0%, blue)',
  'color-mix(in oklab, red 0%, blue 0%)', 'color-mix(in srgb, red, transparent)', 'color-mix(in oklch, oklch(0.7 0.1 200), transparent 30%)', 'color-mix(in lch, white, blue)', 'color-mix(in hsl, white, blue 60%)',
  'color-mix(in lch, lch(50% none 20), lch(70% 30 none))', 'color-mix(in srgb, rgb(none 100 50), rgb(200 none 50))', 'color-mix(in oklab, light-dark(red, green), blue)',
  'color-mix(in srgb, color-mix(in srgb, red, blue), green)', 'color-mix(in srgb, currentcolor, red)', 'color-mix(in srgb, Canvas, red)', 'color-mix(in display-p3, red, blue)', 'color-mix(red, blue)');

addColors('alpha()',
  'alpha(from red / 50%)', 'alpha(from #40b1b780)', 'alpha(from #40b1b780 / calc(alpha / 2))', 'alpha(from oklch(0.7 0.1 200) / .4)', 'alpha(from light-dark(red, blue) / .5)', 'alpha(from red / none)');

addColors('light-dark()',
  'light-dark(#00000080, #ffffff80)', 'light-dark(red, blue)', 'light-dark(red, red)', 'light-dark(oklch(0.7 0.1 200), blue)', 'light-dark(red, oklch(0.7 0.1 200))',
  'light-dark(oklch(0.7 0.1 200), color(display-p3 0 1 0))', 'light-dark(currentcolor, Canvas)', 'light-dark(light-dark(red, blue), light-dark(red, green))', 'LIGHT-DARK(red, blue)');
add('light-dark()',
  'a{color:light-dark(red,blue);background:light-dark(#fff,#000) url(a.png);border:1px solid light-dark(#ccc,#333)}',
  'a{background-image:linear-gradient(light-dark(red,blue),oklch(0.7 0.1 200))}', 'a{box-shadow:0 0 1px light-dark(red,blue),inset 0 0 1px red}',
  'a{--x:light-dark(red,blue)}', 'a{--x:light-dark(oklch(0.7 0.1 200),blue)}', 'a{--x:light-dark(var(--a),rgb(0 0 0 / var(--b)))}', 'a{color:light-dark(var(--a,red),blue)}',
  'a{--x:rgb(from light-dark(red,blue) r g b / var(--a))}', 'a{color:light-dark(red)}', 'a{color:light-dark(red,blue,green)}',
  '.a{color-scheme:light dark;color:light-dark(red,blue)}', '.a{color-scheme:light dark;--x:light-dark(oklch(0.7 0.1 200),blue)}', '.a{color-scheme:dark;color:light-dark(red,blue)}',
  '@keyframes k{from{color:light-dark(red,blue)}to{--x:light-dark(red,oklch(0.7 0.1 200))}}');

// ---- the fallbacks ----

const [ok, p3] = ['oklch(0.7 0.1 200)', 'color(display-p3 0 1 0)'];
for (const c of [ok, 'lab(40% 56.6 39)', p3, 'light-dark(oklch(0.7 0.1 200),red)']) {
  add('typed properties', ...['color:C', 'accent-color:C', 'caret-color:C', 'caret:C block', 'fill:C', 'stroke:C', 'fill:url(#a) C',
    'text-decoration-color:C', 'text-decoration:underline C', 'text-emphasis-color:C', 'text-emphasis:open dot C', 'text-shadow:1px 1px C,2px 2px red', 'box-shadow:0 0 1px C,0 0 2px red',
    'filter:drop-shadow(1px 1px C) blur(2px)', 'backdrop-filter:drop-shadow(1px 1px C)', 'outline-color:C', 'outline:1px solid C', 'background-color:C', 'background:C url(a.png)',
    'border-color:C', 'border-color:C red', 'border:1px solid C', 'border-top:1px solid C', 'border-left-color:C', 'border-block-color:C red', 'border-inline-start:1px solid C', 'border-inline-color:C',
    'scrollbar-color:C red', 'column-rule-color:C', 'flood-color:C', '-webkit-tap-highlight-color:C', '-webkit-text-fill-color:C'].map((d) => `a{${d.replace('C', c)}}`));
}
add('typed properties',
  // Only the first declaration of a property gets fallbacks.
  `a{color:${ok};color:red}`, `a{color:red;color:${ok}}`, `a{color:${ok};color:lab(40% 56.6 39)}`, `a{background:red;background:${ok}}`, `a{background:${ok};background-color:${p3}}`,
  `a{border:1px solid ${ok};border-color:${p3}}`, `a{border:1px solid red;border-top-color:${ok}}`, `a{border-color:red ${ok};border-left:0 solid blue}`, `a{outline:1px solid ${ok};outline-color:red}`,
  `a{box-shadow:0 0 1px red;box-shadow:0 0 1px ${ok}}`, `a{-webkit-box-shadow:0 0 1px ${ok}}`, `a{-webkit-box-shadow:0 0 1px ${ok};box-shadow:0 0 1px ${ok}}`, `a{-webkit-filter:drop-shadow(0 0 1px ${ok})}`,
  `a{color:${ok}!important}`, `a{color:${ok}!important;color:red}`, `.a{color:${ok}}.b{color:${ok}}`, `.a{color:${ok}}.a{color:red}`, `.a{color:red}.a{color:${ok}}`, `a{all:unset;color:${ok}}`, `a{color:${ok};all:unset}`,
  `@media print{a{color:${ok}}}`, `a{&:hover{color:${ok}}@media print{color:${ok}}}`, `@layer x{a{color:${ok}}}`, `@page{color:${ok}}`);

for (const c of [ok, p3, 'light-dark(red,blue)']) {
  add('gradients', ...['background-image:linear-gradient(C,red)', 'background-image:linear-gradient(to right,C 10%,30%,red 50% 60%)', 'background:linear-gradient(45deg,C,red) no-repeat,url(a.png)',
    'background-image:radial-gradient(circle at top left,C,red)', 'background-image:conic-gradient(from 45deg,C 10deg,red 50%)', 'background-image:repeating-linear-gradient(C 0 10px,red 0 20px)',
    'background-image:-webkit-linear-gradient(top,C,red)', 'background-image:-webkit-linear-gradient(top,C,red);background-image:linear-gradient(C,red)',
    'border-image:linear-gradient(C,red) 1', 'border-image-source:linear-gradient(C,red)', 'list-style-image:linear-gradient(C,red)', 'list-style:square linear-gradient(C,red)',
    'mask:linear-gradient(C,red) center / contain no-repeat', 'mask-image:linear-gradient(C,red),url(a.png)', '-webkit-mask-image:linear-gradient(C,red)', 'mask-border:linear-gradient(C,red) 1', 'mask-border-source:linear-gradient(C,red)',
    ].map((d) => `a{${d.split('C').join(c)}}`));
}

for (const c of [ok, 'lab(40% 56.6 39)', p3, 'color-mix(in oklab,red,blue)']) {
  add('custom properties and var()', ...['a{--x:C}', 'a{--x:1px solid C}', 'a{--x:C!important;--y:C}', 'a{color:var(--x,C)}', 'a{background:var(--x) C}', 'a{border:var(--w) solid C}', 'a{outline:var(--w) C}',
    'a{box-shadow:var(--x) C}', 'a{list-style:var(--x,linear-gradient(C,red))}', 'a{mask:var(--x) linear-gradient(C,red)}', 'a{border-image:var(--x) linear-gradient(C,red)}', 'a{text-decoration:var(--x) C}', 'a{fill:var(--x,C)}',
    'a{filter:var(--x) drop-shadow(0 0 1px C)}', 'a{will-change:var(--x,C)}'].map((d) => d.split('C').join(c)));
}
add('custom properties and var()',
  `a{--x:${ok};--x:red}`, `a{--x:red;--x:${ok}}`, `a{--x:f(${ok}, var(--y, ${ok}))}`, `a{--x:${ok};--y:${p3}}`, `a{--x:${ok};color:red}`, `a{color:var(--x,${ok});color:red}`,
  `a{--x:rgb(from red r g b / var(--a))}`, 'a{--x:hsl(from red h s l / var(--a))}', 'a{--x:rgb(0 0 0 / var(--a))}', 'a{color:rgb(from var(--x) r g b)}', 'a{color:color-mix(in oklab,var(--x),red)}', 'a{color:oklch(from var(--x) l c h)}',
  `.a{--x:${ok}}.b{--x:${ok}}`, `.a{--x:#40b1b7}.b{--x:${ok}}`, `.a:hover,.b::foo{--x:${ok}}`, `.c:-moz-any(d){--x:${ok}}`, `.p{--x:${ok};.z{color:red}}`, `.p{color:red;.y{--x:${ok}}--x:${ok};.z{color:red}}`,
  `.a{&{--x:${ok}}}`, `.a{@media print{--x:${ok}}}`, `@media (width>1px){.a{--x:${ok}}}`, `@layer a{.a{--x:${ok}}}`, `@container (width>1px){.a{--x:${ok}}}`, `@page{--x:${ok}}`, `a{all:unset;--x:${ok}}`);

add('@keyframes',
  `@keyframes k{from{color:${ok}}to{color:red}}`, `@keyframes k{from{--x:${ok}}to{color:var(--y,${ok})}}`, `@keyframes k{from{--x:${p3}}to{--x:${ok}}}`, `@keyframes k{from{color:${ok}!important;--x:${ok}}to{color:red}}`,
  `@-webkit-keyframes k{from{--x:${ok}}}@keyframes k{from{--x:${ok}}}`, `@media print{@keyframes k{from{--x:${ok}}}}`, `@supports (color:lab(0% 0 0)){@keyframes k{from{color:${ok};--x:${ok}}}}`);

add('@font-palette-values', ...[
  `font-family:Bixa;base-palette:1;override-colors:1 #7EB7E4`, `font-family:Handover Sans;base-palette:3;override-colors:1 rgb(43, 12, 9), 3 lch(50.998% 135.363 338)`,
  `override-colors:3 ${ok}`, `override-colors:3 ${p3},4 ${ok}`, `override-colors:3 light-dark(red,${ok})`, `override-colors:1 var(--foo), 3 ${ok}`, `override-colors:1 var(--foo), 3 lab(40% 56.6 39);base-palette:2`, `override-colors:1 var(--foo), 3 ${p3}`,
  'override-colors:3 currentcolor', 'override-colors:-3 red', 'override-colors:3 red blue', 'override-colors:70000 red', 'override-colors:', 'base-palette:light', 'base-palette:DARK', 'base-palette:-1', 'base-palette:3 4', 'base-palette:var(--x)',
  'font-family:sans-serif', 'font-family:"Foo Bar"', 'font-family:Foo,Bar', 'foo:bar;base-palette:1',
].map((d) => `@font-palette-values --a{${d}}`),
  '@font-palette-values a{base-palette:1}', '@font-palette-values --a{}', `@media print{@font-palette-values --a{override-colors:1 var(--foo), 3 ${ok}}}`, '.a{color:red;@font-palette-values --a{base-palette:1}opacity:1}');

add('@starting-style',
  `@starting-style{.a{color:${ok}}}`, `.a{@starting-style{color:${ok}}}`, `.a{color:red;@starting-style{color:${ok};opacity:0}}`, `.a{color:red;@starting-style{&:hover{color:${ok}}}opacity:1}`, `@starting-style{.a{--x:${ok}}}`,
  '@starting-style{.a{color:light-dark(red,blue)}}', '@starting-style{}', '@starting-style{.a{}}', '@starting-style foo{.a{color:red}}', '@starting-style{.a{color:red}}@starting-style{.a{color:red}}', '@media print{@starting-style{.a{opacity:0}}}');

for (const c of ['(color:lab(0% 0 0))', '(color:oklch(0% 0 0))', '(color:color(display-p3 0 0 0))', '(color:light-dark(red,blue))', 'not (color:oklch(0% 0 0))',
  '(color:oklch(0% 0 0)) or (color:lab(0% 0 0))', '(color:oklch(0% 0 0)) and (color:lab(0% 0 0))', '(--x:oklch(0% 0 0))', '(display:grid)', 'selector(a)']) {
  add('@supports conditions', `@supports ${c}{.a{color:${ok};--x:${ok}}}`, `@supports ${c}{.a{color:light-dark(red,${p3})}}`);
}
add('@supports conditions',
  `@supports (color:oklch(0% 0 0)){.a{color:${ok}}}.b{color:${ok}}`, `@supports (color:oklch(0% 0 0)){@media print{.a{color:${ok};&:hover{color:${ok}}}}}`, `@supports (color:lab(0% 0 0)){@supports (color:oklch(0% 0 0)){.a{color:${ok}}}.b{color:${ok}}}`,
  `@supports (color:oklch(0% 0 0)){.a{color:${ok}}}@supports (color:oklch(0% 0 0)){.b{color:${ok}}}`);

// ---- the other math functions ----

add('math functions', ...[
  'width:round(22px, 5px)', 'width:round(up, 22px, 5px)', 'width:round(down, 22px, 5px)', 'width:round(to-zero, -22px, 5px)', 'width:round(22px, 5vw)', 'width:round(nearest, 22px, 5vw)', 'width:round(up, 22px, 5vw)',
  'width:mod(18px, 5px)', 'width:mod(-18px, 5px)', 'width:rem(18px, 5px)', 'width:rem(-18px, 5px)', 'width:rem(18px, 5vw)', 'width:mod(18px, 5vw)', 'width:abs(-1px)', 'width:abs(1px - 5vw)', 'width:calc(1px * sign(-3vw))', 'width:calc(sign(1vw) * 1px)',
  'width:hypot(3px, 4px)', 'width:hypot(1px, 2px, 2px)', 'width:hypot(3px, 4vw)', 'width:hypot(3px)', 'width:calc(sqrt(16) * 1px)', 'width:calc(pow(2, 3) * 1px)', 'width:calc(exp(0) * 1px)', 'width:calc(log(e) * 1px)', 'width:calc(log(8, 2) * 1px)',
  'width:calc(sin(30deg) * 1px)', 'width:calc(cos(pi) * 1px)', 'width:calc(tan(45deg) * 1px)', 'width:calc(sin(100grad) * 1px)', 'width:calc(1px * (2 + 3))', 'width:min(1px, 2px, 3vw)', 'width:clamp(1px, 5vw, 10px)', 'width:max(1px, round(2.4px, 1px))',
  'width:calc(1px + 1cm)', 'width:abs(1em)', 'width:round(1em, 0px)', 'width:calc(100% - abs(-10px))', 'margin:abs(-1px) round(1.6px, 1px)', 'width:round(22%, 5%)', 'width:abs(-10%)',
  'rotate:calc(45deg + 45deg)', 'rotate:asin(1)', 'rotate:acos(0)', 'rotate:atan(1)', 'rotate:atan2(1px, 1px)', 'rotate:atan2(1, -1)', 'rotate:round(47deg, 5deg)', 'rotate:abs(-1turn)', 'rotate:max(10deg, .1turn)', 'transform:rotate(calc(1turn / 8))', 'rotate:mod(500deg, 360deg)',
  'transition-duration:calc(1s + 500ms)', 'transition-duration:abs(-1s)', 'transition-duration:round(1.4s, 1s)', 'transition-duration:max(100ms, .2s)', 'transition-delay:calc(-1 * .3s)', 'animation-duration:hypot(3s, 4s)',
  'opacity:abs(-.5)', 'opacity:round(.46, .1)', 'opacity:sin(30deg)', 'opacity:calc(sqrt(4) / 4)', 'opacity:pow(2, -1)', 'opacity:sign(-5)', 'line-height:round(1.24, .1)', 'flex-grow:mod(7, 4)', 'z-index:round(1.6, 1)', 'z-index:calc(1 + 2)',
  'width:round(22px)', 'width:round(sideways, 22px, 5px)', 'width:abs()', 'width:sin(1px)', 'width:calc(sin(1px) * 1px)', 'width:pow(1px, 2)', 'width:hypot(1px, 1s)', 'rotate:atan2(1px, 1s)',
].map((d) => `a{${d}}`));

// Calculations with infinity, division by zero and numbers too large for f32,
// all of which print as numbers.
add('infinity and NaN', ...[
  'border-radius:calc(infinity * 1px)', 'width:calc(-infinity * 1px)', 'width:calc(NaN * 1px)', 'width:1e99px', 'width:4e38px', 'width:3.4028235e38px', 'margin:calc(infinity * 1px) calc(-infinity * 1px)', 'margin:calc(NaN * 1px) calc(NaN * 1px)',
  'width:calc(1px / 0)', 'width:calc(100% - infinity * 1px)', 'width:hypot(1e99px, 1px)', 'width:min(1e99px, 1px)', 'width:rem(1px, 0px)', 'width:mod(1px, 0px)', 'width:round(1px, 0px)', 'line-height:calc(infinity * 1%)',
  'opacity:calc(infinity)', 'opacity:1e99', 'opacity:sqrt(-1)', 'opacity:log(0)', 'opacity:pow(0, -1)', 'z-index:calc(infinity)', 'z-index:1e99', 'order:99999999999', 'scale:calc(infinity)', 'font-weight:1e99',
  'rotate:calc(infinity * 1deg)', 'rotate:calc(NaN * 1turn)', 'rotate:asin(2)', 'transition-duration:calc(infinity * 1s)', 'transition-duration:calc(-1ms * infinity)', 'animation:k 1e99s', 'grid-template-columns:1e99fr',
  'accent-color:lab(calc(infinity) 0 0)', 'accent-color:color(srgb calc(infinity) calc(-infinity) calc(NaN))', 'accent-color:lch(1e99 1e99 1e99)', 'color:oklch(1e99 1e99 1e99)', 'color:rgb(calc(infinity) 0 0)', 'color:rgb(0 0 0 / calc(NaN))', 'color:hsl(calc(infinity) 50% 50%)',
  '--x:calc(infinity * 1px)', '--x:1e99', '--x:-1e99foo', '--x:1e99%', '--x:1e99dppx',
].map((d) => `a{${d}}`), '@media (width > 1e99px){a{color:red}}', '@keyframes k{1e99%{color:red}}');

// ---- equality ----

// Rules join and declarations replace each other only when their values are
// equal, which is stricter than printing the same.
add('equal values',
  'a{color:hsl(none 50% 50%)}b{color:hsl(none 50% 50%)}', 'a{border-color:hsl(none 50% 50%)}', 'a{border:1px solid lab(50% none 50)}', 'a{border-inline-color:hsl(none 50% 50%)}', 'a{border-color:lab(50% 50 50)}',
  `.a{color:oklch(0.7 0.1 200)}.b{color:oklch(70% 0.1 200)}`, `.a{color:oklch(0.7 0.1 200)}.b{color:oklch(0.70000001 0.1 200)}`, `.a{color:oklch(0.7 0.1 200)}.b{color:oklch(0.7000001 0.1 200)}`,
  'a{background:linear-gradient(hsl(none 50% 50%) 10%,hsl(none 50% 50%) 20%)}', 'a{background:linear-gradient(red 10%,red 20%)}',
  `a{background-image:linear-gradient(to top,${ok},red);background-image:linear-gradient(0deg,${ok},red)}`, `a{background-image:linear-gradient(${ok},red);background-image:linear-gradient(to bottom,${ok},red)}`,
  '.a{background-image:linear-gradient(to top,red,blue)}.b{background-image:linear-gradient(0deg,red,blue)}', '.a{background-image:linear-gradient(red,blue)}.b{background-image:linear-gradient(to bottom,red,blue)}',
  '.a{background-position:center}.b{background-position:50% 50%}', '.a{background-position:center}.b{background-position:center center}', '.a{background-position:0 0}.b{background-position:0% 0%}', '.a{mask:url(a.png) 0 0}.b{mask:url(a.png)}', '.a{mask:url(a.png) 0% 0%}.b{mask:url(a.png)}',
  '.a{rotate:180deg}.b{rotate:.5turn}', '.a{transition-duration:300ms}.b{transition-duration:.3s}',
  // Numbers that print the same.
  '.a{width:1.0000001px}.b{width:1px}', '.a{width:1.00000001px}.b{width:1px}', '.a{margin:33.33333%}.b{margin:33.33334%}', '.a{line-height:1.3333333}.b{line-height:1.3333335}', '.a{opacity:.12345671}.b{opacity:.12345672}',
  '.a{margin:123456.7px 123456.8px}', '.a{padding-top:1.0000001px;padding-right:1px;padding-bottom:1px;padding-left:1px}', '.a{margin:0 -0}', '.a{width:0px}.b{width:-0px}', '.a{width:0px}.b{width:0em}',
  '.a{width:calc(1.0000001px + 1%)}.b{width:calc(1px + 1%)}', '.a{transform:translate(1.0000001px,1px)}.b{transform:translate(1px,1px)}', '.a{box-shadow:0 0 1.0000001px red}.b{box-shadow:0 0 1px red}',
  '.a{--x:1.0}.b{--x:1}', '.a{--x:+1}.b{--x:1}', '.a{--x:1.0000001px}.b{--x:1px}', '.a{--x:1px 50%}.b{--x:1px 50%}',
  '@media (min-width:1.0000001px){.a{color:red}}@media (min-width:1px){.b{color:red}}', '@media (min-width:0px){.a{color:red}}@media (min-width:0){.b{color:red}}', '@media (min-width:0px){.a{color:red}}@media (min-width:0em){.b{color:red}}',
  '@media (min-aspect-ratio:16/9){.a{color:red}}@media (min-aspect-ratio:16 / 9.0){.b{color:red}}', '@container (min-width:1.0000001px){.a{color:red}}@container (min-width:1px){.b{color:red}}');

const out = path.join(__dirname, '..', 'testdata', 'lightningcss', 'colors.json');
const lines = Object.entries(gaps).map(([gap, cases]) =>
  `${JSON.stringify(gap)}: [\n${[...cases].map((c) => JSON.stringify(c)).join(',\n')}\n]`);
fs.writeFileSync(out, `{\n${lines.join(',\n')}\n}\n`);
for (const [gap, cases] of Object.entries(gaps)) console.log(cases.size, gap);

const dir = path.join(__dirname, '..', 'testdata', 'templ-colors');
const input = path.join(dir, 'input.css');
process.chdir(dir);
postcss([tailwind({ content: ['./**/*.templ'] })]).process(fs.readFileSync(input, 'utf8'), { from: input }).then((res) => {
  fs.writeFileSync(path.join(dir, 'expected.json'), JSON.stringify({ css: res.css, nextCss: run(res.css) }, null, 1) + '\n');
  console.log('templ-colors:', res.css.length, 'bytes');
}).catch((e) => { console.error(e); process.exit(1); });
