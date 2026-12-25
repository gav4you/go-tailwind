// Settings that few projects have: files named as on Windows, a function in
// darkMode, a list of screens for the container, default values for only the
// elements that need them, a list as the path of a theme value, variants that come
// before others, a plugin that is an async function, and one that reads the content.
const plugin = require('tailwindcss/plugin')

module.exports = {
  content: ['.\\*.html'],
  darkMode: ['variant', () => ['@media not print { .dark & }', '&:is([data-theme="dark"] *)']],
  corePlugins: { preflight: false },
  experimental: { optimizeUniversalDefaults: true },
  theme: {
    container: {
      center: true,
      screens: ['1200px', '640px'],
      padding: { DEFAULT: '1rem', '1200px': '4rem' },
    },
    extend: {
      margin: ({ theme }) => ({ list: theme(['spacing', '1.5']), other: theme(['spacing', '1/2'], '50%') }),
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
    plugin(({ addComponents, config, theme }) => {
      const { relative, files, extract, transform } = config('content')
      addComponents({
        '.about': {
          '--content': JSON.stringify([relative, files, extract, transform, config('safelist'), config('blocklist')]),
          '--sections': Object.keys(theme('')).length,
        },
      })
    }),
  ],
}
