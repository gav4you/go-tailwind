// TypeScript: types, an enum, a class, satisfies, and imports by the names that
// the compiled files would have.
import type { Config } from 'tailwindcss'
import { type PluginAPI } from 'tailwindcss/types/config'
import plugin = require('tailwindcss/plugin')
import { palette, Shade } from './theme/colors.js'
import rem from './theme/rem'
import tokens from './theme/tokens.json'

interface Step<T extends string | number = number> { name: T; size: number }
type Entries<K extends string> = Partial<Record<K, string>>

const steps: Step<string>[] = [{ name: 'tight', size: 4 }, { name: 'loose', size: 18 }]
const toEntries = <K extends string>(list: Step<K>[]): Entries<K> =>
  Object.fromEntries(list.map(({ name, size }) => [name, rem(size)])) as Entries<K>

abstract class Base { protected abstract readonly unit: string }
class Angle extends Base {
  protected readonly unit = 'deg'
  constructor(private value: number, public readonly name?: string) { super() }
  toString(): string { return `${this.value}${this.unit}` }
}

declare global { var neverSet: string | undefined }

const stripes = plugin(function ({ matchUtilities, theme }: PluginAPI) {
  matchUtilities(
    { stripes: (value: string) => ({ backgroundImage: `repeating-linear-gradient(${new Angle(45)}, ${value} 0 1px, transparent 1px ${theme('spacing.2')!})` }) },
    { values: theme('stripes') as Record<string, string>, type: 'color' },
  )
}, { theme: { stripes: { soft: palette[Shade.Soft] } } })

export default {
  content: [`./*.{html,${tokens.extensions.join(',')}}`],
  theme: {
    extend: {
      colors: { shade: { soft: palette[Shade.Soft], hard: palette[Shade.Hard], name: globalThis.neverSet ?? '#010203' } },
      spacing: toEntries(steps),
      rotate: { tilt: String(new Angle(-7)) },
      letterSpacing: { [Shade[Shade.Hard].toLowerCase()]: '0.3em' },
    },
  },
  plugins: [stripes],
} satisfies Config
