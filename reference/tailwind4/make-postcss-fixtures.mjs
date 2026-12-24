// Compares gotw's PostCSS plugin, ../../gotw/postcss.cjs, with npm
// @tailwindcss/postcss, and records what that one does, so that the Go tests need
// no Node:
//   postcss.json.gz   for the cases in postcss-cases.mjs: what gotw's plugin asks
//                     for, and what npm's makes of the same stylesheet
//   urls.json.gz      what npm does to the addresses in imported stylesheets
//
// It builds these cases, the projects in ../../testdata/tailwind4/projects and the
// stylesheets that harvest-tests.mjs and make-fixtures.mjs recorded with both
// plugins, and prints where the CSS, the source of a node, a file to watch or an
// error is not the same. That is a failure. Needs Go.
//
// Run: cd reference/tailwind4 && npm ci && node make-postcss-fixtures.mjs
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import childProcess from 'node:child_process'
import { createRequire } from 'node:module'
import { fileURLToPath } from 'node:url'
import atImport from 'postcss-import'
import postcss from 'postcss'
import tailwindcss from '@tailwindcss/postcss'
import { readFixture, root as installed, writeFixture } from './lib.mjs'
import { CASES } from './postcss-cases.mjs'
import * as urls from './urls.mjs'

const top = path.join(path.dirname(fileURLToPath(import.meta.url)), '../..')
const modules = path.dirname(installed)

// What gotw's plugin asks gotw for
let requests = []
const { spawn } = childProcess
childProcess.spawn = (file, args, options) => {
  // Windows removes no folder that a program runs in
  const child = spawn(file, args, { ...options, cwd: top })
  const write = child.stdin.write.bind(child.stdin)
  child.stdin.write = (line) => {
    requests.push(JSON.parse(line))
    return write(line)
  }
  return child
}
const gotw = createRequire(import.meta.url)('../../gotw/postcss.cjs')

/** Writes the files of a project to a new folder, with the npm packages. */
function write(files) {
  const folder = fs.realpathSync.native(fs.mkdtempSync(path.join(os.tmpdir(), 'tw4-postcss-'))) // native: without RUNNER~1
  for (const [name, text] of Object.entries(files)) {
    fs.mkdirSync(path.dirname(path.join(folder, name)), { recursive: true })
    fs.writeFileSync(path.join(folder, name), text)
  }
  const inside = path.join(folder, 'node_modules')
  if (!fs.existsSync(inside)) fs.symlinkSync(modules, inside, 'junction')
  else for (const name of ['tailwindcss', '@tailwindcss']) fs.symlinkSync(path.join(modules, name), path.join(inside, name), 'junction')
  return folder
}

/** Runs a plugin and returns all that it did. The names of files are short. */
async function run(plugin, folder, { css, from, imports }) {
  // Tailwind's own stylesheets are in gotw, and have no folder there
  const own = [fs.realpathSync(modules), process.cwd()].map((folder) => path.join(folder, 'tailwindcss') + path.sep)
  const short = (file) => {
    if (!file) return '<no file>'
    const start = own.find((start) => file.startsWith(start))
    return (start ? `tailwindcss/${file.slice(start.length)}` : path.relative(folder, file) || '.').replaceAll(path.sep, '/')
  }
  const at = (point) => (point ? `${point.line}:${point.column}(${point.offset})` : '?')
  const describe = (node, depth) => {
    const { type, selector, name, params, prop, value, important, text, source } = node
    const what = [type, selector, name, params, prop, value, important ? '!important' : undefined, text].filter((s) => s !== undefined)
    // npm counts the end of an address that it changed in the new text
    const end = value?.includes('url(') ? '' : at(source?.end)
    const place = source ? `${short(source.input.file)} ${at(source.start)}-${end}` : 'nowhere'
    out.nodes.push(`${'  '.repeat(depth)}${what.join(' ')} | ${place}`)
    for (const child of node.nodes ?? []) describe(child, depth + 1)
  }

  const out = { nodes: [] }
  let messages = [], before
  const first = {
    postcssPlugin: 'first',
    Once(root, { result }) {
      messages = result.messages
      before = root.first
    },
  }
  const last = {
    postcssPlugin: 'last',
    OnceExit(root) {
      out.unchanged = root.first === before
      for (const node of root.nodes) describe(node, 0)
    },
  }
  const { log, warn, error } = console
  console.log = console.warn = console.error = () => {}
  try {
    out.css = (await postcss([...(imports ? [atImport(imports === true ? {} : imports)] : []), first, plugin, last]).process(css, { from })).css
  } catch (e) {
    // npm has the place of a mistake only in the text, or not at all
    out.error = (e.reason ?? e.message).replaceAll(folder, 'DIR').replace(/^DIR[\\/]\S+:\d+:\d+: /, '')
    out.at = `${short(e.file)}:${e.line}:${e.column}`
  } finally {
    Object.assign(console, { log, warn, error })
  }
  const list = (type, name) => [...new Set(messages.filter((m) => m.type === type && m.plugin !== 'postcss-import').map(name))].sort()
  out.files = list('dependency', ({ file }) => short(file)).filter((name) => !name.startsWith('tailwindcss/'))
  out.globs = list('dir-dependency', ({ dir, glob }) => `${short(dir)}: ${glob}`)
  out.warnings = list('warning', ({ text }) => text)
  return out
}

/**
 * Compares two outputs. npm's minifier computes colors with functions of the
 * system, so on others than Linux the last digit can be another one, or there is
 * one more, which moves what comes after it.
 */
function isSame(a, b) {
  if (a === b || process.platform === 'linux') return a === b
  const number = /\d*\.\d+/g
  const column = /:\d+\(\d+\)/g
  const [x, y] = [a, b].map((text) => text.match(number) ?? [])
  const [p, q] = [a, b].map((text) => text.replace(number, '#').replace(column, ''))
  return p === q && x.every((n, i) => Math.abs(n - y[i]) <= 1e-5 * n)
}

const UNKNOWN = 'nobody knows where'
let count = 0
const differing = []

/** Builds a case with both plugins, and returns what the Go tests need of it. */
async function compare(command, { name, files, css, dir = '.', imports, options = {}, at, ...rest }) {
  const from = 'from' in rest ? rest.from : 'src/app.css'
  const folder = write(files)
  process.chdir(path.join(folder, dir))
  const sheet = { css: css ?? files[from], from: from?.startsWith('.') ? from : from && path.join(folder, from), imports }
  if (options.base) options = { ...options, base: path.join(folder, options.base) }
  const want = await run(tailwindcss(options), folder, sheet)
  requests = []
  const got = await run(gotw({ ...options, command }), folder, sheet)
  if (want.error) want.at = at === UNKNOWN ? got.at : at
  if (want.error?.startsWith('Cannot read properties of undefined')) want.error = got.error // a mistake that npm does not expect

  const problems = []
  for (const key of ['error', 'at', 'unchanged', 'css', 'nodes', 'files', 'globs', 'warnings']) {
    const [w, g] = [want[key], got[key]].map((v) => (Array.isArray(v) ? v.join('\n') : String(v)))
    if (isSame(w, g)) continue
    let i = 0
    while (i < w.length && w[i] === g[i]) i++
    problems.push(`${key}, character ${i}\n    want ${JSON.stringify(w.slice(Math.max(0, i - 60), i + 120))}\n    got  ${JSON.stringify(g.slice(Math.max(0, i - 60), i + 120))}`)
  }
  count++
  if (problems.length) {
    differing.push(name)
    console.log(`${name}\n  ${problems.join('\n  ')}`)
  }
  process.chdir(top)
  fs.rmSync(folder, { recursive: true })

  const { css: output, nodes, warnings, ...recorded } = want
  if (options.optimize && !want.unchanged) recorded.css = output
  else if (!want.unchanged && !want.error) recorded.nodes = nodes // which have the places too
  let text = JSON.stringify(requests)
  for (const [real, name] of [[folder, 'DIR'], [fs.realpathSync(modules), 'DIR/node_modules']]) text = text.replaceAll(JSON.stringify(real).slice(1, -1), name)
  return { name, files, requests: JSON.parse(text).map(({ id, ...request }) => request), want: recorded }
}

/** The projects that make-cli-fixtures.mjs builds with Tailwind's command. */
function projects() {
  const folder = path.join(top, 'testdata/tailwind4/projects')
  return fs.readdirSync(folder).flatMap((file) => {
    const [head, ...parts] = fs.readFileSync(path.join(folder, file), 'utf8').replaceAll('\r\n', '\n').split(/^-- (.+) --\n/m)
    const files = {}
    for (let i = 0; i < parts.length; i += 2) if (!['want.css', 'error'].includes(parts[i])) files[parts[i]] = parts[i + 1]
    const { input: from, dir } = Object.fromEntries([...head.matchAll(/^(\w+): (.+)$/gm)].map(([, key, value]) => [key, value]))
    if (!from) return []
    return [{}, { optimize: true }, { optimize: { minify: false } }].flatMap((options) => [
      { name: `${file} ${JSON.stringify(options)}`, files, from, dir, options, at: UNKNOWN },
      { name: `${file} ${JSON.stringify(options)}, after postcss-import`, files, from, dir, options, at: UNKNOWN, imports: true },
    ])
  })
}

/** The stylesheets that other scripts recorded, those that need no other files. */
function recorded() {
  const { files } = readFixture('upstream')
  const upstream = Object.entries(files).flatMap(([file, tests]) => tests.map((c) => ({ ...c, test: `${file}: ${c.test}` })))
  return [...upstream, ...readFixture('stylesheets').cases]
    .filter(({ sheets, builds }) => !sheets?.length && builds)
    .map(({ test, css, builds }, i) => ({
      name: `${test ?? 'random'}: ${css}`,
      files: { 'src/app.css': css, 'index.html': builds.flatMap(({ candidates }) => candidates).join('\n') },
      options: [{}, { optimize: true }, { optimize: { minify: false } }][i % 3],
      at: UNKNOWN,
    }))
}

const [program, part, parts] = process.argv.slice(2)
if (program) {
  for (const [i, c] of recorded().entries()) if (i % parts === Number(part)) await compare([program, '-tailwind', '4'], c)
} else {
  const folder = fs.mkdtempSync(path.join(os.tmpdir(), 'gotw-')), program = path.join(folder, 'gotw.exe')
  childProcess.execFileSync('go', ['build', '-o', program, './cmd/gotw'], { cwd: top, stdio: 'inherit' })
  for (const c of projects()) await compare(program, c)
  const cases = []
  for (const c of CASES) cases.push(await compare(program, c))
  if (path.sep === '/') { // on Windows the paths are others
    writeFixture('postcss', { cases })
    writeFixture('urls', { values: await urls.rewrite([...urls.EXAMPLES, ...urls.randomValues(3000, 1)]) })
  }
  const parts = os.availableParallelism()
  const script = fileURLToPath(import.meta.url)
  const others = Array.from({ length: parts }, (_, part) => spawn(process.execPath, [script, program, part, parts], { stdio: 'inherit' }))
  const codes = await Promise.all(others.map((other) => new Promise((resolve) => other.on('exit', resolve))))
  if (codes.some((code) => code !== 0)) process.exitCode = 1
}
console.log(`${count} stylesheets, ${differing.length} not the same`)
process.exit(differing.length ? 1 : process.exitCode) // gotw is still running
