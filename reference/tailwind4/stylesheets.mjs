// Makes unusual stylesheets. Half are stylesheets of Tailwind's own tests with
// random changes, half are put together from the parts below. One in four is
// written in an unusual way, or damaged. The same seed gives the same list.
//
// To compare the Go port on other ones than those in the fixture:
//   node stylesheets.mjs <count> <seed> /tmp/stylesheets.json.gz
//   TAILWIND4_STYLESHEETS=/tmp/stylesheets.json.gz go test -run TestStylesheets ../../tailwind4
import fs from 'node:fs'
import { gzipSync } from 'node:zlib'
import { VERSION, random, readFixture } from './lib.mjs'
import { runAll } from './oracle.mjs'
import { recordSourceMaps } from './source-maps.mjs'

/** Splits CSS into nodes: {head, body} for a rule, {head} for anything that ends with a semicolon. */
function parse(css) {
  let i = 0
  const list = () => {
    const nodes = []
    let start = i
    let depth = 0
    const flush = (body) => {
      const head = css.slice(start, i).trim()
      if (head || body) nodes.push(body ? { head, body } : { head })
    }
    for (; i < css.length; i++) {
      const c = css[i]
      if (c === '\\') i++
      else if (c === '/' && css[i + 1] === '*') {
        i = css.indexOf('*/', i + 2)
        if (i === -1) i = css.length
        else i++
      } else if (c === '"' || c === "'") {
        for (i++; i < css.length && css[i] !== c && css[i] !== '\n'; i++) if (css[i] === '\\') i++
      } else if (c === '(' || c === '[') depth++
      else if (c === ')' || c === ']') depth--
      else if (c === ';' && depth <= 0) {
        flush()
        start = i + 1
      } else if (c === '{' && depth <= 0) {
        const head = css.slice(start, i).trim()
        i++
        nodes.push({ head, body: list() })
        start = i + 1
      } else if (c === '}' && depth <= 0) {
        flush()
        return nodes
      }
    }
    flush()
    return nodes
  }
  return list()
}

const print = (nodes) => nodes.map((n) => (n.body ? `${n.head} {\n${print(n.body)}}\n` : `${n.head};\n`)).join('')

const words = (s) => s.trim().split(/\s+/)
const lines = (s) => s.trim().split('\n').map((l) => l.trim())

const SELECTORS = lines(`
  .foo
  .bar
  .foo, .bar
  .a .b
  .a > .b
  a
  *
  :root
  :root, :host
  ::before
  &
  &:hover
  &.foo
  & .foo
  .foo &
  .foo & .bar
  .foo &:hover
  &, .foo
  &:hover, &:focus
  > .foo
  + &
  & + &
  &::before
  &::file-selector-button
  &div
  div&
  & > *
  :is(&, .x)
  :is(.a, .b) &
  :where(&)
  :not(&)
  :not(&, .y):hover
  :has(> &)
  &:nth-child(2n + 1 of .x)
  &[data-x="a,b"]
  [data-foo] &
  [data-foo="&"]
  .a\\:b
  .a\\&b
  .foo:hover::before
  ::before &
  &::before .x
  &:is(:hover, ::before)
  svg|a &
  *|a
  & *
  html.dark &
  #x
  .x,
  , .x
  .a..b
  .foo /* c */ .bar
  &/* c */:hover
  @
  .1
  %
  from
  50%
  0%, 100%
  :scope
  :scope > .foo
  &:not(:scope)
  .foo:has(&, .a > .b)
`)

const VALUES = lines(`
  red
  1px
  0
  var(--color-red-500)
  var(--color-red-500, blue)
  var(--color-red-500, var(--color-blue))
  var(--spacing)
  var(--foo)
  --theme(--color-red-500)
  --theme(--color-red-500, blue)
  --theme(--color-red-500 inline)
  --theme(--color-red-500 inline, blue)
  --theme(--color-red-500 / 50%)
  --theme(--foo)
  --theme(--foo, initial)
  --theme(--foo, --theme(--color-red-500))
  --theme(--foo, var(--foo, initial))
  --theme(color-red-500)
  --theme()
  theme(--color-red-500)
  theme(--color-red-500 / 50%)
  theme(--color-red-500, blue)
  theme(colors.red.500)
  theme(colors.red.500 / 50%)
  theme(colors.red.500/var(--o))
  theme(spacing.4)
  theme(spacing.4, 1px)
  theme(foo.bar, 1px)
  theme(foo.bar)
  theme('fontFamily.sans')
  theme(fontSize.xs)
  theme()
  --alpha(red / 50%)
  --alpha(var(--color-red-500) / 50%)
  --alpha(var(--color-red-500) / var(--o))
  --alpha(red)
  --alpha(red / )
  --alpha(currentColor / 0.5)
  --alpha(red / 50%, 1)
  --spacing(4)
  --spacing(1.5)
  --spacing(var(--x))
  --spacing()
  --spacing(1, 2)
  calc(--spacing(4) * -1)
  calc(1px + --spacing(2))
  calc(1px+2px)
  color-mix(in oklab, red 50%, transparent)
  color-mix(in oklab, var(--color-red-500) 50%, transparent)
  color-mix(in oklab, currentcolor 50%, transparent)
  color-mix(in srgb, var(--color-red-500) 50%, transparent)
  color-mix(in oklab, var(--foo) 50%, transparent)
  color-mix(in oklab, var(--color-red-500) var(--o), transparent)
  color-mix(in oklab, red, blue)
  color-mix(in lab, var(--color-red-500), var(--color-blue))
  linear-gradient(to right, color-mix(in oklab, var(--color-red-500) 25%, transparent), blue)
  url("a;b{c}.png")
  url(a.png)
  "a\\"b"
  'x
  "}"
  a, b,   c
  a/b
  a / b
  var(--animate-spin)
  spin 1s linear infinite
  foo 1s, spin 2s
  1px !important
  red!important
  {a: b}
  [a]
  initial
  inherit
  unset
  1px 2px 3px red
  --value(integer)
  --value(number)
  --value(--color-*)
  --value(--color)
  --value(--spacing-*, integer)
  --value('auto', 'none')
  --value([length])
  --value([length], [percentage])
  --value([*])
  --value(ratio)
  --value(percentage)
  --value([color], --color-*)
  --value(integer, [integer])
  --value(foo)
  --value()
  --modifier(number)
  --modifier(--opacity-*)
  --modifier([length], number)
  --modifier('a', "b")
  --modifier(--color-*)
  calc(--value(number) * 1px)
  calc(--value(integer) * --modifier(number))
  --spacing(--value(number))
  --spacing(--value(integer, [length]))
  --alpha(--value(--color-*) / --modifier(integer))
  --alpha(--value(--color-*) / calc(--modifier(number) * 1%))
  color-mix(in oklab, --value(--color-*, [color]) 50%, transparent)
  var(--x, --value(integer))
  theme(--value(--color-*))
  -webkit-box
  fit-content
  stretch
  true
  /* c */ red
  red /* c */
  a\\:b
  -1px
  +1px
  1e3px
  .5px
`)

const PROPERTIES = words(`color background background-color display margin margin-left padding --x --color-red-500 --foo --y animation
  animation-name content width height inset --tw-x --tw-content border grid-template-columns transition font font-size line-height
  -webkit-user-select user-select mask mask-image src COLOR --Foo text-decoration size 1x`)

const THEME = lines(`
  --color-*: initial
  --*: initial
  --color-red-500: red
  --color-red-500: oklch(63.7% 0.237 25.331)
  --color-red-500: initial
  --color-red: tomato
  --color-blue: var(--foo)
  --color-blue: --alpha(red / 50%)
  --color-blue: --theme(--color-red)
  --color-blue: theme(colors.red.500)
  --color-foo-bar: blue
  --color-foo_bar: blue
  --color-x\\.5: blue
  --color-1\\/2: blue
  --color-current: green
  --color: pink
  --spacing: 0.25rem
  --spacing: 1px
  --spacing-*: initial
  --spacing-4: 4px
  --spacing-1_5: 6px
  --spacing-1\\.5: 6px
  --spacing-big: --spacing(20)
  --text-xs: 1px
  --text-xs--line-height: 2px
  --text-xs--letter-spacing: 3px
  --text-xs--font-weight: 4
  --text-big: var(--text-xs)
  --font-sans: Foo, "Bar Baz"
  --font-sans--font-feature-settings: "cv11"
  --font-*: initial
  --breakpoint-sm: 40rem
  --breakpoint-md: 48rem
  --breakpoint-md: 800px
  --breakpoint-*: initial
  --breakpoint-foo: 10px
  --breakpoint-calc: calc(1px + 2px)
  --container-md: 28rem
  --container-foo: 5px
  --radius-lg: 8px
  --radius: 1px
  --shadow-md: 0 0 1px red
  --shadow-md: 0 1px 2px 0 rgb(0 0 0 / 0.5), inset 0 0 #fff
  --drop-shadow-md: 0 0 1px red
  --inset-shadow-md: inset 0 0 1px red
  --text-shadow-md: 0 0 1px red
  --blur: 1px
  --blur-md: 12px
  --animate-spin: spin 1s linear infinite
  --animate-foo: foo 1s
  --animate-foo: var(--x), foo 1s
  --animate-both: spin 1s, foo 1s
  --ease-in: linear
  --leading-tight: 1.1
  --tracking-tight: -1px
  --opacity-half: 0.5
  --opacity-*: initial
  --aspect-video: 16 / 9
  --perspective-near: 1px
  --width-foo: 3px
  --height-foo: 4px
  --default-border-width: 2px
  --default-ring-color: red
  --default-ring-width: 5px
  --default-transition-duration: 1ms
  --z-index-foo: 5
  --background-color-x: red
  --background-image-x: url(a.png)
  --grid-template-columns-x: 1fr 2fr
  --tab-size-github: 8
  --foo: bar
  --foo-bar: 1px
  --foo-*: initial
  --Foo: 1px
  --a: var(--b)
  --b: var(--a)
  --empty:
  --x: ;
  --unquoted: a b  c
  --quoted: "a  b"
  color: red
  --color-red-500: red !important
  --width-1\\/2: 50%
  --color-red-500 : blue
  --color-*: red
  --color-red-*: initial
  --tw-foo: 1px
  --breakpoint-sm: 40em
  --breakpoint-xs: 1rem
  --breakpoint-lg: initial
`)

const THEME_HEADS = lines(`
  @theme
  @theme
  @theme
  @theme
  @theme inline
  @theme static
  @theme default
  @theme reference
  @theme default inline
  @theme inline reference
  @theme default reference
  @theme static inline
  @theme prefix(tw)
  @theme prefix(tw) inline
  @theme prefix(Tw)
  @theme foo
  @theme  inline   static
`)

const UTILITY_NAMES = words(`foo foo bar foo-bar foo-* foo-* foo-* tab-* text-* text-foo-* bg-* p-* flex push-* a/b foo-1\\/2 foo-1/2 foo.5 foo-1.5 foo% foo-50% Foo -foo foo-
  foo-*-bar * foo* *-foo foo_* --foo foo--* 1foo foo-[x] foo:bar foo! tab-size foo-bar-* @foo foo,bar underline -* a a-* @container foo-*/x`)

const VARIANT_HEADS = lines(`
  hover (&:hover)
  foo (&:hover)
  foo (&:hover, &:focus)
  foo (.foo &)
  foo (.foo &, &.bar)
  foo (@media (width >= 1px))
  foo (@media print, @media screen)
  foo (@media print, &:hover)
  foo (&:is(:hover, :focus))
  foo (@supports (a: b))
  foo (@container (width > 1px))
  foo (&::before)
  dark (&:where(.dark, .dark *))
  dark (&.dark)
  foo ()
  foo &:hover
  foo
  foo (:hover)
  foo-bar (&.x)
  foo-1/2 (&.x)
  Foo (&.x)
  -foo (&.x)
  foo- (&.x)
  foo_bar (&.x)
  1foo (&.x)
  @foo (&.x)
  @md (&.x)
  foo.bar (&.x)
  group (&.x)
  data-foo (&.x)
  md (@media (width > 5px))
  a (.a &)
  b (&.b)
  c (@media print)
  foo (.x)
  foo (@media)
  foo (@layer x)
  foo (& > *)
  foo (&;)
  foo (&:hover
  foo (a) (b)
`)

const VARIANT_BODIES = lines(`
  &:hover { @slot; }
  @slot;
  &:hover { @media print { @slot; } }
  @media print { @slot; } &:hover { @slot; }
  @media print { &:hover, &:focus { @slot; } }
  .foo & { @slot; }
  &:hover { color: red; @slot; }
  @variant hover { @slot; }
  @variant dark { @slot; }
  @variant a { @variant b { @slot; } }
  @variant foo { @slot; }
  @media (width >= theme(--breakpoint-md)) { @slot; }
  @media (width >= --theme(--breakpoint-md)) { @slot; }
  @supports (a: b) { &::before { @slot; } }
  &::before { content: var(--tw-content); @slot; }
  &:hover { @slot }
  color: red;
  &:hover { color: red; }
  @slot; @slot;
  @container (width > 1px) { @slot; }
  @starting-style { @slot; }
  @apply underline; @slot;
`)

const SOURCES = lines(`
  @source "./foo"
  @source './foo/**/*.html'
  @source not "./foo"
  @source inline("flex")
  @source inline("{hover:,}{flex,block}")
  @source inline("p-{1..3} m-{0..10..5}")
  @source inline("p-{3..1}")
  @source not inline("flex")
  @source not inline("p-{1,2}")
  @source inline("a{b")
  @source inline("a{1..5..0}")
  @source inline("{01..10}")
  @source inline(flex)
  @source foo
  @source
  @source ""
  @source not
  @source "a" "b"
  @source inline("bg-red-500/{10..30..10} foo-{a,b{c,d}}")
  @source none
`)

const TAILWIND = lines(`
  @tailwind utilities
  @tailwind utilities
  @tailwind utilities
  @tailwind utilities source("./foo")
  @tailwind utilities source(none)
  @tailwind utilities source(foo)
  @tailwind utilities important
  @tailwind base
  @tailwind components
  @tailwind
  @tailwind  utilities
  @tailwind utilities foo
  @tailwind utilities source("a") source("b")
`)

const IMPORTS = lines(`
  @import "tailwindcss"
  @import "tailwindcss" prefix(tw)
  @import "tailwindcss" important
  @import "tailwindcss" theme(inline)
  @import "tailwindcss" theme(static)
  @import "tailwindcss" theme(reference)
  @import "tailwindcss" source(none)
  @import "tailwindcss" source("./foo")
  @import "tailwindcss" layer(x)
  @import "tailwindcss" reference
  @import "tailwindcss" theme(static) prefix(tw) important
  @import "tailwindcss" foo
  @import "tailwindcss" prefix(TW)
  @import "tailwindcss" prefix()
  @import "tailwindcss" screen
  @import "tailwindcss" supports(display: grid)
  @import "tailwindcss/theme"
  @import "tailwindcss/theme" layer(theme)
  @import "tailwindcss/theme.css" layer(theme) theme(inline)
  @import "tailwindcss/theme" theme(reference)
  @import "tailwindcss/theme" prefix(tw)
  @import "tailwindcss/utilities"
  @import "tailwindcss/utilities" layer(utilities)
  @import "tailwindcss/utilities" layer(utilities) important
  @import "tailwindcss/preflight" layer(base)
  @import "one.css"
  @import "one.css" layer(foo)
  @import "one.css" layer
  @import "one.css" layer()
  @import "one.css" supports(display: grid)
  @import "one.css" supports((display: grid) and (not (display: flex)))
  @import "one.css" print
  @import "one.css" screen and (min-width: 1px)
  @import "one.css" layer(foo) supports(display: grid) print
  @import "one.css" theme(inline)
  @import "one.css" prefix(tw)
  @import "one.css" important
  @import "one.css" reference
  @import url("one.css")
  @import url(one.css)
  @import url("one.css") layer(x)
  @import url("http://example.com/a.css")
  @import "http://example.com/a.css"
  @import "//example.com/a.css"
  @import 'one.css'
  @import "one.css" supports(a) layer(b)
  @import "one.css" print layer(b)
  @import one.css
  @import
  @import ""
  @import "two.css"
  @import "two.css" layer(two)
  @import "two.css" print
  @import "three.css"
`)

const WRAPPERS = lines(`
  @media print
  @media (width >= 1px)
  @media (min-width: theme(--breakpoint-md))
  @media (width >= --theme(--breakpoint-md))
  @media (width >= theme(screens.md))
  @media (width < theme(--breakpoint-nope))
  @media prefix(tw)
  @media important
  @media reference
  @media theme(inline)
  @media theme(static)
  @media theme(reference)
  @media theme(default)
  @media theme(inline) reference
  @media important prefix(tw)
  @media source(none)
  @media source("./x")
  @media theme(inline) print
  @media important, print
  @media foo
  @media
  @supports (display: grid)
  @supports not (display: grid)
  @layer foo
  @layer base
  @layer utilities
  @layer components
  @layer theme
  @layer
  @layer a, b
  @container (width > 1px)
  @container foo (width > theme(--container-md))
  @scope (.a) to (.b)
  @scope
  @starting-style
  @variant hover
  @variant foo
  @variant dark
  @variant md
  @variant group-hover
  @variant not-hover
  @variant hover, focus
  @variant hover:focus
  @variant data-foo
  @variant data-[x=y]
  @variant [&:hover]
  @variant nope
  @variant
  @variant sm
  @variant print
  @variant before
  @keyframes foo
  @keyframes spin
  @keyframes "foo"
  @font-face
  @page
  @page :first
  @property --foo
  @property --tw-x
  @counter-style x
  @view-transition
  @unknown a b
  @tailwind utilities
  @-webkit-keyframes foo
  @utility foo
  @theme
`)

const STATEMENTS = lines(`
  @layer a, b
  @layer theme, base, components, utilities
  @layer
  @charset "utf-8"
  @namespace svg url(http://www.w3.org/2000/svg)
  @apply flex
  @apply underline
  @apply foo
  @apply foo bar
  @apply foo-4
  @apply hover:foo
  @apply p-4 !important
  @apply hover:bg-red-500 text-xs
  @apply md:flex dark:hidden
  @apply nope
  @apply
  @apply flex!
  @apply before:flex
  @apply group-hover:underline
  @apply space-x-2
  @apply animate-foo
  @apply animate-spin
  @apply bg-red-500/50
  @apply shadow-md
  @apply tw:flex
  @apply flex --foo
  @apply [color:red]
  @apply  hover:[&_p]:flex   focus:underline
  @apply foo:flex
  @apply a:b:flex
  @slot
  @config "./foo.js"
  @plugin "./foo.js"
  @source "x"
  @media print
  @custom-variant foo (&:hover)
  @reference "tailwindcss"
  @unknown
  @unknown a b c
  foo
  .foo
`)

const CLASSES = lines(`
  flex block underline hidden foo bar foo-bar foo-4 foo-red-500 foo-1/2 foo-1.5 foo-[10px] foo-[red] foo-auto foo-50% foo-4/2 foo-red-500/50 foo-[10px]/[2px] foo-x foo-a/b foo-/a
  foo-(--x) foo-[length:--x] foo-(color:--x) -foo -foo-4 foo! foo/50 bar-4 tab-4 tab-github push-4 text-foo-4 text-xs text-xs/6 text-big text-red-500 text-red-500/50 text-foo-bar text-1.5
  bg-red-500 bg-red-500/50 bg-red-500/[var(--o)] bg-red-500/half bg-blue bg-red bg-current bg-x bg-foo_bar bg-1/2 bg-[--theme(--color-red-500)] bg-[theme(colors.red.500/50%)] bg-(--color-red-500) bg-[var(--color-red-500)]
  p-4 p-1.5 p-big p-px p-[--spacing(3)] m-4 -m-4 w-1/2 w-foo w-md w-4 h-foo size-4 inset-4 max-w-md container z-foo z-5 opacity-half opacity-50 leading-tight leading-4 tracking-tight aspect-video
  font-sans font-bold rounded rounded-lg shadow-md shadow-red-500/50 inset-shadow-md text-shadow-md drop-shadow-md blur blur-md ease-in duration-100 transition animate-spin animate-foo animate-both perspective-near
  border border-2 border-red-500 ring ring-2 divide-x space-x-2 translate-x-2 rotate-45 scale-50 from-red-500 via-blue to-50% content-['x'] grid-cols-2 grid-cols-x line-clamp-2 truncate columns-md basis-md
  @container @container/foo [color:red] [--x:1px] [color:theme(--color-red-500)] [color:--theme(--color-red-500)]/50 [&:hover]:flex
  tw:flex tw:foo tw:bg-red-500 tw:hover:p-4 tw:md:flex tw:text-xs tw:animate-spin a/b foo-1.5/2 Foo foo.5 foo% foo-1\\/2
`.replace(/\n/g, ' ')).flatMap(words)

const VARIANTS = words(`hover focus foo foo-bar dark md sm lg max-md min-[10px] max-[10px] min-foo max-foo print a b c group-hover group-foo peer-foo not-foo not-hover has-foo in-foo not-md not-print
  data-foo data-[x=y] aria-checked supports-[a:b] before after file marker *  ** @md @foo @[10px] @max-md @md/x [&_p] [@media_print] [.x_&] nth-2 starting group-hover/x not-data-foo
  rtl even first noscript @min-foo group-not-foo not-group-foo has-[a] motion-safe portrait nope 2xl`)

/** What a random generator is used with. */
function tools(next) {
  const int = (n) => Math.floor(next() * n)
  return {
    next,
    int,
    pick: (list) => list[int(list.length)],
    chance: (p) => next() < p,
    times: (min, max, f) => Array.from({ length: min + int(max - min + 1) }, f),
  }
}

const SPACE = ['', ' ', ' ', ' ', '\n', '\r\n', '\t', '\f', '  ', '/**/ ']
const DAMAGE = [
  ...['\r', '\r\n', '\n', '\t', '\f', '\0', '\ufeff', '\u2028', '\u00a0', 'é', '😀', ' ', '  ', '\\', '\\\n', '\\\r\n', '\\26 '],
  ...['"', "'", '`', '(', ')', '[', ']', '{', '}', '{}', ';', ';;', ':', ',', '.', '&', '#', '%', '-', '_', '0', 'a', '~', '|', '*', '+', '>', '=', '$', '?', '^', '!'],
  ...['/*', '*/', '/**/', '/* c */', '/*! c */', '/*;*/', '//', '<!--', '-->', '!important', '--', '--x:', '--x:{', '--x: {a:b}', 'url(', 'url(a;b)'],
  ...['@', '@media', '@charset "x"', '@layer a{', '@theme{', '@slot', '@apply flex', '@tailwind utilities', 'theme(', '--theme(', '--value(', '--spacing(', '--alpha('],
]

/** Returns what writes a stylesheet in another way: with other white space and line ends, and half the time with damage. */
function rewriter({ next, int, pick, chance, times }) {
  return (css) => {
    if (chance(0.4)) css = css.replace(/\s+/g, () => pick(SPACE))
    else if (chance(0.3)) css = css.replace(/\s*([{};:])\s*/g, '$1')
    if (chance(0.5)) times(1, 2, () => {
      const at = () => int(css.length + 1)
      const n = next()
      const i = at()
      const from = at()
      if (n < 0.55) css = css.slice(0, i) + pick(DAMAGE) + css.slice(i)
      else if (n < 0.65) css = css.slice(0, i) + pick(DAMAGE) + css.slice(i + 1 + int(2))
      else if (n < 0.85) css = css.slice(0, i) + css.slice(i + 1 + int(3))
      else if (n < 0.95) css = css.slice(0, i) + css.slice(from, from + int(30)) + css.slice(i)
      else css = css.slice(0, i)
    })
    const n = next()
    if (n < 0.2) css = css.replaceAll('\n', '\r\n')
    else if (n < 0.25) css = css.replaceAll('\n', () => pick(['\n', '\r\n', '\r', '\f']))
    return chance(0.1) ? '\ufeff' + css : css
  }
}

/** Makes cases without results. */
function stylesheets(count, seed) {
  const recorded = Object.values(readFixture('upstream').files).flat().filter((c) => !c.js && !c.modules && !c.polyfills)
  const { next, int, pick, chance, times } = tools(random(seed))
  // Another generator, so that the other stylesheets stay the same
  const other = tools(random(~seed))
  const rewrite = rewriter(other)

  const small = recorded.filter((c) => c.css.length < 4000)
  const parsed = small.map((c) => parse(c.css))
  const candidates = [...new Set(recorded.flatMap((c) => c.builds.flatMap((b) => b.candidates)))]

  const declaration = () => ({ head: `${pick(PROPERTIES)}: ${pick(VALUES)}` })
  const statement = () => ({ head: pick(STATEMENTS) })
  const theme = () => ({
    head: pick(THEME_HEADS),
    body: [
      ...times(1, 5, () => ({ head: pick(THEME) })),
      ...(chance(0.25) ? [{ head: `@keyframes ${pick(['spin', 'foo', 'bar'])}`, body: times(0, 2, frame) }] : []),
      ...(chance(0.03) ? [rule(1)] : []),
    ],
  })
  const frame = () => ({ head: pick(['from', 'to', '50%', '0%, 100%']), body: times(1, 2, declaration) })
  const utility = () => ({ head: `@utility ${pick(UTILITY_NAMES)}`, body: content(2, 0.75) })
  const variant = () => {
    const head = `@custom-variant ${pick(VARIANT_HEADS)}`
    return chance(0.6) ? { head } : { head: head.replace(/ [(&].*/, ''), body: parse(pick(VARIANT_BODIES)) }
  }
  const content = (depth, flat = 0.6) => times(1, 4, () => {
    if (depth <= 0 || chance(flat)) return chance(0.75) ? declaration() : statement()
    return rule(depth - 1)
  })
  const rule = (depth) => {
    const head = chance(0.55) ? pick(SELECTORS) : pick(WRAPPERS)
    return { head, body: /@(-webkit-)?keyframes/.test(head) ? times(0, 2, frame) : content(depth) }
  }
  const top = () => {
    const n = next()
    if (n < 0.2) return theme()
    if (n < 0.4) return utility()
    if (n < 0.5) return variant()
    if (n < 0.56) return { head: pick(SOURCES) }
    if (n < 0.6) return { head: pick(TAILWIND) }
    if (n < 0.64) return statement()
    return rule(2)
  }

  // Random changes of a parsed stylesheet
  const lists = (nodes, out = [nodes]) => {
    for (const n of nodes) if (n.body) lists(n.body, (out.push(n.body), out))
    return out
  }
  const mutate = (nodes) => {
    const all = lists(nodes)
    const list = pick(all)
    const i = int(list.length)
    const n = next()
    if (list.length && n < 0.12) list.splice(i, 1)
    else if (list.length && n < 0.2) list.splice(i, 0, structuredClone(list[i]))
    else if (list.length && n < 0.28) list.push(...list.splice(i, 1))
    else if (list.length && n < 0.36) list[i] = { head: chance(0.5) ? pick(SELECTORS) : pick(WRAPPERS), body: [list[i]] }
    else if (list.length && n < 0.42) {
      const other = pick(all)
      other.splice(int(other.length + 1), 0, structuredClone(list[i]))
    } else if (list.length && n < 0.5 && list[i].body) list.splice(i, 1, ...list[i].body)
    else if (list.length && n < 0.58 && !list[i].body) list[i] = { head: list[i].head.replace(/(?<=:\s*)\S.*$/s, pick(VALUES)) }
    else if (list.length && n < 0.64 && list[i].body) list[i].head = chance(0.5) ? pick(SELECTORS) : pick(WRAPPERS)
    else if (n < 0.72) {
      const donor = pick(lists(pick(parsed)))
      if (donor.length) list.splice(int(list.length + 1), 0, structuredClone(pick(donor)))
    } else if (n < 0.86) list.splice(int(list.length + 1), 0, chance(0.6) ? declaration() : statement())
    else if (n < 0.94) list.splice(int(list.length + 1), 0, rule(1))
    else nodes.splice(int(nodes.length + 1), 0, top())
  }

  const classes = (own) => times(0, 14, () => {
    let name = own.length && chance(0.35) ? pick(own) : chance(0.75) ? pick(CLASSES) : pick(candidates)
    while (chance(0.3)) name = `${pick(VARIANTS)}:${name}`
    return name
  })
  const builds = (own) => times(1, chance(0.3) ? 3 : 1, () => ({ candidates: classes(own) }))

  const imported = () => ({
    'one.css': print([...(chance(0.3) ? [{ head: pick(IMPORTS.filter((s) => /two|three|theme/.test(s))) }] : []), ...times(1, 3, top)]),
    'two.css': print(times(1, 3, top)),
    'three.css': pick(['', '.x { color: red }', '@import "one.css";', '@theme { --color-red-500: red; }', '@tailwind utilities;', '} .a { b: c']),
  })

  const out = []
  while (out.length < count) {
    let nodes
    let sheets = imported()
    let own = []
    if (chance(0.5)) {
      const k = int(parsed.length)
      nodes = structuredClone(parsed[k])
      if (chance(0.15)) nodes.push(...structuredClone(pick(parsed)))
      times(1, 4, () => mutate(nodes))
      for (const { id, content } of small[k].sheets ?? []) sheets[id] = content
      own = small[k].builds.flatMap((b) => b.candidates)
    } else {
      nodes = times(1, 6, top)
      if (chance(0.8)) nodes.push({ head: '@tailwind utilities' })
      if (chance(0.2)) nodes.unshift(...times(1, 2, () => ({ head: pick(IMPORTS) })))
    }
    let css = print(nodes)
    if (other.chance(0.25)) {
      css = rewrite(css)
      for (const id of Object.keys(sheets)) if (other.chance(0.3)) sheets[id] = rewrite(sheets[id])
    }
    out.push({ css, base: '/base', sheets: used(css, sheets), builds: builds(own) })
  }
  return out
}

/** The sheets that a stylesheet imports, and those that they import. */
function used(css, sheets) {
  const found = new Set()
  const visit = (text) => {
    for (const id of Object.keys(sheets)) {
      if (id.startsWith('tailwindcss') || found.has(id) || !text.includes(id)) continue
      found.add(id)
      visit(sheets[id])
    }
  }
  visit(css)
  return [...found].map((id) => ({ id, from: '/base', base: '/base', content: sheets[id] }))
}

/** Makes cases and has npm tailwindcss compile them. */
export async function compiledStylesheets(count, seed) {
  return runAll(stylesheets(count, seed))
}

if (process.argv[1]?.endsWith('stylesheets.mjs')) {
  const [, , count, seed, out] = process.argv
  const cases = await compiledStylesheets(+count, +seed)
  // Of several imports with a mistake, Tailwind only waits for the first
  process.on('unhandledRejection', () => {})
  const { plain, optimized } = await recordSourceMaps(cases)
  for (const [i, c] of cases.entries()) c.maps = { plain: plain[i], optimized: optimized[i] }
  fs.writeFileSync(out, gzipSync(JSON.stringify({ version: VERSION, cases })))
  console.log(`${cases.length} stylesheets, ${cases.filter((c) => c.error === undefined).length} without a mistake`)
}
