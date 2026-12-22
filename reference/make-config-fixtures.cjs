// What real Tailwind 3.4.17 makes of the config files in testdata/config/,
// the oracle for reading a config without Node (TestConfigFiles in gotw/).
// Each directory there is a small project: a config file (tailwind.config.*
// in it or in its config/ directory), content, and input.css (when missing:
// "@tailwind components; @tailwind utilities;"). For each one this writes
//   expected.json  what resolveConfig(loadConfig(file)) returns, without
//                  functions, plugins and what is as in the default config:
//                    sections  the names of the theme's sections, in order
//                    theme     the sections that differ from the default theme
//                    config    the other keys
//   expected.css   the Tailwind CLI's output, run in the directory
// Run: cd reference && node make-config-fixtures.cjs [name ...]
const fs = require('fs'), os = require('os'), path = require('path')
const { spawnSync } = require('child_process')
const modules = path.join(__dirname, 'node_modules')
process.env.NODE_PATH = modules // the projects have no node_modules of their own
process.env.BROWSERSLIST_IGNORE_OLD_DATA = '1'
require('module').Module._initPaths()
if (require('tailwindcss/package.json').version !== '3.4.17') throw new Error('tailwindcss must be 3.4.17')
const { loadConfig } = require('tailwindcss/lib/lib/load-config')
const resolveConfig = require('tailwindcss/resolveConfig')

const root = path.join(__dirname, '..', 'testdata', 'config')
const only = process.argv.slice(2)
const json = (v) => JSON.stringify(v, (k, x) => (x instanceof RegExp ? String(x) : x))
const defaults = resolveConfig({ content: [] })
for (const name of fs.readdirSync(root).sort()) {
  const dir = path.join(root, name)
  if ((only.length && !only.includes(name)) || !fs.statSync(dir).isDirectory()) continue
  const config = ['.', 'config'].flatMap((d) => (fs.existsSync(path.join(dir, d)) ? fs.readdirSync(path.join(dir, d)).map((f) => path.join(dir, d, f)) : []))
    .find((f) => /^tailwind\.config\.\w+$/.test(path.basename(f)))
  process.chdir(dir)
  const { theme, plugins, presets, ...rest } = resolveConfig(loadConfig(config))
  const differs = (o, d) => Object.fromEntries(Object.entries(o).filter(([k, v]) => json(v) !== json(d[k])))
  const out = { sections: Object.keys(theme), theme: differs(theme, defaults.theme), config: differs(rest, defaults) }
  fs.writeFileSync('expected.json', JSON.stringify(JSON.parse(json(out)), null, 1) + '\n')

  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'config-fixtures-'))
  let input = 'input.css'
  if (!fs.existsSync(input)) fs.writeFileSync((input = path.join(tmp, 'input.css')), '@tailwind components;\n@tailwind utilities;\n')
  const r = spawnSync(process.execPath, [path.join(modules, 'tailwindcss', 'lib', 'cli.js'), '-c', config, '-i', input, '-o', 'expected.css'], { encoding: 'utf8' })
  fs.rmSync(tmp, { recursive: true })
  if (r.status !== 0) throw new Error(name + ': the Tailwind CLI failed\n' + r.stderr)
  const notes = r.stderr.split('\n').filter((l) => l && !/^(Rebuilding|Done in)/.test(l))
  console.log(name, 'theme', Object.keys(out.theme).length, 'css', fs.statSync('expected.css').size, notes.length ? '\n  ' + notes.join('\n  ') : '')
}
