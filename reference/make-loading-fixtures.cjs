// How Tailwind 3 loads the plugins that a config imports, for TestLoading in
// tailwind/: every kind of package with every kind of import in every kind of
// config. A package is a plugin that adds .right. In some there is another one, which
// adds .wrong.
//
// Node runs the files that it can, and gives them all that a package exports.
// Tailwind's loader, jiti, compiles the others and gives them the default export.
// Later versions of Node run more files. go4wind does what Tailwind does with those
// before 20.19 and 22.12, so this turns off what is new in them.
// Run: cd reference && node make-loading-fixtures.cjs
const fs = require('fs'), os = require('os'), path = require('path')
const { spawnSync } = require('child_process')

const NEW = ['require-module', 'strip-types', 'detect-module'].filter((name) => process.allowedNodeEnvironmentFlags.has(`--experimental-${name}`))
if (NEW.length && !process.env.OLDER_NODE) {
  const flags = NEW.map((name) => `--no-experimental-${name}`)
  process.exit(spawnSync(process.execPath, [...flags, __filename], { stdio: 'inherit', env: { ...process.env, OLDER_NODE: '1' } }).status)
}

const postcss = require('postcss'), tailwindcss = require('tailwindcss')

const adds = (name) => `function ({ addUtilities }) { addUtilities({ '.${name}': { color: 'red' } }) }`
const isES = `Object.defineProperty(exports, '__esModule', { value: true })\n`
const packages = {
  // An ES module that a compiler turned into CommonJS, with one export and with two
  'compiled': { 'index.js': `'use strict'\n${isES}exports.default = ${adds('right')}\n` },
  'compiled-names': { 'index.js': `'use strict'\n${isES}exports.other = 'other'\nexports.default = ${adds('right')}\n` },
  // The same as esbuild and others do it
  'bundled': {
    'index.js': `'use strict'
var __defProp = Object.defineProperty
var __getOwnPropNames = Object.getOwnPropertyNames
var __export = (target, all) => { for (var name in all) __defProp(target, name, { get: all[name], enumerable: true }) }
var __copyProps = (to, from) => {
  for (let key of __getOwnPropNames(from)) if (!Object.prototype.hasOwnProperty.call(to, key)) __defProp(to, key, { get: () => from[key], enumerable: true })
  return to
}
var __toCommonJS = (mod) => __copyProps(__defProp({}, '__esModule', { value: true }), mod)
var index_exports = {}
__export(index_exports, { default: () => index_default, other: () => other })
module.exports = __toCommonJS(index_exports)
var other = 'other'
var index_default = ${adds('right')}
`,
  },
  // One that requires another one
  'nested': { 'index.js': `${isES}var inner = require('./inner')\nexports.keys = Object.keys(inner)\nexports.default = inner.default\n`, 'inner.js': `${isES}exports.default = ${adds('right')}\n` },
  // CommonJS by hand, with a default export too
  'default': { 'index.js': `module.exports = { default: ${adds('right')}, other: 'other' }\n` },
  'itself': { 'index.js': `module.exports = ${adds('right')}\nmodule.exports.default = module.exports\n` },
  'another': { 'index.js': `module.exports = ${adds('right')}\nmodule.exports.default = ${adds('wrong')}\n` },
  'es-module': { 'index.mjs': `export const other = 'other'\nexport default ${adds('right')}\n`, 'package.json': '{ "main": "index.mjs" }' },
}
const imports = [
  [`const plugin = require('NAME')`, ['js', 'cjs', 'ts']],
  [`const plugin = require('NAME').default`, ['js', 'cjs', 'ts']],
  [`import plugin from 'NAME'`, ['js', 'mjs', 'ts']],
  [`import * as plugin from 'NAME'`, ['js', 'mjs', 'ts']],
  [`import { other as plugin } from 'NAME'`, ['js', 'mjs', 'ts']],
  [`import plugin, { other } from 'NAME'\nexport const it = other`, ['js', 'mjs', 'ts']],
]

;(async () => {
  const root = fs.mkdtempSync(path.join(fs.realpathSync(os.tmpdir()), 'loading-'))
  const cases = []
  for (const [name, files] of Object.entries(packages)) {
    for (const [line, extensions] of imports) {
      for (const extension of extensions) {
        // A folder for each, because a file that was loaded is not loaded again
        const folder = path.join(root, String(cases.length)), modules = path.join(folder, 'node_modules', name)
        fs.mkdirSync(modules, { recursive: true })
        for (const [file, text] of Object.entries(files)) fs.writeFileSync(path.join(modules, file), text)
        const config = `tailwind.config.${extension}`
        const text = `${line.replace('NAME', name)}\n${line.startsWith('const') ? 'module.exports =' : 'export default'} { content: [{ raw: 'right wrong' }], plugins: [plugin] }\n`
        fs.writeFileSync(path.join(folder, config), text)
        let result
        try {
          const { css } = await postcss([tailwindcss({ config: path.join(folder, config) })]).process('@tailwind utilities', { from: undefined })
          result = { classes: [...css.matchAll(/^\.(\w+)/gm)].map((m) => m[1]) }
        } catch (error) {
          result = { error: String(error.message).split('\n')[0].replaceAll(folder, '') }
        }
        cases.push({ package: name, config, text, ...result })
      }
    }
  }
  fs.rmSync(root, { recursive: true })
  const json = `{\n "packages": ${JSON.stringify(packages)},\n "cases": [\n${cases.map((c) => '  ' + JSON.stringify(c)).join(',\n')}\n ]\n}\n`
  fs.writeFileSync(path.join(__dirname, '../testdata/tailwind3/loading.json'), json)
  console.log(cases.length, 'configs,', cases.filter((c) => c.classes?.includes('right')).length, 'find the plugin,', cases.filter((c) => c.error).length, 'fail')
})()
