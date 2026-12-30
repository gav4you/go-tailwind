// The source maps that npm tailwindcss makes for recorded stylesheets, those that its last
// step makes of them, and the mistakes in stylesheets that it has a line and a column for.
import { createHash } from 'node:crypto'
import { createRequire } from 'node:module'
import { fileURLToPath } from 'node:url'
import { optimize, toSourceMap } from '@tailwindcss/node'
import { compile } from 'tailwindcss'
import { answer, runSurely } from '../fuzz/random.mjs'
import { loadStylesheet } from './lib.mjs'
import { run } from './modules.mjs'

const require = createRequire(import.meta.url)
const inTailwind = createRequire(require.resolve('@tailwindcss/node'))
const remapping = inTailwind('@jridgewell/remapping')
const { TraceMap, originalPositionFor } = createRequire(inTailwind.resolve('@jridgewell/remapping'))('@jridgewell/trace-mapping')

/**
 * What `optimize` in npm @tailwindcss/node makes of the source map of a stylesheet. It is
 * undefined if that is wrong: lightningcss counts bytes in a line, not characters, and no
 * line ends in what it prints as it was written, such as the value of a variable. A form
 * feed and a \r alone are line ends for it, but not in the map that it gets. A rule at the
 * end shows it: its place has to be right after both of the steps that `optimize` has, also
 * when what the first one has counted wrong is gone after the second.
 *
 * Places that repeat the one before are left out, and so are files without a place. Tailwind
 * does that itself, but only in a stylesheet with `@media not (`.
 */
export function optimizedMap(css, map, minify) {
  const options = { file: 'input.css', minify, map }
  const { code, map: result } = optimize(css, options)
  if (/[^\0-\x7f]|\f|\r(?!\n)/.test(css + code)) return
  const { length } = css.split('\n')
  const lines = JSON.stringify({ version: 3, sources: ['input.css'], names: [], mappings: 'AAAA' + ';AACA'.repeat(length) })
  const last = optimize(css + '\n.last { --a: b }', { ...options, map: lines })
  const above = last.code.slice(0, last.code.lastIndexOf('.last')).split('\n')
  if (originalPositionFor(new TraceMap(last.map), { line: above.length, column: above.at(-1).length }).line !== length + 1) return
  const { sources, mappings } = JSON.parse(remapping(result, () => null).toString())
  // lightningcss shortens the paths
  const before = JSON.parse(map)
  const files = sources.map((source) => before.sources.findIndex((path) => path.replace(/^(\.?\/)+/, '') === source))
  const contents = files.length > 0 && { sourcesContent: files.map((i) => before.sourcesContent[i]) }
  return JSON.stringify({ version: 3, sources: files.map((i) => before.sources[i]), names: [], mappings, ...contents })
}

/**
 * The maps for a record: { plain, minified, pretty }, with one for each build, or { error }
 * with the message about the mistake in it.
 */
export async function sourceMaps(record) {
  const find = (list, id, base) => list?.find((x) => x.id === id && x.from === base)
  const maps = { plain: [], minified: [], pretty: [] }
  try {
    const compiled = await compile(record.css, {
      from: 'input.css',
      ...(record.base !== undefined && { base: record.base }),
      ...(record.polyfills !== undefined && { polyfills: record.polyfills }),
      loadStylesheet: (id, base) => {
        const sheet = find(record.sheets, id, base)
        return sheet ? Promise.resolve({ ...sheet, path: id }) : loadStylesheet(id) // as in oracle.mjs
      },
      loadModule: async (id, base, kind) => {
        const module = record.modules.find((m) => m.id === id && m.from === base && m.kind === kind)
        return { path: '', base: module.base, module: run(module.source) }
      },
    })
    for (const { candidates } of record.builds) {
      const css = compiled.build(candidates)
      const map = toSourceMap(compiled.buildSourceMap()).raw
      maps.plain.push(map)
      maps.minified.push(optimizedMap(css, map, true))
      maps.pretty.push(optimizedMap(css, map, false))
    }
  } catch (error) {
    if (error.name === 'CssSyntaxError') return { error: error.message }
  }
  return maps
}

/**
 * The same as a hash of the maps, or the message, and a hash of the optimized maps. The
 * second is "minified …" where only the minified ones can be compared.
 */
async function hashes(record) {
  const hash = (maps, length) => createHash('sha256').update(maps.join('\n')).digest('hex').slice(0, length)
  const { error, plain, minified, pretty } = await sourceMaps(record)
  if (error) return { plain: error, optimized: '' }
  let optimized = hash([...minified, ...pretty], 8)
  if (minified.includes(undefined)) optimized = ''
  else if (pretty.includes(undefined)) optimized = `minified ${hash(minified, 8)}`
  return { plain: hash(plain, 16), optimized }
}

/** The hashes for many records. They are empty where the real tools crash. */
export async function recordSourceMaps(records) {
  const results = await runSurely(fileURLToPath(import.meta.url), records)
  return { plain: results.map((r) => r?.plain ?? ''), optimized: results.map((r) => r?.optimized ?? '') }
}

if (process.argv[1]?.endsWith('/source-maps.mjs')) {
  console.warn = () => {} // about CSS that is not valid
  // Of several imports with a mistake, Tailwind only waits for the first
  process.on('unhandledRejection', () => {})
  answer(hashes)
}
