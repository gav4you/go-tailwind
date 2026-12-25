// Plugins from npm (testdata/node_modules has three, and go4wind has two of these),
// options that are functions, and Tailwind's own helpers.
const plugin = require('tailwindcss/plugin')
const resolveConfig = require('tailwindcss/resolveConfig')
const { default: flattenColorPalette } = require('tailwindcss/lib/util/flattenColorPalette')
const { parseColor } = require('tailwindcss/lib/util/color')
const toColorValue = require('tailwindcss/lib/util/toColorValue').default
const svgToDataUri = require('mini-svg-data-uri')

const base = { content: [], theme: { extend: { colors: { deep: { sea: { DEFAULT: '#013', 50: '#cde' } } }, spacing: { 128: '32rem' } } } }
const full = resolveConfig(base)

const channels = Object.entries(flattenColorPalette(full.theme.colors.deep))
  .map(([name, value]) => [name, parseColor(value).color.join(' ')])

module.exports = {
  presets: [base],
  content: ['./index.html'],
  prefix: 'x-',
  theme: {
    extend: {
      keyframes: (utils) => ({
        slide: { from: { transform: `translateX(${utils.theme('spacing.128')})` }, to: { transform: 'none' } },
      }),
      animation: { slide: 'slide 1s ease-in' },
      animationDelay: { long: `${Object.keys(full.theme.spacing).length}ms` },
      containers: { card: '23.5rem' },
      backgroundImage: { dot: `url("${svgToDataUri('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 4 4"><circle cx="2" cy="2" r="1" fill="#013"/></svg>')}")` },
      typography: ({ theme }) => ({
        DEFAULT: { css: { maxWidth: '70ch', a: { color: theme('colors.deep.sea.DEFAULT'), '&:hover': { color: toColorValue(({ opacityValue }) => `rgb(0 0 0 / ${opacityValue ?? 1})`) } } } },
      }),
    },
  },
  plugins: [
    require('tailwindcss-animate'),
    require('@tailwindcss/container-queries'),
    // tailwindcss-view-transitions 0.1.1 (MIT)
    ({ addBase, addUtilities, matchUtilities }) => {
      matchUtilities({ 'vt-name': (value) => ({ viewTransitionName: value }) })
      addUtilities([{ '.vt-name-none': { 'view-transition-name': 'none' } }])
      addBase({
        '@media (prefers-reduced-motion)': {
          '::view-transition-group(*),::view-transition-old(*),::view-transition-new(*)': {
            animation: 'none !important',
          },
        },
        '::view-transition-old(root),::view-transition-new(root)': {
          animation: 'none',
        },
        '::view-transition-old(main)': { animationDuration: '0.2s' },
        '::view-transition-new(main)': { 'mix-blend-mode': 'normal' },
      })
    },
    require('@tailwindcss/forms')({ strategy: 'class' }),
    require('@tailwindcss/typography')({ className: 'article' }),
    plugin(({ addBase }) => addBase({ ':root': Object.fromEntries(channels.map(([k, v]) => [`--deep-${k}`, v])) })),
  ],
}
