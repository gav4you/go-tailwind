// testdata/config/content-functions/tailwind.config.js:15: gotw can't use content.transform, so it is left out
// testdata/config/content-functions/tailwind.config.js:16: gotw can't use content.extract, so it is left out
// Extractors and transforms written as functions, content built in the config,
// and content relative to the config file.

module.exports = {
  content: {
    relative: true,
    files: [
      './docs/**/*.{md,html,haml}', './views/**/*.{md,html,haml}',
      '!./docs/skip*.md',
      { raw: '<b class="font-black">', extension: 'html' },
      { raw: 'title: underline' },
    ],
  },
  safelist: ['p-px', { pattern: new RegExp(`^bg-(${['red', 'blue'].join('|')})-[12]00$`), variants: ['hover'] }],
  blocklist: ['m-1'],
}
