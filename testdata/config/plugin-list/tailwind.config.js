// A plugin that calls the project's other plugins with functions of its own, as
// fluid-tailwind does, and a resolved config as a config.
const plugin = require('tailwindcss/plugin')
const resolveConfig = require('tailwindcss/resolveConfig')

const shared = plugin(
  ({ addUtilities, matchUtilities, theme }) => {
    addUtilities({ '.shared': { color: theme('colors.brand') } })
    matchUtilities({ tab: (value) => ({ 'tab-size': value }) }, { values: theme('tabSize') })
  },
  { theme: { tabSize: { 2: '2', 4: '4' } } },
)
const card = plugin.withOptions(
  ({ name = 'card' } = {}) => ({ addComponents }) => addComponents({ [`.${name}`]: { padding: '1rem' } }),
  () => ({ theme: { extend: { spacing: { card: '17px' } } } }),
)
const plain = ({ addUtilities }) => addUtilities([{ '.plain': { float: 'left' } }])

const before = (styles) => Object.fromEntries(Object.entries(styles).map(([name, value]) => [name.replace(/^\./, '.x-'), value]))
let busy = false
const again = plugin((api) => {
  if (busy) return // it is in the list too
  busy = true
  const { config, addUtilities, addComponents, matchUtilities } = api
  const own = {
    ...api,
    addUtilities: (styles) => addUtilities([styles].flat().map(before)),
    addComponents: (styles) => addComponents(before(styles)),
    matchUtilities: (functions, options) =>
      matchUtilities(Object.fromEntries(Object.entries(functions).map(([name, f]) => ['x-' + name, f])), options),
  }
  const list = config('plugins')
  for (const entry of list) {
    if (!entry) continue
    if (entry.__isOptionsFunction) entry().handler(own)
    else if (typeof entry === 'function') entry(own)
    else entry.handler(own)
  }
  addUtilities({
    '.list': {
      '--kinds': list.map((entry) => typeof entry).join(' '),
      '--same': [config().plugins === list, list.includes(plain), list.includes(shared), list.includes(card)].join(' '),
      '--keys': Object.keys(config()).join(' '),
      '--presets': String(config('presets').length),
    },
  })
  busy = false
})

const base = resolveConfig({
  presets: [{ theme: { extend: { colors: { brand: '#123456' } } }, plugins: [shared, false] }],
  plugins: [card, card({ name: 'panel' })],
})

module.exports = {
  ...base,
  presets: [],
  content: ['./index.html'],
  corePlugins: ['padding'],
  plugins: [...base.plugins, plain, again],
}
