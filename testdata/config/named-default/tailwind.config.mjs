// Files that export an object by a name and also as their default, and a JSON file that has a
// default. Versions of Node before 20.19 and 22.12 leave this config to Tailwind's loader, which
// puts such an object in itself, and Tailwind stops. Later ones load it.
import { createRequire } from 'node:module'
import colors, { tokens } from './tokens/colors.mjs'
import { spacing } from './tokens/spacing.mjs'
import widths from './tokens/widths.json' with { type: 'json' }

const require = createRequire(import.meta.url)
const { default: shadows, blur } = require('./tokens/shadows.mjs')

export default {
  content: ['./index.html'],
  theme: {
    colors,
    extend: {
      spacing,
      backgroundColor: { ...colors, page: tokens.colors.leaf },
      boxShadow: shadows,
      blur: { own: blur },
      order: { names: String(Object.keys(colors).length) },
      maxWidth: widths,
    },
  },
}
