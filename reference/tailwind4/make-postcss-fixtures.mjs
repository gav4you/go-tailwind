// Compares go4wind's PostCSS plugin with npm @tailwindcss/postcss, and records what
// that one does, so that the Go tests need no Node:
//   postcss.json.gz   for the cases in postcss-cases.mjs: what go4wind's plugin asks
//                     for, and what npm's makes of the same stylesheet
//   urls.json.gz      what npm does to the addresses in imported stylesheets
//   pipelines.json.gz what npm's makes of the projects in
//                     ../../testdata/tailwind4/projects, and Next.js 16 of that in a
//                     production build, for `go4wind -pipeline`
//
// It builds these cases, the projects and the stylesheets that harvest-tests.mjs and
// make-fixtures.mjs recorded with both plugins, and prints where the CSS, the source
// of a node, a file to watch or an error is not the same. That is a failure. Needs Go.
//
// Run: cd reference/tailwind4 && npm ci && node make-postcss-fixtures.mjs
//
// To build other random stylesheets with both plugins, and only these:
//   node stylesheets.mjs 6000 7 /tmp/stylesheets.json.gz
//   TAILWIND4_STYLESHEETS=/tmp/stylesheets.json.gz node make-postcss-fixtures.mjs
import fs from 'node:fs'
import path from 'node:path'
import { createRequire } from 'node:module'
import { Features, transform } from 'lightningcss'
import atImport from 'postcss-import'
import postcss from 'postcss'
import tailwindcss from '@tailwindcss/postcss'
import { writeFixture } from './lib.mjs'
import { buildProgram, check, CRASH, finish, isForRecords, olderPlugin, others, projects, recorded, runParts, saveEdit, shortener, shortMessage, talk, top, undoEdits, UNKNOWN, withoutFolders, write } from './node-builds.mjs'
import { CASES } from './postcss-cases.mjs'
import * as urls from './urls.mjs'
import { VITE_CASES } from './vite-cases.mjs'

/** Runs a plugin and returns all that it did. The names of files are short. */
async function run(plugin, folder, { css, from, imports }) {
  const short = shortener(folder)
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

/** Saves the edits of a case one after the other, and builds it each time in both plugins. */
async function compareEdits(go4wind, { name, files, edits, options }) {
  const folder = write(files)
  process.chdir(folder)
  const from = path.join(folder, 'src/app.css')
  const steps = async (plugin) => {
    const steps = []
    for (const [i, edit] of [{}, ...edits].entries()) {
      saveEdit(folder, edit, i)
      const step = await run(plugin, folder, { css: fs.readFileSync(from, 'utf8'), from })
      steps.push(step)
    }
    undoEdits(folder, files, edits)
    return steps
  }
  const want = await steps(tailwindcss(options))
  const got = await steps(go4wind(options))
  for (const [i, step] of want.entries()) {
    // A mistake that an edit makes is a warning. go4wind says where it is
    got[i].warnings = got[i].warnings.map((text) => shortMessage(text, folder).replace(/^DIR\/\S+:\d+:\d+: /, ''))
    step.warnings = step.warnings.map((text) => shortMessage(text, folder))
    if (step.warnings.length) {
      step.files = got[i].files // npm's can be those of the build before
      step.nodes = got[i].nodes
    }
    if (step.error) step.at = got[i].at
    check(`${name} ${JSON.stringify(options)}, edit ${i}`, step, got[i])
  }
  process.chdir(top)
  fs.rmSync(folder, { recursive: true })
}

/** Does what Turbopack, the bundler of Next.js 16, does to a stylesheet in a production build. */
function next(css) {
  const targets = { chrome: 111 << 16, edge: 111 << 16, firefox: 111 << 16, safari: (16 << 16) | (4 << 8) }
  const include = Features.MediaRangeSyntax | Features.Nesting
  return transform({ filename: 'app.css', code: Buffer.from(css), minify: true, errorRecovery: true, targets, include }).code.toString()
}

/** Builds a case with both plugins, and returns what the Go tests need of it. */
async function compare(go4wind, { name, files, css, dir = '.', imports, options = {}, at, ...rest }) {
  const from = 'from' in rest ? rest.from : 'src/app.css'
  const folder = write(files)
  process.chdir(path.join(folder, dir))
  const sheet = { css: css ?? files[from], from: from?.startsWith('.') ? from : from && path.join(folder, from), imports }
  if (options.base) options = { ...options, base: path.join(folder, options.base) }
  const want = await run(tailwindcss(options), folder, sheet)
  talk.length = 0
  const got = await run(go4wind(options), folder, sheet)
  if (want.error) want.at = at === UNKNOWN ? got.at : at
  // A mistake that npm does not expect. go4wind can see none, such as in `@source;`
  const isCrash = CRASH.test(want.error)
  if (isCrash) want.error = got.error
  if (!isCrash || got.error) check(name, want, got)
  process.chdir(top)
  fs.rmSync(folder, { recursive: true })

  const { css: output, nodes, warnings, ...recorded } = want
  if (options.optimize && !want.unchanged) recorded.css = output
  else if (!want.unchanged && !want.error) recorded.nodes = nodes // which have the places too
  // The version of PostCSS changes with every update of it, and only Tailwind 3 needs it
  const requests = withoutFolders(talk, folder).map(({ id, postcss, ...request }) => request)
  return { css: output, test: { name, files, requests, want: recorded } }
}

const [program = buildProgram('-postcss-plugin', 'go4wind.cjs'), part, parts] = process.argv.slice(2)
const plugin = createRequire(import.meta.url)(path.join(path.dirname(program), 'go4wind.cjs'))
const OPTIONS = [{}, { optimize: true }, { optimize: { minify: false } }]
let ok = true
if (parts) {
  const go4wind = (options) => plugin({ ...options, command: [program, '-tailwind', '4'] })
  const older = createRequire(import.meta.url)(olderPlugin('go4wind.cjs'))
  for (const [i, c] of recorded().entries()) {
    if (i % parts !== Number(part)) continue
    await compare(go4wind, { ...c, options: OPTIONS[i % 3] })
    if (i % 11 === 0) await compare((options) => older({ ...options, command: [program, '-tailwind', '4'] }), { ...c, name: `with the plugin of 1.1.0: ${c.name}`, options: OPTIONS[i % 3] })
  }
} else if (others) {
  ok = await runParts(import.meta.url, [program])
} else {
  const go4wind = (options) => plugin({ ...options, command: program })
  const pipelines = []
  for (const c of projects()) {
    const built = []
    for (const options of OPTIONS) {
      const name = `${c.name} ${JSON.stringify(options)}`
      built.push((await compare(go4wind, { ...c, name, options })).css)
      await compare(go4wind, { ...c, name: `${name}, after postcss-import`, options, imports: true })
    }
    if (built[0]) pipelines.push({ project: c.name, postcss: built[0], next: next(built[1]) })
  }
  const parts = '@import "tailwindcss/utilities";\n@import "./theme.css";\n@import "./parts.css";'
  const files = { 'index.html': '<p class="flex">', 'src/app.css': parts, 'src/theme.css': '@theme { --color-brand: red; }', 'src/parts.css': '.a { @apply text-brand; }' }
  const nope = { 'src/parts.css': '.a { @apply text-brand nope; }' }
  const mended = { 'src/theme.css': '@theme { --color-brand: red; }\n@utility nope { top: 0; }' }
  const EDITS = [
    ...VITE_CASES.filter(({ edits }) => edits),
    { name: 'a mistake that is mended in another file', files, edits: [nope, { 'index.html': '<p class="flex p-[1px]">' }, mended] },
    { name: 'a mistake from the start', files: { ...files, ...nope }, edits: [{ 'index.html': '<p class="flex p-[1px]">' }, mended, { 'src/theme.css': '' }] },
  ]
  for (const c of EDITS) for (const options of OPTIONS) await compareEdits(go4wind, { ...c, options })

  const cases = []
  for (const c of CASES) cases.push((await compare(go4wind, c)).test)

  // What the stylesheet names and is not there yet. Only ours says so, because then webpack builds again when it comes.
  // Turbopack stops with an error if such a path is not in its root
  const folder = write({ 'src/app.css': '', 'src/there/a.html': 'flex' })
  const sources = '@import "tailwindcss";\n@source "../views";\n@source "../a/*.html";\n@source "./one.html";\n@source "./there";'
  for (const [bundler, names] of [['webpack', ['a', 'src/one.html', 'views']], ['Turbopack', []]]) {
    if (bundler === 'Turbopack') process.env.TURBOPACK = '1'
    const { messages } = await postcss([go4wind({ base: folder })]).process(sources, { from: path.join(folder, 'src/app.css') })
    const missing = messages.filter(({ type }) => type === 'missing-dependency').map(({ file }) => shortener(folder)(file))
    check(`what is not there yet, with ${bundler}`, names, missing.sort())
  }
  delete process.env.TURBOPACK
  fs.rmSync(folder, { recursive: true })

  // A Docker image for Node has no Go. Then the plugin runs the tool itself
  const { PATH } = process.env
  process.env.PATH = path.dirname(program)
  const command = ['go', 'tool', path.basename(program)]
  await compare((options) => plugin({ ...options, command }), { ...CASES[0], name: 'without Go' })
  process.env.PATH = PATH

  if (isForRecords) {
    writeFixture('postcss', { cases })
    writeFixture('pipelines', { pipelines })
    writeFixture('urls', { values: await urls.rewrite([...urls.EXAMPLES, ...urls.randomValues(3000, 1)]) })
  }
  ok = await runParts(import.meta.url, [program])
}
finish(ok)
