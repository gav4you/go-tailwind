// Records what cssnano makes of stylesheets when Tailwind 3's command runs it for
// --minify: the copy that is bundled in npm tailwindcss.
//
// The examples in cssnano.txt, for TestMinify in tailwind/:
//   node cssnano.mjs ../../testdata/minify.json
// Random stylesheets. The same count and seed give the same ones:
//   node cssnano.mjs <count> <seed> /tmp/cssnano.json.gz
//   CSSNANO_CASES=/tmp/cssnano.json.gz go test -run TestRandomMinify ../../tailwind
import fs from 'node:fs'
import Module, { createRequire } from 'node:module'
import path from 'node:path'
import { gunzipSync, gzipSync } from 'node:zlib'
import { stylesheets } from './css.mjs'
import { answer, random, runAll } from './random.mjs'

const require = createRequire(new URL('../package.json', import.meta.url))
const postcss = require('postcss')
process.env.BROWSERSLIST_IGNORE_OLD_DATA = '1'

const EXAMPLES = fs.readFileSync(new URL('cssnano.txt', import.meta.url), 'utf8').split(/\n{2,}/).filter((css) => !/^# /.test(css)).map((css) => css.trim())

/**
 * Loads cssnano with the options of Tailwind's command. It has a mistake: a regular
 * expression that finds what needs quotes in an address goes on where it was the
 * last time, so some lose them. Not here.
 */
function load() {
  const file = require.resolve('tailwindcss/peers/index.js')
  const text = fs.readFileSync(file, 'utf8')
  const wrong = `var escapeChars = /([\\s\\(\\)"'])/g;`
  if (text.split(wrong).length !== 2) throw new Error('cssnano has changed')
  const module = new Module(file)
  module.filename = file
  module.paths = Module._nodeModulePaths(path.dirname(file))
  module._compile(text.replace(wrong, () => `${wrong} escapeChars.test = (s) => /[\\s\\(\\)"']/.test(s);`), file)
  return module.exports.lazyCssnano()({ preset: ['default', { cssDeclarationSorter: false }] })
}

// What cssnano does depends on what the browsers of a project support
const BROWSERS = ['defaults', 'chrome 120', 'safari 9', 'edge 15', 'ie 11', 'ie 8', 'op_mini all']

// A copy of cssnano for each, because it remembers what the first browsers support
const copies = {}
/** Returns the minified CSS, or null for what it can't minify. */
async function minify(css, browsers) {
  copies[browsers] ??= load()
  process.env.BROWSERSLIST = browsers
  try {
    return (await postcss([copies[browsers]]).process(css, { from: undefined, map: false })).css
  } catch {
    return null
  }
}

/** Whether cssnano makes a mistake in this stylesheet that gotw doesn't repeat (NOTES.md, "The minifier for Tailwind 3"). */
function wrong(css, minified) {
  let comment = false
  postcss.parse(minified).walkRules((rule) => {
    comment ||= ((rule.raws.selector?.raw ?? rule.selector) + rule.raws.between).includes('/*')
  })
  return (
    // A comment that stays in a selector can become one of its own, so that
    // browsers skip the rule
    comment ||
    // Styles that a statement of the same name follows are lost: @layer a{b{c:d}}@layer a;
    [...css.matchAll(/@[^@;{}]+(?=;)/g)].some(([statement]) => css.includes(statement + '{') || css.includes(statement + ' {')) ||
    // A namespace that is empty, and "|" in a class and the like: |a, .b|c
    /(^|[^\w*-])\|(?!\|)|[.#:](\\[^]|[\w-])+\|/.test(css) ||
    // The third value and those after it are lost, which is invalid anyway
    /columns\s*:\s*[^\s;{}]+\s+[^\s;{}]+\s+[^\s;{}!]/.test(css) ||
    // Ratios of what are no numbers
    /NaN/.test(minified)
  )
}

let make
/** Random stylesheet number i, for some browsers. */
async function example(seed, i) {
  if (!make) {
    // The others are lightningcss's own tests, and what Tailwind 4 writes
    const fixture = new URL('../../testdata/tailwind4/optimize.json.gz', import.meta.url)
    const others = JSON.parse(gunzipSync(fs.readFileSync(fixture))).cases.map(({ css }) => css).filter((css) => css && css.length < 1500)
    make = [stylesheets(EXAMPLES), stylesheets([...EXAMPLES, ...others])]
  }
  const r = random(seed, i)
  const [browsers, css] = [r.pick(BROWSERS), r.pick(make)(r)]
  const minified = await minify(css, browsers)
  return minified === null || wrong(css, minified) ? null : { css, browsers, minified }
}

const { version } = require('tailwindcss/package.json')
const [, script, first, ...rest] = process.argv
console.warn = () => {}
if (first === 'answer') {
  answer((i) => example(+rest[0], i))
} else if (rest.length) {
  const [seed, out] = rest
  const cases = await runAll(script, [seed], +first)
  fs.writeFileSync(out, gzipSync(JSON.stringify({ version, cases }), { level: 9 }))
  console.log(cases.length, 'stylesheets')
} else {
  const cases = []
  for (const css of EXAMPLES) {
    const results = new Set()
    for (const browsers of BROWSERS) {
      const minified = await minify(css, browsers)
      if (minified === null) throw new Error(`cssnano can't minify ${css}`)
      if (!results.has(minified)) cases.push({ css, browsers, minified })
      results.add(minified)
    }
  }
  fs.writeFileSync(first, JSON.stringify({ version, cases }, null, '\t') + '\n')
  console.log(cases.length, 'examples')
}
