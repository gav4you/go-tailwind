// Runs Tailwind 4's own test files with a stand-in for vitest and records
// every stylesheet they compile, every candidate list they build, and what
// npm tailwindcss gives for each: the oracle for tailwind4's upstream test.
//
// Run: cd reference/tailwind4 && npm ci && node harvest-tests.mjs <checkout>
//   <checkout>: a git checkout of tailwindlabs/tailwindcss at tag v4.3.5
// Writes ../../testdata/tailwind4/upstream.json.gz.
import esbuild from 'esbuild'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { createRequire } from 'node:module'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { gzipSync } from 'node:zlib'

const VERSION = '4.3.5'
const here = path.dirname(fileURLToPath(import.meta.url))
const require = createRequire(import.meta.url)
const checkout = process.argv[2]
const out = process.argv[3] ?? path.join(here, '../../testdata/tailwind4/upstream.json.gz')
if (!checkout) throw new Error('usage: node harvest-tests.mjs <tailwindcss checkout>')

const src = path.join(checkout, 'packages/tailwindcss/src')
for (const file of [require.resolve('tailwindcss/package.json'), path.join(src, '../package.json')]) {
  const { version } = JSON.parse(fs.readFileSync(file, 'utf8'))
  if (version !== VERSION) throw new Error(`${file} is ${version}, need ${VERSION}`)
}

const FILES = [
  'at-import',
  'css-functions',
  'important',
  'index',
  'prefix',
  'sort',
  'utilities',
  'variants',
  'compat/config',
  'compat/container-config',
  'compat/legacy-utilities',
  'compat/plugin-api',
  'compat/screens-config',
]

const shims = {
  vitest: `
    const state = (globalThis.__vitest = { names: [], tests: [], current: null })
    const chain = (value) => {
      const settle = Promise.resolve(value).then(() => {}, () => {})
      const proxy = new Proxy(function () {}, {
        get: (_, key) => (key === 'then' ? undefined : proxy),
        apply: () => settle,
      })
      return proxy
    }
    export const expect = Object.assign(
      (value) => {
        if (typeof value === 'function') {
          try { value = value() } catch { value = undefined }
        }
        const settled = Promise.resolve(value).then(() => {}, () => {})
        state.current?.pending.push(settled)
        return chain(settled)
      },
      Object.fromEntries(['objectContaining', 'stringContaining', 'any', 'anything', 'arrayContaining',
        'stringMatching', 'extend', 'addSnapshotSerializer', 'assertions'].map((k) => [k, () => undefined])),
    )
    const each = (register) => (table, ...rest) => {
      const rows = Array.isArray(table) && !('raw' in table) ? table : []
      return (name, fn) => rows.forEach((row, i) =>
        register(name + ' #' + i, (...ctx) => fn(...(Array.isArray(row) ? row : [row]), ...ctx)))
    }
    export const describe = (name, fn) => {
      if (typeof fn !== 'function') return
      state.names.push(name)
      fn()
      state.names.pop()
    }
    describe.each = each(describe)
    describe.skip = () => {}
    describe.only = describe
    describe.concurrent = describe
    export const test = (name, a, b) => {
      const fn = typeof a === 'function' ? a : b
      if (typeof fn === 'function') state.tests.push({ name: [...state.names, name].join(' > '), fn })
    }
    test.each = each(test)
    test.skip = () => {}
    test.todo = () => {}
    test.only = test
    test.concurrent = test
    export const it = test
    export const beforeEach = () => {}
    export const afterEach = () => {}
    export const beforeAll = () => {}
    export const afterAll = () => {}
    const mock = (impl) => {
      const self = Object.assign((...args) => impl?.(...args), {
        mock: { calls: [] },
        mockImplementation(fn) { impl = fn; return self },
        mockReturnValue(value) { impl = () => value; return self },
        mockResolvedValue(value) { impl = async () => value; return self },
        mockReset() {}, mockRestore() {}, mockClear() {},
        [Symbol.dispose ?? Symbol.for('Symbol.dispose')]() {},
      })
      return self
    }
    export const vi = { fn: mock, spyOn: () => mock(), restoreAllMocks() {}, resetAllMocks() {}, mock() {} }
  `,
  // The optimise step is lightningcss's work; the records hold what the
  // compiler itself gives.
  optimize: `export const optimize = (code) => ({ code })`,
  recorder: `
    import * as tw from 'tailwindcss'
    export * from 'tailwindcss'
    export { default } from 'tailwindcss'
    export async function compile(css, options = {}) {
      const test = globalThis.__vitest.current
      const record = { test: test?.name ?? '', css, builds: [] }
      if (options.base !== undefined) record.base = options.base
      if (options.polyfills !== undefined) record.polyfills = options.polyfills
      const wrapped = { ...options }
      if (options.loadStylesheet) {
        record.sheets = []
        wrapped.loadStylesheet = async (id, base) => {
          const sheet = await options.loadStylesheet(id, base)
          record.sheets.push({ id, from: base, path: sheet.path, base: sheet.base, content: sheet.content })
          return sheet
        }
      }
      if (options.loadModule) {
        wrapped.loadModule = (...args) => {
          record.js = true
          return options.loadModule(...args)
        }
      }
      globalThis.__records.push(record)
      let compiled
      try {
        compiled = await tw.compile(css, wrapped)
      } catch (error) {
        record.error = String(error.message)
        throw error
      }
      record.sources = compiled.sources
      record.root = compiled.root
      record.features = compiled.features
      return {
        ...compiled,
        build(candidates) {
          const entry = { candidates: [...candidates] }
          record.builds.push(entry)
          try {
            entry.css = compiled.build(candidates)
          } catch (error) {
            entry.error = String(error.message)
            throw error
          }
          return entry.css
        },
      }
    }
  `,
}

const plugin = {
  name: 'harvest',
  setup(build) {
    build.onResolve({ filter: /^vitest$/ }, () => ({ path: 'vitest', namespace: 'shim' }))
    build.onResolve({ filter: /@tailwindcss-node\/src\/optimize$/ }, () => ({ path: 'optimize', namespace: 'shim' }))
    build.onResolve({ filter: /^(tailwindcss|dedent)$/ }, ({ path: id }) => ({ path: pathToFileURL(resolveESM(id)).href, external: true }))
    build.onResolve({ filter: /^\.\.?(\/|$)/ }, ({ path: id, resolveDir, importer }) => {
      const target = path.resolve(resolveDir, id)
      const isEntry = target === src || target === path.join(src, 'index')
      if (isEntry && (/\.test\.ts$/.test(importer) || importer.includes('test-utils')))
        return { path: 'recorder', namespace: 'shim' }
    })
    build.onLoad({ filter: /.*/, namespace: 'shim' }, ({ path: id }) => ({ contents: shims[id], loader: 'js', resolveDir: here }))
  },
}

function resolveESM(id) {
  return fileURLToPath(import.meta.resolve(id))
}

const work = fs.mkdtempSync(path.join(os.tmpdir(), 'tw4-harvest-'))
const files = {}
let count = 0
for (const name of FILES) {
  const outfile = path.join(work, name.replace(/\W/g, '-') + '.mjs')
  await esbuild.build({
    entryPoints: [path.join(src, name + '.test.ts')],
    outfile,
    bundle: true,
    format: 'esm',
    platform: 'node',
    target: 'node20',
    logLevel: 'error',
    plugins: [plugin],
    banner: { js: `import { createRequire as __cr } from 'node:module'; const require = __cr(${JSON.stringify(path.join(src, name + '.test.ts'))}); const __filename = ${JSON.stringify(path.join(src, name + '.test.ts'))}; const __dirname = ${JSON.stringify(path.dirname(path.join(src, name)))};` },
  })
  globalThis.__records = []
  await import(pathToFileURL(outfile).href)
  const state = globalThis.__vitest
  for (const test of state.tests) {
    test.pending = []
    state.current = test
    try {
      await test.fn({ expect: () => ({}) })
    } catch {}
    await Promise.all(test.pending)
  }
  files[name] = globalThis.__records
  count += globalThis.__records.length
  console.log(name, state.tests.length, 'tests,', globalThis.__records.length, 'compiles,',
    globalThis.__records.reduce((n, r) => n + r.builds.length, 0), 'builds')
}
fs.rmSync(work, { recursive: true })
fs.mkdirSync(path.dirname(out), { recursive: true })
fs.writeFileSync(out, gzipSync(JSON.stringify({ version: VERSION, files }), { level: 9 }))
console.log(count, 'records,', fs.statSync(out).size, 'bytes')
