// ES modules: imports of every kind, import.meta, and packages that are
// CommonJS.
import { createRequire } from 'node:module'
import plugin from 'tailwindcss/plugin'
import defaultTheme, { fontFamily } from 'tailwindcss/defaultTheme'
import colors from 'tailwindcss/colors'
import forms from '@tailwindcss/forms'
import { sizes } from './tokens/index.js'

const require = createRequire(import.meta.url)
const { radii } = require('./tokens/radii.json')

export const theme = {
  extend: {
    fontFamily: {
      sans: ['"Inter"', ...fontFamily.sans],
      mono: ['"Kit 2 Mono"', ...defaultTheme.fontFamily.mono],
    },
    colors: { ink: colors.zinc[900], legacy: '#abcdef' },
    gap: { kit: '1.125rem', all: '7px' },
    borderRadius: { ...radii, file: '3px' },
    size: sizes,
    order: { here: '7', files: String(1) },
  },
}

export default {
  content: ['./index.html'],
  presets: [
    {
      theme: { extend: { opacity: { 15: '0.15' } } },
      plugins: [],
      gap: '1.125rem',
      version: 'Kit 2',
      more: function more() {
      },
      Extra: undefined,
    },
  ],
  theme,
  plugins: [
    forms({ strategy: 'class' }),
    plugin(({ addUtilities, theme }) => addUtilities({ '.kit-gap': { gap: theme('gap.kit') } })),
    ({ addComponents }) => {
      addComponents({ '.legacy\\/1\\:2': { color: 'red' } })
    },
  ],
}
