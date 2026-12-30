// Runs the tests that Tailwind has for the parts of its upgrade tool, and records what each
// part makes of what it is given: class names, stylesheets, and configs with plugins. The
// oracle for TestUpgradeParts and TestUpgradeStylesheets.
//
// Run: cd reference/upgrade && npm ci && node harvest.mjs <checkout>
//   <checkout>: a git checkout of tailwindlabs/tailwindcss, see tool.mjs
// Writes ../../testdata/tailwind4/upgrade-parts.json.gz.
import fs from 'node:fs'
import path from 'node:path'
import { pathToFileURL } from 'node:url'
import { writeFixture } from '../tailwind4/lib.mjs'
import { vitest } from '../tailwind4/vitest.mjs'
import { bundle, here } from './tool.mjs'

const checkout = process.argv[2]
if (!checkout) throw new Error('usage: node harvest.mjs <tailwindcss checkout>')
const src = path.resolve(checkout, 'packages/@tailwindcss-upgrade/src')
const files = fs.globSync('**/*.test.ts', { cwd: src }).sort()

const calls = [], stylesheets = []
const designs = [] // the stylesheets of the design systems
const contents = new Map() // of stylesheets that went through migrateContents, by what came out
globalThis.__harvest = {
  state: {}, // isMajor: what the test says about the version that is installed
  designs: new Map(),
  // Takes the place of a function of the tool in a test
  record: (name, fn) => (...args) => {
    const result = fn(...args)
    // A plugin for PostCSS is recorded together with the stylesheet that it changes
    if (result?.postcssPlugin) return Object.assign(result, { __made: { name, args } })
    if (name === 'migrateContents') {
      return result.then((result) => {
        contents.set(result.root, { text: args[0], made: { postcssPlugin: name, __made: { name, args: [args[1]] } } })
        return result
      })
    }
    const design = args.map((a) => globalThis.__harvest.designs.get(a)).find((d) => d !== undefined)
    const call = { test: test(), name, v3: globalThis.__harvest.state.isMajor, design, args: args.filter((a) => !globalThis.__harvest.designs.has(a)).map(keep) }
    calls.push(call)
    if (typeof result?.then === 'function') return result.then((value) => (call.result = keep(value), value))
    call.result = keep(result)
    return result
  },
  design: (css, base, system) => {
    if (!designs.includes(css)) designs.push(css)
    globalThis.__harvest.designs.set(system, designs.indexOf(css))
    return system
  },
  stylesheet: (plugins, input, text, result) => {
    if (contents.has(input)) {
      const { text: original, made } = contents.get(input)
      text = original
      plugins = [made, ...plugins]
    }
    const made = plugins.map(({ __made, postcssPlugin }) => {
      if (!__made) return { name: postcssPlugin }
      const [options] = __made.args
      if (__made.name === 'migrateAtLayerUtilities') return { name: __made.name, layers: [...options.layers()] }
      const { designSystem, ...rest } = options ?? {}
      return { name: __made.name, design: globalThis.__harvest.designs.get(designSystem), ...rest }
    })
    stylesheets.push({ test: test(), v3: globalThis.__harvest.state.isMajor, plugins: made, input: text, result })
  },
}
const test = () => `${globalThis.__vitest.file} > ${globalThis.__vitest.current?.name ?? ''}`
const keep = (value) => (value instanceof Map ? Object.fromEntries(value) : typeof value === 'bigint' ? String(value) : value)

const shims = {
  vitest: vitest
    .replace("vi = { fn: mock, spyOn: () => mock()", "vi = { fn: mock, spyOn: (_, name) => ({ mockReturnValue: (value) => { globalThis.__harvest.state[name] = value } })")
    + '\nexpect.getState = () => ({ testPath: globalThis.__vitest.path })\n',
  'recorded postcss': `
    import postcss from ${JSON.stringify(import.meta.resolve('postcss'))}
    export * from ${JSON.stringify(import.meta.resolve('postcss'))}
    const recording = (...plugins) => {
      plugins = plugins.flat()
      const processor = {
        use: (plugin) => (plugins.push(plugin), processor),
        process: (input, options) => {
          const text = String(input)
          return postcss(plugins).process(input, options).then((result) => {
            globalThis.__harvest.stylesheet(plugins, input, text, result.css)
            return result
          })
        },
      }
      return processor
    }
    export default Object.assign(recording, postcss)
  `,
}

/** Lets the tests, and only them, call the tool's functions through the recorder. */
const recorder = {
  name: 'recorder',
  setup(build) {
    build.onResolve({ filter: /^(\.|@tailwindcss\/node$|postcss$)/ }, ({ path: id, importer }) => {
      if (id === 'postcss' && importer.endsWith('.test.ts')) return { path: 'recorded postcss', namespace: 'shim' }
      if (/utils\/version$|^\.\/version$/.test(id) && !importer.startsWith('version:')) return { path: path.join(src, 'utils/version.ts'), namespace: 'version' }
      if (!importer.endsWith('.test.ts')) return
      if (id === '@tailwindcss/node') return { path: 'node', namespace: 'design' }
      const file = path.resolve(path.dirname(importer), `${id}.ts`)
      if (file.startsWith(src) && fs.existsSync(file)) return { path: file, namespace: 'recorded' }
    })
    // The version of Tailwind that is installed is the one that the test names, and 4 otherwise
    build.onLoad({ filter: /.*/, namespace: 'version' }, () => ({ loader: 'js', contents: `
      export const isMajor = (version) => globalThis.__harvest.state.isMajor ?? version === 4
      export const isGreaterThan = (version) => version < 4
      export const installedTailwindVersion = () => '4.3.5'
      export const expectedTailwindVersion = () => '4.3.5'
    ` }))
    build.onLoad({ filter: /.*/, namespace: 'design' }, () => ({ loader: 'js', resolveDir: here, contents: `
      import * as node from ${JSON.stringify(path.resolve(checkout, 'packages/@tailwindcss-node/src/index.ts'))}
      export const __unstable__loadDesignSystem = async (css, options) =>
        globalThis.__harvest.design(css, options.base, await node.__unstable__loadDesignSystem(css, options))
    ` }))
    build.onLoad({ filter: /.*/, namespace: 'recorded' }, ({ path: file }) => {
      const names = [...fs.readFileSync(file, 'utf8').matchAll(/^export (?:async )?function (\w+)/gm)].map((m) => m[1])
      return { loader: 'js', resolveDir: path.dirname(file), contents: `
        import * as real from ${JSON.stringify(file)}
        export * from ${JSON.stringify(file)}
        ${names.map((name) => `export const ${name} = globalThis.__harvest.record('${name}', real.${name})`).join('\n')}
      ` }
    })
  },
}

let count = 0, failed = 0
for (const file of files) {
  globalThis.__harvest.state = {}
  const outfile = await bundle({
    checkout, entry: path.join(src, file), name: file.replaceAll('/', '-'), shims, plugins: [recorder],
    define: { __dirname: JSON.stringify(here) },
  })
  globalThis.__vitest = { file, path: path.join(src, file) }
  await import(pathToFileURL(outfile))
  Object.assign(globalThis.__vitest, { file, path: path.join(src, file) })
  await Promise.all(globalThis.__vitest.loading)
  const { tests } = globalThis.__vitest
  count += tests.length
  for (const test of tests) {
    globalThis.__vitest.current = { name: test.name, pending: [] }
    try {
      await test.fn()
      await Promise.all(globalThis.__vitest.current.pending)
    } catch (error) {
      failed++
      console.log('failed:', file, test.name, error.message)
    }
  }
  console.log(`${file}: ${tests.length} tests`)
}
console.log(`${files.length} files, ${count} tests, ${failed} failed, ${calls.length} calls, ${stylesheets.length} stylesheets, ${designs.length} design systems`)
writeFixture('upgrade-parts', JSON.parse(JSON.stringify({ designs, calls, stylesheets }).replaceAll(here, '/project')))
