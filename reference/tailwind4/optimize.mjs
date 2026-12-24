// Records what `optimize` in npm @tailwindcss/node, the last step of a
// production build, makes of random stylesheets, minified and not. They are what
// Tailwind compiles from those of stylesheets.mjs and from the class names of
// ../fuzz/tailwind4.mjs.
//
// To compare the port on other ones than those in the fixture:
//   node optimize.mjs <count> <seed> /tmp/optimize.json.gz
//   TAILWIND4_OPTIMIZE=/tmp/optimize.json.gz go test -run TestOptimize ../../internal/lightningcss
import fs from 'node:fs'
import { fileURLToPath } from 'node:url'
import { gzipSync } from 'node:zlib'
import { optimize } from '@tailwindcss/node'
import * as lightningcss from 'lightningcss'
import { nextMinify } from '../fuzz/next.mjs'
import { answer, runSurely } from '../fuzz/random.mjs'
import { compiledClassNames } from '../fuzz/tailwind4.mjs'
import { VERSION } from './lib.mjs'
import { compiledStylesheets } from './stylesheets.mjs'

const MODES = { minified: { minify: true }, pretty: { minify: false } }

/** The different stylesheets in recordings of what Tailwind compiles. */
export const stylesheetsIn = (cases) => [...new Set(cases.flatMap((c) => c.builds ?? []).map((b) => b.css).filter((css) => css !== undefined))]

/** Returns {css, minified, pretty}, or {css, error, line, column}. */
function optimized(css) {
  const result = { css }
  try {
    for (const [mode, options] of Object.entries(MODES)) result[mode] = optimize(css, options).code
  } catch (e) {
    if (!e.loc) throw e
    return { css, error: e.message, line: e.loc.line, column: e.loc.column }
  }
  return result
}

/**
 * Returns what `optimize` would write if Tailwind was made for these older
 * browsers too. Without any it is what it writes.
 */
function optimizedFor(css, browsers) {
  const { Features, browserslistToTargets, transform } = lightningcss
  const once = (css) => transform({
    filename: 'input.css', code: Buffer.from(css), minify: true, errorRecovery: true,
    drafts: { customMedia: true }, nonStandard: { deepSelectorCombinator: true },
    include: Features.Nesting | Features.MediaQueries,
    exclude: Features.LogicalProperties | Features.DirSelector | Features.LightDark,
    targets: browserslistToTargets(['chrome 111', 'firefox 128', 'safari 16.4', 'ios_saf 16.4', ...browsers]),
  }).code.toString()
  return once(once(css)).replaceAll('@media not (', '@media not all and (')
}

/**
 * Records stylesheets, each given as {css}. With next: true the result also has what
 * Next makes of it, and for each list of browsers in older what `optimizedFor` does.
 * It is undefined where the real tools crash.
 */
export const recorded = (sheets) => runSurely(fileURLToPath(import.meta.url), sheets)

const [, script, first, ...rest] = process.argv
if (script?.endsWith('/optimize.mjs')) {
  if (first === 'answer') {
    console.warn = () => {}
    answer(({ css, next, older }) => {
      const result = optimized(css)
      if (next) result.next = nextMinify(lightningcss, css)
      if (older && !result.error) result.older = older.map((browsers) => ({ browsers, minified: optimizedFor(css, browsers) }))
      return result
    })
  } else {
    const [count, seed] = [Math.ceil(first / 2), +rest[0]]
    const sheets = stylesheetsIn([...(await compiledStylesheets(count, seed)), ...(await compiledClassNames(count, seed))])
    const cases = (await recorded(sheets.map((css) => ({ css })))).filter((c) => c)
    fs.writeFileSync(rest[1], gzipSync(JSON.stringify({ version: VERSION, cases })))
  }
}
