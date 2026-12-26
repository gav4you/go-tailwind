// Settings that few projects have: files named as on Windows, a function in
// darkMode, a list of screens for the container, default values for only the
// elements that need them, a list as the path of a theme value, variants that come
// before others, a plugin that is an async function, one that reads the content, ones that
// give functions where Tailwind expects styles or values, and promises in the list of
// plugins, for which Tailwind doesn't wait.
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
    import('./later.mjs'),
    (async () => plugin(({ addUtilities }) => addUtilities({ '.later': { color: 'red' } })))(),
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
    plugin(({ addBase, addComponents, addUtilities, addVariant, theme }) => {
      const base = (theme) => ({ html: { '--called-with': JSON.stringify([theme, typeof theme]) } })
      addBase(base)
      addBase([{ body: { margin: theme('spacing.1') } }, (...args) => ({ body: { '--arguments': JSON.stringify(args) } }), () => []])
      addComponents(() => [{ '.always, .there': { color: 'red' } }, [{ '@media print': { '.printed': { color: 'black' } } }]], { respectImportant: true })
      addUtilities(() => ({ '.also': { '&:hover': { top: 0 }, bottom: 0 } }))
      let message
      try {
        addVariant('broken', 'hover')
      } catch (e) {
        message = [e.name, e.message, e instanceof Error, `${e}`]
      }
      addUtilities({ '.caught': { content: JSON.stringify(message) }, '.source': { content: (x) => x + 1 } })
    }),
  ],
}
