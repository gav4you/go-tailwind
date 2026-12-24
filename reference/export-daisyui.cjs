// Exports the styles and themes of daisyUI 4.12.24 as data for the Go port of
// the plugin. The styles that its option prefix changes are written with marks:
// § is where the prefix goes in a class name, ¶ where it goes in an attribute
// selector, which has it unescaped.
// Run: cd reference && node export-daisyui.cjs
//   writes ../tailwind/daisyui/*.json
const fs = require('fs'), path = require('path'), assert = require('assert')
const { version } = require('daisyui/package.json')
if (version !== '4.12.24') throw new Error('need daisyui 4.12.24')
const postcss = require('postcss'), postcssJs = require('postcss-js')
const addPrefix = require('daisyui/src/lib/addPrefix')

const css = (styles) => postcss().process(styles, { parser: postcssJs, from: undefined }).css
const prefixed = (styles, prefix) => postcssJs.sync(addPrefix({ prefix }))(styles)
const withPrefix = (json, inClass, inAttribute) => JSON.parse(json.replaceAll('§', inClass).replaceAll('¶', inAttribute))

const dir = path.join(__dirname, '..', 'tailwind', 'daisyui')
fs.mkdirSync(dir, { recursive: true })
function write(name, object) {
  const json = '{\n' + Object.entries(object).map(([k, v]) => JSON.stringify(k) + ':' + JSON.stringify(v)).join(',\n') + '\n}\n'
  const marked = json.replace(/\[class[^\]]*\]/g, (selector) => selector.replaceAll('§', '¶'))
  fs.writeFileSync(path.join(dir, name + '.json'), marked)
  console.log(name + '.json', Buffer.byteLength(marked), 'bytes', (marked.match(/§/g) || []).length, 'class names', (marked.match(/¶/g) || []).length, 'attributes')
  return marked
}

const themes = require('daisyui/src/theming/themes')
assert.deepStrictEqual(JSON.parse(write('themes', themes)), themes)
for (const name of ['base', 'utilities']) {
  const styles = require('daisyui/dist/' + name)
  assert.deepStrictEqual(JSON.parse(write(name, styles)), styles)
}
for (const name of ['styled', 'unstyled', 'utilities-styled', 'utilities-unstyled']) {
  const styles = require('daisyui/dist/' + name)
  assert(!/[§¶]/.test(JSON.stringify(styles)))
  const json = write(name, prefixed(styles, '§'))
  assert.strictEqual(css(withPrefix(json, '', '')), css(styles))
  assert.strictEqual(css(withPrefix(json, 'my-', 'my-')), css(prefixed(styles, 'my-')))
  assert.strictEqual(css(withPrefix(json, String.raw`d\\:`, 'd:')), css(prefixed(styles, 'd:')))
}
