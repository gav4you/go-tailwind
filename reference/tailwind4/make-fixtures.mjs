// Writes the fixtures that hold what npm tailwindcss gives, so that the Go
// tests need no Node:
//   classes.json.gz       lists of class names, with the default stylesheet
//   class-lists.json.gz   what editors suggest for unusual stylesheets
//   class-order.json.gz   the order of class names in lists
//   stylesheets.json.gz   examples and unusual stylesheets
//   configs.json.gz       projects with a config, as Tailwind 3 has it, and with plugins of
//                         their own
//   theme-paths.json.gz   every path that `theme(…)` can have
//   source-maps.json.gz   where the CSS for the stylesheets above comes from, and for
//                         those in upstream.json.gz and ../lightningcss/upstream.json,
//                         also when it is minified
// upstream.json.gz comes from harvest-tests.mjs, and has to be there first.
//
// Run: cd reference/tailwind4 && npm ci && node make-fixtures.mjs
import { createHash } from 'node:crypto'
import fs from 'node:fs'
import { classLists } from './class-lists.mjs'
import { classOrder } from './class-order.mjs'
import { suggestedVariants, suggestions, utilities, variants } from './classes.mjs'
import { compiledConfigs, compiledPlaces } from './configs.mjs'
import { EXAMPLES } from './examples.mjs'
import { load, random, readFixture, writeFixture } from './lib.mjs'
import { runAll } from './oracle.mjs'
import { recordSourceMaps } from './source-maps.mjs'
import { compiledStylesheets } from './stylesheets.mjs'
import { THEMES, lookUp, themePaths } from './theme-paths.mjs'

const build = async (classes) => (await load()).build(classes)

function sample(list, count, seed) {
  const next = random(seed)
  const pool = [...list]
  for (let i = 0; i < count; i++) {
    const j = i + Math.floor(next() * (pool.length - i))
    ;[pool[i], pool[j]] = [pool[j], pool[i]]
  }
  return pool.slice(0, count)
}

async function classes() {
  const suggested = await suggestions()
  const lists = [
    { name: 'utilities', classes: suggested.map((s) => s.name) },
    { name: 'variants', classes: await suggestedVariants() },
    { name: 'unusual utilities', classes: sample(await utilities(250000, 1), 40000, 1) },
    { name: 'unusual variants', classes: sample(await variants(40000, 2), 12000, 2) },
  ]
  for (const list of lists) list.css = await build(list.classes)

  // With every modifier there are 336,085 classes, and 147 MB of CSS: these are
  // built in parts, and only the hashes are kept.
  const modifiers = []
  const of = suggested.map((s) => {
    let i = modifiers.findIndex((m) => m.join() === s.modifiers.join())
    if (i === -1) i = modifiers.push(s.modifiers) - 1
    return i
  })
  const size = 1000
  const sha256 = []
  for (let i = 0; i < suggested.length; i += size) {
    const part = suggested.slice(i, i + size).flatMap((s) => [s.name, ...s.modifiers.map((m) => `${s.name}/${m}`)])
    sha256.push(createHash('sha256').update(await build(part)).digest('hex'))
  }
  return { lists, modifiers: { lists: modifiers, of, size, sha256 } }
}

async function stylesheets() {
  const examples = await runAll(EXAMPLES)
  if (examples.length !== EXAMPLES.length) throw new Error('Tailwind has no answer to one of the examples')
  const unusual = await compiledStylesheets(6000, 1)
  const good = unusual.filter((c) => c.error === undefined).slice(0, 1700)
  const mistakes = unusual.filter((c) => c.error !== undefined).slice(0, 600)
  return { cases: [...examples, ...good, ...mistakes] }
}

async function paths() {
  const paths = themePaths()
  const results = []
  for (const theme of THEMES) results.push({ theme, css: (await load(lookUp(theme, paths))).build([]) })
  return { paths, results }
}

async function sourceMaps() {
  const lightningcss = JSON.parse(fs.readFileSync(new URL('../../testdata/lightningcss/upstream.json', import.meta.url)))
  const all = {
    ...readFixture('upstream').files,
    stylesheets: readFixture('stylesheets').cases,
    lightningcss: lightningcss.map(([css]) => ({ css, builds: [{ candidates: [] }] })),
  }
  const { plain, optimized } = await recordSourceMaps(Object.values(all).flat())
  const files = {}
  for (const [name, { length }] of Object.entries(all)) {
    files[name] = { plain: plain.splice(0, length), optimized: optimized.splice(0, length) }
  }
  return { files }
}

writeFixture('classes', await classes())
writeFixture('class-lists', { lists: await classLists() })
writeFixture('class-order', { cases: await classOrder() })
writeFixture('stylesheets', await stylesheets())
writeFixture('configs', { cases: [...(await compiledPlaces()), ...(await compiledConfigs(300, 1))] })
writeFixture('theme-paths', await paths())
writeFixture('source-maps', await sourceMaps())
