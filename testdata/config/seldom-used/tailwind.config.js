// Settings that few projects have: a function in darkMode, a list of screens
// for the container, default values for only the elements that need them,
// variants that come before others, and a plugin that is an async function.
const plugin = require('tailwindcss/plugin')

module.exports = {
  content: ['./index.html'],
  darkMode: ['variant', () => ['@media not print { .dark & }', '&:is([data-theme="dark"] *)']],
  corePlugins: { preflight: false },
  experimental: { optimizeUniversalDefaults: true },
  theme: {
    container: {
      center: true,
      screens: ['1200px', '640px'],
      padding: { DEFAULT: '1rem', '1200px': '4rem' },
    },
  },
  plugins: [
    plugin(({ addVariant, matchVariant }) => {
      addVariant('hocus', ['&:hover', '&:focus'])
      addVariant('inverted', '@media (inverted-colors: inverted)', { before: 'hocus' })
      addVariant('quiet', () => '&:where(.quiet *)', { before: ['hocus', 'hover'] })
      matchVariant('themed', (value) => (value === null ? '.themed &' : `.themed-${value} &`), {
        values: { DEFAULT: null, night: 'night' },
        before: 'inverted',
      })
    }),
    plugin.withOptions(({ name }) => async ({ addComponents, theme }) => {
      addComponents({ [`.${name}`]: { color: theme('colors.sky.500'), '&:hover': { color: 'black' } } })
    })({ name: 'notice' }),
  ],
}
