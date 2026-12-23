// Plugins that work with PostCSS's nodes instead of objects.
const plugin = require('tailwindcss/plugin')
const postcss = require('postcss')
const selectorOf = (rule) => rule.selectors.map((s) => s.trim())

module.exports = {
  content: ['./index.html'],
  plugins: [
    plugin(({ addVariant, addUtilities, addComponents, addBase, e, postcss: api }) => {
      addVariant('supports-hover', ({ container, separator }) => {
        const media = postcss.atRule({ name: 'media', params: '(hover: hover)' })
        media.append(container.nodes)
        container.append(media)
        media.walkRules((rule) => {
          rule.selector = `.${e(`supports-hover${separator}${rule.selector.slice(1).replace(/\\/g, '')}`)}:hover`
        })
      })
      addVariant('important2', ({ container }) => {
        container.walkRules((rule) => {
          rule.selector = `.important2\\:${rule.selector.slice(1)}`
          rule.walkDecls((decl) => { decl.important = true })
        })
      })
      addVariant('doubled', ({ container }) => {
        container.walkRules((rule) => {
          const copy = rule.clone({ selector: `.doubled\\:${rule.selector.slice(1)}::before` })
          copy.prepend(postcss.decl({ prop: 'content', value: '""' }))
          rule.replaceWith(copy)
        })
      })
      addVariant('logged', ({ container }) => {
        container.walkDecls(/^margin/, (decl) => { decl.cloneBefore({ prop: '--was-' + decl.prop }); decl.value = `calc(${decl.value} * 2)` })
        container.each((node, i) => { if (node.type === 'rule') node.selectors = selectorOf(node).map((s) => `.logged\\:${s.slice(1)}:nth-child(${i + 1})`) })
      })

      const rule = postcss.rule({ selector: '.made' })
      rule.append({ prop: 'color', value: 'red' }, postcss.comment({ text: 'made of nodes' }))
      rule.append('display: block; margin: 0 auto')
      rule.insertBefore(rule.first, { prop: 'order', value: '-1' })
      rule.last.after(postcss.decl({ prop: 'z-index', value: '1', important: true }))
      addUtilities(rule)

      const root = postcss.parse('.parsed { top: 0; &:hover { top: 1px } }\n@media print { .parsed { top: 2px } .also { left: 0 } }')
      root.walkAtRules('media', (at) => { at.params = 'screen and ' + (at.nodes.length > 1 ? '(color)' : '(monochrome)') })
      root.walkRules('.also', (r) => { r.nodes.forEach((d) => { d.prop = 'right' }) })
      root.walkRules((r) => { if (r.some((d) => d.value === '1px')) r.each((d) => { if (d.value === '1px') d.remove() }) })
      addComponents(root.nodes)
      const names = []
      root.walk((node) => { names.push(node.type + (node.parent === root ? '!' : '') + root.index(node.parent.type === 'root' ? node : node.parent)) })
      addBase({ ':root': { '--nodes': JSON.stringify(names.join(' ')), '--text': JSON.stringify(rule.toString().length + ':' + rule.nodes.length + typeof api) } })
    }),
    // Whole stylesheets, which are not split into utilities.
    ({ addBase }) => addBase(postcss.parse('/* sheet */\n.sheet { color: red; &:hover { color: blue } }\n@media print { h1 { --x:  1; } }\n@font-face { font-family: A; src: url(a.woff) }')),
    ({ addComponents }) => addComponents([postcss.parse('.unused { @apply flex; }\n\n.unused { top: 0 !important }'), { '.object': { top: '1px' } }, postcss.comment({ text: 'note' })]),
  ],
}
