// Tailwind's base styles for a part of the page only, as packages for that do it: a plugin
// reads the file that has them, and changes its rules and the lists of their nodes.
const fs = require('fs')
const postcss = require('postcss')
const plugin = require('tailwindcss/plugin')

const file = require.resolve('tailwindcss/lib/css/preflight.css')
const isRoot = (selector) => ['html', ':host', 'body'].includes(selector)

const scopedBase = plugin.withOptions(({ scope, without = [], change = (decl) => decl }) => ({ addBase }) => {
  const root = postcss.parse(fs.readFileSync(file, 'utf8')), { nodes } = root
  nodes.filter((node) => node instanceof postcss.Comment).forEach((node) => node.remove())
  root.walkRules((rule) => {
    rule.selectors = [...new Set(rule.selectors.map((s) => (isRoot(s) ? scope : `${scope} ${s}`)))]
    rule.nodes = rule.nodes.filter((node) => node.type === 'decl' && !without.includes(node.prop)).flatMap((decl) => change(decl) ?? [])
  })
  for (const rule of [...nodes]) if (!rule.nodes.length) rule.remove()
  addBase(nodes) // which is still the list that the stylesheet has
})

module.exports = {
  content: ['./index.html'],
  corePlugins: { preflight: false },
  plugins: [
    scopedBase({ scope: '.app', without: ['tab-size', '-moz-tab-size'] }),
    scopedBase({
      scope: ':is(.page, .print)',
      without: ['font-family', 'color'],
      change: (decl) => {
        if (decl.prop === 'padding') return [new postcss.Comment({ text: decl.toString() }), decl]
        if (decl.prop === 'margin') return postcss.decl({ prop: 'margin-block', value: decl.value, important: true })
        return decl.value === 'inherit' ? null : decl
      },
    }),
    ({ addVariant, addComponents }) => {
      addVariant('starting', ({ container }) => {
        container.nodes = [new postcss.AtRule({ name: 'starting-style', params: '', nodes: container.nodes })]
        container.walkRules((rule) => { rule.selector = `.starting\\:${rule.selector.slice(1)}` })
      })
      const parts = ['top', 'bottom'].map((side) => postcss.decl({ prop: `margin-${side}`, value: '1rem' }))
      const card = new postcss.Rule({ selector: '.card', nodes: parts })
      parts[0].value = '2rem' // the rule has taken it over
      addComponents([card, postcss.rule({ selector: '.card-body', nodes: card.nodes })])
    },
  ],
}
