// Writes the parts of ../../tailwind4 that are data of npm tailwindcss:
//   css/                  the package's own stylesheets
//   fixed_utilities.css   the utilities without a value that are only declarations
//   suggestions.txt       the values that editors suggest for each utility
//   default_theme.json    the theme of Tailwind 3 and the colors, for `theme(…)`, configs and plugins
//
// Run: cd reference/tailwind4 && npm ci && node export-data.mjs
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import colors from 'tailwindcss/colors'
import defaultTheme from 'tailwindcss/defaultTheme'
import { loadDesignSystem, root } from './lib.mjs'

const target = path.join(path.dirname(fileURLToPath(import.meta.url)), '../../tailwind4')

for (const file of ['index.css', 'theme.css', 'preflight.css', 'utilities.css']) {
  fs.copyFileSync(path.join(root, file), path.join(target, 'css', file))
}

/** Utilities with the same properties are next to each other. */
async function fixedUtilities() {
  const { utilities } = await loadDesignSystem('@theme { --spacing: 0.25rem; }')
  const groups = new Map()
  for (const name of utilities.keys('static')) {
    // Go has these where it has the functional utilities
    if (name.endsWith('-px') || name === 'container') continue
    const [{ compileFn }, ...more] = utilities.get(name).filter((u) => u.kind === 'static')
    if (more.length) throw new Error(`${name} is defined twice`)
    const nodes = compileFn({})
    if (!nodes.every((n) => n.kind === 'declaration')) continue
    const key = nodes.map((n) => n.property).join()
    if (!groups.has(key)) groups.set(key, [])
    groups.get(key).push(`.${name} { ${nodes.map((n) => `${n.property}: ${n.value};`).join(' ')} }\n`)
  }
  return [...groups.values()].map((rules) => rules.join('')).join('\n')
}

/**
 * A line for each group of utilities that take the same values. What depends on
 * the theme is there by the name of the variables: suggestions.go says how.
 */
async function suggestions() {
  const { theme, utilities } = await loadDesignSystem('@tailwind utilities;')
  const variables = new Set()
  let set = null // the only variable that the theme has
  theme.keysInNamespaces = (namespaces) => namespaces.map((n) => `${n}-*`)
  theme.get = (keys) => {
    keys.forEach((key) => variables.add(key))
    return keys.includes(set) ? 'set' : null
  }
  const lists = new Map() // of modifiers, by their names
  const modifiers = (g) => {
    if (g.modifiers.length < 2) return g.modifiers.map((m) => `/${m}`).join() // the names in the theme
    const text = g.modifiers.join(' ')
    if (!lists.has(text)) {
      const name = text.startsWith('oklab ') ? 'interpolations' : text.endsWith(' --opacity-*') ? 'opacities' : 'numbers'
      if ([...lists.values()].includes(name)) throw new Error(`no name for the modifiers ${text}`)
      lists.set(text, name)
    }
    return `/${lists.get(text)}`
  }
  const all = () => new Map(utilities.keys('functional').map((name) => {
    const groups = utilities.getCompletions(name)
    return [name, new Set(groups.flatMap((g) => g.values.map((v) => (g.supportsNegative ? '±' : '') + (v ?? 'DEFAULT') + modifiers(g))))]
  }))

  const values = all()
  let spacing = []
  for (set of variables) {
    for (const [name, now] of all()) {
      const added = [...now].filter((value) => !values.get(name).has(value))
      if (added.length === 0) continue
      const sign = added[0][0] === '±' ? '±' : ''
      let word = `${sign}${set}`
      if (set === '--spacing') {
        spacing = added.map((value) => value.slice(sign.length))
        word = `${sign}spacing`
      } else if (/^DEFAULT(\/\w+)?$/.test(added.join())) {
        word += added[0].slice('DEFAULT'.length)
      } else throw new Error(`${name} has ${added} because of ${set}`)
      values.get(name).add(word)
    }
  }
  const fractions = [...values.get('w')].filter((value) => /^\d+\/\d+$/.test(value))

  const lines = [['fractions', fractions.join(' ')], ['spacing', spacing.join(' ')], ...[...lists].map(([text, name]) => [name, text])]
  const groups = new Map()
  for (const [name, set] of values) {
    let text = [...set].join(' ')
    for (const sign of ['', '±']) text = text.replace(fractions.map((f) => sign + f).join(' '), `${sign}fractions`)
    if (text === '') continue
    if (!groups.has(text)) lines.push([groups.set(text, []).get(text), text])
    groups.get(text).push(name)
  }
  const deprecated = utilities.keys('static').filter((name) => utilities.getCompletions(name).length === 0)
  lines.push(['deprecated', deprecated.join(' ')], ['order-of-utilities', utilities.keys('functional').join(' ')])
  return lines.map(([names, text]) => `${[names].flat().join(' ')}: ${text}\n`).join('')
}

/**
 * The theme of Tailwind 3 and its colors, one section on a line. A section that
 * is a function has the key "...": the name of the section that it copies. Of a
 * function for values that the theme does not have, `z-10`, there is what it
 * makes of `#`.
 */
function theme() {
  const plain = (section) => {
    if (typeof section === 'function') section = section({ theme: (key) => ({ '...': key }) })
    const { __BARE_VALUE__: bare, ...values } = section
    if (bare) {
      if (Object.keys(section).at(-1) !== '__BARE_VALUE__') throw new Error('values after a function')
      const [value, fraction] = ['7', '7/7'].map((value) => bare({ kind: 'named', value, fraction: value.includes('/') ? value : null }))
      values.__BARE_VALUE__ = (value ?? fraction).replaceAll('7', '#')
    }
    return values
  }
  const lines = (sections) => Object.entries(sections).map(([name, section]) => `    ${JSON.stringify(name)}: ${JSON.stringify(section)}`).join(',\n')
  const sections = Object.fromEntries(Object.entries({ ...defaultTheme, colors: {} }).map(([name, section]) => [name, plain(section)]))
  return `{\n  "colors": {\n${lines(colors)}\n  },\n  "theme": {\n${lines(sections)}\n  }\n}\n`
}

fs.writeFileSync(path.join(target, 'fixed_utilities.css'), await fixedUtilities())
fs.writeFileSync(path.join(target, 'suggestions.txt'), await suggestions())
fs.writeFileSync(path.join(target, 'default_theme.json'), theme())
