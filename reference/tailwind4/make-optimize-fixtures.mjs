// Writes optimize.json.gz: what the last step of a production build,
// `optimize` in npm @tailwindcss/node, makes of
//   the examples below,
//   the stylesheets that Tailwind makes in the other recordings,
//   and the stylesheets in lightningcss's own tests.
// Of the long lists of class names it only has the hashes.
//
// Run: cd reference/tailwind4 && npm ci && node make-optimize-fixtures.mjs
//   (after make-fixtures.mjs, which writes what it reads)
import fs from 'node:fs'
import { spawn } from 'node:child_process'
import { createHash } from 'node:crypto'
import { fileURLToPath } from 'node:url'
import { optimize } from '@tailwindcss/node'
import { readFixture, writeFixture } from './lib.mjs'

const EXAMPLES = [
  // Nesting is compiled, and rules that come together are merged
  '.a { color: red; &:hover { color: blue; } @media (width >= 40rem) { color: green; .b & { top: 0; } } }',
  '.a { @media (hover: hover) { &:hover { color: red; } } } .b { @media (hover: hover) { &:hover { color: red; } } }',
  '/*! kept */ /* dropped */ .a { color: red } /*! dropped too */',
  '\ufeff.a { color: red }',
  '',
  ' \n ',

  // Media queries of level 3
  '@media (400px <= width < 800px) { .a { color: red } }',
  '@media not (hover: hover) { .a { color: red } } @media not all and (hover: hover) { .b { color: red } }',
  '@media not (width >= 40rem) { .a { color: red } } @media not print { .b { color: red } }',
  '.a::before { content: "@media not (hover)"; }',

  // Left alone, although some of the browsers lack them
  '.a { color: light-dark(red, blue); color-scheme: light dark; margin-inline: 1px; inset-inline-start: 0 }',
  '.a:dir(rtl) { border-start-start-radius: 1px; text-align: start }',
  // And not
  '.a:lang(en, fr) { text-decoration: underline 10% }',
  '.a { user-select: none; backdrop-filter: blur(4px); mask: url(a.svg) center / contain no-repeat }',
  '.a { color: color-mix(in oklab, red 50%, blue); background: linear-gradient(in oklch, red, blue) }',
  '.a::selection, .b { color: red } .a:fullscreen, .c { color: red }',

  // @custom-media
  '@custom-media --modern (color), (hover); @media (--modern) and (width > 1024px) { .a { color: green } }',
  '@custom-media --a (hover); @custom-media --b (--a) and (color); @media not (--b) { .a { top: 0 } }',
  '@media (--late) { .a { top: 0 } } @custom-media --late print;',
  '@custom-media --none not all; @media (--none) { .a { top: 0 } } @media print, (--none) { .b { top: 0 } }',
  '@custom-media --not not print; @media (--not) { .a { top: 0 } } @media screen and (--not) { .b { top: 0 } }',
  '@custom-media --two (color), print; @media not (--two) { .a { top: 0 } }',
  '.a { @media (--x) { top: 0 } } @custom-media --x (width >= 1px);',
  '@custom-media --X (hover); @media (--x) { .a { top: 0 } }',
  '@custom-media --x (hover); @import "a.css"; @media (--x) { .a { top: 0 } }',
  '@custom-media x (hover); @custom-media --y; @import "a.css"; .a { top: 0 }',
  '@custom-media --x (--missing), print; @media not all and (--x) { .a { top: 0 } }',
  '@media (--missing) { .a { top: 0 } }',
  '.b { top: 0 }\r\n\t/* \u{1f600} */ @media (--missing) { .a { top: 0 } }',
  '.b { content: "\u{1f600}\u00e9" } @media (--missing) { .a { top: 0 } }',
  '.b { top: 0 }\f@supports (display: grid) {\n  .a { top: 0;\r @media (--missing) { top: 1px } } }',
  '@custom-media --a (--b); @custom-media --b (--a); .b { top: 0 } @media (--a) { .a { top: 0 } }',
  '@custom-media --a print; @media not (--a) { .a { top: 0 } }',
  '@custom-media --a print; @media (hover) and (not (--a)) { .a { top: 0 } }',

  // The combinators of Vue
  '.a >>> .b { color: red } .a /deep/ .b { color: red }',
  '.a>>>.b, .c/deep/.d { color: red } .e { >>> .f { color: red } /deep/ .g { color: red } }',
  '.a ::v-deep .b { color: red } .a :deep(.b) { color: red } .a::v-deep(.b) { color: red }',
  '.a /deep .b { color: red } .a / .b { color: blue } .a >> .b { color: green }',

  // How it is laid out
  '@import url(a.css); @import "b.css" layer(x) screen; @layer a, b; @namespace svg "http://www.w3.org/2000/svg"; .a { top: 0 }',
  '.a { grid-template-areas: "a b" "c d"; grid-template: [x] "a" 1px [y] [z] "b" 2px [w] / 1fr }',
  '@media print { .a { grid: "a a" 1px "b c" / 1fr 2fr; } @layer x { .b { grid-template-areas: "a" "b" } } }',
  '.a { grid-template-areas: ; } .b { color: red }',
  '.a { --x: { a: b }; --y:  a   b ; --z:; width: calc( 1px + var( --a ) ); }',
  '@font-face { font-family: A; src: url(a.woff2) format("woff2"), local(b) } @page :first { margin: 1px; @top-left { content: "a" } }',
  '@keyframes a { from { top: 0 } 50%, 60% { top: 1px } to { top: 2px } } @property --a { syntax: "<length>"; inherits: false; initial-value: 0px }',
  '@unknown a b { c d; e { f: g } } @unknown x; .a { @unknown y { z } color: red }',
  '.a { color: red !important; transition: opacity 1s, color .5s ease-in; font: bold 1rem/1.5 "A b", serif }',
]

const MODES = { minified: { minify: true }, pretty: { minify: false } }

function run(css) {
  const result = { css }
  try {
    for (const [mode, options] of Object.entries(MODES)) result[mode] = optimize(css, options).code
  } catch (e) {
    if (!e.loc) throw e
    return { css, error: e.message, line: e.loc.line, column: e.loc.column }
  }
  return result
}

/** All results, from a process of its own. */
function results() {
  return new Promise((resolve, reject) => {
    const child = spawn(process.execPath, [fileURLToPath(import.meta.url), '--child'], { stdio: ['ignore', 'pipe', 'inherit'] })
    const parts = []
    child.stdout.on('data', (part) => parts.push(part))
    child.on('error', reject)
    child.on('close', (code) => (code ? reject(new Error(`exit status ${code}`)) : resolve(JSON.parse(Buffer.concat(parts)))))
  })
}

const sha256 = (s) => createHash('sha256').update(s).digest('hex')

if (process.argv[2] === '--child') {
  console.warn = () => {}
  const compiled = [...Object.values(readFixture('upstream').files).flat(), ...readFixture('stylesheets').cases]
  const css = new Set([...EXAMPLES, ...compiled.flatMap((c) => (c.builds ?? []).map((b) => b.css)).filter((s) => s !== undefined)])
  const own = JSON.parse(fs.readFileSync(new URL('../../testdata/lightningcss/upstream.json', import.meta.url)))
  for (const [input] of own) css.add(input)
  const cases = [...css].map(run)
  for (const { name, css } of readFixture('classes').lists) {
    const { minified, pretty } = run(css)
    cases.push({ classes: name, minified: sha256(minified), pretty: sha256(pretty) })
  }
  process.stdout.write(JSON.stringify(cases))
} else {
  // lightningcss loses a rule now and then: when it looks for an earlier rule that
  // the new one replaces, about one time in 120 it takes the new one itself for
  // that, if the rules before were merged in a certain way. This depends on random
  // numbers that a process gets when it starts, so the result that most processes
  // give is the right one. NOTES.md says more.
  const all = await Promise.all(Array.from({ length: 9 }, results))
  let lost = 0
  const cases = all[0].map((_, i) => {
    const count = new Map()
    for (const cases of all) {
      const key = JSON.stringify(cases[i])
      count.set(key, (count.get(key) ?? 0) + 1)
    }
    if (count.size > 1) lost++
    return JSON.parse([...count].sort((a, b) => b[1] - a[1])[0][0])
  })
  console.log(`${lost} of ${cases.length} stylesheets came out differently now and then`)
  writeFixture('optimize', { cases })
}
