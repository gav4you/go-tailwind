// TypeScript: types, an enum, a class, satisfies, and imports by the names that
// the compiled files would have.

import type { Config } from 'tailwindcss'
import plugin from 'tailwindcss/plugin'

export default {
  content: ['./*.{html,tsx,vue}'],
  theme: {
    extend: {
      colors: { shade: { soft: '#f1f5f9', hard: '#0f172a', name: '#010203' } },
      spacing: { tight: '0.25rem', loose: '1.125rem' },
      rotate: { tilt: '-7deg' },
      letterSpacing: { hard: '0.3em' },
    },
  },
  plugins: [
    plugin(
      ({ matchUtilities, theme }) => {
        matchUtilities(
          {
            stripes: (value) => ({
              backgroundImage: `repeating-linear-gradient(45deg, ${value} 0 1px, transparent 1px 0.5rem)`,
            }),
          },
          { values: theme('stripes'), type: 'color' },
        )
      },
      { theme: { stripes: { soft: '#f1f5f9' } } },
    ),
  ],
} satisfies Config
