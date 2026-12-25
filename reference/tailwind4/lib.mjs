// What these scripts share: npm tailwindcss, compiled the way the Tailwind CLI
// compiles it, with the package's own CSS files for `@import "tailwindcss"`.
import fs from 'node:fs'
import path from 'node:path'
import { createRequire } from 'node:module'
import { fileURLToPath } from 'node:url'
import { gunzipSync, gzipSync } from 'node:zlib'
import { compile, __unstable__loadDesignSystem } from 'tailwindcss'

export const VERSION = '4.3.5'
const require = createRequire(import.meta.url)
export const root = path.dirname(require.resolve('tailwindcss/package.json'))
const { version } = JSON.parse(fs.readFileSync(path.join(root, 'package.json'), 'utf8'))
if (version !== VERSION) throw new Error(`tailwindcss is ${version}, need ${VERSION}`)

/** The files of the stylesheets that an `@import` can name. */
export const SHEETS = { tailwindcss: path.join(root, 'index.css') }
for (const name of ['theme', 'preflight', 'utilities']) {
  SHEETS[`tailwindcss/${name}`] = SHEETS[`tailwindcss/${name}.css`] = path.join(root, `${name}.css`)
}

export async function loadStylesheet(id) {
  if (!Object.hasOwn(SHEETS, id)) throw new Error(`no stylesheet ${id}`)
  return { path: id, base: '', content: fs.readFileSync(SHEETS[id], 'utf8') }
}

/** Loads a plugin that is installed here. */
export const loadModule = async (id, base) => ({ path: id, base, module: (await import(id)).default })

export const DEFAULT = '@import "tailwindcss";'
const options = { base: '', loadStylesheet, loadModule }
export const load = (css = DEFAULT) => compile(css, options)
export const loadDesignSystem = (css = DEFAULT) => __unstable__loadDesignSystem(css, options)

/** A small seeded generator (mulberry32), so that a list is the same each time. */
export function random(seed) {
  return () => {
    seed = (seed + 0x6d2b79f5) | 0
    let t = Math.imul(seed ^ (seed >>> 15), 1 | seed)
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296
  }
}

const here = path.dirname(fileURLToPath(import.meta.url))
const fixture = (name) => path.join(here, '../../testdata/tailwind4', `${name}.json.gz`)

export const readFixture = (name) => JSON.parse(gunzipSync(fs.readFileSync(fixture(name))))

export function writeFixture(name, data) {
  const text = JSON.stringify({ version: VERSION, ...data })
  // Another computer can pack the same data in another way
  if (fs.existsSync(fixture(name)) && gunzipSync(fs.readFileSync(fixture(name))).toString() === text) {
    console.log(`${name}.json.gz: the same as before`)
    return
  }
  const packed = gzipSync(text, { level: 9 })
  packed[9] = 0xff // the system it was made on, which is not part of the data
  fs.mkdirSync(path.dirname(fixture(name)), { recursive: true })
  fs.writeFileSync(fixture(name), packed)
  console.log(`${name}.json.gz: ${packed.length} bytes`)
}

/**
 * What npm tailwindcss gives for stylesheets with plugins: each of the cases has
 * a name, the stylesheet, and the class names.
 */
export async function recordCases(cases) {
  const recorded = []
  for (const [test, css, candidates] of cases) {
    const record = { test, css, base: '', builds: [{ candidates }] }
    recorded.push(record)
    try {
      const compiled = await load(css)
      record.features = compiled.features
      record.root = compiled.root
      record.sources = compiled.sources
      record.builds[0].css = compiled.build(candidates)
    } catch (error) {
      record.error = error.message
    }
    console.log(test, record.error ?? record.builds[0].css.length)
  }
  return recorded
}
