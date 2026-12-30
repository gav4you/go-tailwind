// What real Tailwind 3 makes of the config files in testdata/config/,
// the oracle for reading a config without Node (TestConfigFiles in tailwind/),
// and of those in go4windjs/testdata/config/, which need a JavaScript engine.
// Each directory there is a small project: a config file (tailwind.config.*
// in it or in its config/ directory), content, and input.css (when missing:
// input.css in the directory above). For each one this writes
//   expected.json  the theme of resolveConfig(loadConfig(file)), without
//                  functions: the names of its sections in order, and the
//                  sections that differ from the default theme
//   expected.css   the Tailwind CLI's output, run in the directory
// It also writes expected-NAME.json, the value of each property that a file
// exports, for the files of testdata/config-values and go4windjs/testdata/values that
// are named below.
// Run: cd reference && node make-config-fixtures.cjs [name ...]
const fs = require('fs'), path = require('path')
const { spawnSync } = require('child_process')
const modules = path.join(__dirname, 'node_modules')
process.env.NODE_PATH = modules // the projects have no node_modules of their own
process.env.BROWSERSLIST_IGNORE_OLD_DATA = '1'
require('module').Module._initPaths()
if (parseInt(process.versions.node) < 24) throw new Error('needs Node 24 or newer: older ones calculate x ** y in another way')
if (require('tailwindcss/package.json').version !== require('./package.json').dependencies.tailwindcss) throw new Error('run npm ci first')
const { loadConfig } = require('tailwindcss/lib/lib/load-config')
const resolveConfig = require('tailwindcss/resolveConfig')

const top = path.join(__dirname, '..')
const only = process.argv.slice(2)
const defaults = resolveConfig({ content: [] }).theme
const projects = ['testdata/config', 'go4windjs/testdata/config'].flatMap((root) => fs.readdirSync(path.join(top, root)).sort().map((name) => path.join(top, root, name)))
for (const dir of projects) {
  const name = path.basename(dir)
  if ((only.length && !only.includes(name)) || !fs.statSync(dir).isDirectory()) continue
  const config = ['.', 'config'].flatMap((d) => (fs.existsSync(path.join(dir, d)) ? fs.readdirSync(path.join(dir, d)).map((f) => path.join(dir, d, f)) : []))
    .find((f) => /^tailwind\.config\.\w+$/.test(path.basename(f)))
  process.chdir(dir)
  const { theme } = resolveConfig(loadConfig(config))
  const differs = Object.entries(theme).filter(([k, v]) => JSON.stringify(v) !== JSON.stringify(defaults[k]))
  fs.writeFileSync('expected.json', `{\n "sections": ${JSON.stringify(Object.keys(theme))},\n "theme": {\n` +
    differs.map(([k, v]) => `  ${JSON.stringify(k)}: ${JSON.stringify(v)}`).join(',\n') + '\n }\n}\n')
  const input = fs.existsSync('input.css') ? 'input.css' : '../input.css'
  const r = spawnSync(process.execPath, [path.join(modules, 'tailwindcss', 'lib', 'cli.js'), '-c', config, '-i', input, '-o', 'expected.css'], { encoding: 'utf8' })
  if (r.status !== 0) throw new Error(name + ': the Tailwind CLI failed\n' + r.stderr)
  const notes = r.stderr.split('\n').filter((l) => l && !/^(Rebuilding|Done in)/.test(l))
  console.log(name, 'theme', differs.length, 'css', fs.statSync('expected.css').size, notes.length ? '\n  ' + notes.join('\n  ') : '')
}
process.env.GO4WIND_TEST = process.env.NODE_ENV = 'set'
for (const file of [
  'testdata/config-values/values.ts', 'testdata/config-values/modules.ts', 'testdata/config-values/files.js', 'testdata/config-values/lodash.js',
  'testdata/config-values/nodes.js', 'testdata/config-values/postcss.js', 'testdata/config-values/bundled.js', 'testdata/config-values/types.ts',
  ...['node.js', 'buffer.js', 'language.js', 'edits.js', 'imports.ts'].map((f) => 'go4windjs/testdata/values/' + f),
  'testdata/config-values/library.js', // it changes Tailwind's own colors, which the others read
]) {
  const name = path.parse(file).name
  if (only.length && !only.includes(name)) continue
  process.chdir(path.join(top, path.dirname(file)))
  const values = Object.entries(loadConfig(path.join(top, file))).filter(([, v]) => typeof v !== 'function')
  fs.writeFileSync(`expected-${name}.json`, '{\n' + values.map(([k, v]) => ` ${JSON.stringify(k)}: ${JSON.stringify(v)}`).join(',\n') + '\n}\n')
  console.log(name, values.length)
}
