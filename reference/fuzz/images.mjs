// Records what svgo makes of the SVG images in a stylesheet when cssnano runs it:
// the copy that is bundled in npm tailwindcss.
//
// The examples in images.txt, for TestOptimize in internal/svgo:
//   node images.mjs ../../testdata/images.json
// Random images. The same count and seed give the same ones:
//   node images.mjs <count> <seed> /tmp/images.json.gz
//   IMAGE_CASES=/tmp/images.json.gz go test -run TestRandomImages ../../internal/svgo
import fs from 'node:fs'
import { createRequire } from 'node:module'
import { gzipSync } from 'node:zlib'
import { peers } from './peers.mjs'
import { answer, random, runAll } from './random.mjs'

const require = createRequire(new URL('../package.json', import.meta.url))
const { version } = require('tailwindcss/package.json')

const EXAMPLES = fs.readFileSync(new URL('images.txt', import.meta.url), 'utf8').split(/\n{2,}/).filter((svg) => !/^# /.test(svg)).map((svg) => svg.trimEnd())

let svgo
/** Returns the image and what it is afterwards, or only the image if svgo can't read it. */
function optimize(svg) {
  svgo ??= peers((code) => `${code}\nmodule.exports.svgo = require_svgo_node();`).svgo
  try {
    return { svg, optimized: svgo.optimize(svg).data }
  } catch {
    return { svg }
  }
}

/** The elements of images, with their attributes, and the values of these. */
function vocabulary(images) {
  const [elements, values] = [{}, {}]
  for (const [, name, attributes] of images.join('').matchAll(/<([\w:-]+)((?:\s+[\w:-]+\s*=\s*(?:"[^"]*"|'[^']*'))*)/g)) {
    elements[name] ??= new Set()
    for (const [, attribute, a, b] of attributes.matchAll(/([\w:-]+)\s*=\s*(?:"([^"]*)"|'([^']*)')/g)) {
      elements[name].add(attribute)
      const list = (values[attribute] ??= new Set())
      list.add((a ?? b).replaceAll('"', '&quot;'))
    }
  }
  const lists = (sets) => Object.fromEntries(Object.entries(sets).map(([name, set]) => [name, [...set]]))
  return { elements: lists(elements), values: lists(values) }
}

/** Numbers as they are in real icons, and some that are at a limit. */
function number(r, size = 24) {
  if (r.chance(0.04)) return r.pick(['-0', '1e-5', '1e-3', '.0005', '0.0004999', '1e2', '-1.5e-1', '00.5', '1000000', '0.99999999', '123456.789'])
  const x = (r.upTo(2e6) / 1e6 - 0.7) * size
  return r.chance(0.4) ? String(Math.round(x)) : x.toFixed(r.pick([1, 1, 2, 3, 4, 6]))
}

const ARGUMENTS = { m: 2, l: 2, h: 1, v: 1, c: 6, s: 4, q: 4, t: 2, a: 7, z: 0 }

/** A path of random commands, some of them parts of one circle. */
function pathData(r) {
  const separator = () => r.pick([' ', ' ', ',', ', '])
  const numbers = (count) => r.list(count, count, () => number(r, r.pick([1, 24, 24]))).join(separator())
  const circle = () => {
    const [size, digits, start] = [1 + r.upTo(20), 2 + r.upTo(4), r.upTo(3)]
    const k = 0.5522847498 * size
    const quarters = [[0, -k, size - k, -size, size, -size], [k, 0, size, size - k, size, size], [0, k, k - size, size, -size, size], [-k, 0, -size, k - size, -size, -size]]
    return r.list(1, 5, (i) => 'c' + quarters[(start + i) % 4].map((x) => +x.toFixed(digits)).join(' ')).join('')
  }
  const command = () => {
    if (r.chance(0.12)) return circle()
    const name = r.pick([...'mlhvcsqtazlhvcsa'])
    const argument = () => (name === 'a' ? [number(r, 10), number(r, 10), r.pick(['0', number(r, 180)]), r.upTo(1), r.upTo(1), numbers(2)].join(separator()).replace(/^-/, '') : numbers(ARGUMENTS[name]))
    return (r.chance(0.4) ? name.toUpperCase() : name) + (name === 'z' ? '' : r.list(1, 2, argument).join(' '))
  }
  return r.pick(['M', 'm']) + numbers(2) + r.list(0, 8, command).join('')
}

let make
/** Random image number i. */
function example(seed, i) {
  make ??= vocabulary(EXAMPLES)
  const { elements, values } = make
  const r = random(seed, i)
  const shapes = ['path', 'path', 'path', 'path', 'circle', 'rect', 'g', 'g', 'g']
  const value = (attribute) => {
    if (attribute === 'd' && r.chance(0.6)) return pathData(r)
    const text = r.pick(values[attribute])
    return r.chance(0.2) ? text.replace(/-?\d*\.?\d+/g, (x) => (r.chance(0.4) ? number(r) : x)) : text
  }
  const element = (depth) => {
    const name = r.chance(0.7) ? r.pick(shapes) : r.pick(Object.keys(elements))
    const attributes = new Set(name === 'path' ? ['d'] : [])
    for (let n = r.upTo(4); n > 0; n--) attributes.add(r.pick(elements[r.chance(0.8) && elements[name].length ? name : 'path']))
    const start = name + [...attributes].map((attribute) => ` ${attribute}="${value(attribute)}"`).join('')
    const content = name === 'text' || name === 'tspan' ? r.pick(['', 'a', ' a  b ', '&lt;']) : ''
    const inside = depth < 5 && (name === 'g' || r.chance(0.2)) ? r.list(0, 4, () => element(depth + 1)).join(r.pick(['', '\n'])) : ''
    return `<${start}>${content}${inside}</${name}>`
  }
  const root = r.list(0, 4, () => r.pick(elements.svg)).filter((name, at, all) => !name.startsWith('xmlns') && all.indexOf(name) === at)
  const start = root.map((name) => ` ${name}="${value(name)}"`).join('')
  const spaces = ' xmlns:xlink="http://www.w3.org/1999/xlink" xmlns:inkscape="http://www.inkscape.org/namespaces/inkscape" xmlns:sodipodi="http://sodipodi.sourceforge.net/DTD/sodipodi-0.dtd" xmlns:a="b"'
  const result = optimize(`<svg${spaces}${start}>${r.list(1, 5, () => element(1)).join('')}</svg>`)
  // Where a number can't be read, svgo writes NaN. gotw leaves the path as it is.
  return result.optimized?.includes('NaN') ? null : result
}

const [, script, first, ...rest] = process.argv
if (first === 'answer') {
  answer((i) => example(+rest[0], i))
} else if (rest.length) {
  const [seed, out] = rest
  const cases = await runAll(script, [seed], +first)
  fs.writeFileSync(out, gzipSync(JSON.stringify({ version, cases }), { level: 9 }))
  console.log(cases.length, 'images')
} else {
  fs.writeFileSync(first, JSON.stringify({ version, cases: EXAMPLES.map(optimize) }, null, 1) + '\n')
  console.log(EXAMPLES.length, 'examples')
}
