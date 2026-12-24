// Icons and design tokens that a config and its plugins read from files.
const fs = require('fs')
const path = require('path')
const read = (name) => fs.readFileSync(path.join(__dirname, 'tokens', name), 'utf8')

module.exports = {
  content: ['index.html'],
  corePlugins: { preflight: false },
  plugins: [require('./folder'), require('shape-icons')({ sets: ['basic'] }), require('shape-icons')({ prefix: 'any' })],
  theme: {
    extend: {
      textColor: JSON.parse(read('colors.json')),
      padding: Object.fromEntries([...read('space.css').matchAll(/--space-(\w+):\s*([^;]+);/g)].map(([, name, value]) => [name, value])),
    },
  },
}
