// Records what Tailwind's main branch gives for the fixes that this port has before
// they are released. testdata/tailwind4/next has a file for each pull request of
// Tailwind, with stylesheets and class names, with texts for the scanner, or with
// addresses in the stylesheet of one folder that one in another folder imports. This
// script writes what it makes of them into the same files. TestNext, in
// tailwind4 and its scanner, compares that with the port.
//
// Run: cd "$(mktemp -d)" && npm install tailwindcss@insiders @tailwindcss/node@insiders @tailwindcss/oxide@insiders
//      node <repository>/reference/tailwind4/next.mjs <that folder> [name ...]
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'
import * as releasedNode from '@tailwindcss/node'
import * as releasedScanner from '@tailwindcss/oxide'
import * as released from 'tailwindcss'
import { SHEETS, VERSION } from './lib.mjs'
import { run as runModule } from './modules.mjs'

const [, , folder, ...names] = process.argv
const packages = path.join(path.resolve(folder), 'node_modules')
const about = (name) => JSON.parse(fs.readFileSync(path.join(packages, name, 'package.json')))
const load = (name) => import(pathToFileURL(path.join(packages, name, about(name).exports?.['.'].import ?? about(name).main)))
const next = await load('tailwindcss')
const { optimize, rewriteUrlsInAst } = await load('@tailwindcss/node')
const nextScanner = await load('@tailwindcss/oxide')
const { version } = about('tailwindcss')

// The first line of the CSS names the version, which is that of the port
const named = (css) => css.replace(`tailwindcss v${version} |`, `tailwindcss v${VERSION} |`)

/** Returns a case with what a version of Tailwind makes of it. */
async function run({ compile }, { test, css, base = '/base', sheets, modules, builds, optimized }) {
  const result = { test, css, base, sheets, modules, builds: builds.map(({ candidates }) => ({ candidates })) }
  const options = {
    base,
    loadStylesheet: async (id, from) => {
      const sheet = sheets?.find((s) => s.id === id && s.from === from)
      return sheet ? { path: id, ...sheet } : { path: id, base: '', content: fs.readFileSync(SHEETS[id], 'utf8') }
    },
    loadModule: async (id, from, kind) => {
      const module = modules.find((m) => m.id === id && m.from === from && m.kind === kind)
      return { path: id, base: module.base, module: runModule(module.source) }
    },
  }
  let last
  try {
    const compiled = await compile(css, options)
    result.features = compiled.features
    result.root = compiled.root
    result.sources = compiled.sources
    for (const b of result.builds) {
      last = b
      b.css = named(compiled.build(b.candidates))
      if (optimized !== undefined) result.optimized = optimize(b.css, { minify: true }).code
    }
  } catch (e) {
    if (e instanceof TypeError) throw e // a crash, and no answer
    ;(last ?? result).error = e.message
  }
  return result
}

/** The value of a declaration in a stylesheet in the folder from, when one in the folder to imports it. */
async function rebase({ rewriteUrlsInAst }, { value, from, to }) {
  const declaration = { kind: 'declaration', property: 'x', value, important: false }
  await rewriteUrlsInAst({ ast: [declaration], base: () => from, root: to })
  return declaration.value
}

const find = ({ Scanner }, { text, extension }) => new Scanner({}).scanFiles([{ content: text, extension }])

console.warn = () => {}
const files = fileURLToPath(new URL('../../testdata/tailwind4/next/', import.meta.url))
for (const file of fs.readdirSync(files)) {
  if (names.length > 0 && !names.includes(path.parse(file).name)) continue
  const { what, cases, texts, addresses } = JSON.parse(fs.readFileSync(files + file))
  const recorded = cases && []
  for (const c of cases ?? []) {
    const result = await run(next, c)
    recorded.push(result)
    const before = await run(released, c).catch(() => ({})) // it can crash
    const without = (r) => JSON.stringify({ ...r, optimized: undefined })
    if (without(result) === without(before)) console.log(`${file}: ${c.test}: the same as in the release`)
  }
  for (const t of texts ?? []) t.names = find(nextScanner, t)
  if (texts) console.log(`${file}: ${texts.filter((t) => find(releasedScanner, t).join() !== t.names.join()).length} of ${texts.length} texts are not as in the release`)
  for (const a of addresses ?? []) {
    a.rebased = await rebase({ rewriteUrlsInAst }, a)
    if (a.rebased === (await rebase(releasedNode, a))) console.log(`${file}: ${a.value} from ${a.from} to ${a.to}: the same as in the release`)
  }
  fs.writeFileSync(files + file, JSON.stringify({ what, version, cases: recorded, texts, addresses }, null, 2) + '\n')
}
