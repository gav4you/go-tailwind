import type { Config } from 'tailwindcss'
import type { PluginAPI } from 'tailwindcss/types/config'
import svgToDataUri from 'mini-svg-data-uri'
import plugin from 'tailwindcss/plugin'

const { default: flattenColorPalette } = require('tailwindcss/lib/util/flattenColorPalette')

const config: Config = {
  content: ['./index.html'],
  corePlugins: { preflight: false },
  theme: {
    colors: { white: '#fff', black: '#000000ff', red: { DEFAULT: '#F00F', soft: '#ff634780', odd: '#ff00' }, page: 'var(--page)' },
    extend: {
      backgroundImage: {
        dots: `url("${svgToDataUri(`
          <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" width="16" height="16">
            <circle fill="#008080" stroke='#d2b48cff' cx="8" cy="8" r="1.6"/><!-- #808080x #808080. -->
          </svg>
        `)}")`,
        text: `url("${svgToDataUri('\uFEFF<svg><title>Größe & 100% (ok) ~*! 日本 😀 [a] {b} \\ ^ | ` ; , ? @ $ +</title></svg>')}")`,
        set: `image-set("${svgToDataUri.toSrcset('<svg viewBox="0 0 1 1"/>')}" 1x)`,
      },
    },
  },
  plugins: [
    colorVariables,
    plugin(({ matchUtilities, theme }) => {
      matchUtilities(
        {
          'bg-grid': (value: string) => ({
            backgroundImage: `url("${svgToDataUri(
              `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32" fill="none" stroke="${value}"><path d="M0 .5H31.5V32"/></svg>`
            )}")`,
          }),
        },
        { values: flattenColorPalette(theme('backgroundColor')), type: 'color' }
      )
    }),
  ],
}

// Declared below its use, and typed.
function colorVariables({ addBase, theme }: PluginAPI) {
  const { DEFAULT: red, ...others } = theme('colors.red') as Record<string, string>
  addBase({ ':root': { '--red': red, '--red-soft': others.soft } })
}

export default config
