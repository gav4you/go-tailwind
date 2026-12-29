// Makes random projects whose plugins change what Tailwind gave them, or what they gave Tailwind
// before: sections of the theme, the values of a utility, the options of a variant, the safelist,
// the blocklist and the dark mode.
//
// Many of them change the theme that Tailwind itself has, and so all that the process builds later.
// The function that restorer returns has to be called before each build.
import { words } from './random.mjs'

const KEYS = words('a b c DEFAULT own sm 0 1 2')
// The sections of the theme by what they have. No section is a function that asks for another one than
// base, or some would ask for each other without an end.
const SECTIONS = {
  length: 'spacing gap width height padding margin inset borderWidth borderRadius lineHeight custom',
  number: 'opacity zIndex',
  color: 'colors textColor backgroundColor borderColor fill',
  size: 'fontSize',
  fonts: 'fontFamily',
  shadow: 'boxShadow',
  time: 'transitionDuration',
  screen: 'screens',
}
const ALL = Object.entries(SECTIONS).flatMap(([kind, names]) => words(names).map((name) => [name, kind]))
const ROOTS = words('p m w h gap inset border rounded leading opacity z text bg fill font shadow duration -m -inset')

// What the source of each project starts with. A section can be missing, or have a text for a name.
const HELPERS = `const set = (o, name, value) => { if (o && typeof o === 'object') o[name] = value }
const remove = (o, name) => { if (o && typeof o === 'object') delete o[name] }
const add = (o, more) => { if (o && typeof o === 'object') Object.assign(o, more) }
const some = (o, count) => Object.keys(o ?? {}).slice(0, count)
const inside = (o) => some(o).filter((name) => name !== '__CSS_VALUES__').map((name) => o[name]) // that one is Tailwind 4's
const text = (value) => JSON.stringify(JSON.stringify(value))
`

/** Returns what both kinds of projects are made of. functions says whether colours can be functions. */
function parts(r, functions) {
  const length = () => `'${1 + r.upTo(39)}${r.pick(['px', 'rem', 'em'])}'`
  const color = () => `'#${100 + r.upTo(799)}'`
  const VALUES = {
    length,
    number: () => `'${r.upTo(89)}'`,
    color: () => r.choose([
      [7, color],
      [2, () => `{ ${r.pick(KEYS)}: ${color()}, x: ${color()} }`],
      [functions && 1, () => `({ opacityValue }) => \`rgb(1 2 ${r.upTo(199)} / \${opacityValue})\``],
    ]),
    size: () => r.pick([length(), `[${length()}, ${length()}]`, `[${length()}, { lineHeight: ${length()} }]`]),
    fonts: () => r.pick([`['Inter', 'x${r.upTo(8)}']`, `'mono${r.upTo(8)}'`]),
    shadow: () => r.pick([`'0 0 ${r.upTo(9)}px red'`, `['0 0 ${r.upTo(9)}px red', '0 1px 2px blue']`]),
    time: () => `'${r.upTo(899)}ms'`,
    screen: () => `'${300 + 100 * r.upTo(11)}px'`,
  }
  const value = (kind) => VALUES[kind]()
  const object = (kind, max = 4) => {
    const names = new Set(r.list(1, max, () => r.pick(KEYS)))
    return `{ ${[...names].map((name) => `${name}: ${value(kind)}`).join(', ')} }`
  }
  // Objects of the project itself, which can be in several places
  const own = r.list(0, 3, (i) => [`own${i}`, r.pick(ALL)[1]])
  const start = () => HELPERS + own.map(([name, kind]) => `const ${name} = ${object(kind)}\n`).join('')

  /** A part of the config that has or adds some sections. */
  const sections = (max) => [...new Map(r.list(0, max, () => r.pick(ALL)))].map(([name, kind]) => {
    const same = own.filter(([, other]) => other === kind)
    return `${name}: ${r.choose([
      [same.length && 5, () => r.pick(same)[0]],
      [4, () => object(kind)],
      [kind === 'length' && 1, () => `({ theme }) => ({ ...theme('base'), ${r.pick(KEYS)}: ${value(kind)} })`],
      [1, () => `({ theme }) => { const base = theme('base'); set(base, 'late', '1px'); return ${object(kind)} }`],
    ])}`
  })
  const themeOf = () => `{ ${[`base: ${object('length')}`, ...sections(3), `extend: { ${sections(3).join(', ')} }`].join(', ')} }`

  /** Where a plugin finds a section, or an object of the project of the same kind. */
  const place = (name, kind) => {
    const same = own.filter(([, other]) => other === kind)
    return r.choose([
      [7, () => `theme('${name}')`],
      [1, () => `config('theme.${name}')`],
      [1, () => `config().theme.${name}`],
      [same.length && 5, () => r.pick(same)[0]],
    ])
  }
  /** A statement that changes something in the theme. */
  const change = () => {
    const [name, kind] = r.pick(ALL), at = place(name, kind), key = `'${r.pick(KEYS)}'`
    return r.choose([
      [4, () => `set(${at}, ${key}, ${value(kind)})`],
      [3, () => `remove(${at}, ${key})`],
      [2, () => `add(${at}, ${object(kind)})`],
      [1, () => `for (const name of some(${at}, ${1 + r.upTo(2)})) ${r.chance(0.5) ? `remove(${at}, name)` : `set(${at}, name, ${value(kind)})`}`],
      [1, () => `for (const value of inside(${at})) if (Array.isArray(value)) value.${r.pick(['pop()', "push('z')", "unshift('q')", 'reverse()'])}; else set(value, 'a', ${value(kind)})`],
      [1, () => `set(${at}, 'nested', Object.values(theme('${r.pick(ALL.filter(([, other]) => other === kind))[0]}') ?? {})[${r.upTo(2)}])`],
      [1, () => `config${r.pick(["('theme')", '().theme'])}.${name} = ${object(kind)}`],
    ])
  }
  /** The values of a utility: a section, a copy of one, or others. */
  const valuesOf = () => {
    const [name, kind] = r.pick(ALL), at = place(name, kind)
    return [r.pick([at, at, `{ ...${at} }`, object(kind)]), kind]
  }
  /** Statements that add a utility, and that can change its values then. */
  const utility = (n) => {
    const [values, kind] = valuesOf()
    const options = [`values: values${n}`, ...(r.chance(0.4) ? [`modifiers: ${r.pick([`values${n}`, `theme('${r.pick(ALL)[0]}')`, "'any'"])}`] : []), ...(r.chance(0.3) ? [`type: '${r.pick(['color', 'length', 'any'])}'`] : [])]
    return [
      `const values${n} = ${values}`,
      `matchUtilities({ u${n}: (value, { modifier }) => ({ content: text([value, modifier, some(theme('${r.pick(ALL)[0]}'), 9)]) }) }, { ${options.join(', ')} })`,
      ...(r.chance(0.6) ? [r.pick([`set(values${n}, 'late', ${value(kind)})`, `set(values${n}, 'a', ${value(kind)})`, `remove(values${n}, '${r.pick(KEYS)}')`])] : []),
    ]
  }
  /** A class with what a section has, and if theme() gives the same object each time. */
  const shown = (n) => {
    const [name, kind] = r.pick(ALL)
    return `addUtilities({ '.s${n}': { content: text([some(theme('${name}'), 30), theme('${name}')?.a, theme('${name}') === theme('${name}'), ${place(name, kind)} === config('theme.${name}')]) } })`
  }
  return { r, start, object, themeOf, change, utility, shown }
}

/** Class names for what the sections have, and for the first utilities and variants of the plugins. */
function classes(r, count, variants) {
  const keys = ['', ...KEYS, 'late', 'nested', 'nested-a', 'a-x', 'a-a']
  const names = [
    ...ROOTS.flatMap((root) => keys.map((key) => [root, key])),
    ...Array.from({ length: count }, (_, n) => keys.flatMap((key) => [[`u${n}`, key], [`u${n}`, `${key}/a`], [`u${n}`, `${key}/[x]`]])).flat(),
  ].map(([root, key]) => (key && !key.startsWith('/') ? `${root}-${key}` : root + key))
  const shown = Array.from({ length: count }, (_, n) => `s${n}`)
  return [...new Set([...shown, ...r.list(40, 160, () => r.pick(names)), ...r.list(2, 9, () => `${r.pick(variants)}:flex`)])]
}

const SCREENS = words('a b own sm 0 1 max-a max-sm dark late')

/** Returns a project for Tailwind 3: {config, css, extension, content}. */
export function changed3(r) {
  const { start, themeOf, change, utility, shown } = parts(r, true)
  let count = 0
  const plugins = r.list(1, 3, () => r.list(1, 5, () => r.choose([[6, () => [change()]], [2, () => utility(count++)], [2, () => [shown(count++)]]])).flat())
  const lists = [], settings = []
  // The setting name is a list, which one of the plugins changes
  const setting = (name, list, ...changes) => {
    lists.push(`const ${name}List = ${list}\n`)
    settings.push(`${name}: ${name}List`)
    const lines = r.pick(plugins)
    lines.splice(r.upTo(lines.length), 0, r.pick(changes))
  }
  if (r.chance(0.6)) {
    setting('safelist', `['mt-[1px]', { pattern: /^u\\d/ }]`, "safelistList.push('mt-[2px]', 'dark:mt-[3px]')", "safelistList.unshift('mt-[4px]')", 'safelistList.length = 0', 'safelistList.pop()',
      "config('safelist').push('mt-[5px]')", 'safelistList[1].pattern = /^opacity-(a|b)$/', "safelistList[1].variants = ['dark', 'hover']")
  }
  if (r.chance(0.3)) {
    const list = r.pick(["['class', '.night']", "['selector', '.night']", "['class']", "['variant', '.night &']", "['variant', ['.night &', '.dusk &']]"])
    setting('darkMode', list, "darkModeList[1] = '.late'", "darkModeList[0] = 'selector'", "darkModeList[0] = 'class'", "config('darkMode')[1] = '.late &'", 'darkModeList.length = 0', "darkModeList[0] = 'media'")
  }
  if (r.chance(0.3)) setting('blocklist', "['p-a', 'm-b', 'w-1']", "blocklistList.push('gap-a')", 'blocklistList.length = 0', "blocklistList[0] = 'gap-b'", "config('blocklist').push('gap-a')")
  const functions = plugins.map((lines) => `({ theme, config, matchUtilities, addUtilities }) => {\n    ${lines.join('\n    ')}\n  }`)
  const config = `${start()}${lists.join('')}module.exports = {
  content: ['./index.html'],
  corePlugins: { preflight: false },
  ${settings.map((text) => `${text},\n  `).join('')}theme: ${themeOf()},
  plugins: [${functions.join(', ')}],
}\n`
  const css = `@tailwind components;\n@tailwind utilities;\n.x {\n  color: theme('colors.a', none);\n  top: theme('spacing.a', none);\n  left: theme('spacing.1', none);\n}\n`
  return { config, css, extension: 'html', content: `<p class="${classes(r, count, SCREENS).join(' ')}"></p>\n` }
}

/** Returns a project for Tailwind 4: {css, sources: {config or plugin: its source}, builds: [the class names of each]}. */
export function changed4(r) {
  // Tailwind 4 writes the source of a function into the CSS
  const { start, object, themeOf, change, utility, shown } = parts(r, false)
  let count = 0
  /** A variant whose options change. */
  const variant = (n) => [
    `const options${n} = { values: ${object('length')}${r.chance(0.3) ? ', sort: (a, z) => String(a.value).length - String(z.value).length' : ''} }`,
    `matchVariant('v${n}', (value) => \`&:is(.v-\${String(value).replace(/[^a-z0-9]/g, '')})\`, options${n})`,
    ...(r.chance(0.7) ? [r.pick([`options${n}.values = ${object('length')}`, `set(options${n}.values, 'late', '1px')`, `remove(options${n}.values, 'a')`, `delete options${n}.values`])] : []),
  ]
  /** The same for a utility. */
  const options = (n) => [
    `const options${n} = { values: ${object('length')} }`,
    `matchUtilities({ u${n}: (value) => ({ content: text(value) }) }, options${n})`,
    r.pick([`options${n}.values = ${object('length')}`, `options${n}.modifiers = 'any'`, `delete options${n}.values`]),
  ]
  const lines = r.list(1, 7, () => r.choose([
    [6, () => [change()]],
    [3, () => utility(count++)],
    [2, () => [shown(count++)]],
    [1.5, () => variant(count++)],
    [1, () => options(count++)],
  ])).flat()
  const blocked = r.chance(0.3)
  if (blocked) lines.splice(r.upTo(lines.length), 0, r.pick(["blocklist.push('gap-b')", 'blocklist.length = 0', "blocklist[0] = 'gap-b'", "config('blocklist').push('gap-a')"]))
  const handler = `({ theme, config, matchUtilities, matchVariant, addUtilities }) => {\n  ${lines.join('\n  ')}\n}`
  const config = `${blocked ? 'blocklist, ' : ''}theme: ${themeOf()}`
  const begin = `const plugin = require('tailwindcss/plugin')\n${start()}${blocked ? "const blocklist = ['w-a', 'gap-a', 'p-sm']\n" : ''}`
  const kind = r.chance(0.3) ? 'config' : 'plugin'
  const variants = [...SCREENS, ...Array.from({ length: count }, (_, n) => ['a', 'b', 'own', '1', 'late', '[x]'].map((key) => `v${n}-${key}`)).flat()]
  return {
    css: `@import "tailwindcss/theme" theme(reference);\n@import "tailwindcss/utilities";\n@${kind} "./${kind}.js";\n.x {\n  color: --theme(--color-a, none);\n  top: theme(spacing.a, none);\n  left: theme(spacing.1, none);\n}\n`,
    sources: { [kind]: `${begin}module.exports = ${kind === 'config' ? `{ ${config}, plugins: [${handler}] }` : `plugin(${handler}, { ${config} })`}\n` },
    builds: r.list(1, 2, () => classes(r, count, variants)),
  }
}

/** Returns a function that gives the objects, and all that are in them, what they have now. */
export function restorer(...objects) {
  const before = new Map()
  const visit = (o) => {
    if (typeof o !== 'object' || o === null || before.has(o)) return
    const properties = Object.getOwnPropertyDescriptors(o)
    before.set(o, properties)
    for (const { value } of Object.values(properties)) visit(value)
  }
  objects.forEach(visit)
  return () => {
    for (const [o, properties] of before) {
      for (const name of Object.keys(o)) delete o[name]
      Object.defineProperties(o, properties)
    }
  }
}
