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
import { gunzipSync } from 'node:zlib'
import { stylesheets } from './css.mjs'
import { minify, mistaken, record } from './peers.mjs'
import { paragraphs, random } from './random.mjs'

const EXAMPLES = paragraphs(new URL('cssnano.txt', import.meta.url))

// What cssnano does depends on what the browsers of a project support
const BROWSERS = ['defaults', 'chrome 120', 'safari 9', 'edge 15', 'ie 11', 'ie 8', 'op_mini all']

/** Records a random stylesheet, or returns null if there is nothing to compare. */
async function again({ css, browsers }) {
  const minified = await minify(css, browsers)
  return minified === null || mistaken(css, minified) ? null : { css, browsers, minified }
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
