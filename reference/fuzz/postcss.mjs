// Records what the versions of PostCSS from 8.5.26 on read, write and split in
// different ways: the one in package.json and those before it that changed something.
//
// The examples below and random texts, for TestPostCSSRandom in tailwind/:
//   node postcss.mjs 1500 1 ../../testdata/random/postcss.json.gz
// Others. The same count and seed give the same ones:
//   node postcss.mjs <count> <seed> /tmp/postcss.json.gz
//   POSTCSS_CASES=/tmp/postcss.json.gz go test -run TestPostCSSRandom ../../tailwind
//
// A version is only in the recording where it gives something else than the one before.
// Needs the network, for the versions that are not in package.json.
import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import fs from 'node:fs'
import { createRequire } from 'node:module'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { gzipSync } from 'node:zlib'
import { random } from './random.mjs'

const OLDER = {
  '8.5.26': 'u82N74LFzG8ca+dD8puPnplTXoGH4fTPpVGuIbt36G3qvNlkvfD0lEAZSxaly3KX8TS/L1A1gsCEmvKmBcVbkQ==',
  '8.5.27': '79Iho8QeYyooJ8e9lCRyTVlyTAkS/kXBYKff6TMzS3kEWGQ8Ds5UEtXpGrSUDLUWok6QTvxeYy0GO8fopHnaSA==',
  '8.5.29': '49cGhUbXj8Qenv0iTMxA1cFBzxXoctpC9Ujd77t1WcbJIr6nF/eI7g/8MgxrYldFRuAXvja7xQRwavoW7kgrxQ==',
  '8.5.33': 'RVHEU9/Pp1Fnjr/MpAJsZoADukCKhfIi15OunEYiGktIkYLkPVvC1sioWolGDS7XByMTx9m/IGbro0Js13zhnQ==',
}

const EXAMPLES = [
  'a { background: url(a.png),url(/b/*.png) }',
  'a { b: url( /c/*.png ) }',
  'a { b: URL(c;d) }',
  'a { b: url c("d") url(e;f) }',
  'a { b: image-url(/c/*.png) }',
  'a { b: url(\n"c/*d" ) }',
  'a { b: c ! important }',
  'a { b: ! important }',
  'a { b: c !/* d */important ; e: f!\n IMPORTANT }',
  'a { b: c !d important }',
  'a { b: \\c\n"d" }',
  '\\a\r\nb\\c\td {}',
  'a { *--b:c; /* d */ }',
  'a { ;--b:c; /* d */ }',
  'a { b: c; ; --d:e; /* f */ }',
  'a { b: "</style>"; c: "<!--" }',
  '@a <!--b; /* <STYLE */',
  'a {}\n ; b {} ;; c { d: e }',
]
const LISTS = ['a,,b', 'a, ,b,', ',', ' , a', 'a/*,*/,b', 'a /* b c */ d', 'a(/*)*/,b),c', '"/*",a*/', 'a\\/*,b', 'a\rb\fc', '\r', 'a /* b', '.x:is( , .y), , .z']

const PARTS = ['a', 'b', ' ', '  ', '\n', '\r\n', '\t', '\f', ',', '-', 'é', '.a', '#fff', '&:hover', '"x"', "'y'", '/* c */', '/**/', '/*!*/', '%', 'calc(1px + (2px))', '[c]',
  'url(a.png)', ',url(/b/*.png)', 'url( /b/*.png )', 'URL(a;b)', "url( 'q' )", 'url(a\\)b)', 'image-url(a/b)', 'url', '\\9', '\\41 ', '\\41\n', '\\41\r\n', '\\a\f', '\\z',
  '!important', ' !IMPORTANT', '! important', '!/*x*/important', '!\n/*x*/ important', 'important', '!', '!x important', '<', '<style', '</style', '<!--', 'style', '!--']
const RARE = [':', ';', '{', '}', '(', ')', '[', ']', '"', "'", '\\', '/*', '*/', 'url(', 'url( "', ',url(/b/*.png', '@', '\ufeff']
const NAMES = ['a', 'b', '*c', '_d', '--e', '*--f', '_--g', '$h', '--style']
const HEADS = ['a', '.b,.c', 'b,,c', ', .d', '@media (x)', '@x', '@x <', 'a:url(b/c)', 'a:not( , .b)', '<style', '']
const LETTERS = ['a', 'b', ' ', ' ', ',', ',', '\t', '\r', '\f', '\n', '(', ')', '"', "'", '\\', '/*', '*/', ', ,', 'é', '/', '*', '\u00a0']

/** A random stylesheet. */
function stylesheet(r) {
  const part = () => (r.chance(0.02) ? r.pick(RARE) : r.pick(PARTS))
  const space = () => r.pick(['', '', ' ', '\n  '])
  const declaration = () => `${space()}${r.pick(NAMES)}${r.pick([':', ': ', ' :', '/* c */:'])}${r.list(1, 5, part).join('')}`
  const inside = () => r.list(0, 4, () => r.choose([
    [8, () => declaration() + r.pick([';', ';', ';', ' ;', ';;', '; ;'])],
    [2, () => `${space()}/* c */`],
    [1, () => `${space()}@y${r.list(0, 3, part).join('')};`],
  ])).join('') + r.pick(['', '', ' ', declaration()])
  const rule = () => `${space()}${r.pick(HEADS)}${r.pick(['', ' ', '/* c */'])}{${r.chance(0.15) ? rule() : inside()}}${r.pick(['', '', '', ';', ' ;'])}`
  return (r.chance(0.02) ? '\ufeff' : '') + r.list(1, 3, () => (r.chance(0.05) ? part() : rule())).join('') + space()
}

const reference = fileURLToPath(new URL('../', import.meta.url))
const require = createRequire(path.join(reference, 'package.json'))
process.env.NODE_PATH = path.join(reference, 'node_modules') // which has the packages that PostCSS needs
require('node:module').Module._initPaths()

const newest = require('postcss/package.json').version
const versions = { ...Object.fromEntries(Object.keys(OLDER).map((version) => [version, fetchOlder(version)])), [newest]: require('postcss') }

function fetchOlder(version) {
  const folder = fs.mkdtempSync(path.join(os.tmpdir(), `postcss-${version}-`))
  execFileSync('npm', ['pack', '--loglevel', 'error', `postcss@${version}`], { cwd: folder, stdio: ['ignore', 'ignore', 'inherit'], shell: process.platform === 'win32' })
  const file = `postcss-${version}.tgz`
  if (createHash('sha512').update(fs.readFileSync(path.join(folder, file))).digest('base64') !== OLDER[version]) throw new Error(`${file} is another file than before`)
  execFileSync('tar', ['-xzf', file], { cwd: folder }) // into the folder "package"
  return createRequire(path.join(folder, 'package/'))('./lib/postcss.js')
}

/** What each version gives, without those that give the same as the one before. */
function record(give) {
  let last
  const all = Object.entries(versions).map(([version, postcss]) => [version, give(postcss)])
  return Object.fromEntries(all.filter(([, result]) => JSON.stringify(result) !== last && (last = JSON.stringify(result))))
}

/** A node with its raws, as make-parser-fixtures.cjs has it. */
function dump(n) {
  const r = n.raws, block = n.nodes && { semicolon: r.semicolon, after: r.after, nodes: n.nodes.map(dump) }
  if (n.type === 'root') return block
  const { line, column } = n.source.start, node = { at: `${line}:${column}`, before: r.before }
  switch (n.type) {
    case 'comment': return { ...node, comment: r.left + n.text + r.right }
    case 'decl': return { ...node, prop: n.prop, between: r.between, value: n.value, raw: r.value?.raw, important: n.important && (r.important ?? ' !important') }
    case 'rule': return { ...node, selector: n.selector, raw: r.selector?.raw, between: r.between, ownSemicolon: r.ownSemicolon, ...block }
    case 'atrule': return { ...node, name: n.name, afterName: r.afterName, params: n.params, raw: r.params?.raw, between: r.between, ...block }
  }
}

/** The nodes of a stylesheet, how they are printed if that is not the same, and without some of their raws. */
function read(postcss, css) {
  try {
    const root = postcss.parse(css), printed = root.toString(), bare = root.clone()
    bare.walk((node) => { delete node.raws.semicolon })
    delete bare.raws.semicolon
    return { root: dump(root), printed: printed === css ? undefined : printed, bare: bare.toString() }
  } catch (error) {
    if (error.name !== 'CssSyntaxError') throw error
    return { error: error.message }
  }
}

const [, , count, seed, out] = process.argv
const all = (examples, make) => [...examples, ...Array.from({ length: +count }, (_, i) => make(random(+seed, i)))]
const cases = all(EXAMPLES, stylesheet).map((css) => ({ css, by: record((postcss) => read(postcss, css)) }))
const lists = all(LISTS, (r) => r.list(1, 8, () => r.pick(LETTERS)).join('')).map((text) => ({ text, by: record(({ list }) => [list.comma(text), list.space(text)]) }))
fs.writeFileSync(out, gzipSync(JSON.stringify({ version: newest, cases, lists }), { level: 9 }))
const differ = (list) => list.filter(({ by }) => Object.keys(by).length > 1).length
console.log(`${cases.length} stylesheets, ${cases.filter(({ by }) => by['8.5.26'].error).length} with an error, ${differ(cases)} not the same in all versions; ${lists.length} lists, ${differ(lists)}`)
