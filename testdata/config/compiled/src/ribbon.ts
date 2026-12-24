import plugin from 'tailwindcss/plugin'
import colors, { red } from 'tailwindcss/colors'
import * as theme from 'tailwindcss/defaultTheme'
import type { Config } from 'tailwindcss'
import makeShades, { type Shade, darkest } from './shades'

export { darkest, makeShades as shades }
export * from './sizes'
export const name = 'ribbon'
export let uses = 0

export interface Options {
  prefix?: string
  sides?: Side[]
  size?: { small?: string; large?: string } | null
  colors?: Record<string, string>
}

export enum Side {
  Top = 'top',
  Bottom = 'bottom',
}

const defaults = { prefix: 'ribbon', sides: [Side.Top, Side.Bottom], colors: { info: colors.sky[500], alarm: red[600] } }

/** A stripe at one side of a box. */
const ribbon = plugin.withOptions<Options | undefined>(
  (options = {}) =>
    ({ addComponents, addUtilities, matchUtilities, addVariant, theme: get, e }) => {
      uses++
      const { prefix, sides, ...rest } = { ...defaults, ...options }
      const small = options.size?.small ?? '2px'
      const all: Record<string, Record<string, string>> = {}
      for (const side of sides) {
        all[`.${prefix}-${side}`] = { [`border-${side}-width`]: small, [`border-${side}-style`]: 'solid' }
      }
      addComponents(all)
      for (const [name, { color, light }] of Object.entries(makeShades({ ...rest.colors, ...options.colors }))) {
        addUtilities({ [`.${(e ?? String)(`${prefix}-${name}`)}`]: { borderColor: color, '&:hover': { borderColor: light } } })
      }
      matchUtilities(
        { [`${prefix}-gap`]: (value: string) => ({ gap: value, padding: get('ribbon.padding', '1px') }) },
        { values: { ...theme.spacing, none: '0' }, type: ['length', 'any'] as any },
      )
      addVariant('sided', sides.map((side) => `&[data-side="${side}"]`))
    },
  (options) => ({
    theme: {
      ribbon: { padding: options?.size?.large ?? '4px' },
      extend: { spacing: { ribbon: '0.3rem' }, colors: ({ colors }: any) => ({ ribbon: colors.red[500] }) },
    },
  }),
)

export type { Config, Shade }
export default ribbon
