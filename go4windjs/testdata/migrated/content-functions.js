// tailwind.config.js:15: go4wind can't use content.transform, so it is left out
// tailwind.config.js:16: go4wind can't use content.extract, so it is left out
// Extractors and transforms written as functions, content built in the config,
// and content relative to the config file.
const { readdirSync } = require('fs')

module.exports = {
  content: {
    relative: true,
    files: [
      ...readdirSync(__dirname, { withFileTypes: true }).filter((entry) => entry.isDirectory()).map((dir) => `./${dir.name}/**/*.{md,html,haml}`),
      '!./docs/skip*.md',
      { raw: '<b class="font-black">', extension: 'html' },
      { raw: 'title: underline' },
    ],
  },
  safelist: ['p-px', { pattern: new RegExp(`^bg-(${['red', 'blue'].join('|')})-[12]00$`), variants: ['hover'] }],
  blocklist: ['m-1'],
}
