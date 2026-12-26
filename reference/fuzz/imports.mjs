// Makes random projects with stylesheets that import each other, and records what
// postcss-import makes of them, and of some of them Tailwind 3's command, which uses it
// too (record in ../make-import-fixtures.cjs). The same count and seed give the same.
//
// To compare go4wind on others than those in the fixture:
//   node imports.mjs <count> <seed> /tmp/imports.json.gz
//   IMPORT_CASES=/tmp/imports.json.gz go test -run TestImportRandom ../../tailwind
import fs from 'node:fs'
import { createRequire } from 'node:module'
import path from 'node:path'
import { gzipSync } from 'node:zlib'
import { rewriter } from './damage.mjs'
import { answer, lines, random, runAll, words } from './random.mjs'

const require = createRequire(import.meta.url)
const { record } = require('../make-import-fixtures.cjs')

const FOLDERS = ['', '', 'styles', 'styles', 'styles/deep']
const PACKAGES = words('ui ui @s/kit @s/kit a lib.css')
const NAMES = [...words('a.css a.css b.css b.css index.css index.css main.css _x.css a.b.css x.css.css a index é.css #a.css %20.css'), 'a b.css']

const LAYERS = words('a a b x.y tailwind components utilities')
const MEDIA = lines(`
  screen
  screen
  print
  all
  not all
  only screen
  screen and (min-width: 640px)
  (min-width: 640px)
  (min-width:640px)
  (width >= 600px)
  not (hover: hover)
  (prefers-color-scheme: dark)
  supports(display: grid)
  supports(display: grid) screen
  screen(md)
  theme(screens.md)
  /* c */ screen
  screen /* c */
  Screen
  x
  !x
  "x"
`)

const HEADS = lines(`
  @layer a, b;
  @layer x;
  /* head */
  /*! kept */
  /**/
`)
const SELECTORS = words('.a .b .c .d .a:hover .b>.c h1 .a,.b')
const DECLARATIONS = lines(`
  color: red
  color: blue
  margin: 0
  color: theme(colors.red.500)
  @apply p-4
  @apply flex hover:underline
  background: url(./x.png)
  background: url("../img/x.png")
  --x: 1px
  color: red !important
`)
const BLOCKS = lines(`
  @layer components
  @layer components
  @layer utilities
  @layer utilities
  @layer base
  @layer a
  @media print
  @media print
  @media screen, print
  @media (min-width: 640px)
  @media (min-width: theme(screens.md))
  @media screen(md)
  @media
  @supports (display: grid)
  @screen md
`)
const OTHER = lines(`
  /* c */
  /*! c */
  @font-face { font-family: X; src: url(x.woff2) }
  @keyframes spin { to { rotate: 360deg } }
  @media print { }
  @layer b;
  @charset "utf-8";
  @namespace svg url(http://www.w3.org/2000/svg);
  .a { }
`)

/** What a sheet looks like: its rules have one line in the lists above. */
const STYLES = [
  (css) => css,
  (css) => css.replace(/ \{ /g, ' {\n  ').replace(/; (?=[^ ])/g, ';\n  ').replace(/ \}/g, '\n}'),
  (css) => css.replace(/ \{ /g, ' {\n\t').replace(/; (?=[^ ])/g, ';\n\t').replace(/ \}/g, ';\n}'),
  (css) => css.replace(/\s*([{};:,])\s*/g, '$1'),
]
const RULES = ['@', '@import', '@import "./a.css"', '@import "./a.css";', '@import url(b);', '@charset "x";', '@media', '@layer a{', '@layer components{', '@tailwind utilities', 'layer', 'layer(', 'url(']

/** Returns project number index of a seed: {files, links, input, content}. */
function project(seed, index) {
  const r = random(seed, index)
  const folders = [...FOLDERS]
  for (const name of r.list(1, 3, () => r.pick(PACKAGES))) {
    const folder = path.join(r.pick(['', '', '', 'styles']), r.pick(['node_modules', 'node_modules', 'node_modules', 'web_modules']), name)
    folders.push(folder, folder, `${folder}/dist`)
  }
  const files = {}, packages = {}, links = {}
  const input = r.pick(['in.css', 'in.css', 'styles/in.css'])
  const isUsed = (file) => Object.keys({ ...files, [input]: '' }).some((other) => other === file || other.startsWith(file + '/') || file.startsWith(other + '/'))
  for (const file of r.list(4, 12, () => path.join(r.pick(folders), r.pick(NAMES)))) if (!isUsed(file) && !folders.includes(file)) files[file] = ''
  const sheets = Object.keys(files)
  if (r.chance(0.2)) {
    const link = path.join('node_modules', r.pick(PACKAGES)), to = r.pick(folders)
    if (!isUsed(link) && !(link + '/').startsWith(to + '/') && sheets.some((file) => file.startsWith(to + '/'))) links[link] = path.relative(path.dirname(link), to)
  }

  // The path of a file as in a package.json or an @import
  const vary = (file) => {
    if (r.chance(0.2)) file = file.replace(/\.css$/, '')
    if (r.chance(0.3)) file = file.replace(/(^|\/)index(\.css)?$/, '$1') || '.'
    if (r.chance(0.04)) file = path.dirname(file)
    if (r.chance(0.04)) file = file.replace('/', r.pick(['//', '/./', '/x/../']))
    if (r.chance(0.06)) file += r.pick(['/', '/', '?x', '#x', '.css'])
    return file
  }
  for (const folder of new Set(folders)) {
    const own = sheets.filter((file) => file.startsWith(folder + '/')).map((file) => file.slice(folder.length + 1))
    if (!own.length || isUsed(`${folder}/package.json`) || !r.chance(folder.includes('_modules/') ? 0.6 : 0.1)) continue
    // Without ./. or .., with which the search for a file has no end if it comes back
    const field = () => r.choose([
      [12, () => ((file) => (r.chance(0.5) || /^\.\/?$/.test(file) ? file : `./${file}`))(vary(r.pick(own)))],
      [1, () => r.pick(['.', './', '', 'missing.css', 'missing', './missing/', 'index.js', 'dist', './dist/'])],
      [0.3, () => r.pick([null, 5, false, true, ['./a.css'], {}])],
    ])
    const data = { name: 'x' }
    if (r.chance(0.6)) data.style = field()
    if (r.chance(0.6)) data.main = field()
    packages[folder] = data
    files[`${folder}/package.json`] = r.chance(0.95) ? JSON.stringify(data) : r.pick(['', '{', 'null', '\ufeff{"style":"a.css"}', '{"style":"a.css",}'])
  }

  // The sheet that an `@import` in a folder finds, roughly: links are not looked at
  const asFile = (file) => [file, `${file}.css`].find((name) => name in files)
  const asFolder = (folder, depth = 0) => {
    const { style, main } = packages[folder] ?? {}
    const to = style || (/\.css$/.test(main) ? main : 'index.css')
    if (typeof to !== 'string' || depth > 3) return
    const at = path.join(folder, to).replace(/\/$/, '')
    return asFile(at) ?? asFolder(at, depth + 1) ?? asFile(`${folder}/index`)
  }
  const at = (file) => (file.endsWith('/') ? undefined : asFile(file)) ?? asFolder(file.replace(/\/$/, ''))
  const find = (folder, id) => {
    let file = at(path.join(folder, id))
    for (let dir = folder; !file; dir = path.dirname(dir)) {
      file = at(path.join(dir, 'web_modules', id)) ?? at(path.join(dir, 'node_modules', id))
      if (dir === '.') break
    }
    return file
  }

  /** The rest of an `@import` behind its uri. */
  const condition = () => {
    const layer = () => r.pick([`layer(${r.pick(LAYERS)})`, `layer(${r.pick(LAYERS)})`, `layer( ${r.pick(LAYERS)} )`, r.chance(0.02) ? r.pick(['layer', 'layer()']) : 'LAYER(a)'])
    const media = () => r.list(1, r.chance(0.3) ? 3 : 1, () => r.pick(MEDIA)).join(r.pick([',', ', ', ' , ']))
    const list = r.choose([[6, () => []], [2, () => [layer()]], [3, () => [media()]], [1, () => [layer(), media()]], [0.1, () => [media(), layer()]]])
    return list.map((part) => (r.chance(0.97) ? ' ' : r.pick(['', '  ', '/**/', ' /* c */ ', '\n  '])) + part).join('')
  }
  // Each time around in a circle of sheets, their media queries and layers are added to
  // the others, without an end. So circles are only in projects that have none
  const hasCircles = r.chance(0.1)
  /** An `@import` in the sheet with a number, or in the input, which has -1. */
  const importOf = (own) => {
    const folder = path.dirname(sheets[own] ?? input), later = sheets.slice(own + 1)
    const near = () => {
      const file = r.pick(hasCircles ? sheets : later)
      const inside = file.split(/(?:node|web)_modules\//)
      const relative = path.relative(folder, file)
      for (let i = 0; i < 5; i++) {
        const id = r.choose([
          [inside.length > 1 && 6, () => vary(inside.at(-1))],
          [inside.length > 1 && 4, () => inside.at(-1).split('/').slice(0, inside.at(-1)[0] === '@' ? 2 : 1).join('/')],
          [inside.length > 1 ? 1 : 10, () => (relative[0] !== '.' && r.chance(0.7) ? './' : '') + vary(relative)],
        ])
        const found = find(folder, id)
        if (found ? hasCircles || later.includes(found) : r.chance(0.01)) return id
      }
      return r.chance(0.05) ? '/ROOT/' + file : relative
    }
    const uri = r.choose([
      [later.length && 20, near],
      [2, () => `tailwindcss/${r.pick(words('base components utilities base.css utilities.css screens variants tailwind.css'))}`],
      [1.5, () => r.pick(['https://x.example/a.css', '//x.example/b.css', 'HTTP://x.example/c.css', 'https://x.example/css2?family=A:wght@400;700&display=swap', 'x://y'])],
      [1, () => `data:text/css;base64,${Buffer.from(sheet(sheets.length)).toString(r.pick(['base64', 'base64', 'base64url']))}`],
      [0.05, () => r.pick(['missing.css', './missing', 'data:text/css,.a{}', 'tailwindcss', 'missing/a.css', ''])],
    ])
    const text = r.pick([() => `"${uri}"`, () => `"${uri}"`, () => `'${uri}'`, () => `url(${uri})`, () => `url("${uri}")`, () => `url('${uri}')`, () => `url( ${uri} )`])()
    const end = r.chance(0.99) ? ';' : r.pick([' {}', '', ' ;', ' { color: red }'])
    return `@import${r.chance(0.96) ? ' ' : r.pick(['', '  ', ' /* c */ '])}${text}${hasCircles ? '' : condition()}${end}`
  }
  const rule = () => `${r.pick(SELECTORS)} { ${r.list(1, 3, () => (r.chance(0.005) ? '@apply a' : r.pick(DECLARATIONS))).join('; ')} }`
  const piece = () => r.choose([
    [5, rule],
    [5, () => `${r.pick(BLOCKS)} { ${r.list(1, 2, rule).join(' ')} }`],
    [1, () => r.pick(OTHER)],
  ])
  function sheet(own, directives) {
    if (!directives && r.chance(0.04)) return r.pick(['', ' \n', '/* c */', '\ufeff', '\u00a0'])
    const parts = r.list(directives ? 1 : 0, own < sheets.length - 1 ? 3 : r.chance(0.2) ? 1 : 0, () => importOf(own))
    if (r.chance(0.25)) parts.splice(r.upTo(parts.length), 0, r.pick(HEADS))
    if (r.chance(0.12)) parts.unshift(`@charset "${r.chance(0.97) ? r.pick(['utf-8', 'UTF-8']) : 'x'}";`)
    if (directives) parts.push(...directives)
    parts.push(...r.list(0, 3, piece))
    if (r.chance(0.03)) parts.push(importOf(own))
    if (r.chance(0.02)) parts.splice(r.upTo(parts.length), 0, r.pick(['@tailwind base;', '@tailwind components;', '@tailwind utilities;']))
    const style = r.pick(STYLES)
    let css = parts.map((part) => (/^@(?:import|charset)/.test(part) ? part : style(part))).join(r.pick(['\n', '\n', '\n\n', '', ' '])) + r.pick(['\n', '\n', ''])
    if (r.chance(0.1)) css = css.replaceAll('\n', '\r\n')
    if (r.chance(0.04)) css = '\ufeff' + css
    if (r.chance(0.03)) css = rewriter(r.next, RULES)(css)
    return css.replace(/\/ROOT\/[^;\n]*;/g, '$&\n') // what follows would have another column in each folder
  }
  sheets.forEach((file, i) => { files[file] = sheet(i) })
  // Tailwind wants the directive of each layer that is used
  const base = Object.values(files).some((css) => css.includes('@layer base')) ? ['@tailwind base;'] : []
  files[input] = sheet(-1, [...base, '@tailwind components;', '@tailwind utilities;'])
  return { files, links, input, content: 'a b c d md:a hover:b flex' }
}

const [, script, count, seed, out] = process.argv
if (count === 'answer') {
  // Tailwind takes much longer than postcss-import
  answer((i) => record(project(+seed, i), i % 4 ? ['imported'] : ['imported', 'cli']))
} else {
  const projects = await runAll(script, [seed], +count)
  const { version } = require('tailwindcss/package.json')
  fs.writeFileSync(out, gzipSync(JSON.stringify({ version, projects }), { level: 9 }))
}
