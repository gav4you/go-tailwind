// Records what cssnano makes of stylesheets when Tailwind 3's command runs it for
// --minify: the copy that is bundled in npm tailwindcss.
//
// The examples in cssnano.txt, and the random stylesheets that a file has already,
// for TestMinify and TestRandomMinify in tailwind/:
//   node cssnano.mjs ../../testdata/minify.json ../../testdata/random/cssnano.json.gz
// Other random stylesheets. The same count and seed give the same ones:
//   node cssnano.mjs <count> <seed> /tmp/cssnano.json.gz
//   CSSNANO_CASES=/tmp/cssnano.json.gz go test -run TestRandomMinify ../../tailwind
import fs from 'node:fs'
import { createRequire } from 'node:module'
import { gunzipSync } from 'node:zlib'
import { stylesheets } from './css.mjs'
import { paragraphs, peers, record } from './peers.mjs'
import { random } from './random.mjs'

const require = createRequire(new URL('../package.json', import.meta.url))
const postcss = require('postcss')
process.env.BROWSERSLIST_IGNORE_OLD_DATA = '1'

const EXAMPLES = paragraphs('cssnano.txt')

/**
 * Loads cssnano with the options of Tailwind's command. It has a mistake: a regular
 * expression that finds what needs quotes in an address goes on where it was the
 * last time, so some lose them. Not here.
 */
function load() {
  const wrong = `var escapeChars = /([\\s\\(\\)"'])/g;`
  const { lazyCssnano } = peers((code) => {
    if (code.split(wrong).length !== 2) throw new Error('cssnano has changed')
    return code.replace(wrong, () => `${wrong} escapeChars.test = (s) => /[\\s\\(\\)"']/.test(s);`)
  })
  return lazyCssnano()({ preset: ['default', { cssDeclarationSorter: false }] })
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

/** Records a random stylesheet, or returns null if there is nothing to compare. */
async function again({ css, browsers }) {
  const minified = await minify(css, browsers)
  return minified === null || wrong(css, minified) ? null : { css, browsers, minified }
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
  return again({ browsers: r.pick(BROWSERS), css: r.pick(make)(r) })
}

/** The examples, each for the first browsers that have a result of their own. */
async function examples() {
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
  return cases
}

console.warn = () => {}
await record({ examples, random: example, again })
