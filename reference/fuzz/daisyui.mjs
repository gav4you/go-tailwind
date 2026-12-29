// Random options of daisyUI 4 for the config of a project with Tailwind 3: themes of its
// own with colours in all notations, daisyUI's themes with changes, and the other options.
// (reference/tailwind4/daisyui-options.mjs has those of daisyUI 5.)
import { createRequire } from 'node:module'
import { lines, words } from './random.mjs'

const require = createRequire(import.meta.url)
let THEMES, COLORS // not read at the start, because daisyUI 4 is only installed for Tailwind 3

const NAMED = words('white AntiqueWhite rebeccapurple RED transparent currentColor nocolor fade black gray tomato inherit')
const STRANGE = lines(`
  var(--p)
  oklch(var(--p))
  rgb(var(--x) / 0.5)
  hsl(var(--h) 10% 20%)
  theme(colors.red.500)
  5fF3F5
  rgb(1 2)
  rgb(1 2 3 4)
  rgb(1,2 3)
  rgb(a b c)
  rgb(10px 2 3)
`)
const OTHERS = lines(`
  '--rounded-box': '1rem'
  "--rounded-btn": "3px"
  '--animation-btn': 0
  '--border-btn': '2px'
  '--tab-radius': 4
  '--x': ''
  '--b1': '1 2 3'
  '--btn-text-case': 'uppercase'
  'color-scheme': 'dark'
  colorScheme: 'light'
  fontFamily: 'Inter, sans-serif'
  'font-family': 'ui-monospace, "Open Sans"'
  '.btn-twitter': { 'background-color': '#1EA1F1', borderColor: '#1EA1F1' }
  '.btn-twitter:hover': { 'background-color': '#1C96E1' }
  '.card': { '.x &': { color: 'red' } }
  '&:hover': { color: 'red' }
  '@media (min-width: 1px)': { '.x': { top: 0 } }
  'primary-focus': 'blue'
  Primary: 'red'
  color: ['red', 'blue']
`)
const NAMES = words('mine mytheme my-theme a_b 2024 A light dark cupcake')
const ROOTS = [':root', '*', '.app', '#app', ':host', '.a, .b', '']

function color(r) {
  const number = (max, signed) => {
    if (r.chance(0.07)) return r.pick(['none', '0', String(max)])
    const x = r.next() * max * (r.chance(0.1) ? 1.5 : 1) * (signed && r.chance(0.5) ? -1 : 1)
    return r.pick([(x) => x.toFixed(r.upTo(4)), String, (x) => x.toFixed(2).replace(/^(-?)0\./, '$1.'), (x) => x.toExponential(3)])(x)
  }
  const share = (max, signed) => (r.chance(0.5) ? number(max, signed) : number(100, signed).replace(/^(?!none$).*$/, '$&%'))
  const percent = () => number(100) + '%'
  const angle = () => r.pick([() => number(400) + 'deg', () => number(7) + 'rad', () => number(400) + 'grad', () => number(1.2) + 'turn', () => number(400), () => number(400)])()
  const hex = (length) => '#' + r.list(length, length, () => r.pick([...'0123456789abcdefABCDEF'])).join('')
  const alpha = () => (r.chance(0.75) ? '' : r.pick([' / ', '/']) + r.pick([number(1), percent(), 'none']))
  const call = (name, ...values) => `${name}(${values.join(' ')}${alpha()})`
  const old = (name, ...values) => `${name}(${values.join(r.pick([',', ', ', ' , ']))}${r.chance(0.7) ? '' : `, ${r.pick([number(1), percent()])}`})`
  return r.choose([
    [10, () => hex(6)],
    [2, () => hex(r.pick([3, 3, 4, 8, 5, 7]))],
    [2, () => r.pick(NAMED)],
    [2, () => call(r.pick(['rgb', 'rgba']), share(255), share(255), share(255))],
    [1, () => old('rgb', number(255), number(255), number(255))],
    [0.5, () => old('rgba', percent(), percent(), percent())],
    [2, () => call('hsl', angle(), percent(), percent())],
    [1, () => old(r.pick(['hsl', 'hsla']), angle(), percent(), percent())],
    [1, () => call('hwb', angle(), percent(), percent())],
    [1, () => call('lab', share(100), share(125, true), share(125, true))],
    [1, () => call('lch', share(100), share(150), angle())],
    [1, () => call('oklab', share(1), share(0.4, true), share(0.4, true))],
    [3, () => call('oklch', share(1), share(0.4), angle())],
    [1, () => call('color', r.pick(words('srgb srgb-linear display-p3 a98-rgb prophoto-rgb rec2020 xyz xyz-d50 p3')), share(1), share(1), share(1))],
    [0.4, () => r.pick(STRANGE)],
    [0.1, () => r.pick(['', ' #fff ', '#FFF '])],
  ])
}

const key = (name) => (/^[a-zA-Z]\w*$/.test(name) ? name : `'${name}'`)

function theme(r) {
  const names = new Set([...(r.chance(0.6) ? words('primary secondary accent neutral base-100') : []), ...r.list(0, 8, () => r.pick(COLORS))])
  const list = [...names].map((name) => `${key(name)}: ${r.chance(0.01) ? r.pick(['null', '0', '5', 'undefined']) : `'${color(r)}'`}`)
  if (r.chance(0.5)) list.push(...r.list(1, 4, () => r.pick(OTHERS)))
  if (r.chance(0.1)) list.reverse()
  if (r.chance(0.25)) {
    const name = r.pick(THEMES)
    list.splice(r.chance(0.85) ? 0 : r.upTo(list.length), 0, `...require('daisyui/src/theming/themes')${r.pick([`['${name}']`, `["${name}"]`, `.${name}`, `['[data-theme=${name}]']`])}`)
  }
  return `{ ${list.join(', ')} }`
}

const themes = (r) => r.choose([
  [1, () => r.pick(['true', 'false', '[]', 'undefined', "'light'", '{}', 'null'])],
  [12, () => `[${r.list(1, 4, () => r.choose([
    [3, () => `'${r.pick(THEMES)}'`],
    [0.2, () => r.pick(["'unknown'", 'null', '1', "''"])],
    [6, () => `{ ${r.list(1, r.chance(0.7) ? 1 : 3, () => `${key(r.pick(NAMES))}: ${theme(r)}`).join(', ')} }`],
  ])).join(', ')}]`],
])

/** Returns the text of the options, the prefix among them and the names of all colours, such as base-100. */
export function daisyUI(r) {
  THEMES ??= require('daisyui/src/theming/themeDefaults').themeOrder
  COLORS ??= Object.keys(require('daisyui/src/theming/colorNames'))
  const prefix = r.chance(0.15) ? r.pick(['d-', 'd-', 'daisy_', 'x', '']) : undefined
  const flag = () => r.pick(['false', 'false', 'true', '0', 'null'])
  const options = [
    ['logs', 1, () => 'false'],
    ['themes', 0.9, () => themes(r)],
    ['darkTheme', 0.3, () => r.pick(["'dark'", 'false', `'${r.pick(THEMES)}'`, `'${r.pick(NAMES)}'`, 'true', "''", 'null'])],
    ['base', 0.1, flag],
    ['styled', 0.1, flag],
    ['utils', 0.1, flag],
    ['prefix', prefix === undefined ? 0 : 1, () => `'${prefix}'`],
    ['themeRoot', 0.12, () => (r.chance(0.1) ? 'null' : `'${r.pick(ROOTS)}'`)],
  ]
  return { colors: COLORS, prefix: prefix ?? '', options: `{ ${options.filter(([, chance]) => r.chance(chance)).map(([name, , make]) => `${name}: ${make()}`).join(', ')} }` }
}
