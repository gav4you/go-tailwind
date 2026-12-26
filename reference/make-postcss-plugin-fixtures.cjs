// Compares go4wind's PostCSS plugin with tailwindcss 3.
// Run: cd reference && node make-postcss-plugin-fixtures.cjs
// (.github/workflows/node-builds.yml does, on Linux and on Windows)
//   reads  ../testdata/postcss-plugin/cases.json {files, sheets, cases}
//          files: {path: text} of the project that all cases are in
//          sheets: [{name, file, css}] that are built before those of some cases
//          cases: [{name, css, file, noFile, config, imports, after, postcss}] (css is
//          the text of styles/app.css, of another file, or of no file; config: the
//          option of the plugin; imports: postcss-import runs first; after: the
//          names of the sheets that both plugins build before it; postcss:
//          "8.4.31" if that version runs the plugins)
//   writes ../testdata/postcss-plugin/expected.json {name: {request, ...}}: the
//          CSS that the plugin sends to go4wind, and what tailwindcss makes of it:
//          css, sources (for each node of css, the byte in the request where the
//          node begins that it comes from), files and globs (what to watch), or
//          reason and offset of the error. The project's directory is DIR.
//          ../testdata/postcss-plugin/nodes.json {name: the nodes of css, with
//          all that the next plugins see of them}
// It then builds these cases, the projects in ../testdata/config, the stylesheets of
// ../testdata/layers and the projects of ../testdata/random/tailwind3.json.gz with both
// plugins, and prints where the CSS, a node, its source or an error is not the same, or
// a file to watch is missing. That is a failure. Every second random project is for
// PostCSS 8.4.31. A few stylesheets are Sass and Less. Needs Go and the network.
//
// To build other random projects with both plugins, and only these:
//   node fuzz/tailwind3.mjs 2000 7 /tmp/tailwind3.json.gz
//   TAILWIND3_CASES=/tmp/tailwind3.json.gz node make-postcss-plugin-fixtures.cjs
const fs = require('fs'), path = require('path'), os = require('os'), { execFileSync, execSync, spawn } = require('child_process')
const { createHash } = require('crypto')
const { gunzipSync } = require('zlib')
const newest = require('postcss'), atImport = require('postcss-import')
const { version } = require('tailwindcss/package.json')

const top = path.join(__dirname, '..'), modules = path.join(__dirname, 'node_modules'), td = path.join(top, 'testdata')
const others = process.env.TAILWIND3_CASES
// It runs itself once for each processor, for a part of the random projects
const [folder = fs.mkdtempSync(path.join(os.tmpdir(), 'go4wind-')), part, parts] = process.argv.slice(2)
const command = [path.join(folder, 'go4wind.exe')], plugin = path.join(folder, 'go4wind.cjs')
if (!parts) {
  execFileSync('go', ['build', '-o', command[0], './cmd/go4wind'], { cwd: top, stdio: 'inherit' })
  execFileSync(command[0], ['-postcss-plugin', '-o', plugin], { stdio: 'inherit' })
  fetchOlder()
}
const go4wind = require(plugin)
process.env.NODE_PATH = modules // for the configs
process.env.BROWSERSLIST_IGNORE_OLD_DATA = '1'
require('module').Module._initPaths()

// fetchOlder gets PostCSS 8.4.31, which Next.js 14 and 15 bring along. It is not in
// package.json, because everyone who reads that would hear of the alerts about it. The
// packages that it needs are there.
function fetchOlder() {
  const file = 'postcss-8.4.31.tgz'
  execSync('npm pack --loglevel error postcss@8.4.31', { cwd: folder, stdio: ['ignore', 'ignore', 'inherit'] })
  const sum = createHash('sha512').update(fs.readFileSync(path.join(folder, file))).digest('base64')
  if (sum !== 'PS08Iboia9mts/2ygV3eLpY5ghnUcfLV/EXTOW1E2qYxJKGGBUtNjN76FYHnMs36RmARn41bC0AZmn+rR0OVpQ==') throw new Error(`${file} is another file than before`)
  execFileSync('tar', ['-xzf', file], { cwd: folder }) // into the folder "package"
}

// tailwindcss keeps what it built by file name, so each case gets a new one.
function tailwindcss(config) {
  // The configs too, which would keep in memory what was built with them
  const isOld = (file) => file.startsWith(path.join(modules, 'tailwindcss')) || !file.startsWith(modules)
  for (const file of Object.keys(require.cache)) if (isOld(file)) delete require.cache[file]
  module.children.length = 0
  return require('tailwindcss')(config)
}

// describe returns a node with its parts and what is in it, as go4wind tells the plugin.
function describe(node, sourceOf) {
  const { tailwind, ...raws } = node.raws // without what tailwindcss remembers
  const pick = (from, keys) => Object.fromEntries(keys.filter((key) => from[key] !== undefined).map((key) => [key, from[key]]))
  return {
    type: node.type === 'atrule' ? 'atRule' : node.type,
    ...pick(node, ['selector', 'name', 'params', 'prop', 'value', 'important', 'text']),
    raws: pick(raws, Object.keys(raws).sort()),
    source: node.type === 'root' ? 0 : sourceOf(node.source),
    ...(node.type !== 'root' && !node.parent && { orphan: true }),
    nodes: node.nodes?.map((child) => describe(child, sourceOf)),
  }
}

async function build(plugin, { css, from, imports, postcss: version }) {
  const postcss = version ? require(path.join(folder, 'package')) : newest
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
    if (e.line === 1 && e.column === 1) out.offset = 0 // also that of the stylesheet as a whole
    for (const [{ input, start }, at] of starts) if (input.file === e.file && start.line === e.line && start.column === e.column) out.offset = at
  } finally {
    Object.assign(console, { warn, error })
  }
  return out
}

let count = 0
const differing = []
async function compare(name, config, sheet, before = [], isRandom) {
  const last = async (plugin) => {
    for (const other of before) await build(plugin, other)
    return build(plugin, sheet)
  }
  const want = await last(tailwindcss(config)), got = await last(go4wind({ config, command }))
  // A mistake without a place. This makes the message of the whole error the same
  if (want.reason && !want.places) got.reason = got.reason?.replace(/^<css input>: /, '')
  if (isRandom) {
    if (/can't be read without a JavaScript engine/.test(got.reason)) return // go4windjs has one
    // go4wind knows more names that could have been meant
    for (const built of [want, got]) built.reason = built.reason?.replace(/(?<=in your theme config\.|resolve to a string\.) .*/s, '')
  }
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

// random builds the projects that fuzz/tailwind3.mjs has recorded, or a part of them.
async function random() {
  const { cases } = JSON.parse(gunzipSync(fs.readFileSync(others ?? path.join(td, 'random', 'tailwind3.json.gz'))))
  for (const [i, { name, config, css, extension, content }] of cases.entries()) {
    if (i % parts !== +part) continue
    if (/<(!--|\/style)/i.test(css)) continue // PostCSS doesn't print this as it is, but with an escape
    const page = `./index.${extension}`
    const dir = project({
      'package.json': JSON.stringify({ devDependencies: { tailwindcss: version } }), // some stylesheets don't show for which one they are
      'tailwind.config.js': config ? config.replace('./index.html', page) : `module.exports = { content: ['${page}'] }`,
      [page]: content,
    })
    await compare(`random/${name}`, undefined, { css, from: path.join(dir, 'in.css'), postcss: i % 2 && !isRefused(css) ? '8.4.31' : undefined }, [], true)
    remove(dir)
  }
}

// isRefused reports whether the newest PostCSS stops at a stylesheet, as go4wind does. The
// older one takes some brackets that nothing closes, as in (a (b[)).
function isRefused(css) {
  try {
    newest.parse(css)
  } catch {
    return true
  }
  return false
}

// inParts runs this script for all of them, and returns whether they are the same.
async function inParts() {
  const count = os.availableParallelism()
  const ended = Array.from({ length: count }, (_, i) => new Promise((resolve) => {
    spawn(process.execPath, [__filename, folder, i, count], { stdio: 'inherit' }).on('exit', resolve)
  }))
  return (await Promise.all(ended)).every((code) => code === 0)
}

async function recorded() {
  const json = (...p) => JSON.parse(fs.readFileSync(path.join(td, ...p), 'utf8'))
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
    const sheet = { from, css: fs.readFileSync(from, 'utf8') }
    await compare(`config/${name}`, undefined, sheet)
    await withOlderPlugins(`config/${name}`, sheet)
  }
  for (const { name, css, content = '', config } of json('layers', 'cases.json')) {
    dir = project({ 'tailwind.config.js': `module.exports = ${JSON.stringify({ content: [{ raw: content }], ...config })}` })
    await compare(`layers/${name}`, undefined, { css, from: path.join(dir, 'in.css') })
    remove(dir)
  }
}

// withOlderPlugins compares the CSS that the plugins of older versions make. Projects keep
// the files with these, so they have to work with every newer go4wind.
async function withOlderPlugins(name, sheet) {
  const want = await build(tailwindcss(), sheet)
  if (isRefused(want.css)) return // These plugins read what go4wind makes with PostCSS
  for (const version of ['1.0.0', '1.1.0']) {
    const got = await build(require(path.join(td, 'plugins', version, 'go4wind.cjs'))({ command }), sheet)
    count++
    if (got.css === want.css) continue
    differing.push(`${name} with the plugin of ${version}`)
    console.log(`${name} with the plugin of ${version}\n  ${got.reason ?? got.css}`)
  }
}

// syntaxes builds stylesheets that PostCSS reads and prints as Sass or Less. In both,
// @apply stands behind a comment once. Tailwind puts its declarations on the same line,
// where they are a part of the comment, and go4wind on the next one.
async function syntaxes() {
  const sheets = {
    'postcss-scss': `
// first, with "quotes' and */
/// with three
$space: ( a: 1px, // of a map
  b: 2px );
%box { top: 0 }
.a-#{$name}, .b { @extend %box; color: theme('colors.red.500'); // of a declaration
  @apply flex; }
.c {
  // alone
  @apply p-4 hover:flex;
  #{$side}: map-get($space, a); margin-#{$side}: calc(100% - #{$width}); font: bold { family: x; size: 1px }
  width: 1px // in a value
    + 2px;
  height: // it's } in front of one
    1px;
  background: url(//example.org/a.png) "//";
}
@media #{$query} { @include box($space) { .d { @apply flex } } }
.f, // it's } in a selector
.f-#{"a#{$name}"}:nth-child(#{$n + 1}) // it's { behind one
{ @apply flex }
@layer components { .g { margin: 1px // in a layer
  2px } }
.h { @apply g }
@tailwind components; @tailwind utilities;
@each $i in 1, 2 { .e-#{$i} { width: $i } }
// last`,
    'postcss-less': `
// first, with "quotes' and */
@color: red; @detached: { color: blue };
.mixin(@a: 1; @b: 2) when (iscolor(@color)) { width: @a }
.a-@{name}, .b { .mixin(1; 2) !important; .c; #ns > .mixin(); @detached(); .mixin(theme('spacing.4')); .mixin({ top: 0; }); color: theme('colors.red.500'); // of a declaration
  @apply flex; }
.c {
  // alone
  @apply p-4 hover:flex;
  &:extend(.b); @{side}: @color; margin-@{side}: ~"calc(100% - @{width})"; background+: url(x.png);
}
@media @query { .d { @apply flex } }
@tailwind utilities;
.e { each(@list, {
  .f-@{value} { width: 1px }
}); }
// last`,
  }
  const dir = project({ 'tailwind.config.js': "module.exports = { content: [{ raw: 'flex p-4 g' }] }" })
  for (const [name, css] of Object.entries(sheets)) {
    const build = async (plugin) => (await newest([plugin]).process(css, { from: `${dir}/in.css`, syntax: require(name) })).css
    const want = (await build(tailwindcss())).replace(/(?<=of a declaration) /, '\n '), got = await build(go4wind({ command }))
    count++
    if (got !== want) differing.push(name)
    if (got !== want) console.log(`${name}\n--- want\n${want}\n--- got\n${got}`)
  }
  remove(dir)
}

// warnings compares when go4wind's plugin says that it left out the config that it got.
// The one of Tailwind takes a whole config where go4wind's has its options.
async function warnings() {
  const dir = project({ 'tailwind.config.js': "module.exports = { content: [{ raw: 'flex' }] }" })
  const config = './tailwind.config.js'
  const cases = [[{}, false], [{ config }, false], [{ base: '.' }, false], [{ content: [] }, true], [{ default: { theme: {} } }, true], [{ config, theme: {} }, false]]
  for (const [options, want] of cases) {
    const result = await newest([go4wind({ command, ...options })]).process('@tailwind utilities;', { from: `${dir}/in.css` })
    const got = result.warnings().some(({ text }) => text.includes('left out the one that this plugin was given'))
    if (got !== want) differing.push(`warning for ${JSON.stringify(options)}`)
  }
  remove(dir)
}

;(async () => {
  if (parts) await random()
  else if (!others) {
    await recorded()
    await syntaxes()
    await warnings()
  }
  const areSame = parts || (await inParts())
  if (count) console.log(`${count} stylesheets, ${differing.length} not the same: ${differing.join(', ')}`)
  if (!areSame || differing.length) process.exitCode = 1
})().catch((e) => { console.error(e); process.exit(1) })
