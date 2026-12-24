// Copies the plugin of Flowbite 2.5.2 for package tailwind, which reads it like
// a config file. Most projects with this plugin also have Flowbite's scripts in
// their content, so this lists the classes in them, for projects that don't
// have the package.
// Run: cd reference && node export-flowbite.cjs
//   writes ../tailwind/flowbite/plugin.js and classes.txt
const fs = require('fs'), path = require('path')
const { version } = require('flowbite/package.json')
if (version !== '2.5.2') throw new Error('need flowbite 2.5.2')
const resolveConfig = require('tailwindcss/resolveConfig')
const { createContext } = require('tailwindcss/lib/lib/setupContextUtils')
const { generateRules } = require('tailwindcss/lib/lib/generateRules')
const { defaultExtractor } = require('tailwindcss/lib/lib/defaultExtractor')

const from = path.dirname(require.resolve('flowbite/package.json')), to = path.join(__dirname, '..', 'tailwind', 'flowbite')
fs.mkdirSync(to, { recursive: true })
fs.copyFileSync(path.join(from, 'plugin.js'), path.join(to, 'plugin.js'))

const plugins = [require('flowbite/plugin')({ charts: true, datatables: true, wysiwyg: true }), require('@tailwindcss/forms'), require('@tailwindcss/typography')]
const primary = Object.fromEntries([50, 100, 200, 300, 400, 500, 600, 700, 800, 900, 950].map((shade) => [shade, 'blue'])) // Flowbite's guide adds this color
const context = createContext(resolveConfig({ content: [], theme: { extend: { colors: { primary } } }, plugins }))
const extract = defaultExtractor(context)
const files = fs.readdirSync(from, { recursive: true }).filter((f) => f.endsWith('.js'))
const words = new Set(files.flatMap((f) => fs.readFileSync(path.join(from, f), 'utf8').split('\n').flatMap(extract)))
const classes = [...words].filter((word) => generateRules(new Set([word]), context).length > 0).sort()
fs.writeFileSync(path.join(to, 'classes.txt'), classes.join('\n') + '\n')
console.log(files.length, 'files,', words.size, 'words,', classes.length, 'classes')
