// Runs the tests that Tailwind has for its canonicalizer, and records what it gives for
// each list of class names in them: the oracle for TestCanonicalizeUpstream.
//
// Run: cd reference/tailwind4 && npm ci && node harvest-canonicalize.mjs <checkout>
//   <checkout>: a git checkout of tailwindlabs/tailwindcss, see canonicalize.mjs
// Writes ../../testdata/tailwind4/canonicalize-upstream.json.gz.
import esbuild from 'esbuild'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { writeFixture } from './lib.mjs'
import { sourceOf } from './modules.mjs'
import { vitest } from './vitest.mjs'

const here = path.dirname(fileURLToPath(import.meta.url))
const checkout = process.argv[2]
if (!checkout) throw new Error('usage: node harvest-canonicalize.mjs <tailwindcss checkout>')
const src = path.join(checkout, 'packages/tailwindcss/src')

const shims = {
  vitest,
  recorder: `
    import * as tw from ${JSON.stringify(path.join(src, 'index.ts'))}
    export async function __unstable__loadDesignSystem(css, options = {}) {
      const record = { test: globalThis.__vitest.current?.name ?? '', css, sheets: {}, modules: {}, calls: [] }
      const wrapped = { ...options }
      if (options.loadStylesheet) wrapped.loadStylesheet = async (id, base) => {
        const sheet = await options.loadStylesheet(id, base)
        record.sheets[id] = globalThis.__text(sheet.content)
        return sheet
      }
      if (options.loadModule) wrapped.loadModule = async (id, base, kind) => {
        const loaded = await options.loadModule(id, base, kind)
        record.modules[id] = globalThis.__sourceOf(loaded.module)
        return loaded
      }
      const system = await tw.__unstable__loadDesignSystem(css, wrapped)
      globalThis.__records.push(record)
      const original = system.canonicalizeCandidates
      system.canonicalizeCandidates = function (candidates, options) {
        const result = original.call(this, candidates, options)
        record.calls.push({ classes: [...candidates], ...options, result: [...result] })
        return result
      }
      return system
    }
  `,
}

const plugin = {
  name: 'harvest',
  setup(build) {
    build.onResolve({ filter: /^vitest$/ }, () => ({ path: 'vitest', namespace: 'shim' }))
    build.onResolve({ filter: /^lightningcss$/ }, () => ({ path: import.meta.resolve('lightningcss'), external: true }))
    build.onResolve({ filter: /^\.$/ }, ({ importer }) => {
      if (importer.endsWith('.test.ts')) return { path: 'recorder', namespace: 'shim' }
    })
    build.onLoad({ filter: /.*/, namespace: 'shim' }, ({ path: id }) => ({ contents: shims[id], loader: 'js', resolveDir: here }))
  },
}

// Some have the path of the checkout in them
const withoutFolder = (text) => text.replaceAll(path.resolve(checkout), '/tailwindcss')
globalThis.__sourceOf = (value) => withoutFolder(sourceOf(value))
const texts = []
globalThis.__text = (text) => {
  text = withoutFolder(text)
  if (!texts.includes(text)) texts.push(text)
  return texts.indexOf(text)
}
const records = (globalThis.__records = [])
const work = fs.mkdtempSync(path.join(os.tmpdir(), 'tw4-harvest-'))
const outfile = path.join(work, 'tests.mjs')
await esbuild.build({
  entryPoints: [path.join(src, 'canonicalize-candidates.test.ts')],
  bundle: true, format: 'esm', platform: 'node', target: 'node22', outfile, plugins: [plugin], logLevel: 'warning',
  define: { __dirname: JSON.stringify(src), __filename: JSON.stringify(path.join(src, 'canonicalize-candidates.test.ts')) },
  banner: { js: 'import { createRequire as __cr } from "node:module"; const require = __cr(import.meta.url);' },
})
await import(pathToFileURL(outfile))
const { tests } = globalThis.__vitest
let failed = 0
for (const test of tests) {
  globalThis.__vitest.current = { name: test.name, pending: [] }
  try {
    await test.fn()
  } catch (error) {
    failed++
    console.log('failed:', test.name, error.message)
  }
}
fs.rmSync(work, { recursive: true })
const used = records.filter((r) => r.calls.length)
console.log(`${tests.length} tests, ${failed} failed, ${used.length} stylesheets, ${used.reduce((n, r) => n + r.calls.length, 0)} lists`)
writeFixture('canonicalize-upstream', { texts, records: used })
