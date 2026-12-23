// A project with the package postcss: a variant's container has nodes of that
// package, and the config adds others that it makes itself.
const plugin = require('tailwindcss/plugin')
const postcss = require('postcss')

module.exports = {
  content: ['./index.html'],
  plugins: [
    plugin(({ addVariant, e }) => {
      addVariant('supports-grid', ({ container, separator }) => {
        const supports = postcss.atRule({ name: 'supports', params: '(display: grid)' })
        supports.append(container.nodes)
        container.append(supports)
        supports.walkRules((rule) => {
          rule.selector = `.${e(`supports-grid${separator}`)}${rule.selector.slice(1)}`
        })
      })
      addVariant('important', ({ container }) => {
        container.walkRules((rule) => {
          rule.selector = `.\\!${rule.selector.slice(1)}`
          rule.walkDecls((decl) => { decl.important = true })
        })
      })
    }),
    ({ addVariant, addUtilities, postcss: own }) => {
      addVariant('twice', ({ container, modifySelectors }) => {
        modifySelectors(({ className }) => `.twice\\:${className}`)
        const copies = container.nodes.map((n) => n.clone())
        copies.filter((n) => n.type === 'rule').forEach((n) => { n.selectors = n.selectors.map((s) => `.js ${s}`) })
        container.append(own.atRule({ name: 'media', params: 'print', nodes: [] }).append(copies))
        container.append(postcss.rule({ selector: '.after', nodes: [{ prop: 'order', value: '1' }] }))
      })
      addUtilities({ '.box': { width: '1px', '&:hover': { height: '2px' }, '@media print': { color: 'red' } } }, ['responsive'])
    },
  ],
}
