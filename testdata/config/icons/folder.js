// A plugin that makes a class for each SVG file in a folder.
const plugin = require('tailwindcss/plugin')
const { readdirSync, readFileSync, statSync } = require('node:fs')
const { basename, extname, join, relative, sep } = require('node:path')

module.exports = plugin(function ({ matchComponents, theme }) {
  const root = join(__dirname, 'svg')
  const values = {}
  for (const kind of readdirSync(root, { withFileTypes: true })) {
    if (!kind.isDirectory()) continue
    for (const file of readdirSync(join(root, kind.name))) {
      const full = join(root, kind.name, file)
      if (extname(file) !== '.svg' || !statSync(full).isFile()) continue
      values[basename(file, '.svg') + (kind.name === 'solid' ? '-solid' : '')] = { full, from: relative(__dirname, full).split(sep) }
    }
  }
  matchComponents(
    {
      own: ({ full, from }) => {
        const svg = encodeURIComponent(readFileSync(full).toString().replace(/\r?\n|\r/g, ''))
        return {
          '--from': JSON.stringify(from),
          mask: `url("data:image/svg+xml;utf8,${svg}")`,
          width: theme(from.includes('solid') ? 'spacing.5' : 'spacing.6'),
        }
      },
      base64: ({ full }) => ({ background: `url(data:image/svg+xml;base64,${readFileSync(full, { encoding: 'base64' })})` }),
    },
    { values }
  )
})
