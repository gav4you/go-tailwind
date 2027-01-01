// Records what Tailwind 4 makes when its known mistakes are corrected: what a stylesheet with
// `@import "go4wind/fixes.css"` has to give. The corrections are in fixes.patch. Most of them
// are pull requests for Tailwind that were open when it was made, and CREDITS.md names those.
// The others are go4wind's own. They are written for Tailwind as well, so that there are two
// programs to compare.
//
// Run: cd reference/tailwind4 && npm ci && node fixes.mjs <checkout>
//   <checkout>: a git checkout of tailwindlabs/tailwindcss at the version that the patch is for.
//     It stays as it is. So far that is commit e4b450a2, because the version after 4.3.5 is not
//     released yet, see research/tailwind-next.md.
// Writes ../../testdata/tailwind4/fixes.json.gz. It takes about three minutes.
//
// To compare much more, name a folder. All that the other scripts here record goes there, from
// the corrected Tailwind:
//   node fixes.mjs <checkout> /tmp/fixes
//   TAILWIND4_FIXES=/tmp/fixes go test ../../tailwind4 ../../go4windjs -run \
//     'Test(Upstream|Stylesheets|Classes|ClassList|HasClass|ClassOrder|ThemePaths|Canonicalize|Configs)$'
import { execFileSync, spawn } from 'node:child_process'
import { createHash } from 'node:crypto'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const here = path.dirname(fileURLToPath(import.meta.url))
const [checkout, folder] = process.argv.slice(2)
if (!checkout) throw new Error('usage: node fixes.mjs <tailwindcss checkout> [folder]')
if (checkout === '--record') await record(folder)
else await prepare()

/**
 * Makes a copy of the scripts whose tailwindcss is the corrected one, and runs them there.
 * Node looks for a package next to the file that imports it, so there is no other way.
 */
async function prepare() {
  const work = fs.mkdtempSync(path.join(os.tmpdir(), 'tw4-fixes-'))
  const inWork = (name) => path.join(work, name)
  const isOurs = (name) => path.basename(name) !== 'node_modules'

  const source = inWork('source/packages/tailwindcss')
  fs.cpSync(path.join(checkout, 'packages/tailwindcss'), source, { recursive: true, filter: isOurs })
  execFileSync('git', ['apply', '--whitespace=nowarn', path.join(here, 'fixes.patch')], { cwd: inWork('source'), stdio: 'inherit' })

  const reference = inWork('reference/tailwind4')
  fs.cpSync(path.join(here, '..'), inWork('reference'), { recursive: true, filter: isOurs })
  link(path.join(here, '../node_modules'), inWork('reference/node_modules'))
  for (const name of fs.readdirSync(path.join(here, 'node_modules'))) {
    if (name !== 'tailwindcss') link(path.join(here, 'node_modules', name), path.join(reference, 'node_modules', name))
  }
  await build(source, path.join(reference, 'node_modules/tailwindcss'))

  const recorded = inWork('testdata/tailwind4')
  fs.mkdirSync(recorded, { recursive: true })
  link(path.join(here, '../../testdata/lightningcss'), inWork('testdata/lightningcss'))
  if (folder) {
    await run(reference, 'harvest-tests.mjs', inWork('source'))
    await run(reference, 'make-fixtures.mjs')
    await run(reference, 'canonicalize.mjs', inWork('source'))
    fs.cpSync(recorded, folder, { recursive: true })
  } else {
    for (const name of ['classes', 'theme-paths']) {
      fs.cpSync(path.join(here, '../../testdata/tailwind4', `${name}.json.gz`), path.join(recorded, `${name}.json.gz`))
    }
    await run(reference, 'fixes.mjs', '--record', inWork('source'))
    fs.cpSync(path.join(recorded, 'fixes.json.gz'), path.join(here, '../../testdata/tailwind4/fixes.json.gz'))
  }
  fs.rmSync(work, { recursive: true })
}

function run(cwd, ...args) {
  return new Promise((resolve, reject) => {
    const script = spawn(process.execPath, args, { cwd, stdio: 'inherit' })
    script.on('exit', (code) => (code === 0 ? resolve() : reject(new Error(`${args[0]} has failed`))))
  })
}

function link(target, name) {
  if (!fs.existsSync(target)) return
  fs.mkdirSync(path.dirname(name), { recursive: true })
  fs.symlinkSync(target, name, 'junction')
}

/** Makes the npm package from the source. */
async function build(source, out) {
  const { build } = await import('esbuild')
  const npm = path.join(here, 'node_modules/tailwindcss')
  fs.cpSync(npm, out, { recursive: true, filter: (name) => name !== path.join(npm, 'dist') })
  const files = { lib: 'index', plugin: 'plugin', colors: 'compat/colors', 'default-theme': 'compat/default-theme', 'flatten-color-palette': 'compat/flatten-color-palette' }
  const entries = (extension) => Object.fromEntries(Object.entries(files).map(([name, file]) => [name, path.join(source, `src/${file}.${extension}`)]))
  const options = { bundle: true, platform: 'node', target: 'node22', logLevel: 'error', outdir: path.join(out, 'dist'), define: { 'process.env.FEATURES_ENV': '"stable"' } }
  await build({ ...options, entryPoints: entries('ts'), format: 'esm', splitting: true, outExtension: { '.js': '.mjs' } })
  await build({ ...options, entryPoints: entries('cts'), format: 'cjs' })

  // index.css has the base styles once more, with other quotes
  const base = fs.readFileSync(path.join(source, 'preflight.css'), 'utf8')
  fs.writeFileSync(path.join(out, 'preflight.css'), base)
  const index = fs.readFileSync(path.join(npm, 'index.css'), 'utf8')
  const start = index.indexOf('@layer base {\n') + '@layer base {\n'.length
  const end = index.indexOf('\n}\n\n@layer utilities {')
  if (end < start) throw new Error('index.css has changed')
  fs.writeFileSync(path.join(out, 'index.css'), index.slice(0, start) + base.trimEnd().replaceAll("'", '"') + index.slice(end))
}

/** Records a part of what the scripts can, with the corrected Tailwind. */
async function record(source) {
  const canonicalized = run(here, 'canonicalize.mjs', source)
  await run(here, 'harvest-tests.mjs', source)
  const { load, readFixture, writeFixture } = await import('./lib.mjs')
  const { classLists } = await import('./class-lists.mjs')
  const { classOrder } = await import('./class-order.mjs')
  const { compiledConfigs, compiledPlaces } = await import('./configs.mjs')
  const { compiledStylesheets } = await import('./stylesheets.mjs')
  const { lookUp } = await import('./theme-paths.mjs')
  const hash = (text) => createHash('sha256').update(text).digest('hex')
  const some = (list, count) => list.filter((_, i) => i % Math.ceil(list.length / count) === 0)

  // Those that make very much CSS have only a hash of it. The Go tests have the class names, the
  // stylesheets and the paths from the recordings of the same name.
  const classes = []
  for (const list of readFixture('classes').lists) classes.push(hash((await load()).build(list.classes)))
  const { paths, results } = readFixture('theme-paths')
  const themePaths = []
  for (const { theme } of results) themePaths.push(hash((await load(lookUp(theme, paths))).build([])))
  const lists = (await classLists()).map((list) => hash([list.classes, list.empty, list.variants].map((names) => names.join('\n')).join('\n\n')))

  await canonicalized
  const stylesheets = await compiledStylesheets(1500, 2)
  const good = stylesheets.filter((c) => c.error === undefined)
  const mistakes = stylesheets.filter((c) => c.error !== undefined)
  writeFixture('fixes', {
    files: readFixture('upstream').files,
    stylesheets: [...good.slice(0, 500), ...mistakes.slice(0, 150)],
    configs: [...some(await compiledPlaces(), 100), ...(await compiledConfigs(100, 2))],
    canonical: readFixture('canonicalize').records.map(({ css, options, classes, results, sorted }) => {
      const kept = some(classes.map((_, i) => i), 150)
      return { css, options, classes: kept.map((i) => classes[i]), results: kept.map((i) => results[i]), sorted: kept.map((i) => sorted[i]) }
    }),
    classOrder: await classOrder(2, 20),
    classes,
    classLists: lists,
    themePaths,
  })
}
