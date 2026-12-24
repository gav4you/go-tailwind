// Exports the styles of @tailwindcss/typography 0.5.20 (src/styles.js), which
// it computes from Tailwind 3's colours, as data for the Go port of the
// plugin.
// Run: cd reference && node export-typography.cjs
//   writes ../tailwind/typography.json
const fs = require('fs'), path = require('path'), assert = require('assert')
const pinned = require('./package.json').dependencies
for (const name of ['tailwindcss', '@tailwindcss/typography']) {
  if (require(name + '/package.json').version !== pinned[name]) throw new Error('run npm ci first')
}
const styles = require('@tailwindcss/typography/src/styles.js')
const json = JSON.stringify(styles, null, 1)
assert.deepStrictEqual(JSON.parse(json), styles) // there is nothing in it that JSON leaves out
const out = path.join(__dirname, '..', 'tailwind', 'typography.json')
fs.writeFileSync(out, json + '\n')
console.log(path.relative(process.cwd(), out), json.length + 1, 'bytes,', Object.keys(styles).length, 'sizes and colours')
