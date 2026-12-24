// testdata/config/plugin-api/tailwind.config.js:30: the plugin gives other CSS for nth-[&>p]/a:space-x-1, nth-[&>p]:space-x-1, nth-[&>p]/a:underline and another one
// What a plugin can call, with functions that need an engine.
const plugin = require('tailwindcss/plugin')

module.exports = {
  content: ['./index.html'],
  corePlugins: { float: false },
  theme: { extend: { tabSize: { 1: '1', 2: '2' }, supports: { grid: 'display: grid' } } },
  plugins: [
    plugin(
      ({ addComponents, matchComponents, theme }) => {
        addComponents([
          {
            '.btn-sm': {
              padding: '0.25rem',
              '&:hover:not(:disabled)': { opacity: '0.8' },
              '@media (min-width: 1024px)': { padding: 'calc(0.25rem * 1.5)' },
            },
            '.btn-x\\/l': {
              padding: '2rem',
              '&:hover:not(:disabled)': { opacity: '0.8' },
              '@media (min-width: 1024px)': { padding: 'calc(2rem * 1.5)' },
            },
          },
          {
            '.btn': {
              fontWeight: 600,
              WebkitAppearance: 'none',
              '--tw-x': 0,
              msFlex: 1,
              color: ['black', 'canvastext'],
            },
          },
        ])
        addComponents(
          { '.no-variants': { order: 2, content: '":none"' } },
          { respectPrefix: false },
        )
        matchComponents(
          {
            'btn-tone': (value, { modifier }) => modifier
              ? { background: value, '--tone': modifier }
              : { background: value },
          },
          { values: theme('buttonTones'), modifiers: { soft: '30%', any: 'x' } },
        )
      },
      { theme: { buttonTones: { plain: '#eee', loud: '#e11', mild: '#adf' } } },
    ),
    ({ addBase, addDefaults, addUtilities, addVariant, matchUtilities, matchVariant, theme }) => {
      addBase({
        h1: { fontSize: '1.5rem' },
        '@font-face': [
          { fontFamily: 'A', src: 'url(a.woff2)' },
          { fontFamily: 'B', src: 'url(b.woff2)' },
        ],
      })
      addUtilities({
        '.drag-auto': { '-webkit-user-drag': 'auto' },
        '.drag-none': { '-webkit-user-drag': 'none' },
      })
      addUtilities([
        { '.stack > * + *': { marginTop: '1em' } },
        { '@supports (display: grid)': { '.grid-if': { display: 'grid' } } },
      ])
      matchUtilities(
        {
          tab: (value) => ({ tabSize: value, MozTabSize: value }),
          'fade-out': (value) => [
            { '@keyframes fade-out': { to: { opacity: value } } },
            { animation: 'fade-out 1s' },
          ],
        },
        { values: theme('tabSize'), type: ['number', 'any'] },
      )
      matchUtilities(
        { inset2: (value) => ({ top: value, bottom: value }) },
        { values: theme('spacing'), supportsNegativeValues: true },
      )
      addDefaults('glow', { '--glow': '0 0 #0000' })
      addVariant('hocus', ['&:hover', '&:focus-visible'])
      addVariant('is-open', '&[data-state="open"]')
      addVariant('is-closed', '&[data-state="closed"]')
      addVariant('wide', '@media (min-width: 90rem)')
      addVariant('both', [
        '@media print',
        '@supports (color: red) { &:first-child }',
      ])
      addVariant(
        'renamed',
        ({ modifySelectors, separator }) => {
          modifySelectors(({ className, selector }) => `.renamed${'\\' + separator}${className.replace(/[/.]/g, '\\$&')}:only-child`)
        },
      )
      matchVariant(
        'nth',
        (value, { modifier }) => modifier
          ? `&:nth-child(${value} of .${modifier})`
          : `&:nth-child(${value})`,
        {
          values: { 3: '3', odd: '2n+1' },
          sort: (a, z) => (a.value < z.value ? -1 : a.value > z.value ? 1 : 0),
        },
      )
      matchVariant(
        'min-h',
        (value) => `@media (min-height: ${value})`,
        {
          values: { low: '20rem', high: '50rem' },
          sort: (a, b) => parseInt(a.value) - parseInt(b.value),
        },
      )
    },
    { handler: ({ addUtilities }) => addUtilities({ '.from-object': { all: 'unset' } }), config: { theme: { extend: { colors: { late: 'hsl(200 50% 50%)' } } } } },
  ],
}
