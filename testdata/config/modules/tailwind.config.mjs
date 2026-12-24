// ES modules: imports of every kind, import.meta, and packages that are
// CommonJS.
import fs, { existsSync } from 'node:fs'
import { createRequire } from 'node:module'
import * as path from 'node:path'
import { fileURLToPath } from 'node:url'
import plugin from 'tailwindcss/plugin'
import defaultTheme, { fontFamily } from 'tailwindcss/defaultTheme'
import colors from 'tailwindcss/colors'
import forms from '@tailwindcss/forms'
import kit, { gap as kitGap, version } from './lib/kit.mjs'
import * as everything from './lib/kit.mjs'
import legacy from './lib/legacy.cjs'
import { sizes } from './tokens/index.js'

const __filename = fileURLToPath(import.meta.url)
const __dirname = path.dirname(__filename)
const require = createRequire(import.meta.url)
const module = path.basename(__filename), exports = 1
const { radii } = require('./tokens/radii.json')
const beside = new URL('./tokens/radii.json', import.meta.url)

export const theme = {
  extend: {
    fontFamily: { sans: ['"Inter"', ...fontFamily.sans], mono: [`"${version} Mono"`, ...defaultTheme.fontFamily.mono] },
    colors: { ink: colors.zinc[900], ...legacy.colors },
    gap: { kit: kitGap, all: String(Object.keys(everything).length) + 'px' },
    borderRadius: { ...radii, file: existsSync(beside) ? '3px' : '4px' },
    size: sizes,
    order: { here: path.basename(__dirname) === 'modules' && module === 'tailwind.config.mjs' ? '7' : '8', files: String(fs.readdirSync(__dirname).filter((f) => f.endsWith('.mjs')).length * exports) },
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
