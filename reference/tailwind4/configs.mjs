// Makes random projects for Tailwind 4 with a config, as Tailwind 3 has it, and
// with plugins of their own, and records what npm tailwindcss makes of them. The
// same count and seed give the same projects.
//
// To compare the Go port on other ones than those in the fixture:
//   node configs.mjs <count> <seed> /tmp/configs.json.gz
//   TAILWIND4_CONFIGS=/tmp/configs.json.gz go test -run TestConfigs ../../tailwind4 ../../go4windjs
import fs from 'node:fs'
import { gzipSync } from 'node:zlib'
import { changed4 } from '../fuzz/changes.mjs'
import { PACKAGES, config } from '../fuzz/configs.mjs'
import { lines, random, words } from '../fuzz/random.mjs'
import { PLUGINS } from '../fuzz/tailwind4.mjs'
import { value } from '../fuzz/values.mjs'
import { suggestions } from './classes.mjs'
import { VERSION } from './lib.mjs'
import { runAll } from './oracle.mjs'

const SUGGESTED = await suggestions()

/** Returns what a plugin from npm adds. daisyUI is an ES module, which a config can't require everywhere. */
const addedBy = (name) => PLUGINS.find(({ css }) => css.startsWith(`@plugin "${name}"`))
const packages = Object.fromEntries(Object.entries(PACKAGES).filter(([name]) => name !== 'daisyui' && addedBy(name)))

const SHEETS = [
  [6, '@import "tailwindcss/theme" layer(theme); @import "tailwindcss/utilities";'],
  [1, '@import "tailwindcss";'],
  [1, '@import "tailwindcss" important;'],
  [1, '@import "tailwindcss/theme" prefix(tw); @import "tailwindcss/utilities";'],
  [1, '@import "tailwindcss/theme" theme(static); @import "tailwindcss/utilities" layer(utilities);'],
  [1, '@import "tailwindcss/theme" theme(inline); @import "tailwindcss/utilities";'],
  [1, '@import "tailwindcss" reference;'],
  [2, '@tailwind utilities;'],
]

// What some stylesheets have besides
const THEMES = lines(`
  @theme { --color-foo: #123456; --color-foo-bar: rgb(1 2 3 / 50%); --spacing: 5px; --spacing-foo: 7px }
  @theme { --color-*: initial; --color-red-500: red; --breakpoint-sm: 30rem; --breakpoint-tablet: 700px; --text-foo: 1rem; --text-foo--line-height: 2 }
  @theme { --*: initial; --color-red-500: red }
  @theme inline { --color-foo: var(--p); --font-sans: "Open Sans", serif; --font-sans--font-feature-settings: "cv11"; --container-foo: 20rem }
  @theme default { --color-foo: green; --color-big: green; --spacing-1: 1rem; --radius-foo: 1px; --shadow-foo: 0 1px red }
  @theme reference { --color-foo-bar: green; --breakpoint-desk: 1px; --leading-foo: 3 }
  @theme { --animate-foo: foo 1s infinite; @keyframes foo { to { rotate: 1turn } } --ease-foo: steps(3); --blur-foo: 3px }
`)
const RULES = lines(`
  @utility btn { color: red; &:hover { color: blue } }
  @utility tab-* { tab-size: --value(integer, [number], --spacing-*); color: --modifier([color], --color-*) }
  @custom-variant hocus (&:where(.foo, .foo *));
  @custom-variant dark (&:is(.night *));
  @custom-variant tablet { @media (width > 1px) { &:hover { @slot; } } }
  @layer utilities { .btn { color: green } }
`)
const PATHS = words(`colors.foo colors.foo.500 colors.foo-bar colors.red.500 colors.big spacing.foo spacing.4 spacing[2.5] spacing.1 width.foo width.1/2 screens.sm screens.tablet
  fontSize.foo fontSize.xs fontSize.xs[1].lineHeight fontFamily.sans fontFamily.foo borderRadius.foo borderRadius.DEFAULT boxShadow.foo opacity.foo opacity.50
  animation.spin animation.foo keyframes.fade.to nothing nothing.here transitionDuration.foo maxWidth.sm aspectRatio.foo lineHeight.foo extend.colors.foo`)
const VARIABLES = words('--color-foo --color-foo-bar --color-red-500 --color-big --spacing --spacing-foo --text-foo --radius-foo --breakpoint-tablet --width-foo --opacity-foo --font-sans')

/** Text for a value in JavaScript. */
const quote = (text) => (text.includes("'") || text.includes('\\') || text.includes('\n') ? JSON.stringify(text) : `'${text}'`)
const key = (name) => (/^[a-zA-Z_$][\w$]*$/.test(name) ? name : quote(name))
const object = (entries) => (entries.length ? `{ ${entries.map(([name, value]) => (value === undefined ? name : `${key(name)}: ${value}`)).join(', ')} }` : '{}')

const KEYS = words('DEFAULT foo foo-bar big sm xl 1 2 4 13 0 2.5 0.3 1/3 5/7 a/b x_y a.b 50% px full A é -1 [x] none')
const VALUES = lines(`
  1px
  0
  .5rem
  50%
  red
  #0f766e
  #FFF
  rgb(1 2 3 / 40%)
  rgb(var(--c) / <alpha-value>)
  var(--c)
  var(--c, 1px)
  calc(100% - 1px)
  1px 2px
  a, b
  "x"
  theme(spacing.4)
  theme('colors.red.500')
  theme(colors.foo / 50%)
  --theme(--color-red-500)
  --theme(--color-foo, blue)
  --spacing(4)
  --alpha(red / 50%)
  color-mix(in oklab, red 50%, transparent)
  url("a.png")
  1px !important
`)
const PROPERTIES = words(`color backgroundColor background-color padding top zIndex lineHeight fontSize --x --foo-bar WebkitUserSelect -webkit-user-select msTouchAction
  MozAppearance content transform animation animationName boxShadow tabSize Color gridArea`)
const NESTED = lines(`
  &:hover
  & .x
  .dark &
  &::before
  > svg
  &-lg
  .a
  &:hover, &.on
  :is(&, .y)
  @media (min-width: 640px)
  @media print
  @media (width >= theme(screens.sm))
  @media screen(md)
  @supports (display: grid)
  @container (width > 1px)
  @variant hover
  @layer base
  @starting-style
`)
const NAMES = words('btn card tag x-1 a_b btn-lg flex p-4 tab glow')
const SELECTORS = lines(`
  .NAME
  .NAME
  .NAME
  .NAME
  .NAME:hover
  .NAME > .icon
  .NAME .icon
  .NAME, .card
  .NAME.on
  .NAME:not(.x)
  .NAME::after
  a.NAME
  .dark .NAME
  &.NAME
  :is(.NAME, .x)
  @keyframes NAME
`)
const ROOTS = words('tab glow x-y bg text w p')
// Sections whose default theme also takes numbers that are not in it
const BARE = words('aspectRatio zIndex opacity lineClamp gridColumnStart gridRowEnd gridTemplateColumns order columns flexGrow flexShrink strokeWidth ringWidth scale rotate transitionDuration transitionDelay lineHeight spacing')
const VARIANT_NAMES = words('hocus on a-b or_so tablet dark hover x')
// A plugin with one of these is a mistake
const WRONG = {
  selectors: ['a', '.1NAME', '.Name', '.-NAME', '*', '.', '.NAME\\/2', '.NAME, a', '@media print', '@supports (display: grid)'],
  roots: words('a_b Foo -x 1a x/y'),
  variants: words('Foo foo/bar 1x x.y @x -a a-'),
}
const VARIANTS = lines(`
  '&:hover'
  '&:hover, &:focus'
  ['&:hover', '&:focus']
  '@media (inverted-colors: inverted)'
  '@supports (display: grid) { &:hover }'
  ['@media print', '&:hover']
  '.on &'
  '& > *'
  '&::part(x)'
  '&'
  ':hover'
  '@media print { @supports (a: b) { &:hover } }'
  '@scope (.x)'
  '@scope (.x) to (.y) { &:hover }'
  { '&:hover': '@slot' }
  { '@media print': { '&:hover': '@slot', '&:focus': '@slot' } }
  { '@media print': '@slot', '&:hover': '@slot' }
  { '&:hover': { '@slot': {} } }
  { '&:hover': { color: 'red', '@slot': {} } }
  { '&:hover': {} }
  []
`)
const DARK = lines(`
  'class'
  'media'
  'selector'
  ['class', '.night']
  ['selector', '.night']
  ['class']
  ['selector', '']
  ['variant', '&:not(.light *)']
  ['variant', '.night']
  ['variant', []]
  ['variant', ['&:is(.dark *)', 'a']]
  ['variant', ['&:is(.dark *)', '@media (prefers-color-scheme: dark) { &:not(.light *) }']]
  'other'
  null
  false
`)
// What a theme can have in place of a text
const ODD = lines(`
  null
  undefined
  0
  1.5
  -1
  1e21
  true
  false
  ''
  ' '
  []
  {}
  ['1px', '2px']
  ['1px', { lineHeight: '2', letterSpacing: '1px', fontWeight: 700 }]
  [['Inter', 'serif'], { fontFeatureSettings: '"cv11"', fontVariationSettings: '"opsz" 32' }]
  [{ a: '1px' }, { b: '2px' }]
  { DEFAULT: '3px' }
  { DEFAULT: '3px', a: { b: null, c: ['x', 'y'], DEFAULT: 'z' } }
  { min: '10px' }
  { min: '10px', max: '20px' }
  { raw: 'print' }
  'a;b'
  'a}b'
  'a\\nb'
  'calc(1px+2px)'
  'theme(spacing.4)'
  'theme(colors.nothing)'
  '--spacing(4)'
  'var(--color-red-500)'
  '--value(integer)'
`)
const MATCHED = lines(`
  \`&:nth-child(\${value})\`
  \`@media (min-height: \${value})\`
  \`@media (min-height: \${value}) { &:hover }\`
  [\`&:nth-child(\${value})\`, \`&:nth-last-child(\${value})\`]
  \`&:is(\${value})\${modifier ? \`:is(.\${modifier})\` : ''}\`
  \`.\${value} &\`
  value
  \`&[data-x="\${value}"]\`
`)
const OPTIONS = words('size color names flag n')
const OPTION_VALUES = lines(`
  5px
  red
  "a b"
  'x'
  a, b, c
  "a", 2, true
  true
  false
  null
  3
  1.50
  -1
  1e3
  0x10
  Infinity
  .5
  5 px
  rgb(1, 2, 3)
  calc(1px + 2px)
  ""
  #abc
  { a: 1 }
`)

/** The text of a file that exports a plugin, and what that adds: {source, options, names}. */
function plugin(r) {
  const names = { classes: [], roots: [], variants: [] }
  const has = r.chance(0.5) // options
  const option = () => `options.${r.pick(OPTIONS)}`
  const path = () => r.pick(PATHS)
  const literal = () => r.choose([
    [6, () => quote(r.pick(VALUES))],
    [1.5, () => r.pick(['0', '1', '1.5', '-1', '10', '1e21', '0.1 + 0.2'])],
    [0.7, () => r.pick(['null', 'undefined', 'true', 'false', "''", '[]', 'NaN'])],
    [2, () => `theme('${path()}'${r.chance(0.4) ? `, ${quote(r.pick(VALUES))}` : ''})`],
    [0.5, () => `theme('${path()} / 50%')`],
    [0.3, () => `theme('${r.pick(VARIABLES)}')`],
    [0.1, () => "Object.keys(config()).join(' ')"],
    [0.3, () => `String(config('${r.pick(['blocklist', 'prefix', 'important', 'theme.spacing.foo', 'nothing'])}', 'x'))`],
    [has && 2, () => `${option()}${r.chance(0.5) ? ` ?? ${quote(r.pick(VALUES))}` : ''}`],
    [0.6, () => `[${r.list(1, 3, () => quote(r.pick(VALUES))).join(', ')}]`],
  ])
  const style = (depth = 0) => object(r.list(depth ? 1 : r.upTo(1), 3, () => r.choose([
    [6, () => [r.pick(PROPERTIES), literal()]],
    [0.6, () => [`@apply ${r.pick(['flex', 'p-4 hover:underline', 'bg-red-500/50', 'flex', r.pick(['bg-foo', 'btn'])])}`, '{}']],
    [0.3, () => ['@apply', quote(r.pick(['flex', 'p-4 hover:underline']))]],
    [depth < 2 && 2.5, () => [r.pick(NESTED), r.chance(0.1) ? `[${style(depth + 1)}, ${style(depth + 1)}]` : style(depth + 1)]],
  ])))
  const selector = () => {
    const name = r.pick(NAMES)
    names.classes.push(name)
    return r.pick(r.chance(0.01) ? WRONG.selectors : SELECTORS).replaceAll('NAME', name)
  }
  const utilities = () => object(r.list(1, 3, () => {
    const text = selector()
    return [text, text.startsWith('@keyframes') ? "{ to: { rotate: '1turn' } }" : text.startsWith('@') ? object(r.list(1, 2, () => [selector(), style(1)])) : r.chance(0.08) ? `[${style()}, ${style()}]` : style()]
  }))
  const entries = (max, value) => [...new Set(r.list(1, max, () => r.pick(KEYS)))].map((name) => [name, value(name)])
  const values = () => r.choose([
    [6, () => object(entries(4, literal))],
    [2, () => `theme('${r.pick(['spacing', 'colors', 'width', 'opacity', 'screens', 'fontSize', 'borderRadius', 'nothing', 'colors.red', 'sizes', r.pick(BARE)])}'${r.chance(0.3) ? ', { a: 1 }' : ''})`],
    [0.6, () => object([['...theme(\'spacing\')'], ...entries(2, literal)])],
    [0.5, () => object([...entries(2, literal), ['__BARE_VALUE__', r.pick(['({ value }) => value + "px"', '({ value }) => (isNaN(value) ? undefined : value * 2)', '({ value, fraction }) => fraction'])]])],
    [has && 0.8, () => 'Object.fromEntries([options.names ?? []].flat().map((name, i) => [name, i + "px"]))'],
    [0.3, () => object(entries(2, () => object(entries(2, literal))))],
  ])
  const KINDS = [
    [3, () => `${r.pick(['addUtilities', 'addUtilities', 'addComponents'])}(${r.chance(0.1) ? `[${utilities()}, ${utilities()}]` : utilities()}${r.chance(0.1) ? ', { respectPrefix: false }' : ''})`],
    [4, () => {
      const roots = r.list(1, r.chance(0.8) ? 1 : 2, () => r.pick(r.chance(0.02) ? WRONG.roots : ROOTS))
      const list = values()
      const result = () => r.pick([
        () => '{ tabSize: value }', () => '{ color: value }', () => "{ '--glow': value, '&:hover': { width: value } }", () => '{ margin: `calc(${value} * 2)` }',
        () => '{ width: value, height: modifier }', () => '[{ width: value }, { height: modifier ?? value }]', () => "{ '@media print': { width: value } }",
        () => '(value === "1px" ? null : { top: value })', () => style(),
      ])()
      const keys = [...list.matchAll(/(?:^\{|,) ([\w-]+|'[^']+'|"[^"]+"): /g)].map((m) => m[1].replace(/^['"]|['"]$/g, '')).filter((name) => name !== '__BARE_VALUE__')
      names.roots.push(...roots.map((root) => [root, keys]))
      return `${r.pick(['matchUtilities', 'matchUtilities', 'matchComponents'])}(${object(roots.map((root) => [root, `(value, { modifier }) => (${result()})`]))}${r.chance(0.1) ? '' : `, ${object([
        ...(r.chance(0.92) ? [['values', list]] : []),
        ...(r.chance(0.3) ? [['supportsNegativeValues', r.pick(['true', 'true', 'false'])]] : []),
        ...(r.chance(0.5) ? [['type', r.pick(["'length'", "'color'", "['color', 'any']", "'any'", "['length', 'percentage']", "['number', 'length']", "['image', 'url']", "['family-name', 'generic-name']", "'nothing'", '[]', "['shadow', 'color']", "'line-width'"])]] : []),
        ...(r.chance(0.35) ? [['modifiers', r.pick(["'any'", "{ x: '1px', foo: '2px' }", "theme('lineHeight')", "theme('opacity')", '{}'])]] : []),
      ])}`})`
    }],
    [2, () => {
      const name = r.pick(r.chance(0.03) ? WRONG.variants : VARIANT_NAMES)
      names.variants.push(name)
      return `addVariant('${name}', ${r.pick(VARIANTS)})`
    }],
    [1.5, () => {
      const name = r.pick(r.chance(0.03) ? WRONG.variants : ['nth', 'tall', 'is', 'on', 'data'])
      const list = r.pick(["{ 1: '1', odd: 'odd' }", "{ 1: '1', DEFAULT: '2n' }", "{ b: '10px', a: '2px', c: '1rem' }", "theme('screens')", undefined, '{}'])
      names.variants.push(name, ...['1', 'odd', 'a', 'b', 'c', 'sm', '[7]', '[2n+1]', '[.x_&]', '1/x', '(--x)', '[7]/foo'].map((v) => `${name}-${v}`))
      const options = [['values', list], ['sort', r.pick([undefined, undefined, '(a, z) => (parseInt(a.value) || 0) - (parseInt(z.value) || 0)', '(a, z) => (a.value < z.value ? 1 : -1)', '(a, z) => a.value - z.value', '() => 0'])]].filter(([, v]) => v)
      return `matchVariant('${name}', (value, { modifier }) => ${r.pick(MATCHED)}${options.length ? `, ${object(options)}` : ''})`
    }],
    [1.5, () => `addBase(${r.chance(0.1) ? `[${object([['a', style()]])}, ${object([['b', style()]])}]` : object(r.list(1, 2, () => [r.pick(['h1', 'a:hover', ':root', '*', 'h1, h2', '@media print', '@font-face', '@layer foo', '.btn', '@keyframes foo', '@property --x']), style(1)]))})`],
  ]
  const body = r.list(1, 4, () => r.choose(KINDS)).map((call) => `    ${call}\n`).join('')
  const api = `{ ${words('addBase addComponents addUtilities addVariant config matchComponents matchUtilities matchVariant prefix theme').filter((name) => new RegExp(`\\b${name}\\(`).test(body)).join(', ')} }`
  const theme = () => object([
    ...(r.chance(0.3) ? [['darkMode', r.pick(DARK)]] : []),
    ['theme', object([
      ...(r.chance(0.3) ? [['sizes', object(entries(3, literal))]] : []),
      ...(r.chance(0.2) ? [[r.pick(['colors', 'spacing', 'screens']), object(entries(3, literal))]] : []),
      ['extend', object(r.list(1, 3, () => [r.pick(['colors', 'spacing', 'width', 'borderRadius', 'opacity', 'fontSize']), r.chance(0.2) ? `({ theme }) => (${object(entries(3, literal))})` : object(entries(3, () => quote(r.pick(VALUES))))]))],
    ])],
  ])
  // Outside of the handler there is no theme() and no config()
  const settings = r.chance(0.35) ? theme().replace(/\bString\(config\('[^']*', 'x'\)\)|Object\.keys\(config\(\)\)\.join\(' '\)/g, "'c'").replace(/(?<!\{ )\btheme\('[^']*'(?:, (?:'[^']*'|"[^"]*"))?\)/g, "'t'") : undefined
  const handler = `(${api}) => {\n${body}  }`
  const start = `const plugin = require('tailwindcss/plugin')\n`
  const source = has
    ? `${start}module.exports = plugin.withOptions((options = {}) => ${handler}${settings ? `, (options = {}) => (${settings})` : ''})\n`
    : r.chance(0.3) ? `module.exports = ${handler}\n` : `${start}module.exports = plugin(${handler}${settings ? `, ${settings.replace(/\boptions\.\w+/g, "'o'")}` : ''})\n`
  const options = has ? r.chance(0.7) : r.chance(0.04)
  return { source, names, options: options ? ` { ${r.list(1, 3, () => `${r.pick(OPTIONS)}: ${r.pick(OPTION_VALUES)}`).join('; ')} }` : ';' }
}

/** A config for Tailwind 3, with other settings for its content. */
function settings(r, functions) {
  const made = config(r, { packages, addedBy, functions })
  const content = r.choose([
    [3, () => `content: ['./index.html']`],
    [1, () => `content: ['./src/**/*.{html,js}', '!./src/x.html', '../y/*.vue']`],
    [1, () => `content: { files: ['a.html'], relative: true }`],
    [1, () => `content: []`],
    [0.2, () => `content: [{ raw: 'flex' }]`],
  ])
  made.source = made.source.replace(`content: ['./index.html']`, content).replace(/darkMode: .*/, (all) => (r.chance(0.5) ? `darkMode: ${r.pick(DARK)},` : all))
  made.source = made.source.replace(/(?<=fontFamily: \{ )[^:]+(?=: )/, (all) => (r.chance(0.6) ? r.pick(['sans', 'mono']) : all))
  if (r.chance(0.3)) { // other values for some in the theme
    made.source = made.source.replace(/^  theme: .*/m, (all) => all.replace(/(?<=[\w'"]: )'(?:[^'\\]|\\.)*'(?=[,} ])/g, (text) => (r.chance(0.2) ? r.pick(ODD) : text)))
  }
  return made
}

function classes(r, configs, plugins) {
  const values = [...configs.flatMap(({ names }) => names.values), ...plugins.flatMap(({ names }) => names.roots.map(([root, keys]) => [[root], [...keys, ...keys, ...words('foo 4 17 2.5 7.25 16/9 1/x [3px] [color:red] red-500 1/2 -1 current inherit')]]))]
  const variants = [...configs.flatMap(({ names }) => names.variants), ...plugins.flatMap(({ names }) => names.variants)]
  const own = [...configs.flatMap(({ names }) => names.classes), ...plugins.flatMap(({ names }) => names.classes)]
  const plain = () => r.choose([
    [values.length && 8, () => {
      const [roots, keys] = r.pick(values)
      return `${r.pick(roots)}-${r.pick(keys)}`.replace(/-DEFAULT$/, '')
    }],
    [own.length && 4, () => r.pick(own)],
    [2, () => r.pick(SUGGESTED).name],
    [1, () => r.pick(words('container underline p-foo bg-foo text-foo font-sans font-foo rounded-foo shadow-foo tab-4 w-foo bg-red-500 text-xs animate-spin animate-fade border ring divide-x sr-only max-w-tablet'))],
    [0.7, () => `${r.pick(['bg', 'text', 'w', 'p', 'tab', 'glow', 'font', 'border'])}-${value(r)}`],
  ])
  const modifier = () => '/' + r.pick(words('50 foo 6 x [0.3] [2px] (--x) 1.5 sm'))
  const variant = () => r.choose([
    [variants.length && 5, () => r.pick(variants)],
    [3, () => r.pick(words('hover focus dark sm md lg 2xl max-md min-foo max-tablet min-tablet tablet group-hover print aria-asc data-open supports-grid group-aria-asc not-dark not-hocus not-tablet group-hocus peer-hocus before'))],
    [1, () => r.pick(words('min-[10px] max-[50rem] [&_p] [@media_print] data-[x=y] supports-[a:b] has-[p] not-supports-grid in-hover *'))],
  ])
  return r.list(1, 25, () => {
    const name = (r.chance(0.07) ? '-' : '') + plain() + (r.chance(0.15) ? modifier() : '') + (r.chance(0.04) ? '!' : '')
    return [...r.list(0, r.chance(0.5) ? 0 : 2, variant), name].join(':')
  })
}

/** A project whose plugins change the theme and more, see changes.mjs. */
function changed(test, r) {
  const { css, sources, builds } = changed4(r)
  const modules = Object.entries(sources).map(([kind, source]) => ({ kind, id: `./${kind}.js`, from: '/base', base: '/base', source }))
  return { test, css, base: '/base', sheets: [], modules, builds: builds.map((candidates) => ({ candidates })) }
}

function project(seed, i) {
  const changes = random(seed ^ 0x6a09e667, i) // so that the other projects stay the same
  if (changes.chance(0.1)) return changed(`${seed}-${i}`, changes)
  const r = random(seed, i)
  const own = r.chance(0.6)
  // Tailwind writes the source of a function where a plugin takes the colour for a text
  const configs = r.list(r.chance(0.3) && own ? 0 : 1, r.chance(0.9) ? 1 : 2, () => settings(r, !own))
  const plugins = own ? r.list(1, r.chance(0.5) ? 1 : 2, () => plugin(r)) : []
  const names = classes(r, configs, plugins)
  const applied = () => r.list(1, 2, () => r.pick(names)).join(' ')
  const reading = () => r.choose([
    [3, () => `theme(${r.pick(PATHS)}${r.chance(0.2) ? ' / 50%' : ''}${r.chance(0.6) ? ', 9px' : ''})`],
    [1, () => `theme('${r.pick(PATHS)}', 9px)`],
    [1, () => `--theme(${r.pick(VARIABLES)}, 9px)`],
    [1, () => `var(${r.pick(VARIABLES)})`],
  ])
  const rule = () => r.choose([
    [2, () => `.r { @apply ${applied()}; }`],
    [2, () => `.r { a: ${reading()}; b: ${reading()} }`],
    [1, () => `@media (width >= theme(screens.${r.pick(['tablet', 'desk', 'sm', 'xs'])}, 9px)) { .r { color: red } }`],
    [1, () => `.r { @variant ${r.pick(['tablet', 'sm', 'dark', 'hocus', 'max-desk'])} { color: red } }`],
    [1, () => r.pick(RULES)],
  ])
  // Some are in a stylesheet that the first one imports, from another folder
  const folder = r.chance(0.2) ? '/base/css' : '/base'
  const up = folder === '/base' ? './' : '../'
  const parts = [
    ...configs.map((_, i) => `@config "${up}config${i}.js";`),
    ...plugins.map(({ options }, i) => `@plugin "${up}plugin${i}.js"${options}`),
  ]
  const others = [...(r.chance(0.35) ? [r.pick(THEMES)] : []), ...(r.chance(0.35) ? r.list(1, 2, rule) : [])]
  const sheets = folder === '/base' ? [] : [{ id: './css/one.css', from: '/base', base: folder, content: [...parts, ...(r.chance(0.3) ? others.splice(0) : [])].join('\n') }]
  const imported = sheets.map(({ id }) => `@import "${id}"${r.chance(0.05) ? r.pick([' layer(x)', ' print']) : r.pick(['', '', ' reference', ' theme(inline)', ' theme(static)', ' important', ' theme(reference)'])};`)
  const module = (kind) => ({ source }, i) => ({ kind, id: `${up}${kind}${i}.js`, from: folder, base: '/base', source })
  return {
    test: `${seed}-${i}`,
    css: r.choose(SHEETS.map(([weight, sheet]) => [weight, () => {
      const all = [...(sheets.length ? imported : parts), ...others]
      return (r.chance(0.9) ? [sheet, ...all] : [...all, sheet]).join('\n')
    }])),
    base: '/base',
    sheets,
    modules: [...configs.map(module('config')), ...plugins.map(module('plugin'))],
    builds: [{ candidates: names }, ...(r.chance(0.2) ? [{ candidates: classes(r, configs, plugins) }] : [])],
  }
}

// Values of all kinds, and the places of a config and of a plugin that each of them gets
// into: it is V there. After the "|" is a plugin that reads the config
const ANY = lines(`
  '1px'
  5
  0
  null
  undefined
  ''
  true
  false
  NaN
  []
  {}
  ['a', 'b']
  [['a'], 'b', null, 3, { max: 4 }]
  [undefined, 'a']
  { a: 'b', c: null }
  { DEFAULT: '9px' }
  { min: '3px' }
  { min: null }
  { raw: 'print' }
  { '.x': { color: 'red' } }
  '.x &'
  'é😀'
`)
const PLACES = [
  { classes: 'container md:flex', places: lines(`
    { theme: { container: V } }
    { theme: { container: { center: V } } }
    { theme: { container: { padding: V } } }
    { theme: { container: { padding: { sm: V, lg: '2px', nope: '3px' } } } }
    { theme: { container: { screens: V, padding: { sm: '5px', 0: '6px' } } } }
    { theme: { container: { screens: { sm: V, lg: '2px' }, padding: { sm: '5px', 0: '6px' } } } }
  `) },
  { classes: 'container foo:flex md:flex 0:flex min:flex a:flex raw:flex max-md:flex min-md:flex max-0:flex max-foo:flex min-foo:flex foo:md:flex', places: lines(`
    { theme: { screens: V } }
    { theme: { extend: { screens: { foo: V, md: V } } } }
  `) },
  ...words('aria supports animation keyframes spacing colors fontFamily fontSize').map((name) => ({
    classes: `aria-0:flex aria-a:flex aria-foo:flex supports-0:flex supports-a:flex supports-foo:flex animate-0 animate-a animate-foo p-0 p-a p-4 p-foo p-foo-0 p-foo-min p-DEFAULT
      text-0 text-a text-sm text-foo text-foo-raw bg-0 bg-a bg-foo bg-foo-0 bg-foo-a bg-red-500 font-0 font-a font-foo font-sans`,
    places: [`{ theme: { extend: { ${name}: V } } }`, `{ theme: { ${name}: { foo: V } } }`, `{ theme: { extend: { ${name}: { foo: V, sans: V, 4: V } } } }`],
  })),
  { classes: 'flex dark:flex p-4 a b text-a text-foo text-red-500 x:flex tw:flex', places: lines(`
    { prefix: V }
    { important: V }
    { blocklist: V }
    { darkMode: V }
    { darkMode: ['selector', V] }
    { darkMode: ['class', V] }
    { darkMode: ['variant', V] }
    { presets: V }
    { presets: [V], theme: { extend: { colors: { foo: 'red' } } } }
    { plugins: V }
    { plugins: [V] }
    { theme: V }
    { theme: { extend: V } }
  `) },
  { classes: 'foo -foo-a -foo-1 foo-a foo-1 foo-b foo-0 foo-1/2 foo-red foo-red/50 foo-DEFAULT foo-[x] foo-[3px] foo-a/b foo-a/1 foo-a/[2px] foo-[x]/a', places: lines(`
    addBase(V)
    addBase({ '.foo': V })
    addBase({ '.foo': { fontSize: V, '--x': V } })
    addUtilities(V)
    addUtilities([{ '.foo': { color: 'red' } }, V])
    addUtilities({ '.foo': V })
    addUtilities({ '.foo': [V, { width: '1px' }] })
    addUtilities({ '.foo': { fontSize: V, '--x': V, width: '1px' } })
    addUtilities({ '.foo': { '&:hover': V, width: '1px' } })
    addUtilities({ '@keyframes foo': V, '.foo': { animation: 'foo' } })
    addUtilities({ '.foo': { width: String(theme(V)), height: 1 } })
    addUtilities({ '.foo': { width: theme('nothing', V), height: 1 } })
    addUtilities({ '.foo': { width: theme('colors.nothing / 50%', V), height: 1 } })
    addUtilities({ '.foo': { width: String(typeof config(V)), height: 1 } })
    addUtilities({ '.foo': { width: config('nothing', V), height: 1 } })
    { theme: { foo: V } } | addUtilities({ '.foo': { width: theme('foo'), height: theme('foo.a', 'x'), margin: theme('foo.0', 'y'), padding: theme('foo.DEFAULT', 'z') } })
    { theme: { foo: { bar: V } } } | addUtilities({ '.foo': { width: theme('foo.bar / 50%'), height: theme('foo.bar.a / 50%', 'x') } })
    matchUtilities(V)
    matchUtilities({ foo: V })
    matchUtilities({ foo: (value) => V }, { values: { DEFAULT: 1, a: 2, 1: 3 } })
    matchUtilities({ foo: (value) => ({ width: value }) }, V)
    matchUtilities({ foo: (value) => ({ width: value }) }, { values: V })
    matchUtilities({ foo: (value) => ({ width: value }) }, { values: { DEFAULT: V, a: V, 1: V } })
    matchUtilities({ foo: (value) => ({ width: value }) }, { values: { DEFAULT: V, a: V, 1: V }, supportsNegativeValues: true })
    matchUtilities({ foo: (value) => ({ width: value }) }, { values: { a: '3px' }, supportsNegativeValues: V })
    matchUtilities({ foo: (value) => ({ width: value }) }, { values: { a: 'x' }, type: V })
    matchUtilities({ foo: (width) => ({ width }) }, { values: { a: 'x' }, type: V }); matchUtilities({ foo: (value, { modifier }) => ({ margin: value, padding: modifier }) }, { values: { a: 'y' }, modifiers: 'any' })
    matchUtilities({ foo: (value) => ({ width: value }) }, { values: { a: '3px', __BARE_VALUE__: () => V } })
    matchUtilities({ foo: (value) => ({ color: value }) }, { values: { DEFAULT: V, a: V, 1: V, red: 'red' }, type: 'color' })
    matchUtilities({ foo: (value, { modifier }) => ({ width: value, height: modifier }) }, { values: { DEFAULT: 1, a: 2, 1: 3 }, modifiers: V })
    matchUtilities({ foo: (value, { modifier }) => ({ width: value, height: modifier }) }, { values: { DEFAULT: V, a: V, 1: V }, modifiers: { b: V, 1: V } })
    matchUtilities({ foo: (value, { modifier }) => ({ width: value, height: modifier }) }, { values: { DEFAULT: V, a: V, 1: V }, modifiers: 'any' })
  `) },
  { classes: 'x:flex x-a:flex x-b:flex x-1:flex x-0:flex x-DEFAULT:flex x-[p]:flex x-[.y_&]:flex x/a:flex x-a/b:flex x-a:p-4 x-1:p-4 x-b:p-4', places: lines(`
    addVariant('x', V)
    addVariant('x', ['&:hover', V])
    addVariant('x', () => V)
    matchVariant('x', V)
    matchVariant('x', () => V)
    matchVariant('x', () => ['&:hover', V])
    matchVariant('x', (value) => \`.\${value} &\`, V)
    matchVariant('x', (value) => \`.\${value} &\`, { values: V })
    matchVariant('x', (value) => \`.\${value} &\`, { values: { a: '3px', b: '2px', 1: '1px' }, sort: V })
    matchVariant('x', (value) => \`.\${value} &\`, { values: { a: '3px', b: '2px', 1: '1px' }, sort: () => V })
    matchVariant('x', (value, { modifier }) => \`.\${value} .\${modifier} &\`, { values: { DEFAULT: V, a: V, b: 'x', 1: V } })
  `) },
]

/** Makes projects with a value of each kind in each of the places, and has npm tailwindcss compile them. */
export function compiledPlaces() {
  const projects = PLACES.flatMap(({ classes, places }) => places.flatMap((place) => ANY.map((any) => {
    const parts = place.split(' | ').map((part) => part.replace(/\bV\b/g, () => any))
    const modules = parts.map((part) => {
      const [kind, source] = part.startsWith('{') ? ['config', part] : ['plugin', `({ addBase, addUtilities, addVariant, config, matchUtilities, matchVariant, theme }) => { ${part} }`]
      return { kind, id: `./${kind}.js`, from: '/base', base: '/base', source: `module.exports = ${source}` }
    })
    const css = ['@import "tailwindcss/theme"; @import "tailwindcss/utilities";', ...modules.map(({ kind, id }) => `@${kind} "${id}";`)].join('\n')
    return { test: parts.join(' | '), css, base: '/base', sheets: [], modules, builds: [{ candidates: words(classes) }] }
  })))
  return runAll(projects)
}

/** Makes random projects and has npm tailwindcss compile them. */
export function compiledConfigs(count, seed) {
  return runAll(Array.from({ length: count }, (_, i) => project(seed, i)))
}

if (process.argv[1]?.endsWith('configs.mjs')) {
  const [, , count, seed, out] = process.argv
  const cases = await compiledConfigs(+count, +seed)
  fs.writeFileSync(out, gzipSync(JSON.stringify({ version: VERSION, cases })))
  console.log(`${cases.length} projects, ${cases.filter((c) => c.error === undefined && !c.builds.some((b) => b.error)).length} without a mistake`)
}
