// Plugins whose values have colours that are functions, and classes with an opacity for them.
const { default: flattenColorPalette } = require('tailwindcss/lib/util/flattenColorPalette')

const variable = (name) => ({ opacityValue }) =>
  opacityValue === undefined ? `rgb(var(${name}))` : `rgb(var(${name}) / ${opacityValue})`
const text = (color) => (typeof color === 'function' ? color({}) : color)

module.exports = {
  content: ['./index.html'],
  corePlugins: { preflight: false },
  theme: {
    extend: {
      colors: { brand: variable('--brand'), shop: { sale: variable('--sale') }, paper: 'rgb(7 8 9 / <alpha-value>)' },
    },
  },
  plugins: [
    ({ matchUtilities, theme }) => {
      matchUtilities({ glow: (value) => ({ boxShadow: `0 0 4px ${text(value)}` }) }, { values: flattenColorPalette(theme('colors')), type: 'color' })
      matchUtilities({ edge: (value) => ({ borderColor: text(value) }) }, { values: theme('borderColor'), type: ['color', 'any'] })
      matchUtilities({ mark: (value) => ({ backgroundColor: text(value) }) }, { values: { DEFAULT: variable('--mark'), own: variable('--own'), none: 'transparent' }, type: 'color' })
    },
    ({ matchUtilities, theme }) => {
      // The list is new, so the plugin can change it, and the functions in it are the config's.
      const flat = flattenColorPalette(theme('colors'))
      flat.late = variable('--late')
      delete flat['shop-sale']
      matchUtilities({ flat: (value) => ({ color: text(value), '--same': String(value === theme('colors').brand) }) }, { values: flat, type: ['color', 'any'] })
    },
  ],
}
