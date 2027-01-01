// Plugins that work on others: they call the function of a plugin, change its config, give it
// an API with functions of their own, and change selectors with postcss-selector-parser. Some
// of the others are from npm.
const plugin = require('tailwindcss/plugin')
const forms = require('@tailwindcss/forms')({ strategy: 'class' }), animate = require('tailwindcss-animate')
const ratio = require('@tailwindcss/aspect-ratio'), typography = require('@tailwindcss/typography')({ className: 'text' })
const rtl = require('tailwindcss-rtl')({ forms: 'class' })
const parser = require('postcss-selector-parser')
const pc = require('picocolors')

const start = Date.now()
const settings = { theme: { extend: { spacing: { gutter: '7px' } } } }
const gaps = plugin(({ matchUtilities, theme }) => {
  matchUtilities({ gutter: (value) => ({ 'column-gap': value }) }, { values: theme('spacing') })
}, settings)
settings.theme.extend.spacing.tight = '3px' // Tailwind reads it later

const cards = plugin.withOptions(
  ({ name = 'card' } = {}) => ({ addComponents, addVariant }) => {
    addComponents({
      [`.${name}`]: { padding: '1rem', '&:hover': { color: 'red' }, '> p': { margin: 0 } },
      [`.${name}-title, .${name} h2::before`]: { fontWeight: '700' },
    })
    addVariant(`in-${name}`, `.${name} &`)
  },
  () => ({ theme: { extend: { colors: { card: '#123456' } } } }),
)

/** The selector for the same elements inside a scope, and with less specificity. */
const scope = (name) => (selector) => parser((root) => root.each((one) => {
  const inside = parser.pseudo({ value: ':where' })
  const last = one.nodes.findIndex((node) => parser.isPseudoElement(node))
  const kept = last < 0 ? [] : one.nodes.slice(last)
  const moved = one.nodes.filter((node) => !kept.includes(node))
  inside.append(parser.selector())
  moved.forEach((node) => inside.first.append(node.clone()))
  one.removeAll()
  one.append(parser.className({ value: name }))
  one.append(parser.combinator({ value: ' ' }))
  one.append(inside)
  kept.forEach((node) => one.append(node))
})).processSync(selector)

const scoped = (name, inner) => plugin((api) => {
  const change = scope(name)
  inner.handler({
    ...api,
    addComponents: (styles) => api.addComponents(Object.fromEntries(Object.entries(styles).map(([selector, style]) => [change(selector), style]))),
    addVariant: (variant, ...rest) => api.addVariant(`${name}-${variant}`, ...rest),
  })
}, { ...inner.config, theme: { extend: { ...inner.config.theme.extend, zIndex: { [name]: '77' } } } })

/** The names of an object with something before them. */
const renamed = (o, before) => Object.fromEntries(Object.entries(o).map(([name, value]) => [before + name, value]))

module.exports = {
  content: ['./index.html'],
  plugins: [
    gaps,
    plugin((api) => {
      forms.handler(api)
      ratio.handler({ ...api, matchComponents: (makers, { values }) => api.matchComponents(renamed(makers, 'box-'), { values: { ...values, 20: '20' } }) })
    }, ratio.config),
    { ...animate, handler: (api) => animate.handler({ ...api, matchUtilities: (makers, options) => api.matchUtilities(renamed(makers, 'go-'), options) }) },
    plugin(({ addComponents, addVariant, prefix, e, theme }) => {
      const change = scope('page')
      typography.handler({
        prefix, e, theme,
        addVariant: (name, format) => addVariant(`${name}-inside`, format),
        addComponents: (all) => addComponents(all.map((styles) => Object.fromEntries(Object.entries(styles).map(([selector, style]) => [change(selector), style])))),
      })
    }, { theme: { typography: { DEFAULT: { css: { ...typography.config.theme.typography.base.css[0], maxWidth: '65ch' } } } } }),
    // It asks which core plugins there are
    plugin((api) => rtl.handler({ ...api, corePlugins: (name) => name !== 'float' && api.corePlugins(name), matchUtilities: (makers, options) => api.matchUtilities(renamed(makers, 'at-'), options) })),
    scoped('shop', cards({ name: 'tile' })),
    cards,
    plugin(({ addVariant }) => {
      addVariant('peer-open', ({ container, separator }) => {
        container.walkRules((rule) => {
          rule.selector = parser((root) => root.walkClasses((node) => {
            node.replaceWith(parser.className({ value: 'peer' }), parser.combinator({ value: '~' }), node.clone({ value: `peer-open${separator}${node.value}` }))
          })).processSync(rule.selector)
        })
      })
      addVariant('both', ({ container }) => {
        container.walkRules((rule) => { rule.selectors = [`.a .both\\:${rule.selector.slice(1)}`, `.b .both\\:${rule.selector.slice(1)}`] })
      })
    }),
  ],
}
console.log(pc.green('read'), `in ${Date.now() - start} ms`)
