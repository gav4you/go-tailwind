// Records what npm lightningcss makes of CSS such as people write by hand: as the
// last step of Tailwind 4, for the browsers that Tailwind is made for and for older
// ones, and as the step that Next has after Tailwind.
//
// The examples in any-css.txt, and the random stylesheets that a file has already, for
// TestOptimize in internal/lightningcss:
//   node any-css.mjs ../../testdata/lightningcss/examples.json.gz ../../testdata/random/lightningcss.json.gz
// Other random stylesheets. The same count and seed give the same ones:
//   node any-css.mjs <count> <seed> /tmp/any-css.json.gz
//   TAILWIND4_OPTIMIZE=/tmp/any-css.json.gz go test -run TestOptimize ../../internal/lightningcss
import fs from 'node:fs'
import { gunzipSync, gzipSync } from 'node:zlib'
import { alone, stylesheets } from '../fuzz/css.mjs'
import { paragraphs, random } from '../fuzz/random.mjs'
import { VERSION } from './lib.mjs'
import { recorded } from './optimize.mjs'

const EXAMPLES = paragraphs(new URL('any-css.txt', import.meta.url))

/** The examples, and each of their parts alone, for browsers from all times. */
function examples() {
  const older = [
    [], ['chrome 99', 'safari 15.4', 'firefox 97'], ['chrome 109'], ['ie 11'], ['safari 9', 'ios_saf 9'], ['chrome 25', 'firefox 15', 'opera 12'],
    ['android 4', 'samsung 5', 'edge 15'], ['ie 9', 'safari 7', 'chrome 10'],
  ]
  return [...new Set([...EXAMPLES, ...EXAMPLES.flatMap(alone)])].map((css) => ({ css, next: true, older }))
}

// The first and the last version to try. Tailwind needs cascade layers, which are in
// the version between them. Older ones than the first have gradients that nobody else
// has, and the port does not write them.
const VERSIONS = {
  android: [4, 99, 110], chrome: [10, 99, 110], edge: [12, 99, 110], firefox: [2, 97, 127], ie: [6, 6, 11],
  ios_saf: [7, 15, 16], opera: [10, 86, 97], safari: [7, 15, 16], samsung: [4, 18, 22],
}

function browsers(r) {
  const recent = r.chance(0.5)
  return r.list(1, 4, () => {
    const name = r.pick(Object.keys(VERSIONS))
    const [first, layers, last] = VERSIONS[name]
    const from = recent ? layers : first
    return `${name} ${from + r.upTo(last - from)}${/saf/.test(name) ? `.${r.upTo(6)}` : ''}`
  })
}

/** Random stylesheets, each for some older browsers. */
function randomOnes(count, seed) {
  const upstream = JSON.parse(fs.readFileSync(new URL('../../testdata/lightningcss/upstream.json', import.meta.url)))
  const make = stylesheets([...EXAMPLES, ...upstream.map(([css]) => css)])
  return Array.from({ length: count }, (_, i) => {
    const r = random(seed, i)
    return { css: make(r), next: true, older: [browsers(r)] }
  })
}

/** Those that a file has. */
function again(file) {
  const { cases } = JSON.parse(gunzipSync(fs.readFileSync(file)))
  return cases.map(({ css, older = [] }) => ({ css, next: true, older: older.map((o) => o.browsers) }))
}

async function write(file, sheets) {
  const cases = (await recorded(sheets)).filter((c) => c)
  fs.writeFileSync(file, gzipSync(JSON.stringify({ version: VERSION, cases }), { level: 9 }))
  console.log(cases.length, 'cases in', file)
}

const [, , first, ...rest] = process.argv
if (rest.length === 2) {
  await write(rest[1], randomOnes(+first, +rest[0]))
} else {
  await write(first, examples())
  for (const file of rest) await write(file, again(file))
}
