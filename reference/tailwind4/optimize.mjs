// Records what `optimize` in npm @tailwindcss/node, the last step of a
// production build, makes of random stylesheets, minified and not. They are what
// Tailwind compiles from those of stylesheets.mjs and from the class names of
// ../fuzz/tailwind4.mjs.
//
// To compare the port on other ones than those in the fixture:
//   node optimize.mjs <count> <seed> /tmp/optimize.json.gz
//   TAILWIND4_OPTIMIZE=/tmp/optimize.json.gz go test -run TestOptimize ../../internal/lightningcss
import fs from 'node:fs'
import { gzipSync } from 'node:zlib'
import { optimize } from '@tailwindcss/node'
import { answer, runAll } from '../fuzz/random.mjs'
import { compiledClassNames } from '../fuzz/tailwind4.mjs'
import { VERSION } from './lib.mjs'
import { compiledStylesheets } from './stylesheets.mjs'

const MODES = { minified: { minify: true }, pretty: { minify: false } }

/** The different stylesheets in recordings of what Tailwind compiles. */
export const stylesheetsIn = (cases) => [...new Set(cases.flatMap((c) => c.builds ?? []).map((b) => b.css).filter((css) => css !== undefined))]

/** Returns {css, minified, pretty}, or {css, error, line, column}. */
export function optimized(css) {
  const result = { css }
  try {
    for (const [mode, options] of Object.entries(MODES)) result[mode] = optimize(css, options).code
  } catch (e) {
    if (!e.loc) throw e
    return { css, error: e.message, line: e.loc.line, column: e.loc.column }
  }
  return result
}

const [, script, first, ...rest] = process.argv
if (script?.endsWith('/optimize.mjs')) {
  console.warn = () => {}
  const out = rest.at(-1)
  if (first === 'answer') {
    const sheets = JSON.parse(fs.readFileSync(out))
    answer((i) => optimized(sheets[i]))
  } else {
    const [count, seed] = [Math.ceil(first / 2), +rest[0]]
    const sheets = stylesheetsIn([...(await compiledStylesheets(count, seed)), ...(await compiledClassNames(count, seed))])
    fs.writeFileSync(out, JSON.stringify(sheets)) // for the processes that answer
    fs.writeFileSync(out, gzipSync(JSON.stringify({ version: VERSION, cases: await runAll(script, [out], sheets.length) })))
  }
}
