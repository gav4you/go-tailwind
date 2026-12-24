// Writes the parts of ../../tailwind4 that are data of npm tailwindcss:
//   css/                  the package's own stylesheets
//   fixed_utilities.css   the utilities without a value that are only declarations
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
fs.writeFileSync(path.join(target, 'default_theme.json'), theme())
