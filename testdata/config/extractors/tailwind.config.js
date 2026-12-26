// Functions that read the content: which words of a line can be classes, and
// what is changed in a file before.
const { defaultExtractor } = require('tailwindcss/lib/lib/defaultExtractor')

const usual = defaultExtractor({ tailwindConfig: { separator: ':', prefix: '' } })

module.exports = {
  content: {
    files: ['./src/*.*', { raw: 'm-[3px] `m-[4px]`', extension: 'md' }, { raw: 'p-[5px] `p-[6px]`' }],
    extract: {
      // only what is in backticks
      md: (content) => (content.match(/`[^`]*`/g) ?? []).flatMap((code) => code.slice(1, -1).split(' ')),
      json: (line) => (line.trim() ? Object.values(JSON.parse(line)).flat() : []),
      pug: (line) => [...usual(line), ...line.split(/[\s.#]+/)],
    },
    transform: {
      html: (content) => content.replace(/<!--.*?-->/gs, ''),
      svelte(content) {
        return content.replace(/(?:^|\s)class:/g, ' ').replaceAll('gap-', 'gap-x-')
      },
    },
  },
  corePlugins: { preflight: false },
  plugins: [
    ({ config, addUtilities }) => {
      const { extract, transform } = config('content')
      addUtilities({
        '.seen': { '--extract': Object.keys(extract).join(' '), '--same': String(extract.md === config('content.extract.md')) },
        '.called': { '--md': extract.md('a `b c`').join('+'), '--html': transform.html('x<!-- y\nz -->x') },
      })
    },
  ],
}
