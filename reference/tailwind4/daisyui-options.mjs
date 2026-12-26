// Makes random stylesheets with daisyUI 5: its options, themes of a project and class
// names, and records what npm tailwindcss makes of them. The same count and seed give the
// same ones. (daisyui.mjs has written examples.)
//
// To compare the Go port on them:
//   node daisyui-options.mjs <count> <seed> /tmp/daisyui.json.gz
//   TAILWIND4_STYLESHEETS=/tmp/daisyui.json.gz go test -run TestStylesheets ../../tailwind4
import fs from 'node:fs'
import { gzipSync } from 'node:zlib'
import { base, components, utilities } from 'daisyui/imports.js'
import THEMES from 'daisyui/theme/object.js'
import { lines, random, words } from '../fuzz/random.mjs'
import { DEFAULT, VERSION, loadDesignSystem } from './lib.mjs'
import { runAll } from './oracle.mjs'

const classes = async (css) => (await loadDesignSystem(DEFAULT + css)).getClassList().map(([name]) => name)
const known = new Set(await classes(''))
const CLASSES = (await classes('@plugin "daisyui" { logs: false; }')).filter((name) => !known.has(name))
const PARTS = [...Object.keys({ ...base, ...components, ...utilities }), 'themecontroller']
const TOKENS = Object.keys(THEMES.light)

// Without null, false and 0, for which daisyUI writes variables that nothing sets, such as --nullroot-bg
const PREFIXES = words(`d- d- "d-" 'my_' daisy- d x x1- tw btn- is- "" true`)
const WRONG = words(`7 D 1- é- - _ -- --d a.b d: "a_b" a\\b`) // Tailwind has no names of utilities or variants that start so
const ROOTS = lines(`
  :root
  ":root"
  ":host"
  ".app"
  .app
  .a, .b
  ".a, .b"
  "#app"
  html.dark
  .a > .b
  ":root:has(.x)"
  ":where(.a, :host)"
  "[data-app='x']"
  ":root:not([data-theme])"
  "&"
  ""
  null
`)
const NAMES = lines(`
  mine
  "mine"
  "my theme"
  2024
  a.b
  "é🌼"
  a, b
  "a]"
  "it's"
  A-b_1
  null
  ""
`)
const VALUES = lines(`
  red
  #123456
  #fff8
  oklch(98% 0.02 240)
  oklch(0.7 .1 120deg / 50%)
  rgb(1, 2, 3)
  hsl(120 10% 20%)
  color-mix(in oklab, red 10%, blue)
  var(--color-red-500)
  var(--x, 1px)
  --alpha(red / 50%)
  0
  0.5rem
  1.50
  .5
  1e3
  -1px
  calc(1px + 2px)
  9999px
  "quoted"
  'a, b'
  a, b
  1, 2
  true
  false
  null
  dark
  light
  url(a.png)
  Red
  0x10
`)
const VARIANTS = words(`hover focus dark md max-md group-hover peer-checked * ** [&>a] before first not-hover has-checked aria-disabled data-[x=y] print
  is-drawer-open is-drawer-close not-is-drawer-open group-is-drawer-open sm supports-[display:grid] @md in-[.x] file marker open starting`)
const EXTRAS = lines(`
  @theme { --color-primary: red; --color-base-100: blue; --radius-box: 9px; --breakpoint-md: 700px }
  @theme inline { --color-primary: var(--p); --color-mine: #abc; --radius-field: 1px }
  @theme { --*: initial; --color-red-500: red }
  @theme static { --color-secondary: green; --size-field: 1rem; --depth: 1 }
  @custom-variant dark (&:where([data-theme=dark], [data-theme=dark] *));
  @custom-variant is-drawer-open (&.open);
  @utility btn { color: red; &:hover { top: 0 } }
  @utility btn-primary { @apply badge; --x: 1 }
  @utility mine-* { color: --value(--color-*); border-radius: --value(--radius-*) }
  @layer components { .btn { padding: 1px } .card { @apply rounded-box bg-base-100/50 } }
  .a { @apply btn btn-primary hover:btn-secondary; color: theme(colors.primary / 50%); border-radius: theme(borderRadius.box) }
  .b { @apply modal-backdrop link link-hover; & a { @apply md:text-primary-content/20 } }
  .c { color: --theme(--color-primary, red); background: theme(colors.base-100); top: --spacing(2) }
  @variant is-drawer-open { .d { top: 0 } }
  .e { @variant is-drawer-close { @apply btn-sm } }
`)
const SHEETS = [
  [8, '@tailwind utilities;'],
  [2, '@layer theme, base, components, utilities; @import "tailwindcss/theme" layer(theme); @import "tailwindcss/utilities" layer(utilities);'],
  [1, '@import "tailwindcss/theme" theme(inline); @import "tailwindcss/utilities" important;'],
  [1, DEFAULT],
  [2, '@import "tailwindcss/utilities" prefix(tw);'],
  [1, '@reference "tailwindcss";'],
]

/** One of the ways to write a list of names. */
const list = (r, names) => r.choose([
  [4, () => names.join(', ')],
  [2, () => names.join(',')],
  [2, () => names.map((name) => (r.chance(0.5) ? `"${name}"` : name)).join(', ')],
  [2, () => `"${names.join(r.pick([',', ', ', ' , ']))}"`],
  [1, () => names.join(',\n    ')],
])
const parts = (r) => list(r, r.list(1, 6, () => r.choose([[12, () => r.pick(PARTS)], [1, () => r.pick(words('Button unknown btn "" null rootscroll'))]])))
const theme = (r) => r.choose([[12, () => r.pick(Object.keys(THEMES))], [1, () => r.pick(NAMES)], [0.3, () => 'constructor-x']])
const themes = (r) => r.choose([
  [2, () => 'all'],
  [1, () => r.pick(['false', 'null', '""', '"all"', 'true', '0'])],
  [10, () => list(r, r.list(1, 4, () => theme(r) + r.pick(['', '', ' --default', ' --prefersdark', ' --default --prefersdark', ' --prefersdark --default', '  --default', ' --other', '--default', '\t--prefersdark'])))],
])

function options(r, choices) {
  const chosen = choices.filter(([, chance]) => r.chance(chance)).map(([name, , make]) => `${name}: ${make()}`)
  if (r.chance(0.05)) chosen.reverse()
  return chosen.length || r.chance(0.3) ? ` { ${chosen.join('; ')}${r.pick([';', ';', ''])} }` : ';'
}
const daisyUI = (r) => `@plugin "daisyui"${options(r, [
  ['logs', 0.2, () => r.pick(['false', 'true', '0'])],
  ['prefix', 0.4, () => r.pick(r.chance(0.05) ? WRONG : PREFIXES)],
  ['include', 0.3, () => parts(r)],
  ['exclude', 0.3, () => parts(r)],
  ['themes', 0.6, () => themes(r)],
  ['root', 0.2, () => r.pick(ROOTS)],
  ['other', 0.03, () => r.pick(VALUES)],
])}`
const daisyUITheme = (r) => `@plugin "daisyui/theme"${options(r, [
  ['name', 0.9, () => theme(r)],
  ['default', 0.4, () => r.pick(['true', 'true', 'false', '"false"', 'null', '1', '0'])],
  ['prefersdark', 0.4, () => r.pick(['true', 'true', 'false', '""', 'null', '1'])],
  ['color-scheme', 0.5, () => r.pick(['dark', '"light"', 'light', 'null', '"light dark"', 'normal'])],
  ['root', 0.15, () => r.pick(ROOTS)],
  ['themecontroller', 0.15, () => r.pick(['false', '"false"', 'true', 'null', '0'])],
  ...r.list(0, 6, () => [r.choose([[8, () => r.pick(TOKENS)], [1, () => r.pick(words('--mine --color-mine color fontSize --Color-X --é prefix'))]]), 1, () => r.pick(VALUES)]),
])}`

function stylesheet(r) {
  const sheet = r.choose(SHEETS.map(([weight, sheet]) => [weight, () => sheet]))
  const plugins = [
    ...(r.chance(0.95) ? [daisyUI(r)] : []),
    ...(r.chance(0.05) ? [daisyUI(r)] : []),
    ...r.list(0, r.chance(0.6) ? 0 : 3, () => daisyUITheme(r)),
  ]
  if (r.chance(0.2)) plugins.reverse()
  const extras = r.chance(0.4) ? r.list(1, 2, () => r.pick(EXTRAS)) : []
  return r.chance(0.8) ? [sheet, ...plugins, ...extras].join('\n') : [...extras, ...plugins, sheet].join('\n')
}

function candidates(r, css) {
  const prefix = /prefix: ["']?([^"';}]*)/.exec(css)?.[1].trim() ?? ''
  const own = (name) => (prefix && r.chance(0.7) ? prefix + name : name)
  return r.list(12, 12, () => {
    const variants = r.list(0, r.chance(0.6) ? 0 : 2, () => { const name = r.pick(VARIANTS); return name.startsWith('is-') ? own(name) : name })
    const name = own(r.pick(CLASSES)) + (r.chance(0.1) ? r.pick(['/50', '/2', '/[3%]', '-foo', '-[3px]', '/x']) : '') + (r.chance(0.05) ? '!' : '')
    return [...(css.includes('prefix(tw)') && r.chance(0.8) ? ['tw'] : []), ...variants, name].join(':')
  })
}

/** Makes cases of a stylesheet and class names, and has npm tailwindcss compile them. */
export function compiled(count, seed) {
  return runAll(Array.from({ length: count }, (_, i) => {
    const r = random(seed, i)
    const css = stylesheet(r)
    return { test: `${seed}-${i}`, css, base: '/base', sheets: [], builds: [{ candidates: candidates(r, css) }], plugins: true }
  }))
}

if (process.argv[1]?.endsWith('daisyui-options.mjs')) {
  const [, , count, seed, out] = process.argv
  console.log = () => {} // daisyUI writes its version each time
  fs.writeFileSync(out, gzipSync(JSON.stringify({ version: VERSION, cases: await compiled(+count, +seed) })))
}
