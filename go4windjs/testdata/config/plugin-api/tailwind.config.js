// What a plugin can call, with functions that need an engine.
const plugin = require('tailwindcss/plugin')

const buttons = plugin.withOptions(
  ({ className = 'btn', sizes = {} } = {}) =>
    ({ addComponents, matchComponents, theme, config, e, corePlugins }) => {
      const rules = {}
      for (const [name, padding] of Object.entries(sizes)) {
        rules[`.${e(`${className}-${name}`)}`] = {
          padding,
          '&:hover:not(:disabled)': { opacity: theme('opacity.80', '1') },
          [`@media (min-width: ${theme('screens.lg')})`]: { padding: `calc(${padding} * 1.5)` },
        }
      }
      addComponents([rules, { [`.${className}`]: { fontWeight: 600, WebkitAppearance: 'none', '--tw-x': 0, msFlex: 1, color: ['black', 'canvastext'] } }])
      addComponents({ '.no-variants': { order: corePlugins('float') ? 1 : 2, content: `"${config('separator')}${config('no.such', 'none')}"` } }, { respectPrefix: false })
      matchComponents({ [`${className}-tone`]: (value, { modifier }) => ({ background: value, ...(modifier ? { '--tone': modifier } : null) }) }, { values: theme('buttonTones'), modifiers: { soft: '30%', any: 'x' } })
    },
  (options = {}) => ({ theme: { buttonTones: { plain: '#eee', loud: '#e11', ...options.tones } } }),
)

const pseudo = ['open', 'closed']

module.exports = {
  content: ['./index.html'],
  corePlugins: { float: false },
  theme: { extend: { tabSize: { 1: '1', 2: '2' }, supports: { grid: 'display: grid' } } },
  plugins: [
    buttons({ sizes: { sm: '0.25rem', 'x/l': '2rem' }, tones: { mild: '#adf' } }),
    plugin(({ addUtilities, matchUtilities, addVariant, matchVariant, addDefaults, addBase, theme, variants }) => {
      addBase({ h1: { fontSize: theme('fontSize.2xl') }, '@font-face': [{ fontFamily: 'A', src: 'url(a.woff2)' }, { fontFamily: 'B', src: 'url(b.woff2)' }] })
      addUtilities(Object.fromEntries(['auto', 'none'].map((v) => [`.drag-${v}`, { '-webkit-user-drag': v }])), variants('drag'))
      addUtilities([{ '.stack > * + *': { marginTop: '1em' } }, { '@supports (display: grid)': { '.grid-if': { display: 'grid' } } }])
      matchUtilities({
        tab: (value) => ({ tabSize: value, MozTabSize: value }),
        'fade-out': (value) => [{ '@keyframes fade-out': { to: { opacity: value } } }, { animation: 'fade-out 1s' }],
      }, { values: theme('tabSize'), type: ['number', 'any'] })
      matchUtilities({ inset2: (value) => ({ top: value, bottom: value }) }, { values: theme('spacing'), supportsNegativeValues: true })
      addDefaults('glow', { '--glow': '0 0 #0000' })
      addVariant('hocus', ['&:hover', '&:focus-visible'])
      pseudo.forEach((state) => addVariant(`is-${state}`, `&[data-state="${state}"]`))
      addVariant('wide', () => '@media (min-width: 90rem)')
      addVariant('both', ['@media print', '@supports (color: red) { &:first-child }'])
      addVariant('renamed', ({ modifySelectors, separator }) => {
        modifySelectors(({ className, selector }) => `.renamed${'\\' + separator}${className.replace(/[/.]/g, '\\$&')}:only-child`)
      })
      matchVariant('nth', (value, { modifier }) => `&:nth-child(${value}${modifier ? ` of .${modifier}` : ''})`, {
        values: { odd: '2n+1', 3: '3' },
        sort: (a, b) => String(a.value).localeCompare(String(b.value), 'da'),
      })
      matchVariant('min-h', (value) => `@media (min-height: ${value})`, { values: { low: '20rem', high: '50rem' }, sort: (a, b) => parseInt(a.value) - parseInt(b.value) })
    }),
    { handler: ({ addUtilities }) => addUtilities({ '.from-object': { all: 'unset' } }), config: { theme: { extend: { colors: { late: 'hsl(200 50% 50%)' } } } } },
  ],
}
