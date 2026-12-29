// Runs the tests that Tailwind has for the parts of its upgrade tool, and records what the
// whole tool makes of each class name, file, stylesheet and config in them, and of random
// class names: the oracle for TestUpgradeClasses, TestUpgradeFiles, TestUpgradeSheets and
// TestPluginsUpstream.
//
// Run: cd reference/tailwind4 && npm ci && node upgrade.mjs <checkout>
//   <checkout>: a git checkout of tailwindlabs/tailwindcss, see upgrade-tool.mjs, which also
//   says what else has to be installed
// Writes ../../testdata/tailwind4/upgrade.json.gz. With a number after the checkout it takes
// that seed and many more class names, and writes upgrade-SEED.json.gz for
//   GO4WIND_UPGRADE=upgrade-SEED.json.gz go test ./tailwind4 -run TestUpgradeClasses
import fs from 'node:fs'
import path from 'node:path'
import { pathToFileURL } from 'node:url'
import { gunzipSync } from 'node:zlib'
import { modules, build, clean, load } from './upgrade-tool.mjs'
import { random, readFixture, writeFixture } from './lib.mjs'
import { vitest } from './vitest.mjs'

const [checkout, seed] = process.argv.slice(2)
if (!checkout) throw new Error('usage: node upgrade.mjs <tailwindcss checkout> [seed]')
const src = path.resolve(checkout, 'packages/@tailwindcss-upgrade/src')

const tool = await load(checkout, {
  '@tailwindcss/node': '__unstable__loadDesignSystem',
  './codemods/template/migrate': 'migrateCandidate, default as migrateTemplate',
  './codemods/css/migrate': 'migrateContents',
  './codemods/css/sort-buckets': 'sortBuckets',
  './codemods/css/format-nodes': 'formatNodes',
  './utils/extract-static-plugins': 'findStaticPlugins',
  postcss: 'default as postcss',
})

// ---- Tailwind's tests ----

const texts = [], sheets = [], calls = []
globalThis.__record = {
  systems: new WeakMap(),
  text: (text) => texts.push(text),
  sheet: (css) => sheets.push(css),
  call: (name, args) => calls.push({ name, args }),
}
const relative = (from) => JSON.stringify(path.join(src, from))
const shims = {
  vitest,
  // Tailwind's own tests take the texts of stylesheets and configs with this
  dedent: `import real from 'dedent'
    export default (...args) => {
      const text = real(...args)
      if (globalThis.__vitest.current) globalThis.__record[globalThis.__isAboutCSS ? 'sheet' : 'text'](text)
      return text
    }`,
  node: `import { __unstable__loadDesignSystem as real } from ${relative('../../@tailwindcss-node/src/index.ts')}
    export async function __unstable__loadDesignSystem(css) {
      const system = await real(css, { base: ${JSON.stringify(modules)} })
      globalThis.__record.systems.set(system, css)
      return system
    }`,
}
const recorder = {
  name: 'recorder',
  setup(build) {
    const isTest = ({ importer }) => importer.endsWith('.test.ts')
    build.onResolve({ filter: /^vitest$/ }, () => ({ path: 'vitest', namespace: 'shim' }))
    build.onResolve({ filter: /^dedent$/ }, (args) => (isTest(args) ? { path: 'dedent', namespace: 'shim' } : undefined))
    build.onResolve({ filter: /^@tailwindcss\/node$/ }, (args) => (isTest(args) ? { path: 'node', namespace: 'shim' } : undefined))
    build.onLoad({ filter: /.*/, namespace: 'shim' }, ({ path: id }) => ({ contents: shims[id], loader: 'js', resolveDir: modules }))
    // The functions that the tests for class names call
    build.onResolve({ filter: /^\.\/(migrate|candidates)/ }, (args) =>
      isTest(args) && args.resolveDir.endsWith('template') ? { path: path.join(args.resolveDir, `${args.path}.ts`), namespace: 'watched' } : undefined)
    build.onLoad({ filter: /.*/, namespace: 'watched' }, ({ path: file }) => {
      const names = [...fs.readFileSync(file, 'utf8').matchAll(/^export (?:async )?function (\w+)/gm)].map((m) => m[1])
      const contents = names.map((name) => `export const ${name} = (...args) => {
        globalThis.__record.call(${JSON.stringify(name)}, args)
        return real.${name}(...args)
      }`)
      return { contents: [`import * as real from ${JSON.stringify(file)}`, ...contents].join('\n'), loader: 'js', resolveDir: path.dirname(file) }
    })
  },
}

async function run(file) {
  globalThis.__isAboutCSS = !file.startsWith('utils')
  const entry = (globalThis.__testPath = path.join(src, file))
  await import(pathToFileURL(await build(checkout, path.basename(file), {
    entryPoints: [entry],
    define: { __dirname: JSON.stringify(path.dirname(entry)), __filename: JSON.stringify(entry) },
  }, [recorder])))
  const { tests, groups } = globalThis.__vitest
  await Promise.all(groups)
  for (const test of tests) {
    globalThis.__vitest.current = { name: test.name, pending: [] }
    try {
      await test.fn()
    } catch (error) {
      console.log('failed:', file, test.name, error.message)
    }
  }
  globalThis.__vitest.current = null
  console.log(`${file}: ${tests.length} tests`)
}

const system = async (css) => {
  systems[css] ??= await tool.__unstable__loadDesignSystem(css, { base: modules })
  return systems[css]
}
const systems = {}
const DEFAULT = '@import "tailwindcss";'

/** What the whole tool makes of a class name, or null where it stops. */
async function classOf(css, config, name) {
  try {
    return await tool.migrateCandidate(await system(css), config, name)
  } catch {
    return null
  }
}

/** Class names with their new names, in the parts that a stylesheet and a config belong to. */
class Classes {
  parts = new Map()
  async add(css, config, name) {
    const key = JSON.stringify([css, config])
    if (!this.parts.has(key)) this.parts.set(key, { css, prefix: config?.prefix ?? '', classes: {} })
    this.parts.get(key).classes[name] ??= await classOf(css, config, name)
  }
  list = () => [...this.parts.values()]
}

const result = {}
if (!seed) {
  const files = fs.readdirSync(src, { recursive: true }).filter((file) => /^(index|codemods\/.*|utils\/extract-static-plugins)\.test\.ts$/.test(file)).sort()
  for (const file of files) {
    globalThis.__major = file.endsWith('template/migrate.test.ts') ? 4 : 3 // that is about projects that have it
    await run(file)
  }
  globalThis.__major = 3

  const classes = new Classes()
  const pages = new Map()
  for (const { name, args } of calls) {
    if (name === 'extractRawCandidates') {
      pages.set(args[0], { css: DEFAULT, text: args[0] })
      continue
    }
    const [system, config, candidate, place] = args
    const css = globalThis.__record.systems.get(system)
    if (place) pages.set(place.contents, { css, text: place.contents })
    await classes.add(css, config ?? {}, candidate)
  }
  result.classes = classes.list()
  result.files = []
  for (const page of pages.values()) {
    result.files.push({ ...page, result: await tool.migrateTemplate(await system(page.css), {}, page.text, '.html') })
  }

  result.sheets = []
  const options = { designSystem: await system(DEFAULT), userConfig: {}, newPrefix: null, configFilePath: path.join(src, 'tailwind.config.js'), jsConfigMigration: null }
  for (const css of new Set(sheets)) {
    try {
      const { root, opts } = await tool.migrateContents(css, options, path.join(src, 'input.css'))
      result.sheets.push({ css, result: (await tool.postcss([tool.sortBuckets(), tool.formatNodes()]).process(root, opts)).css })
    } catch (error) {
      result.sheets.push({ css, error: String(error.message).split('\n')[0] })
    }
  }
  result.plugins = [...new Set(texts)].map((text) => ({ text, plugins: tool.findStaticPlugins(text) }))
}

// ---- random class names ----

const list = (text) => text.trim().split(/\s+/)
// Those that have another name in version 4, or that mean something else there
const renamed = list(`
  shadow shadow-sm shadow-xs drop-shadow drop-shadow-sm rounded rounded-sm rounded-t rounded-t-sm rounded-tl blur blur-sm backdrop-blur
  backdrop-blur-sm ring ring-1 ring-inset outline outline-none outline-dashed flex-grow flex-shrink flex-grow-0 flex-shrink-0 overflow-ellipsis
  decoration-clone decoration-slice bg-left-top object-right-bottom max-w-screen-sm max-w-screen-2xl max-w-screen-foo order-none break-words
  bg-gradient-to-r bg-gradient-to-tl bg-opacity-50 text-opacity-75 inset-shadow inset-shadow-sm group peer group/x peer/y transform transform-gpu
  transform-none filter backdrop-filter duration start-1 ordinal bg-superRed text-brandColor/halfOpa w-bigCard`)
const arbitrary = list(`
  bg-[--x] text-[--my-color,red] bg-red-500/[--o] w-[--w,calc(1px+2px)] [color:--c] [font-palette:--p] supports-[--x]:flex data-[--x]:flex
  grid-cols-[auto,1fr] grid-rows-[1fr,minmax(0,2fr)] object-[1px,2px] bg-[length:--s] text-[length:--fs] bg-[_--x] shadow-[0_0_1px_--c]
  w-[theme(spacing.4)] bg-[theme(colors.red.500/50%)] h-[calc(100%-theme(spacing.4))] w-[16rem] h-[18rem] mt-[0.5rem] p-[13px] text-[#ff0000]
  group-[]:flex group-[]/name:flex peer-[]:flex peer-[]/a:flex group-[.is-x]:flex has-group-[]:flex [&:hover]:flex [&>*]:flex [&_p]:mt-4
  [@media(min-width:640px)]:flex aria-[selected=true]:flex data-[state=open]:flex data-[x]:flex min-[640px]:flex max-[640px]:flex
  [@supports(display:grid)]:flex`)
const variants = list(`
  hover focus sm md dark group-hover peer-focus first last odd * before after file placeholder selection marker first-letter backdrop
  aria-checked data-[a] [&_p] [&>*] [&:hover] has-[:checked] group-[.x] max-lg motion-safe print open rtl supports-[display:grid] [@media(print)]
  space even group-data-[x] not-hover in-focus **`)
const names = (fixture) => fixture.lists.flatMap((l) => l.classes)
const three = JSON.parse(gunzipSync(fs.readFileSync(new URL('../../testdata/tailwind3/classes.json.gz', import.meta.url))))
const pools = [[names(readFixture('classes')), 0.3], [names(three), 0.6], [renamed, 0.8], [arbitrary, 1]]

const withoutBrackets = (name) => name.replace(/\[.*?\]/g, '')

function randomName(next, prefix) {
  const pick = (all) => all[Math.floor(next() * all.length)]
  const at = next()
  let name = pick(pools.find(([, until]) => at < until)[0])
  const hasVariants = withoutBrackets(name).includes(':') || name.includes(']:')
  let before = Array.from({ length: hasVariants ? Math.min(1, pick([0, 0, 1])) : pick([0, 0, 1, 1, 2, 3]) }, () => `${pick(variants)}:`).join('')
  if (!hasVariants) {
    const lead = pick(['', '', '', '', 'first', 'last'])
    // Most names have the prefix, as those in a project do
    if (prefix && next() < 0.9 && !/^-?\[/.test(name)) name = name.replace(/^-?/, (minus) => minus + prefix)
    if (lead === 'first') name = `!${name}`
    if (lead === 'last') name = `${name}!`
  }
  return before + name
}

const theme = `@theme {
  --shadow-sm: 0 0 1px red; --radius: 9px; --radius-xs: 1px; --blur: 3px; --color-super-red: #f00; --color-brand-color: #0f0;
  --opacity-half-opa: 50%; --width-big-card: 9rem; --breakpoint-foo: 900px; --text-sm: 13px; --ring-width-3: 9px }`
const next = random(Number(seed ?? 1))
const some = new Classes()
for (const [css, config] of [[DEFAULT, {}], [`${DEFAULT}\n${theme}`, {}], ['@import "tailwindcss" prefix(tw);', { prefix: 'tw-' }]]) {
  for (let i = 0; i < (seed ? 20000 : 2000); i++) await some.add(css, config, randomName(next, config.prefix))
}
result.random = some.list()

clean()
const count = (parts) => parts.reduce((n, part) => n + Object.keys(part.classes).length, 0)
console.log(`${count(result.classes ?? [])} class names of the tests, ${result.files?.length ?? 0} files, ${result.sheets?.length ?? 0} stylesheets, ${result.plugins?.length ?? 0} configs, ${count(result.random)} random class names`)
writeFixture(seed ? `upgrade-${seed}` : 'upgrade', result)
