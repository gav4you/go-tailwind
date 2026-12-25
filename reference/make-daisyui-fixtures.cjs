// What Tailwind 3 and daisyUI 4.12.24 make of every class of daisyUI and of
// colours in every notation, the oracle for the port in tailwind/daisyui.go.
// Writes
//   testdata/daisyui-classes.json  the classes, and for some configs the size
//                                  and the SHA-256 of the CSS for all of them,
//                                  each with what is in "before" in front of it,
//                                  and for "more"
//   testdata/daisyui-colors.json   [colour, then what daisyUI writes for it, for
//                                  text on it, and for the two darker shades]
//   testdata/culori.json           the SHA-256 of the file of culori that daisyUI
//                                  loads, and [colour, colour, t, and the exact
//                                  results of oklch() for the first one, of
//                                  wcagContrast() and of interpolate() for both]
// Two sample projects are in testdata/config/ (make-config-fixtures.cjs).
// Run: cd reference && node make-daisyui-fixtures.cjs [DIR to write the CSS to]
const fs = require('fs'), path = require('path'), crypto = require('crypto')
const postcss = require('postcss'), tailwind = require('tailwindcss'), daisyui = require('daisyui')
const functions = require('daisyui/src/theming/functions'), { oklch, wcagContrast, interpolate } = require('culori/require')
const { dependencies } = require('./package.json')
if (['tailwindcss', 'daisyui'].some((name) => require(name + '/package.json').version !== dependencies[name])) throw new Error('run npm ci first')

const out = path.join(__dirname, '..', 'testdata')
const cssDir = process.argv[2]

// ---- classes ----

const classes = new Set()
const collect = (styles) => {
  for (const [selector, value] of Object.entries(styles)) {
    if (!selector.startsWith('@') && !/^\d/.test(selector)) {
      for (const m of selector.replace(/\[[^\]]*\]/g, '').matchAll(/\.((?:\\.|[\w-])+)/g)) classes.add(m[1].replace(/\\(.)/g, '$1'))
    }
    if (typeof value === 'object' && value !== null) collect(value)
  }
}
for (const file of ['styled', 'unstyled', 'utilities', 'utilities-styled', 'utilities-unstyled']) collect(require('daisyui/dist/' + file))
const names = [...classes].sort()
const colors = ['primary', 'secondary-content', 'accent/50', 'neutral', 'neutral-500', 'base-300', 'info/[0.33]', 'error-content']
const more = ['bg', 'text', 'border', 'ring', 'from', 'via', 'to', 'fill', 'stroke', 'shadow'].flatMap((p) => colors.map((c) => p + '-' + c)).concat('rounded-badge', 'rounded-t-box', 'rounded-s-btn')
const builds = [
  { name: 'plain', before: [''], more, config: {} },
  { name: 'all themes', before: [], more: ['btn', 'bg-primary'], config: { daisyui: { themes: true } } },
  { name: 'options', before: [''], more: [], config: { daisyui: { styled: false, base: false, utils: false, themes: ['dim', 'nord', 'light'], darkTheme: 'nord', themeRoot: '*' } } },
  { name: 'prefixes', before: ['tw-d-', 'tw-'], more: ['btn'], config: { prefix: 'tw-', important: '#app', daisyui: { prefix: 'd-', themes: false } } },
  { name: 'variants', before: ['sm:', 'hover:', 'dark:', 'group-focus:', 'has-[:checked]:', '[&_a]:', '!'], more: [], config: { darkMode: 'class', daisyui: { themes: ['cupcake'] } } },
]

// ---- colours ----

let seed = 20
const random = () => (seed = (seed * 1103515245 + 12345) % 2147483648) / 2147483648
const int = (n) => Math.floor(random() * n), pick = (a) => a[int(a.length)]
const num = (max, signed) => {
  if (int(15) === 0) return pick(['none', '0', String(max)])
  const x = random() * max * (int(12) ? 1 : 1.5) * (signed && int(2) ? -1 : 1)
  return pick([(x) => x.toFixed(int(5)), String, (x) => x.toFixed(2).replace(/^(-?)0\./, '$1.'), (x) => x.toExponential(3)])(x)
}
const share = (max, signed) => (int(2) ? num(max, signed) : num(100, signed).replace(/^(?!none$).*$/, '$&%'))
const percent = () => num(100) + '%'
const angle = () => pick([() => num(400) + 'deg', () => num(7) + 'rad', () => num(400) + 'grad', () => num(1.2) + 'turn', () => num(400), () => num(400)])()
const hex = (n) => '#' + Array.from({ length: n }, () => '0123456789abcdefABCDEF'[int(22)]).join('')
const alpha = () => (int(4) ? '' : pick([' / ', '/']) + pick([num(1), percent(), 'none']))
const legacy = (name, values) => name + '(' + values.join(pick([',', ', ', ' , '])) + (int(3) ? '' : ', ' + pick([num(1), percent()])) + ')'
const call = (name, ...values) => name + '(' + values.join(' ') + alpha() + ')'
const kinds = [
  () => hex(6), () => hex(6), () => hex(pick([3, 4, 8, 5, 7])), () => hex(6).slice(1),
  () => pick(['white', 'AntiqueWhite', 'rebeccapurple', 'RED', 'transparent', 'currentColor', 'nocolor', 'fade']),
  () => call(pick(['rgb', 'rgba']), share(255), share(255), share(255)), () => legacy('rgb', [num(255), num(255), num(255)]), () => legacy('rgba', [percent(), percent(), percent()]),
  () => call('hsl', angle(), percent(), percent()), () => legacy(pick(['hsl', 'hsla']), [angle(), percent(), percent()]), () => call('hwb', angle(), percent(), percent()),
  () => call('lab', share(100), share(125, true), share(125, true)), () => call('lch', share(100), share(150), angle()),
  () => call('oklab', share(1), share(0.4, true), share(0.4, true)), () => call('oklch', share(1), share(0.4), angle()), () => call('oklch', percent(), num(0.4), num(360)),
  () => call('color', pick(['srgb', 'srgb-linear', 'display-p3', 'a98-rgb', 'prophoto-rgb', 'rec2020', 'xyz', 'xyz-d50', 'p3']), share(1), share(1), share(1)),
  () => 'rgb(' + pick(['1 2', '1 2 3 4', '1,2 3', 'a b c', '10px 2 3', '']) + ')',
]
const cases = []
const spaces = ['rgb( 1 2 3 )', 'rgb(1 2 3 / 0.5 )', 'color( srgb 1 0.5 0 /50% )', 'oklch(0.5 0.1 180/ 0.5)', 'rgb(1 2 3 0.5 )']
for (let i = -spaces.length; i < 252; i++) {
  const s = i < 0 ? spaces.at(i) : kinds[i % kinds.length]()
  let own = false
  try { own = functions.colorObjToString(oklch(s)) } catch {} // convertColorFormat leaves the theme out
  cases.push([s, own, functions.generateForegroundColorFrom(s, 0.8), functions.generateDarkenColorFrom(s, 0.07), functions.generateDarkenColorFrom(s, 0.14)])
}
fs.writeFileSync(path.join(out, 'daisyui-colors.json'), '[\n' + cases.map((c) => JSON.stringify(c)).join(',\n') + '\n]\n')
console.log(cases.length, 'colours,', cases.filter((c) => c[1] === false).length, 'that daisyUI can\'t read')

// Numbers are their bits here: some are not JSON, and the last digit counts too.
const view = new DataView(new ArrayBuffer(8))
const exact = (v) => {
  if (typeof v === 'object') return Object.entries(v).map(([k, v]) => `${k}=${exact(v)}`).join(' ')
  if (typeof v !== 'number' || Number.isNaN(v)) return String(v)
  view.setFloat64(0, v)
  return view.getBigUint64(0).toString(16)
}
const result = (f) => {
  try { return exact(f()) } catch { return 'throws' }
}
const calls = []
for (let i = 0; i < 200; i++) {
  const a = pick(kinds)(), b = int(2) ? pick(kinds)() : pick(['black', 'white']), t = pick([0.07, 0.14, 0.8, random(), random(), 1, 0, 2])
  calls.push([a, b, t, result(() => oklch(a)), result(() => wcagContrast(a, b)), result(() => interpolate([a, b], 'oklch')(t))])
}
const sum = crypto.createHash('sha256').update(fs.readFileSync(require.resolve('culori/require'))).digest('hex')
fs.writeFileSync(path.join(out, 'culori.json'), `{\n"file": "${sum}",\n"calls": [\n${calls.map((c) => JSON.stringify(c)).join(',\n')}\n]\n}\n`)

;(async () => {
  const lines = []
  for (const { name, before, more, config } of builds) {
    const classes = before.flatMap((b) => names.map((c) => b + c)).concat(more)
    const daisy = { ...config.daisyui, logs: false }
    const { css } = await postcss([tailwind({ ...config, daisyui: daisy, content: [{ raw: classes.join('\n') }], plugins: [daisyui] })])
      .process('@tailwind base;\n@tailwind components;\n@tailwind utilities;\n', { from: undefined })
    if (cssDir) fs.writeFileSync(path.join(cssDir, name.replace(/\W/g, '-') + '.css'), css)
    lines.push(JSON.stringify({ name, config, before, more: more.join(' '), size: Buffer.byteLength(css), sha256: crypto.createHash('sha256').update(css).digest('hex') }))
    console.log(name, classes.length, 'classes,', css.length)
  }
  fs.writeFileSync(path.join(out, 'daisyui-classes.json'), `{\n"classes": ${JSON.stringify(names.join(' '))},\n"builds": [\n${lines.join(',\n')}\n]\n}\n`)
})()
