// Writes the parts of ../../tailwind4 that are data of npm tailwindcss:
//   css/                  the package's own stylesheets
//   fixed_utilities.css   the utilities without a value that are only declarations
//   default_theme.go      the theme of Tailwind 3, which `theme(…)` still reads
//
// Run: cd reference/tailwind4 && npm ci && node export-data.mjs
import { execFileSync } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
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

// create-compat-config.ts gives these sections the values of the stylesheet
const FROM = {
  colors: 'color', fontSize: 'text', boxShadow: 'shadow', animation: 'animate', aspectRatio: 'aspect',
  borderRadius: 'radius', screens: 'breakpoint', letterSpacing: 'tracking', lineHeight: 'leading',
}

function goTheme() {
  const string = (s) => (/["\\]/.test(s) ? '`' + s + '`' : JSON.stringify(s))
  const value = (v) => {
    if (v === null) return 'nil'
    if (typeof v === 'string') return string(v)
    if (Array.isArray(v)) return `[]any{${v.map(value).join(', ')}}`
    if (typeof v === 'object') return `object{${Object.entries(v).map(([k, v]) => `${string(k)}: ${value(v)}`).join(', ')}}`
    throw new Error(`unexpected ${typeof v}`)
  }

  let go = `package tailwind4

// Port of compat/default-theme.ts and compat/config/create-compat-config.ts.

type object = map[string]any

// legacySection is one section of the theme that Tailwind 3 had. Its values
// are strings, objects and lists, or nil.
type legacySection struct {
	values object
	from   string // the section that it takes over, with priority over its own values
}

var defaultTheme = map[string]legacySection{
`
  for (const [name, section] of Object.entries(defaultTheme)) {
    let values = section
    let from = FROM[name] ?? ''
    if (name === 'colors') values = {} // only those of the stylesheet
    else if (typeof section === 'function') {
      values = section({ theme: (key) => ({ FROM: key }) })
      if (values.FROM) {
        if (from) throw new Error(`${name} takes over two sections`)
        from = values.FROM
        if (Object.keys(values).filter((k) => k !== '__BARE_VALUE__').at(-1) !== 'FROM') throw new Error(`the order in ${name}`)
      }
    }
    const own = Object.entries(values).filter(([k]) => k !== '__BARE_VALUE__' && k !== 'FROM')
    if (own.length === 0) {
      go += `\t${string(name)}: {${from && `from: ${string(from)}`}},\n`
      continue
    }
    go += `\t${string(name)}: {${from && `from: ${string(from)}, `}values: object{\n`
    let line = ''
    for (const [k, v] of own) {
      const entry = `${string(k)}: ${value(v)}, `
      if (line.length + entry.length > 100) {
        if (line) go += `\t\t${line.trimEnd()}\n`
        line = ''
      }
      line += entry
    }
    go += `\t\t${line.trimEnd()}\n\t}},\n`
  }
  return go + '}\n'
}

fs.writeFileSync(path.join(target, 'fixed_utilities.css'), await fixedUtilities())
const file = path.join(target, 'default_theme.go')
fs.writeFileSync(file, goTheme())
execFileSync('gofmt', ['-w', file])
