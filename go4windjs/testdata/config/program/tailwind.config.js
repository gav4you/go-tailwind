// A config that is a program: it reads files, loops, and works out its values
// with scripts of its own.
const fs = require('node:fs')
const path = require('path')
const colors = require('tailwindcss/colors')
const defaultTheme = require('tailwindcss/defaultTheme')
const { scale, mix, round } = require('./scripts/scale')
const kebab = require('./scripts/kebab.cjs')

const tokens = JSON.parse(fs.readFileSync(path.join(__dirname, 'tokens.json'), 'utf8'))
const partials = fs.readdirSync(path.resolve(__dirname, 'pages')).filter((f) => /\.html$/.test(f)).sort()

const spacing = {}
for (let i = 1; i <= 6; i++) {
  if (i === 5) continue
  spacing[`step-${i}`] = `${round(i * 0.35)}rem`
}

const brand = Object.fromEntries(Object.entries(tokens.brand).map(([shade, hex]) => [shade, mix(hex, '#ffffff', shade / 4000)]))
const steps = Object.keys(brand).sort((a, b) => b.localeCompare(a, 'da', { numeric: true }))

const fontSize = scale({ steps: ['xs', 'sm', 'base', 'lg', 'xl', '2xl'], from: -2, ratio: 1.2 })
Object.keys(defaultTheme.fontSize).forEach((name) => {
  if (!(name in fontSize)) fontSize[name] = defaultTheme.fontSize[name]
})

const screens = Object.entries(defaultTheme.screens).reduce((all, [name, width]) => {
  const px = parseInt(width, 10)
  all[name] = width
  all[`h-${name}`] = { raw: `(min-height: ${Math.round(px * 0.75)}px)` }
  return all
}, {})

class Shadow {
  #layers = []
  add(y, blur, alpha) {
    this.#layers.push(`0 ${y}px ${blur}px rgb(0 0 0 / ${alpha.toFixed(2)})`)
    return this
  }
  toString() {
    return this.#layers.join(', ')
  }
}

const config = {
  content: partials.map((file) => `./pages/${file}`),
  darkMode: ['class', '[data-mode="dark"]'],
  theme: {
    screens,
    fontSize,
    extend: {
      colors: {
        brand,
        accent: ({ opacityValue }) => (opacityValue === undefined ? 'rgb(var(--accent))' : `rgb(var(--accent) / ${opacityValue})`),
        strongest: brand[steps[0]],
        [kebab('mutedText')]: colors.slate[500],
      },
      spacing: ({ theme }) => ({ ...spacing, gutter: `calc(${theme('borderWidth.4')} + ${defaultTheme.spacing[4]})` }),
      boxShadow: { stacked: String(new Shadow().add(1, 2, 0.1).add(4, 8, 0.075)) },
      gridTemplateColumns: Object.assign({}, ...[13, 14].map((n) => ({ [n]: `repeat(${n}, minmax(0, 1fr))` }))),
      zIndex: Array.from({ length: 3 }, (_, i) => (i + 1) * 100).reduce((o, z) => ({ ...o, [z]: String(z) }), {}),
    },
  },
}

switch (tokens.corners) {
  case 'round':
    config.theme.extend.borderRadius = { card: '1.25rem' }
    break
  default:
    config.theme.extend.borderRadius = { card: '0' }
}
if (process.env.NO_SUCH_VARIABLE || new Function('return false')()) config.important = true
try {
  Object.assign(config, require('./local.config'))
} catch (e) {
  if (e.code !== 'MODULE_NOT_FOUND') throw e
}

module.exports = config
