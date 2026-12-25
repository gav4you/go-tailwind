// Records which prefixes autoprefixer writes and takes out for the browsers of a
// project: the copy that is bundled in npm tailwindcss, for Tailwind 3's command.
//
// The examples in autoprefixer.txt, and the random stylesheets that a file has already,
// for TestPrefixes and TestRandomPrefixes in tailwind/:
//   node autoprefixer.mjs ../../testdata/autoprefixer/examples.json ../../testdata/random/autoprefixer.json.gz
// Other random stylesheets. The same count and seed give the same ones:
//   node autoprefixer.mjs <count> <seed> /tmp/autoprefixer.json.gz
//   AUTOPREFIXER_CASES=/tmp/autoprefixer.json.gz go test -run TestRandomPrefixes ../../tailwind
import { createRequire } from 'node:module'
import { stylesheets } from './css.mjs'
import { rewriter } from './damage.mjs'
import { peers, record } from './peers.mjs'
import { paragraphs, random } from './random.mjs'

const require = createRequire(new URL('../package.json', import.meta.url))
const postcss = require('postcss')
const { browserslist, lazyAutoprefixer } = peers((code) => `${code}\nmodule.exports.browserslist = require_browserslist()`)

const EXAMPLES = paragraphs(new URL('autoprefixer.txt', import.meta.url))
const COMMENTS = ['/* autoprefixer: off */', '/* autoprefixer: on */', '/* autoprefixer: ignore next */', '/* Autoprefixer:OFF */', '/* autoprefixer grid: off */', '/*! a */']
const NAMES = Object.keys(browserslist.data)

/**
 * Records a stylesheet for some browsers, with those that the queries select. The
 * result is null where autoprefixer stops with an error.
 */
async function again({ css, browsers }) {
  let selected
  try {
    selected = browserslist(browsers).filter((browser) => !browser.startsWith('node ')).sort().join(', ')
  } catch (error) {
    if (error.name !== 'BrowserslistError') throw error
    return { css, browsers, error: error.message }
  }
  process.env.BROWSERSLIST = browsers
  try {
    return { css, browsers, selected, prefixed: (await postcss(lazyAutoprefixer()).process(css, { from: undefined, map: false })).css }
  } catch {
    return null
  }
}

/** Random queries as projects have them in their browserslist config. */
function queries(r) {
  const query = () => {
    const name = r.pick(NAMES)
    const { versions } = browserslist.data[name]
    const version = () => r.pick(versions).split('-', 1)[0] // some are two in one, such as 15.2-15.3
    const compare = r.pick(['>', '>=', '<', '<='])
    return r.choose([
      [6, () => `${name} ${r.pick(versions)}`],
      [3, () => `${name} ${compare} ${version()}`],
      [2, () => `${name} ${[version(), version()].sort((a, b) => a - b).join('-')}`],
      [2, () => `last ${r.upTo(30)} ${r.pick(['', 'major '])}versions`],
      [2, () => `last ${r.upTo(60)} ${name} ${r.pick(['', 'major '])}versions`],
      [2, () => `${compare} ${r.pick([0, 0.01, 0.1, 0.5, 1, 2, 5])}%`],
      [1, () => `cover ${r.pick([10, 50, 90, 99, 99.9])}%`],
      [1, () => `since ${2008 + r.upTo(16)}${r.pick(['', '-06', '-02-28'])}`],
      [1, () => r.pick(['dead', 'defaults', 'firefox esr', 'op_mini all', 'unreleased versions', `unreleased ${name} versions`])],
    ])
  }
  if (r.chance(0.1)) return 'defaults'
  if (r.chance(0.1)) return `${r.pick(NAMES)} > 0`
  return r.list(0, 5, () => query() + r.pick([', ', ', ', ', ', ' or ', ' and ', ', not ', ' and not '])).join('') + query()
}

/**
 * Puts line breaks, spaces and comments between the declarations and rules of a
 * stylesheet. How they stand decides how autoprefixer lines up the ones that it adds.
 */
function spread(r, css) {
  const line = r.pick([
    () => '',
    (depth) => '\n' + '  '.repeat(depth),
    (depth) => '\n' + r.pick(['  ', '    ', '\t']).repeat(depth),
    () => r.pick(['', ' ', '\n', '\n  ', '\n\n', '\n    ', '\t', '\r\n']),
  ])
  const comments = r.chance(0.3) ? 0.1 : 0
  let depth = 0
  const after = (token) => token + line(depth) + (r.chance(comments) ? r.pick(COMMENTS) + line(depth) : '')
  return css.replace(/\/\*[^]*?\*\/|"(?:\\[^]|[^"\\])*"|'(?:\\[^]|[^'\\])*'|\\[^]|[{};]/g, (token) => {
    if (token === '{') return depth++, after(token)
    if (token === '}') return (depth = Math.max(0, depth - 1)), line(depth) + after(token)
    return token === ';' ? after(token) : token
  })
}

const make = stylesheets(EXAMPLES)
/** Random stylesheet number i, for random browsers. The next ones have the same, because their tables take most of the time. */
async function example(seed, i) {
  const r = random(seed, i)
  let css = spread(r, make(r))
  if (r.chance(0.2)) css = rewriter(r.next, COMMENTS)(css)
  return again({ css, browsers: queries(random(~seed, i >> 4)) })
}

/** The examples, each for the first browsers that have a result of their own. */
async function examples() {
  const cases = []
  for (const css of EXAMPLES) {
    const results = new Set()
    for (const browsers of ['defaults', 'last 8 versions', 'cover 100%', 'firefox > 0, ie > 0', 'safari 3.1 - 8, opera > 0']) {
      const { selected, ...result } = await again({ css, browsers }) ?? {}
      if (selected && !results.has(result.prefixed)) cases.push(result)
      results.add(result.prefixed)
    }
    if (!cases.some((example) => example.css === css)) throw new Error(`autoprefixer can't read this example: ${css}`)
  }
  return cases
}

console.warn = () => {}
await record({ examples, random: example, again })
