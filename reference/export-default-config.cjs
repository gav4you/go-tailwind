// Exports Tailwind's default config (stubs/config.full.js) and colour
// palette (lib/public/colors.js) as data for the Go config resolver.
// Run: cd reference && node export-default-config.cjs
//   writes ../tailwind/default_config.json
// A theme section that is a function in JavaScript becomes a small expression
// (functions only spread other sections and add literal values):
//   {"$theme": ["blur"]}                  theme('blur')
//   {"$theme": ["colors.gray.200", "x"]}  theme('colors.gray.200', 'x')
//   {"$breakpoints": <expr>}              breakpoints(<expr>)
//   {"$merge": [<expr or object>, ...]}   ({ ...a, k: v, ...b })
// A function that uses none of these (theme.colors) is a $merge of one object,
// so it stays a function: spreading defaultTheme.colors adds nothing in Tailwind.
// Every expression is evaluated here again and compared with what the real
// function returns, so a form this script does not know fails the export.
const fs = require('fs'), path = require('path'), crypto = require('crypto')
const assert = require('assert')
const root = path.join(__dirname, 'node_modules', 'tailwindcss')
if (require('tailwindcss/package.json').version !== require('./package.json').dependencies.tailwindcss) throw new Error('run npm ci first')
const full = require('tailwindcss/stubs/config.full.js')
const colors = require('tailwindcss/colors')
const resolveConfig = require('tailwindcss/resolveConfig')

// The deprecated names are getters that warn: exported as aliases.
const aliases = { lightBlue: 'sky', warmGray: 'stone', trueGray: 'neutral', coolGray: 'gray', blueGray: 'slate' }
const palette = {}
for (const [k, d] of Object.entries(Object.getOwnPropertyDescriptors(colors))) {
  if (d.get) { if (!aliases[k]) throw new Error('unknown colour getter ' + k) } else palette[k] = d.value
}

const MARK = '\u0001'
function symbolic(fn) {
  const refs = []
  const ref = (expr) => { refs.push(expr); return { [MARK + (refs.length - 1)]: MARK } }
  const take = (o) => { const k = Object.keys(o); return k.length === 1 && o[k[0]] === MARK ? refs[+k[0].slice(1)] : null }
  const theme = (p, d) => ref({ $theme: d === undefined ? [p] : [p, d] })
  const out = fn({ theme, colors: palette, breakpoints: (s) => ref({ $breakpoints: take(s) }) })
  if (take(out)) return take(out)
  const parts = []
  let lit = null
  for (const [k, v] of Object.entries(out)) {
    if (k[0] === MARK) { if (lit) parts.push(lit); lit = null; parts.push(refs[+k.slice(1)]); continue }
    if (/^(0|[1-9]\d*)$/.test(k)) throw new Error('integer key next to a spread: its place is lost')
    lit = lit || {}
    lit[k] = v && typeof v === 'object' && take(v) ? take(v) : v
  }
  if (lit) parts.push(lit)
  return { $merge: parts }
}
const breakpoints = (s) => Object.fromEntries(Object.entries(s).filter(([, v]) => typeof v === 'string').map(([k, v]) => ['screen-' + k, v]))
function evaluate(e, theme) {
  if (!e || typeof e !== 'object' || Array.isArray(e)) return e
  if (e.$theme) return theme(...e.$theme)
  if (e.$breakpoints) return breakpoints(evaluate(e.$breakpoints, theme))
  if (e.$merge) return Object.assign({}, ...e.$merge.map((p) => evaluate(p, theme)))
  return Object.fromEntries(Object.entries(e).map(([k, v]) => [k, evaluate(v, theme)]))
}

const theme = {}
const resolved = resolveConfig({ content: ['x'] }).theme
const lookup = (p, d) => p.split('.').reduce((o, k) => (o == null ? undefined : o[k]), resolved) ?? d
for (const [k, v] of Object.entries(full.theme)) {
  theme[k] = typeof v === 'function' ? symbolic(v) : v
  assert.deepStrictEqual(JSON.stringify(evaluate(theme[k], lookup)), JSON.stringify(resolved[k]), k)
}
const rest = Object.fromEntries(Object.entries(full).filter(([k]) => k !== 'theme'))
if (JSON.stringify(rest) !== '{"content":[],"presets":[],"darkMode":"media","plugins":[]}') throw new Error('unexpected default config ' + JSON.stringify(rest))
const sha = (f) => crypto.createHash('sha256').update(fs.readFileSync(path.join(root, f))).digest('hex')
const out = {
  source: `tailwindcss ${require('tailwindcss/package.json').version} (MIT, Tailwind Labs, Inc.)`,
  files: { 'stubs/config.full.js': sha('stubs/config.full.js'), 'lib/public/colors.js': sha('lib/public/colors.js') },
  config: rest, colors: palette, colorAliases: aliases, theme,
}
// one theme section or colour per line, so diffs stay readable
const lines = (o) => '{\n' + Object.entries(o).map(([k, v]) => '  ' + JSON.stringify(k) + ': ' + JSON.stringify(v)).join(',\n') + '\n }'
fs.writeFileSync(path.join(__dirname, '..', 'tailwind', 'default_config.json'),
  '{\n' + Object.entries(out).map(([k, v]) => ' ' + JSON.stringify(k) + ': ' + (k === 'theme' || k === 'colors' ? lines(v) : JSON.stringify(v))).join(',\n') + '\n}\n')
console.log('theme sections', Object.keys(theme).length, 'computed', Object.values(theme).filter((v) => JSON.stringify(v).includes('"$')).length, 'colours', Object.keys(palette).length)
