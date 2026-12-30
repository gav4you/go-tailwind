// Records what Prettier makes of stylesheets, with the options of Tailwind's upgrade tool:
// Prettier's own tests for CSS, and random stylesheets, half of them made of pieces and half
// of them cuts from the tests with something changed. The oracle for internal/prettiercss.
//
// Run: cd reference/upgrade && npm ci && node prettier.mjs <checkout> [count [seed]]
//   <checkout>: a git checkout of prettier/prettier with the tag 3.9.6
// Writes ../../testdata/tailwind4/upgrade-prettier.json.gz.
import fs from 'node:fs'
import { availableParallelism } from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { isMainThread, parentPort, Worker } from 'node:worker_threads'
import { format, version } from 'prettier'

const LIMIT = 5000 // milliseconds for one stylesheet

if (isMainThread) await record()
else {
  parentPort.on('message', async (css) => {
    try {
      parentPort.postMessage(await format(css, { parser: 'css', semi: true, singleQuote: true }))
    } catch {
      parentPort.postMessage(null)
    }
  })
}

/**
 * What Prettier makes of each stylesheet: null where it fails, and 0 where it never ends.
 * It runs in threads, because these can be stopped.
 */
async function formatAll(sheets) {
  const results = Array(sheets.length).fill(0)
  let next = 0
  const work = async () => {
    let worker
    while (next < sheets.length) {
      const i = next++
      worker ??= new Worker(fileURLToPath(import.meta.url))
      let timer
      const ended = await new Promise((resolve) => {
        worker.once('message', (result) => {
          results[i] = result
          resolve(true)
        })
        timer = setTimeout(resolve, LIMIT, false)
        worker.postMessage(sheets[i])
      })
      clearTimeout(timer)
      if (!ended) {
        await worker.terminate()
        worker = undefined
      }
    }
    await worker?.terminate()
  }
  await Promise.all(Array.from({ length: Math.min(availableParallelism(), 8) }, work))
  return results
}

async function record() {
  const { random, words } = await import('../fuzz/random.mjs')
  const { writeFixture } = await import('../tailwind4/lib.mjs')
  const [checkout, count = 4000, seed = 1] = process.argv.slice(2)
  if (!checkout) throw new Error('usage: node prettier.mjs <prettier checkout> [count [seed]]')
  const folder = path.join(checkout, 'tests/format/css')
  const own = fs.readdirSync(folder, { recursive: true }).filter((file) => file.endsWith('.css')).sort()
    .map((file) => fs.readFileSync(path.join(folder, file), 'utf8'))
    .filter((css) => !/^\ufeff?(?:---|\+\+\+)/.test(css)) // not those with front matter

  const values = words(`a b red RED #FFF #aBc 1px 1PX 0.50 .5 +.5 -0.0 1e3 1E+03px 10Q 5x 1.0e-7 url( url("a_b") 'x' "y" "it's" '\\'' var(--x) var(--x,)
    calc(1px+2px) min(1px,2px) theme(spacing.4) --a -- - + * / % = < > ~ | & ! !important !default , , , : : ; ( ) [ ] { } # . @ $ $x \\ \\: \\/ // U+26 u+0-7F
    and not or only from to FROM 100% 50.0% 1/2 initial INHERIT é 😀 漢字 --x:{a:b} ... $a... #{ #{$x} progid:X(a=1) data:image/png;base64,AA== http://x.y/z
    cubic-bezier(.4,0,.2,1) with as`)
    .concat('URL( x )', 'var(--x, )', 'calc( 1px + (2px*3) )', 'calc(-1 * var(--a))', 'theme("colors.red.500 / 50%")', '! important', '/* c */', '/* c\n d */', '// x', '1 / 2',
      'linear-gradient(to right,red 0%,blue 100%)', 'rgb(0 0 0/50%)', '\n', '\n', '\n\n', ' ', ' ', '  ', '\t', '\u00a0', '\f')
  const selectors = words(`a A DIV .a .A #a #A * & &-x &.b ::before :HOVER :hover :not(.a,.b) :nth-child(even) ::-webkit-Foo [a] [a=b] [a|=b] a|b *|* |a > + ~ >>> /deep/ > , ,
    .w-1\\.5 .w-1\\/2 .md\\:flex 50% from TO ( ) [ ] : :: . # | || "x" 'x' \\ 1.50 .5a %x :host(.x) :where() :--foo @ ! ; = $ é #{$a} .a:not(:first-child):hover>b`)
    .concat(':is( a , b )', ':nth-child( 2N + 1 )', '[ a = "b" ]', "[a='b' i]", '.a\\ b', '/* c */', ' ', ' ', '\n', '  ', '\t')
  const props = words(`color COLOR --x --X-y --_y $x @x *zoom _x grid grid-template-areas grid-template GRID-area font transition mask will-change src filter composes margin
    background unicode-range a:b -webkit-x grid-template-columns animation box-shadow content`)
  const names = words(`media MEDIA supports import IMPORT layer theme utility variant custom-variant apply tailwind config plugin source screen charset namespace keyframes KEYFRAMES
    font-face page container property custom-media custom-selector nest extend include mixin if else for each while return function use forward at-root warn debug define-mixin x foo:
    tw-bucket starting-style scope slot responsive variants reference counter-style`).concat('else if', '')
  const params = words(`(min-width:100px) screen Screen and AND not only or (width>=100px) (100px<=width<=200px) (--md) theme(--breakpoint-md) "x" 'x' "./a.css" url(x) layer(base)
    supports(display:grid) prefix(tw) source(none) theme(inline) , , base utilities,components x-* --x (display:grid) (--a:b) selector(a>b) (&:hover) $x ( ) { : // #{$a} "[&_p]" .a dark
    (1.50dppx) (min-resolution:1.50DPPX) 1.0 100PX static inline default '../x/y.js' hover:(a,b) !important w-[calc(1px+2px)] shadow-[0_0_1px_red] foo/50 \\ % = > < ...`)
    .concat('( min-width : 100px )', '(width >= theme(--breakpoint-md))', 'url( "x" )', ':--foo a,b', '/* c */', '// x', '--foo (a:b)', 'with (a:b)', 'as *', ' ', '\n', '  ')

  // What breaks a stylesheet comes less often, or Prettier would fail for nearly all of them
  const breaking = /^[(){}[\]"';@\\:,|]$|^\/\/|\/\*|#\{|^url\($/
  function make(r, depth) {
    const piece = (list) => {
      for (;;) {
        const word = r.pick(list)
        if (!breaking.test(word) || r.chance(0.04)) return word
      }
    }
    const some = (list, min, max) => r.list(min, max, () => piece(list)).join(r.chance(0.7) ? ' ' : r.pick(['', '\n']))
    const space = () => r.pick(['', '', ' ', '\n', '\n\n', ' \n \n ', '/* c */', ' /* c */ ', '\n/* c */\n', '/* prettier-ignore */', '\n/* prettier-ignore */\n', ';', '\r\n', '\f'])
    const small = () => r.chance(0.8) ? r.pick(['', ' ', '\n']) : space()
    const body = () => r.list(0, depth > 3 ? 0 : 3, () => make(r, depth + 1)).join('')
    return space() + r.pick([
      () => some(selectors, 1, r.chance(0.7) ? 3 : 8) + small() + '{' + body() + (r.chance(0.99) ? '}' : ''),
      () => r.pick(props) + small() + ':' + small() + some(values, r.chance(0.95) ? 1 : 0, r.chance(0.7) ? 4 : 14) + r.pick(['', '', '', '!important', ' ! important', ' !IMPORTANT']) + r.pick([';', ';', ';', '', ' ;', ';;']),
      () => r.pick(props) + ':' + some(values.slice(0, 50), 1, 4) + ';',
      () => '@' + r.pick(names) + r.pick([' ', ' ', ' ', '', '  ', '\n', '/* c */']) + some(params, 0, r.chance(0.8) ? 3 : 8) + (r.chance(0.5) ? small() + '{' + body() + '}' : r.pick([';', ';', '', ' ;'])),
      () => '@' + r.pick(names) + ' ' + some(values, 0, 6) + (r.chance(0.5) ? '{' + body() + '}' : ';'),
    ])() + space()
  }

  function change(r) {
    const all = r.pick(own).match(/\s+|[\w-]+|[^\s\w-]/gu) ?? []
    const start = r.pick(all.flatMap((_, i) => i === 0 || all[i - 1].includes('\n') ? [i] : [])) ?? 0
    const pieces = all.slice(start, start + 5 + r.upTo(60))
    for (let i = r.upTo(3); i > 0 && pieces.length; i--) {
      const at = r.upTo(pieces.length - 1)
      r.pick([
        () => pieces.splice(at, 1),
        () => pieces.splice(at, 0, r.pick(values)),
        () => pieces.splice(at, 0, r.pick(pieces)),
        () => (pieces[at] = r.pick(r.pick([values, selectors, params]))),
      ])()
    }
    let open = 0
    const css = pieces.join('').replace(/[{}]/g, (c) => c === '{' ? (open++, c) : open ? (open--, c) : '')
    return css + '}'.repeat(open)
  }

  const sheets = [...new Set(own.concat(Array.from({ length: Number(count) }, (_, i) => {
    const r = random(Number(seed), i)
    return i % 2 ? change(r) : r.list(1, 3, () => make(r, 0)).join('')
  })))]
  const results = await formatAll(sheets)
  const count0 = (kind) => results.filter((result) => result === kind).length
  console.log(`Prettier ${version}: ${sheets.length} stylesheets, ${count0(null)} with an error, ${count0(0)} without an end`)
  writeFixture('upgrade-prettier', { prettier: version, cases: sheets.map((css, i) => [css, results[i]]) })
}
