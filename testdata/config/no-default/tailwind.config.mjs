// The default import of a file that was compiled from an ES module without a default export.
// Versions of Node before 20.19 and 22.12 leave this config to Tailwind's loader, where that
// is undefined, and Tailwind stops. In later ones it is all that the file exports.
import tokens, { radius } from './tokens.cjs'
import * as all from './tokens.cjs'

const { colors, spacing } = tokens

export default {
  content: ['./index.html'],
  theme: {
    colors,
    extend: {
      spacing,
      borderRadius: { card: radius },
      ringWidth: all.default.ring,
    },
  },
}
