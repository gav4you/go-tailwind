// Runs the command of Tailwind 3 in small projects, with Tailwind's package and with that of
// go4wind, and compares the files that it writes and whether it fails: init with all its
// options, and builds with the project's own plugins for PostCSS, autoprefixer and cssnano.
//
//   go run ./tools/npm -version 1.2.0 -systems host -o /tmp/npm
//   node reference/npm/commands.mjs /tmp/npm /tmp/commands [names of cases, or none for all]
import { spawn, spawnSync } from 'node:child_process'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { settingsFor, startRegistry } from './registry.mjs'
import { swap } from './swap.mjs'

const [packages, folder, ...names] = process.argv.slice(2)
const PLUGINS = { autoprefixer: '*', 'postcss-custom-media': '*', 'postcss-import': '*', 'postcss-nesting': '*', 'postcss-scss': '*', yaml: '*' }
const own = `const list = require('./list.json')
module.exports = (options = {}) => ({
  postcssPlugin: 'own',
  Once: (root) => { root.append({ selector: '.own', nodes: [] }); root.last.append({ prop: 'content', value: JSON.stringify([...list, ...Object.entries(options).flat()].join()) }) },
})
module.exports.postcss = true
`
const base = {
  'index.html': '<p class="flex select-none bg-brand/50 backdrop-blur md:p-4 card more part own">Hi</p>\n',
  'tailwind.config.js': `module.exports = { content: ['./*.html'], theme: { extend: { colors: { brand: '#0ea5e9' } } } }\n`,
  'in.css': `@import './more.css';\n@tailwind components;\n@tailwind utilities;\n@custom-media --small (max-width: 30em);\n@media (--small) { .card { @apply p-2; &:hover { @apply underline; } } }\n`,
  'more.css': '.more { @apply flex; }\n@layer components { .part { color: theme(colors.red.500) } }\n',
  'own.js': own, 'list.json': '["list"]\n',
}
const build = 'tailwindcss -i in.css -o out.css'
const config = (plugins) => ({ ...base, 'postcss.config.js': `module.exports = { plugins: ${plugins} }\n` })
const all = `{ 'postcss-import': {}, 'tailwindcss/nesting': {}, tailwindcss: {}, 'postcss-custom-media': { preserve: true }, './own.js': { a: 1 }, autoprefixer: {} }`
const modules = `import importer from 'postcss-import'
import nesting from 'tailwindcss/nesting/index.js'
import tailwindcss from 'tailwindcss'
import own from './own.js'

export default { plugins: [importer(), nesting, tailwindcss, own({ b: 2 })] }
`

// A case is a command, files, and what is installed besides Tailwind
const cases = {
  init: ['tailwindcss init', {}],
  'init again': ['tailwindcss init -p', { 'tailwind.config.js': 'x', 'postcss.config.js': 'y' }],
  'init with PostCSS': ['tailwindcss init -p', {}],
  'init with --postcss': ['tailwindcss init --postcss', {}],
  'init in TypeScript': ['tailwindcss init --ts', {}],
  'init in TypeScript with PostCSS': ['tailwindcss init --ts -p', {}],
  'init as a module': ['tailwindcss init --esm', {}],
  'init in a project with modules': ['tailwindcss init -p', { 'package.json': '{ "type": "module" }' }],
  'init with all values': ['tailwindcss init --full', {}],
  'init with all values as a module': ['tailwindcss init -f --esm -p', {}],
  'init with all values in TypeScript': ['tailwindcss init --full --ts', {}],
  'init with a name': ['tailwindcss init other.config.cjs', {}],
  'init with a name in TypeScript': ['tailwindcss init other.config.ts --ts', {}],

  'PostCSS config as an object': [`${build} --postcss`, config(all)],
  'and small': [`${build} --postcss --minify`, config(all)],
  'and without prefixes': [`${build} --postcss --no-autoprefixer`, config(all.replace(', autoprefixer: {}', ''))],
  'as a list': [`${build} --postcss`, config(`[require('postcss-import'), require('postcss-nesting')(), require('tailwindcss'), require('./own.js')]`)],
  'as a list with settings': [`${build} --postcss`, config(`[require('postcss-import'), require('tailwindcss')({ content: [] }), require('./own.js')({ c: 3 })]`)],
  'as a module': [`${build} --postcss`, { ...base, 'postcss.config.mjs': modules }],
  'in TypeScript': [`${build} --postcss`, { ...base, 'postcss.config.ts': `import type { A } from './a'\n${modules}` }],
  'as a function': [`${build} --postcss`, { ...base, 'postcss.config.js': `module.exports = ({ env }) => ({ plugins: { tailwindcss: {}, './own.js': { env } } })\n` }],
  'without Tailwind in it': [`${build} --postcss`, config(`{ './own.js': {} }`)],
  'Tailwind first': [`${build} --postcss`, config(`{ tailwindcss: {}, './own.js': {} }`)],
  'Tailwind last': [`${build} --postcss`, config(`{ 'postcss-import': {}, './own.js': {}, tailwindcss: {} }`)],
  'with one that is off': [`${build} --postcss`, config(`{ tailwindcss: {}, './own.js': false, nothing: false }`)],
  'with no plugins': [`${build} --postcss`, { ...base, 'postcss.config.js': 'module.exports = {}\n' }],
  'by its name': [`${build} --postcss ./config/of-postcss.js`, { ...base, 'config/of-postcss.js': `module.exports = { plugins: [require('postcss-import'), require('tailwindcss'), require('../own.js')] }\n` }],
  'in the folder above': [`${build} --postcss`, { ...base, '../postcss.config.js': `module.exports = { plugins: { tailwindcss: {}, 'postcss-custom-media': {} } }\n` }],
  'in package.json': [`${build} --postcss`, { ...base, 'package.json': `{ "postcss": { "plugins": { "postcss-import": {}, "tailwindcss": {}, "./own.js": {} } } }` }],
  'in .postcssrc': [`${build} --postcss`, { ...base, '.postcssrc': `{ "plugins": { "tailwindcss": {}, "./own.js": {} } }` }],
  'in .postcssrc.json': [`${build} --postcss`, { ...base, '.postcssrc.json': `{ "plugins": { "tailwindcss": {}, "./own.js": {} } }` }],
  'in YAML': [`${build} --postcss`, { ...base, '.postcssrc.yaml': `plugins:\n  tailwindcss: {}\n  ./own.js:\n    d: 4\n` }],
  'with a parser': [`${build} --postcss`, { ...base, 'in.css': '// a comment\n@tailwind utilities;\n', 'postcss.config.js': `module.exports = { parser: 'postcss-scss', plugins: { tailwindcss: {} } }\n` }],
  'from standard input': ['tailwindcss --postcss -i - -o out.css', { ...config(`{ tailwindcss: {}, './own.js': {} }`), input: '@tailwind utilities;' }],
  'to standard output': ['tailwindcss --postcss -i in.css', config(`{ 'postcss-import': {}, tailwindcss: {}, './own.js': {} }`)],
  'without an input': ['tailwindcss --postcss -o out.css', config(`{ tailwindcss: {}, './own.js': {} }`)],
  'no PostCSS config': [`${build} --postcss`, base],
  'a plugin that is not there': [`${build} --postcss`, config(`{ 'postcss-nothing': {} }`)],
  'a plugin that fails': [`${build} --postcss`, config(`[() => { throw new Error('this one') }]`)],
  'an import that leads nowhere': [`${build} --postcss`, { ...config(all), 'in.css': "@import './nothing.css';" }],

  'its own autoprefixer': [build, base],
  'its own autoprefixer, small': [`${build} --minify`, base],
  'its own autoprefixer for old browsers': [build, { ...base, '.browserslistrc': 'chrome 40\nfirefox 20\nsafari 8\n' }],
  'its own autoprefixer is off': [`${build} --no-autoprefixer`, base],
  'its own cssnano': [`${build} --minify`, base, 'nano'],
  'its own cssnano, and PostCSS': [`${build} --postcss --minify`, config(all), 'nano'],
  'its own cssnano, not small': [build, base, 'nano'],
}

const { address, close } = await startRegistry(packages)
const hosts = '127.0.0.1,localhost'
const env = { ...process.env, ...settingsFor(address), NO_PROXY: hosts, no_proxy: hosts, npm_config_noproxy: hosts, NODE_ENV: '' }
const run = (command, args, cwd, input = '') =>
  new Promise((resolve) => {
    const child = spawn(command, args, { cwd, env })
    let [output, errors] = ['', '']
    child.stdout.on('data', (text) => (output += text))
    child.stderr.on('data', (text) => (errors += text))
    child.on('error', (error) => resolve({ code: 1, output, errors: error.message }))
    child.on('close', (code) => resolve({ code, output, errors }))
    child.stdin.on('error', () => {})
    child.stdin.end(input)
  })

async function install(kind, more) {
  const dir = path.resolve(folder, `${kind}${more ? `-${more}` : ''}`)
  const about = { private: true, dependencies: { tailwindcss: '3.4.19', ...PLUGINS, ...(more === 'nano' && { cssnano: '*' }) } }
  fs.mkdirSync(dir, { recursive: true })
  fs.rmSync(path.join(dir, 'package-lock.json'), { force: true })
  if (kind === 'go4wind') fs.rmSync(path.join(dir, 'node_modules'), { recursive: true, force: true })
  fs.writeFileSync(path.join(dir, 'package.json'), JSON.stringify(kind === 'go4wind' ? swap(about, { 3: '3.4.19', 4: '4.3.5' }) : about, null, 2))
  const { code, errors } = await run('npm', ['install', '--ignore-scripts', '--no-audit', '--no-fund', '--prefer-online', '--loglevel=error'], dir)
  if (code) throw new Error(errors)
  return dir
}

/** Runs a command in an empty folder with some files, and returns the files after it. */
async function outcome(dir, name, [command, { input, ...files }]) {
  const at = path.join(dir, 'cases', name.replace(/\W+/g, '-'), 'project')
  fs.rmSync(path.dirname(at), { recursive: true, force: true })
  fs.mkdirSync(at, { recursive: true })
  for (const [file, text] of Object.entries(files)) {
    fs.mkdirSync(path.dirname(path.join(at, file)), { recursive: true })
    fs.writeFileSync(path.join(at, file), text)
  }
  if (!files['package.json']) fs.writeFileSync(path.join(at, 'package.json'), '{}')
  const [program, ...args] = command.split(' ')
  const { code, output, errors } = await run(path.join(dir, 'node_modules/.bin', program), args, at, input)
  const after = {}
  for (const entry of fs.readdirSync(at, { recursive: true, withFileTypes: true })) {
    if (entry.isFile()) after[path.relative(at, path.join(entry.parentPath, entry.name))] = fs.readFileSync(path.join(entry.parentPath, entry.name), 'utf8')
  }
  return { fails: code !== 0, output, files: after, errors }
}

let other = 0
try {
  const dirs = {}
  const work = Object.entries(cases).filter(([name]) => !names.length || names.includes(name))
  for (const more of new Set(work.map(([, one]) => one[2] ?? ''))) dirs[more] = await Promise.all([install('tailwind', more), install('go4wind', more)])
  const waiting = [...work]
  const outcomes = new Map()
  const workers = Array.from({ length: os.availableParallelism() }, async () => {
    for (let next; (next = waiting.shift()); ) {
      const [name, one] = next
      outcomes.set(name, [await outcome(dirs[one[2] ?? ''][0], name, one), await outcome(dirs[one[2] ?? ''][1], name, one)])
    }
  })
  await Promise.all(workers)
  for (const [name, one] of work) {
    const more = one[2] ?? ''
    const [theirs, ours] = outcomes.get(name)
    const differs = ['fails', 'output', 'files'].filter((part) => JSON.stringify(theirs[part]) !== JSON.stringify(ours[part]))
    console.log(`${differs.length ? 'OTHER' : 'same '} ${name}${theirs.fails ? ', which fails' : ''}`)
    if (!differs.length) {
      if (process.argv.includes('-v') || theirs.fails) console.log(`      ${ours.errors.trim().split('\n').slice(-1)}`)
      continue
    }
    other++
    if (ours.fails) console.log(`  ${ours.errors.trim()}`)
    if (theirs.fails) console.log(`  Tailwind: ${theirs.errors.trim().split('\n')[0]}`)
    for (const file of ['output', ...new Set([...Object.keys(theirs.files), ...Object.keys(ours.files)])]) {
      const [a, b] = [theirs, ours].map((side) => (file === 'output' ? side.output : side.files[file]) ?? '')
      if (a === b) continue
      const at = dirs[more].map((dir, i) => (fs.writeFileSync(path.join(dir, 'differs'), [a, b][i]), path.join(dir, 'differs')))
      console.log(spawnSync('diff', at, { encoding: 'utf8' }).stdout.split('\n').slice(0, 12).map((line) => `  ${line}`).join('\n'))
    }
  }
  console.log(`\n${work.length - other} of ${work.length} are the same`)
} finally {
  close()
}
process.exitCode = other ? 1 : 0
