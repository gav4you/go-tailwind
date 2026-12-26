// Extractors and transforms written as functions, content built in the config,
// and content relative to the config file.
const { readdirSync } = require('fs')
const words = (content) => content.match(/[\w-/:[\]#.]+/g) || []
const classes = new Function("const comma = ','; return (code) => code.split(comma)")()

module.exports = {
  content: {
    relative: true,
    files: [
      ...readdirSync(__dirname, { withFileTypes: true }).filter((entry) => entry.isDirectory()).map((dir) => `./${dir.name}/**/*.{md,html,haml}`),
      '!./docs/skip*.md',
      { raw: '<b class="font-black">', extension: 'html' },
      { raw: 'title: underline' },
    ],
    transform: { md: (text) => text.replace(/`([^`]*)`/g, (_, code) => classes(code).map((c) => `class="${c.trim()}"`).join('\n')).toLowerCase() },
    extract: {
      haml: (content) => words(content).flatMap((word) => word.split('.')).filter(Boolean),
      *DEFAULT(content) {
        yield* [...words(content), 'from-default-extractor']
        yield 'italic'
      },
    },
  },
  safelist: ['p-px', { pattern: new RegExp(`^bg-(${['red', 'blue'].join('|')})-[12]00$`), variants: ['hover'] }],
  blocklist: ['m-1'],
}
