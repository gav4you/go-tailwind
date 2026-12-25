// Compares go4wind's PostCSS plugin with tailwindcss 3.
// Run: cd reference && node make-postcss-plugin-fixtures.cjs
// (.github/workflows/node-builds.yml does, on Linux and on Windows)
//   reads  ../testdata/postcss-plugin/cases.json {files, sheets, cases}
//          files: {path: text} of the project that all cases are in
//          sheets: [{name, file, css}] that are built before those of some cases
//          cases: [{name, css, file, noFile, config, imports, after}] (css is the
//          text of styles/app.css, of another file, or of no file; config: the
//          option of the plugin; imports: postcss-import runs first; after: the
//          names of the sheets that both plugins build before it)
//   writes ../testdata/postcss-plugin/expected.json {name: {request, ...}}: the
//          CSS that the plugin sends to go4wind, and what tailwindcss makes of it:
//          css, sources (for each node of css, the byte in the request where the
//          node begins that it comes from), files and globs (what to watch), or
//          reason and offset of the error. The project's directory is DIR.
//          ../testdata/postcss-plugin/nodes.json {name: the nodes of css, with
//          all that the next plugins see of them}
// It then builds these cases, the projects in ../testdata/config and the
// stylesheets of ../testdata/layers with both plugins, and prints where the CSS,
// a node, its source or an error is not the same, or a file to watch is missing.
// That is a failure. Needs Go.
const fs = require('fs'), path = require('path'), os = require('os'), { execFileSync } = require('child_process')
const postcss = require('postcss'), atImport = require('postcss-import')

const top = path.join(__dirname, '..'), modules = path.join(__dirname, 'node_modules')
const command = ['go', 'run', '-C', top, './cmd/go4wind']
const plugin = path.join(fs.mkdtempSync(path.join(os.tmpdir(), 'go4wind-')), 'go4wind.cjs')
execFileSync(command[0], [...command.slice(1), '-postcss-plugin', '-o', plugin], { stdio: 'inherit' })
const go4wind = require(plugin)
process.env.NODE_PATH = modules // for the configs
process.env.BROWSERSLIST_IGNORE_OLD_DATA = '1'
require('module').Module._initPaths()

// tailwindcss keeps what it built by file name, so each case gets a new one.
function tailwindcss(config) {
  for (const file of Object.keys(require.cache)) if (file.startsWith(path.join(modules, 'tailwindcss'))) delete require.cache[file]
  return require('tailwindcss')(config)
}

// describe returns a node with its parts and what is in it, as go4wind tells the plugin.
function describe(node, sourceOf) {
  if (node.type !== 'root' && !node.parent) {
    // One that a plugin of the config has put into a list by hand, and some of @apply.
    // PostCSS doesn't look at the nodes around it then to print it.
    const { source } = node
    node = postcss.parse(node.toString()).first
    sourceOf = ((of) => () => of(source))(sourceOf)
  }
  const { tailwind, ...raws } = node.raws // without what tailwindcss remembers
  const pick = (from, keys) => Object.fromEntries(keys.filter((key) => from[key] !== undefined).map((key) => [key, from[key]]))
  return {
    type: node.type === 'atrule' ? 'atRule' : node.type,
    ...pick(node, ['selector', 'name', 'params', 'prop', 'value', 'important', 'text']),
    raws: pick(raws, Object.keys(raws).sort()),
    source: node.type === 'root' ? 0 : sourceOf(node.source),
    nodes: node.nodes?.map((child) => describe(child, sourceOf)),
  }
}

async function build(plugin, { css, from, imports }) {
  const out = { request: '' }, starts = new Map() // by source, the byte in out.request
  const before = {
    postcssPlugin: 'before',
    Once(root) {
      postcss.stringify(root, (text, node, type) => {
        if (node === root) return
        if (node && type !== 'end') starts.set(node.source, Buffer.byteLength(out.request))
        out.request += text
      })
    },
  }
  const after = {
    postcssPlugin: 'after',
    OnceExit(root) {
      out.sources = []
      out.places = []
      const add = (n) => {
        const { input, start, end } = n.source || root.source
        const name = (n.selector || n.prop || n.name || '').replace(/\/\*.*?\*\//g, '').trim()
        out.places.push(`${n.type} ${name} ${input.file}:${start.line}:${start.column}-${end?.line}:${end?.column}`)
      }
      add(root)
      root.walk((n) => {
        if (n.type === 'root') return // from addBase(postcss.parse(...)). go4wind puts its nodes there
        out.sources.push(starts.get(n.source) ?? -1)
        add(n)
      })
      out.root = describe(root, (source) => starts.get(source) ?? -1)
    },
  }
  const { warn, error } = console
  console.warn = console.error = () => {}
  try {
    const { css: text, messages } = await postcss([...(imports ? [atImport()] : []), before, plugin, after]).process(css, { from })
    out.css = text
    if (messages.some((m) => m.type === 'warning' && !m.node)) throw new Error('a warning without a node, which Angular needs')
    out.files = messages.filter((m) => m.type === 'dependency' && m.plugin !== 'postcss-import').map((m) => m.file)
    out.globs = messages.filter((m) => m.type === 'dir-dependency').map(({ dir, glob }) => ({ dir, glob }))
  } catch (e) {
    out.reason = e.reason || e.message
    if (e.line) out.places = [`${e.file}:${e.line}:${e.column}`]
    for (const [{ input, start }, at] of starts) if (input.file === e.file && start.line === e.line && start.column === e.column) out.offset = at
  } finally {
    Object.assign(console, { warn, error })
  }
  return out
}

let count = 0
const differing = []
async function compare(name, config, sheet, before = []) {
  const last = async (plugin) => {
    for (const other of before) await build(plugin, other)
    return build(plugin, sheet)
  }
  const want = await last(tailwindcss(config)), got = await last(go4wind({ config, command }))
  const problems = []
  for (const key of ['reason', 'css', 'places', 'root']) {
    if (key === 'places' && !want.places) continue // go4wind says more
    const [w, g] = [want, got].map((built) => (key === 'root' ? JSON.stringify(built.root) ?? '' : String(built[key])))
    let i = 0
    while (i < w.length && w[i] === g[i]) i++
    if (w !== g) problems.push(`${key}, character ${i}\n    want ${JSON.stringify(w.slice(Math.max(0, i - 60), i + 80))}\n    got  ${JSON.stringify(g.slice(Math.max(0, i - 60), i + 80))}`)
  }
  for (const key of ['files', 'globs']) {
    const g = JSON.stringify(got[key] || [])
    for (const w of want[key] || []) if (!g.includes(JSON.stringify(w))) problems.push(`${key} has no ${JSON.stringify(w)}`)
  }
  count++
  if (problems.length) differing.push(name)
  if (problems.length) console.log(`${name}\n  ${problems.join('\n  ')}`)
  return want
}

function project(files) {
  const dir = fs.realpathSync.native(fs.mkdtempSync(path.join(os.tmpdir(), 'go4wind-postcss-'))) // native: without RUNNER~1
  for (const [file, text] of Object.entries(files)) {
    fs.mkdirSync(path.dirname(path.join(dir, file)), { recursive: true })
    fs.writeFileSync(path.join(dir, file), text)
  }
  fs.symlinkSync(modules, path.join(dir, 'node_modules'), 'junction')
  process.chdir(dir)
  return dir
}

function remove(dir) {
  process.chdir(top)
  try {
    fs.rmSync(dir, { recursive: true })
  } catch (e) {
    if (e.code !== 'EBUSY' && e.code !== 'EPERM') throw e // on Windows, the folder where go4wind was started
  }
}

;(async () => {
  const td = path.join(top, 'testdata'), json = (...p) => JSON.parse(fs.readFileSync(path.join(td, ...p), 'utf8'))
  const { files, sheets, cases } = json('postcss-plugin', 'cases.json')
  const expected = {}, nodes = []
  let dir = project(files)
  for (const { name, noFile, config, after, file = 'styles/app.css', ...sheet } of cases) {
    if (after) {
      remove(dir)
      dir = project(files) // because go4wind remembers the stylesheets of the other one
    }
    const before = after?.map((name) => sheets.find((sheet) => sheet.name === name)).map(({ file, css }) => ({ css, from: path.join(dir, file) }))
    const { places, root, ...want } = await compare(name, config, { ...sheet, from: noFile ? undefined : path.join(dir, file) }, before)
    if (want.reason) want.offset ??= -1
    expected[name] = JSON.parse(JSON.stringify(want).replaceAll(dir, 'DIR'))
    if (root) nodes.push(`${JSON.stringify(name)}: ${JSON.stringify(root)}`)
  }
  if (path.sep === '/') { // on Windows the paths are others
    const text = JSON.stringify(expected, null, 1).replace(/\[[^[\]]*\]/g, (list) => list.replace(/\n */g, ' ')) // lists on one line
    fs.writeFileSync(path.join(td, 'postcss-plugin', 'expected.json'), text + '\n')
    fs.writeFileSync(path.join(td, 'postcss-plugin', 'nodes.json'), `{\n${nodes.join(',\n')}\n}\n`)
  }
  remove(dir)

  for (const name of fs.readdirSync(path.join(td, 'config'))) {
    dir = path.join(td, 'config', name)
    if (!fs.statSync(dir).isDirectory()) continue
    process.chdir(dir)
    const from = [path.join(dir, 'input.css'), path.join(dir, '..', 'input.css')].find((f) => fs.existsSync(f))
    await compare(`config/${name}`, undefined, { from, css: fs.readFileSync(from, 'utf8') })
  }
  for (const { name, css, content = '', config } of json('layers', 'cases.json')) {
    dir = project({ 'tailwind.config.js': `module.exports = ${JSON.stringify({ content: [{ raw: content }], ...config })}` })
    await compare(`layers/${name}`, undefined, { css, from: path.join(dir, 'in.css') })
    remove(dir)
  }
  console.log(`${count} stylesheets, ${differing.length} not the same: ${differing.join(', ')}`)
  if (differing.length) process.exitCode = 1
})().catch((e) => { console.error(e); process.exit(1) })
