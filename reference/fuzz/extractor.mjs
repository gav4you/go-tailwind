// Makes random texts as pages have them, and records what Tailwind 3 takes for a class
// name in each of their lines (defaultExtractor), with a few separators and prefixes.
// Half as many random regular expressions come with them, and what Node matches: the port
// of that function has an engine of its own. The same count and seed give the same.
//
// To compare go4wind on others than those in the fixture:
//   node extractor.mjs <count> <seed> /tmp/extractor.json.gz
//   EXTRACTOR_CASES=/tmp/extractor.json.gz go test -run TestExtractorRandom ../../tailwind
import fs from 'node:fs'
import { createRequire } from 'node:module'
import { gzipSync } from 'node:zlib'
import { classNames } from './classes.mjs'
import { rewriter } from './damage.mjs'
import { answer, random, runAll, words } from './random.mjs'

const require = createRequire(import.meta.url)
const { defaultExtractor } = require('tailwindcss/lib/lib/defaultExtractor')

// Tailwind doesn't escape the separator, so some are a part of the expression
const SEPARATORS = [':', ':', ':', ':', ':', ':', '_', '--', '::', '.', '|', '?', '$']
const PREFIXES = ['', '', '', 'tw-', 'tw-', '-', 'é', 'a.', '[']

/** The characters that steer the expressions, and others. */
const CHARS = [...`[[]](){}''""\`\`:::///---__..@!\\<>=,#%$*&~^+?;|abzA019é \t\u00a0\u3000\ufeff\u2028`, '😀', '\ud83d', ' ', ' ', 'tw-']
const PARTS = words(`hover: md: group-hover/x: [&>*]: [&_p]: @[1px]/x: @[a]: data-[a=b]: aria-[c]:/ group-[.x]: peer-[.y]/z:
  supports-[display:grid]: hover_ [&_p]_ tw- -tw- !tw- p-1 -m-2 p-[1px] p-[calc(1px+2px)] bg-[url('x.png')] bg-[url("x")] bg-[\`y\`]
  text-[color:red] [color:red] [--x:1] [a:b[c]d] text-sm/6 bg-red/50 bg-red/[0.5] w-1/2 grid-cols-[1fr_2fr] font-['Foo_Bar']
  content-['a[b]'] before:content-[''] @apply @container inset-0.5 p-1.5 .5 1.5 a.b.c class="p-1" className={\`x fn('a','b') [a,b]
  ({['p-1']:x}) <div /> :class \\[x\\] md\\:p-1 !p-1 !* *:p-1 **:p-1 a--b a-b-[c]-d x-[y]-[z] x-[[y]] x-[y[z]w]`)
/** What stands next to each other in a word in ways that no page has. */
const PIECES = words(`[ [ ] ] : : - - / a a 1 _ " ' \` \\ { ( ) } $ = < > @ ! ! . % # * & , é 😀 tw- a- a:b -[ ]: ]/ @[ [' '] [\` \`] () []`)

/** How a list of classes stands in the files of front ends and of Go programs. */
const AROUND = [
  (list) => `<p class="${list.join(' ')}">`,
  (list) => `<p class='${list.join('\n  ')}'>text</p>`,
  (list) => `<div className={\`${list.join(' ')} \${active ? '${list[0]}' : "${list.at(-1)}"}\`}>`,
  (list) => `<div :class="{ '${list.join(' ')}': open, ${list[0]}: !open }">`,
  (list) => `<div class:${list.join('={a} class:')} class={b}>`,
  (list) => `<div x-bind:class="! open ? '${list.join(' ')}' : ''">`,
  (list) => `clsx('${list.join("', '")}', { ['${list[0]}']: x })`,
  (list) => `cva("${list.join(' ')}", { variants: { size: { sm: ["${list.join('", "')}"] } } })`,
  (list) => `const a = ${JSON.stringify({ [list[0]]: list })}`,
  (list) => `Div(Class("${list.join(' ')}"), g.If(x, Class(\`${list[0]}\`)))`,
  (list) => `<div class={ "${list.join(' ')}", templ.KV("${list[0]}", x) }>`,
  (list) => `<a class="${list[0]} {{ if .Active }}${list.join(' ')}{{ else }}${list.at(-1)}{{ end }}">`,
  (list) => `@class(['${list.join(' ')}' => $x, "${list[0]}"])`,
  (list) => `.${list.join('.')} { @apply ${list.join(' ')}; }`,
  (list) => `%div.${list.join('.')}{ class: "${list[0]}" }`,
  (list) => `[${list[0]}](# "x"){.${list.join(' .')}}`,
  (list) => list.join('\r\n'),
  (list) => list.join(','),
]

/** Returns a text of one line or more. */
function text(r, { separator, prefix }) {
  const some = r.list(1, 8, () => r.pick(PIECES))
  const line = () => r.list(1, 20, () => (r.chance(0.4) ? r.pick(CHARS) : r.pick(PARTS) + (r.chance(0.3) ? r.pick(CHARS) : '') + (r.chance(0.25) ? ' ' : ''))).join('')
  const page = () => {
    const className = classNames(r, { values: ['brand', 'a.b'], variants: ['mine'], classes: ['btn', 'x_y'], prefix, separator })
    return r.list(1, 3, () => r.pick(AROUND)(r.list(1, 8, className))).join(r.pick(['\n', '', ' ']))
  }
  return r.choose([
    [4, page],
    [4, () => rewriter(r.next, [...PARTS, ...PIECES])(page())],
    [3, line],
    [3, () => r.list(1, 3, () => r.list(1, 16, () => r.pick(some)).join('')).join(' ')],
    // Long, and always the same
    [1, () => r.list(20, 300 / Math.max(3, some.join('').length), () => (r.chance(0.95) ? r.pick(some) : r.pick(PARTS))).join('')],
  ])
}

const extractors = new Map()

/** Returns text number index of a seed, with what Tailwind finds in its lines. */
function extracted(seed, index) {
  const r = random(seed, index)
  const config = { separator: r.pick(SEPARATORS), prefix: r.pick(PREFIXES) }
  const key = JSON.stringify(config)
  if (!extractors.has(key)) extractors.set(key, defaultExtractor({ tailwindConfig: config }))
  const extract = extractors.get(key)
  const string = text(r, config).toWellFormed() // as from a file
  // getClassCandidates in lib/expandTailwindAtRules.js
  return { ...config, text: string, found: string.split('\n').map((line) => extract(line.trim())) }
}

const QUANTIFIERS = ['*', '+', '?', '{2}', '{0,2}', '{1,}', '*?', '+?', '??', '{1,2}?']

/** Returns regular expression number index of a seed, with what it matches in a few texts. */
function matched(seed, index) {
  const r = random(~seed, index)
  let groups = 0
  const term = (depth) => {
    const [assertion, back, ahead, not, group, noGroup] = [5, 6, 7, 8, 9, 12]
    const kind = r.upTo(depth > 0 ? 13 : 6)
    if (kind === assertion) return r.pick(['^', '$', '\\b', '\\B'])
    if (kind === back) return '\\#' // a group's number, once it is known how many there are
    if (kind === ahead) return `(?=${alternatives(depth - 1)})`
    if (kind === not) return `(?!${alternatives(depth - 1)})`
    let atom = r.pick(['a', 'b', 'c', '.', '[ab]', '[^a]', '\\w', '\\s'])
    if (kind >= noGroup) atom = `(?:${alternatives(depth - 1)})`
    else if (kind >= group) groups++, (atom = `(${alternatives(depth - 1)})`)
    return atom + (r.chance(0.5) ? r.pick(QUANTIFIERS) : '')
  }
  const sequence = (depth) => r.list(1, 3, () => term(depth)).join('')
  const alternatives = (depth) => r.list(1, r.chance(1 / 3) ? 2 : 1, () => sequence(depth)).join('|')
  const source = alternatives(3).replace(/\\#/g, () => (groups ? '\\' + (1 + r.upTo(Math.min(groups, 9) - 1)) : 'a'))
  const inputs = r.list(4, 4, () => r.list(0, 9, () => r.pick([...'aaabbc '])).join(''))
  return { source, inputs, matches: inputs.map((input) => input.match(new RegExp(source, 'g')) ?? []) }
}

const [, script, count, seed, out] = process.argv
if (count === 'answer') {
  answer((i) => ({ text: extracted(+seed, i), regex: i % 2 ? undefined : matched(+seed, i) }))
} else {
  const cases = await runAll(script, [seed], +count)
  const { version } = require('tailwindcss/package.json')
  const texts = cases.map(({ text }) => text)
  const regexes = cases.flatMap(({ regex }) => regex ?? [])
  fs.writeFileSync(out, gzipSync(JSON.stringify({ version, texts, regexes }), { level: 9 }))
}
