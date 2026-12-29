// Records what npm's tailwindcss/nesting (3.4.19, with postcss-nested 6.2.0) makes of
// stylesheets with rules inside of rules, for ../testdata/nesting.json:
//   css      the stylesheet
//   want     what it becomes, or the message in error
//   sources  where in css each node of that begins, in the order of a walk, or -1
//   before   what another plugin for nesting gets, where Tailwind changes something for it
// Run: node make-nesting-fixtures.cjs
const fs = require('fs'), path = require('path'), postcss = require('postcss'), nesting = require('tailwindcss/nesting')

const cases = [
  '', '.a {}', '.a { .b {} }', '.a { b: c }', '.a{b:c;.d{e:f}g:h}',
  '.card { color: red; &:hover { color: blue } }',
  '.a { color: red; .b & { x: y } .c { z: 1; } top: 0; @media (min-width: 1px) { left: 0; .d { right: 0 } } bottom: 0 }',
  '.a, .b { &-c, &.d { x: y } > .e { f: g } + & { h: i } }',
  '.a { :is(&, .b) .c { x: y } &:not(&.d) { e: f } :is( & ) { g: h } }',
  '.a,\n.b\n{ .c,\t.d { e: f } }', '.a, .b, { .c, { d: e } }',
  '.a { [x="&, y"] & { b: c } }', 'svg|a { *|b & { c: d } }', '.a\\:b { &\\/c { d: e } &:hover\\:x { f: g } }',
  '.a { @apply m-1 p-2; @screen md { @apply p-3; } &:hover { @apply mt-1 !important; } }',
  '@apply  a /* b */  c;\n@screen  md /* x */ { .a { @apply  b;c: d } }', '@screen a, b { c { d: e } } @screen;',
  '.a { /* one */ .b { x: y } /* two */ @supports (a: b) { /* three */ c: d; } /* four */ }',
  '.a { /* 1 */ /* 2 */ .b { x: y } /* 3 */ /* 4 */ c: d /* 5 */ }',
  '.a { b: c; .d { e: f }; g: h }', '.a { b: c;; .d { e: f };; }',
  '.a { .b { .c { .d { x: y } } z: 1 } w: 2 }',
  '.a { @media x { @media y { b: c } .d { @media z { e: f } } } }',
  '.a { @layer x { b: c } @layer y; @container (a) { b: c } @starting-style { d: e } }',
  '.a { @font-face { x: y } @keyframes z { from { a: b } } @include foo; @other { x: y } c: d }',
  '.a { @document url(x) { .b { c: d } } @-webkit-keyframes y { to { e: f } } g: h; @media z { @keyframes q { to { r: s } } } }',
  '@tailwind base;\n@layer components {\n  .btn {\n    @apply px-2;\n    &:hover { @apply px-3 }\n    .icon & { margin: theme(\'spacing.1\') }\n  }\n}\n',
  '.a\n{\n  color: red;\n\n  &:hover,\n  &:focus {\n    color: blue;\n  }\n\n  @media (x) {\n    & .b { c: d }\n    e: f\n  }\n}\n\n.g { h: i }\n',
  // @at-root
  '.a { @at-root .b { x: y } @at-root { .c { d: e } } }', '.a { @at-root { x: y } @at-root; b: c }',
  '.a { @at-root .b { .c { x: y } @at-root .d { e: f } } }', '@at-root .a { b: c } @at-root { .d { e: f } }',
  '@media print { .a { @at-root (without: media) { .b { x: y } z: w } c: d } .e { f: g } }',
  '@media print { @supports (a: b) { .a { @at-root (without: media) { .b { x: y } z: w } c: d } .e { f: g } } .h { i: j } }',
  '@media print { @supports (a: b) { .a { @at-root (with: media) { .b { x: y } z: w } c: d } .e { f: g } } .h { i: j } }',
  '@media print { @supports (a: b) { .a { @at-root (without: supports) { .b { x: y } } } } }',
  '@media print { .a { @at-root (without: all) { .b { x: y } } } }', '.a { @at-root (with: all) { .b { x: y } } }',
  '@media print { .a { @at-root (with: rule) { .b { x: y } @layer c { d: e } @other { f: g } } } }',
  // mistakes
  '.a { @at-root (nope: all) { .b { x: y } } }', '.a:hover { color: red; b:c { d: e } }', '.a { b:(c { d: e } }', '.a { b( { d: e } }',
  '.a { 1..b { d: e } }', '.a..b { c { d: e } }', '.a..b { c: d }',
  '.a { x: y } .b { . { d: e } }', '.a { x: y } . { b { d: e } }', '.a { :: { d: e } }', '.a { [b { d: e } }', '.a { b, > > { d: e } }', '@media x { : { b { c: d } } }',
]

// Stylesheets of random parts, the same ones each time
let seed = 7
const random = (n) => (seed = (seed * 48271) % 2147483647) % n
const pick = (list) => list[random(list.length)]
const space = () => pick([' ', ' ', '\n', '\n  ', '', '\t'])
const selector = () => pick(['.a', '.b', '#c', 'p', '&', '&:hover', '& .d', '.e &', '> .f', '~ &', '&-g', ':is(&, h)', '.i::before', '[j]', '*', '& + &', '&&'])
const rules = ['@media print', '@media (min-width: 1px)', '@supports (a: b)', '@layer x', '@screen md', '@container', '@font-face', '@keyframes k', '@other', '@at-root',
  '@at-root .r', '@at-root (without: media)', '@at-root (with: supports)', '@at-root (without: all)']
function block(depth) {
  let text = ''
  for (let i = random(5 - depth); i >= 0; i--) {
    const kind = random(10)
    text += space()
    if (kind < 3 || depth === 4) text += `${pick(['x', 'y', 'z'])}: ${random(100)};`
    else if (kind === 3) text += `@apply ${pick(['m-1', 'p-2 m-3', 'x !important'])};`
    else if (kind === 4) text += `/* ${random(100)} */`
    else if (kind < 7) text += `${pick(rules)}${pick([' ', ''])}{${block(depth + 1)}}`
    else text += `${selector()}${random(3) ? '' : pick([', ', ',', ',\n']) + selector()}${pick([' ', ''])}{${block(depth + 1)}}`
  }
  return text + space()
}
const top = () => (random(4) ? pick(['.a', '.b, .c', 'p > q']) : pick(rules.slice(0, 6)))
for (let i = 0; i < 400; i++) {
  let css = ''
  for (let j = random(3); j >= 0; j--) css += `${top()}${pick([' ', ''])}{${block(0)}}${space()}`
  cases.push(css)
}

const run = (css, plugin) => postcss([nesting(plugin)]).process(css, { from: undefined }).root
const recorded = cases.map((css) => {
  let before
  try {
    run(css, { postcssPlugin: 'other', Once: (root) => (before = String(root)) })
    const root = run(css), sources = []
    root.walk(({ source }) => { sources.push(source ? source.start.offset : -1) })
    return { css, want: String(root), sources, before: before === css ? undefined : before }
  } catch (error) {
    // PostCSS puts the name of the plugin that called for the error in front
    if (error.name === 'CssSyntaxError') return { css, error: error.message.replace(/^postcss-nested: /, '') }
    return { css, error: '', failed: error.message }
  }
})
fs.writeFileSync(path.join(__dirname, '../testdata/nesting.json'), '[\n' + recorded.map((c) => JSON.stringify(c)).join(',\n') + '\n]\n')
console.log(recorded.length, 'cases,', recorded.filter((c) => 'error' in c).length, 'errors, of which', recorded.filter((c) => c.failed).length, 'are not about the CSS')
