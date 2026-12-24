const plugin = require('tailwindcss/plugin')
const { default: flattenColorPalette } = require('tailwindcss/lib/util/flattenColorPalette')

const stack = plugin.withOptions(
  function ({ name = 'stack', gap } = {}) {
    return function ({ addComponents, theme }) {
      addComponents({ [`.${name}`]: { display: 'flex', flexDirection: 'column', gap: gap ?? theme('spacing.4') } })
    }
  },
  (options) => ({ theme: { extend: { spacing: { stack: options?.gap || '9px' } } } })
)

module.exports = {
  content: ['./index.html'],
  mine: { nested: { value: '12px' }, list: ['a', 'b'] },
  theme: {
    tabSize: { 1: '1', 2: '2', 4: '4', DEFAULT: '8' },
    extend: {
      textShadow: { sm: '0 1px 2px var(--tw-shadow-color)', DEFAULT: '0 2px 4px var(--tw-shadow-color)' },
    },
  },
  plugins: [
    plugin(function ({ addBase, addComponents, addUtilities, theme, config, e, prefix, corePlugins }) {
      addBase({
        h1: { fontSize: theme('fontSize.2xl'), fontFamily: theme('fontFamily.sans') },
        'h2, h3': { fontWeight: theme('fontWeight.bold', '600'), margin: config('mine.nested.value'), lineHeight: 1.5 },
        '@font-face': { fontFamily: 'Demo', src: ['url(a.woff2)', 'url(b.woff)'] },
        ':root': { '--x': 0, '--Y': theme('colors.gray.500'), color: corePlugins('float') ? 'red' : 'blue' },
      })
      addComponents([
        {
          '.btn': {
            padding: '.5rem 1rem',
            borderRadius: 4,
            fontWeight: 600,
            '&:hover': { opacity: 0.8 },
            '&-large': { padding: 16 },
            '.icon &': { color: 'red' },
            '@media (min-width: 640px)': { padding: '1rem' },
            '> svg': { width: '1em' },
          },
        },
        { [prefix('.card')]: { '@apply rounded-lg shadow': {}, color: theme('colors.red.500') } },
        null ?? { '.btn-blue': { backgroundColor: theme('colors.blue.500'), '&:hover': { backgroundColor: theme('colors.blue.700') } } },
      ])
      addUtilities({
        '.content-auto': { 'content-visibility': 'auto' },
        '.flex-fallback': { display: ['-webkit-box', 'flex'] },
        [`.${e('w-1/7')}`]: { width: '14.28%' },
        '.scroll-hide': { '&::-webkit-scrollbar': { display: 'none' }, 'scrollbar-width': 'none', skipped: undefined, alsoSkipped: null },
        '.imp': { color: 'red !important' },
        '@supports (display: grid)': { '.grid-only': { display: 'grid' } },
        '.multi-a, .multi-b': { zoom: 1 },
      }, ['responsive'])
      addUtilities({ '.no-important': { top: 0 } }, { respectImportant: false, respectPrefix: false })
    }),
    plugin(({ matchUtilities, matchComponents, theme }) => {
      matchUtilities({ tab: (value) => ({ tabSize: value }) }, { values: theme('tabSize') })
      matchUtilities(
        { 'text-shadow': (value, { modifier }) => ({ textShadow: value, ...(modifier === null ? {} : { '--mod': modifier }) }) },
        { values: theme('textShadow'), modifiers: { big: '10px' } }
      )
      matchUtilities(
        { 'bg-grid': (value) => ({ backgroundImage: `linear-gradient(${value} 1px, transparent 1px)` }) },
        { values: flattenColorPalette(theme('backgroundColor')), type: ['color', 'any'] }
      )
      matchUtilities({ nudge: (v) => [{ marginTop: v }, { paddingTop: v }] }, { values: { 1: '1px', 2: 2 }, supportsNegativeValues: true })
      matchComponents({ panel: (value) => ({ '--panel': value, '.title': { fontSize: value } }) }, { values: theme('spacing'), type: 'length' })
    }),
    plugin(function ({ addVariant, matchVariant, e }) {
      addVariant('optional', '&:optional')
      addVariant('hocus', ['&:hover', '&:focus'])
      addVariant('inverted-colors', '@media (inverted-colors: inverted)')
      addVariant('supports-grid', '@supports (display: grid) { &:hover }')
      addVariant('sidebar-open', ({ modifySelectors, separator }) => {
        modifySelectors(({ className }) => `.sidebar-open .${e(`sidebar-open${separator}${className}`)}`)
      })
      addVariant('fn', () => '.fn &')
      addVariant('fns', [() => ['& > a', '& > b'], '&:active'])
      matchVariant('nth', (value) => `&:nth-child(${value})`, { values: { 1: '1', 2: '2', DEFAULT: 'odd' } })
      matchVariant('min-h', (value) => `@media (min-height: ${value})`, {
        values: { tall: '800px', short: '400px' },
        sort: (a, z) => parseInt(a.value) - parseInt(z.value),
      })
      matchVariant('grp', (value, { modifier }) => modifier ? `:merge(.grp\\/${modifier})[data-x="${value}"] &` : `:merge(.grp)[data-x="${value}"] &`, { values: { on: 'on' } })
    }),
    plugin(() => {}, { theme: { extend: { spacing: { frompl: '11px' }, colors: ({ colors }) => ({ frompl: colors.lime[300] }) } } }),
    stack,
    stack({ name: 'pile', gap: '3px' }),
    require('./plugins/local'),
    { handler: ({ addUtilities }) => addUtilities({ '.from-object': { color: 'green' } }), config: { theme: { extend: { spacing: { obj: '1px' } } } } },
    process.env.NODE_ENV === 'unset' ? require('./does-not-exist') : false,
    // Tailwind passes over these.
    require('tailwindcss'), 'prettier-plugin-tailwindcss', '@tailwindcss/forms', ['@tailwindcss/typography', { className: 'text' }], [], {}, 1,
  ].concat(false),
}
