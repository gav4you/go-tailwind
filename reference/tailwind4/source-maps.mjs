// The source maps that npm tailwindcss makes for recorded stylesheets, and the
// mistakes in them that it has a line and a column for.
import { createHash } from 'node:crypto'
import { toSourceMap } from '@tailwindcss/node'
import { compile } from 'tailwindcss'
import { loadStylesheet } from './lib.mjs'
import { run } from './modules.mjs'

/** The map of each build of a record, or the message about the mistake in it. */
export async function sourceMaps(record) {
  const find = (list, id, base) => list?.find((x) => x.id === id && x.from === base)
  const maps = []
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
      compiled.build(candidates)
      maps.push(toSourceMap(compiled.buildSourceMap()).raw)
    }
  } catch (error) {
    if (error.name === 'CssSyntaxError') return { error: error.message }
  }
  return { maps }
}

/** The same for many records. Of the maps only a hash is kept. */
export async function recordSourceMaps(records) {
  const recorded = []
  for (const record of records) {
    const { maps, error } = await sourceMaps(record)
    recorded.push(error ?? createHash('sha256').update(maps.join('\n')).digest('hex').slice(0, 16))
  }
  return recorded
}
