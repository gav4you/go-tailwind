// TypeScript: types, an enum, a class, satisfies, and imports by the names that
// the compiled files would have.
import type { Config } from 'tailwindcss'
import { type PluginAPI } from 'tailwindcss/types/config'
import rem from './theme/rem'
import tokens from './theme/tokens.json'
import plugin2 from 'tailwindcss/plugin'

interface Step<T extends string | number = number> { name: T; size: number }
type Entries<K extends string> = Partial<Record<K, string>>

const steps: Step<string>[] = [{ name: 'tight', size: 4 }, { name: 'loose', size: 18 }]
const toEntries = <K extends string>(list: Step<K>[]): Entries<K> =>
  Object.fromEntries(list.map(({ name, size }) => [name, rem(size)])) as Entries<K>

declare global { var neverSet: string | undefined }

const stripes = plugin2(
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
)

export default {
  content: [`./*.{html,${tokens.extensions.join(',')}}`],
  theme: {
    extend: {
      colors: {
        shade: {
          soft: '#f1f5f9',
          hard: '#0f172a',
          name: globalThis.neverSet ?? '#010203',
        },
      },
      spacing: toEntries(steps),
      rotate: { tilt: '-7deg' },
      letterSpacing: { hard: '0.3em' },
    },
  },
  plugins: [stripes],
} satisfies Config
