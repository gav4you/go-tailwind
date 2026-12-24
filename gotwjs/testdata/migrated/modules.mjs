// ES modules: imports of every kind, import.meta, and packages that are
// CommonJS.
import { createRequire } from 'node:module'
import plugin from 'tailwindcss/plugin'
import defaultTheme, { fontFamily } from 'tailwindcss/defaultTheme'
import colors from 'tailwindcss/colors'
import forms from '@tailwindcss/forms'
import kit, { gap as kitGap, version } from './lib/kit.mjs'
import * as everything from './lib/kit.mjs'
import legacy from './lib/legacy.cjs'
import { sizes } from './tokens/index.js'

const require = createRequire(import.meta.url)
const { radii } = require('./tokens/radii.json')

export const theme = {
  extend: {
    fontFamily: { sans: ['"Inter"', ...fontFamily.sans], mono: [`"${version} Mono"`, ...defaultTheme.fontFamily.mono] },
    colors: { ink: colors.zinc[900], ...legacy.colors },
    gap: { kit: kitGap, all: String(Object.keys(everything).length) + 'px' },
    borderRadius: { ...radii, file: '3px' },
    size: sizes,
    order: { here: '7', files: String(1) },
  },
}

export default {
  content: ['./index.html'],
  presets: [kit],
  theme,
  plugins: [
    forms({ strategy: 'class' }),
    plugin(({ addUtilities, theme }) => addUtilities({ '.kit-gap': { gap: theme('gap.kit') } })),
    legacy.default,
  ],
}
