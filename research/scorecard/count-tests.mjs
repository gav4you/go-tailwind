// Counts Tailwind 4's own tests, with those that a loop makes, by running its
// test files with stand-ins for vitest's functions, and compares them with the
// tests whose stylesheets are recorded here.
//
// Run: npm install esbuild dedent postcss fast-glob (in an empty folder)
//      node count-tests.mjs CHECKOUT FOLDER
//   CHECKOUT: tailwindlabs/tailwindcss at the tag of the recorded version
//   FOLDER:   the folder with esbuild
import fs from 'node:fs'
import { createRequire } from 'node:module'
import os from 'node:os'
import path from 'node:path'
import { pathToFileURL } from 'node:url'
import { gunzipSync } from 'node:zlib'

const [checkout, folder] = process.argv.slice(2).map((p) => path.resolve(p))
if (!folder) throw new Error('usage: node count-tests.mjs CHECKOUT FOLDER')
const installed = path.join(folder, 'package.json')
const require = createRequire(installed)
const esbuild = require('esbuild')
const source = path.join(checkout, 'packages/tailwindcss/src')
globalThis.__dirname = source
globalThis.__filename = path.join(source, 'index.ts')

const files = fs
  .readdirSync(path.join(checkout, 'packages'), { recursive: true })
  .filter((f) => /\.test\.[mc]?[tj]sx?$/.test(f) && !/(^|\/)(node_modules|fixtures)\//.test(f))
  .map((f) => path.join('packages', f))

// vitest: each test adds one to a counter, and nothing in it runs.
const vitest = `
const add = (n, a, b) => { if (typeof a === 'function' || typeof b === 'function') globalThis.__tests++ }
const each = (f) => (t, ...rest) => {
  let rows = t
  if (!Array.isArray(t) || 'raw' in t) {
    const columns = (t.raw[0].split('\\n').find((x) => x.trim()) || '').split('|').length
    rows = Array(Math.floor(rest.length / columns)).fill([])
  }
  return (n, fn) => rows.forEach((row, i) => f(n + i, (...c) => fn && fn(...(Array.isArray(row) ? row : [row]), ...c)))
}
export const describe = (n, a, b) => { const f = typeof a === 'function' ? a : b; if (typeof f === 'function') f() }
describe.each = each((n, f) => f())
describe.skip = () => {}
describe.only = describe.concurrent = describe
describe.runIf = describe.skipIf = () => describe
export const test = (n, a, b) => add(n, a, b)
test.each = test.for = each(add)
test.skip = test.todo = () => {}
test.only = test.concurrent = test.fails = test
test.runIf = test.skipIf = () => test
export const it = test, bench = () => {}
const any = new Proxy(function () {}, { get: (_, k) => (k === 'then' ? undefined : any), apply: () => any })
export const expect = any, vi = any, assert = any, assertType = any, expectTypeOf = any
export const beforeEach = () => {}, afterEach = beforeEach, beforeAll = beforeEach, afterAll = beforeEach, onTestFinished = beforeEach`

// Everything that is not installed, such as the native scanner.
const nothing = `
const any = new Proxy(function () {}, {
  get: (_, k) => (k === 'then' ? undefined : k === '__esModule' ? false : k === Symbol.toPrimitive ? () => 'x' : any),
  apply: () => any, construct: () => any })
module.exports = any`

const plugin = {
  name: 'stand-ins',
  setup(build) {
    const missing = (a) => ({ path: a.path, namespace: 'nothing' })
    build.onResolve({ filter: /^vitest$/ }, () => ({ path: 'vitest', namespace: 'vitest' }))
    build.onResolve({ filter: /(oxide|crates\/node)/ }, missing)
    build.onResolve({ filter: /^[^./]/ }, (a) => {
      if (a.kind === 'entry-point' || a.path.startsWith('node:')) return
      try {
        const found = require.resolve(a.path)
        if (!path.isAbsolute(found)) return { path: 'node:' + found, external: true }
        return found.startsWith(folder) ? { path: found } : missing(a)
      } catch {
        return missing(a)
      }
    })
    build.onLoad({ filter: /.*/, namespace: 'vitest' }, () => ({ contents: vitest }))
    build.onLoad({ filter: /.*/, namespace: 'nothing' }, () => ({ contents: nothing, loader: 'js' }))
  },
}

const out = fs.mkdtempSync(path.join(os.tmpdir(), 'count-tests-'))
const counts = {}
try {
  await Promise.all(
    files.map((file, i) =>
      esbuild.build({
        entryPoints: [path.join(checkout, file)],
        outfile: path.join(out, i + '.mjs'),
        bundle: true,
        format: 'esm',
        platform: 'node',
        target: 'es2022',
        supported: { 'top-level-await': true },
        logLevel: 'silent',
        loader: { '.css': 'text', '.html': 'text', '.node': 'empty' },
        banner: { js: `import { createRequire as makeRequire } from 'node:module'; const require = makeRequire(${JSON.stringify(installed)})` },
        plugins: [plugin],
      }),
    ),
  )
  for (const [i, file] of files.entries()) {
    globalThis.__tests = 0
    try {
      await import(pathToFileURL(path.join(out, i + '.mjs')))
    } catch (e) {
      console.error(`${file} stopped after ${globalThis.__tests} tests: ${e.message.slice(0, 120)}`)
    }
    counts[file] = globalThis.__tests
  }
} finally {
  fs.rmSync(out, { recursive: true })
}

const recorded = JSON.parse(gunzipSync(fs.readFileSync(new URL('../../testdata/tailwind4/upstream.json.gz', import.meta.url)))).files
let have = 0, of = 0, all = 0
for (const [file, n] of Object.entries(counts).sort((a, b) => b[1] - a[1])) {
  all += n
  const cases = recorded[file.replace('packages/tailwindcss/src/', '').replace('.test.ts', '')]
  if (cases) {
    const names = new Set(cases.map((c) => c.test)).size
    have += names
    of += n
  }
  console.log(String(n).padStart(6), file, cases ? `(${new Set(cases.map((c) => c.test)).size} recorded)` : '')
}
console.log(`${all} tests in ${files.length} files. Of the ${of} in files with stylesheets, ${have} are recorded.`)
process.exit(0)
