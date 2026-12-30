// Records what Tailwind's upgrade tool makes of random stylesheets: all of its changes to one
// of them, from the first to the formatted result. The oracle for TestRandomStylesheets in
// internal/upgrade.
//
// Run: cd reference/upgrade && npm ci && node stylesheets.mjs <checkout> [count [seed [name]]]
//   <checkout>: a git checkout of tailwindlabs/tailwindcss, see tool.mjs
// Writes ../../testdata/tailwind4/upgrade-stylesheets.json.gz.
import path from 'node:path'
import { pathToFileURL } from 'node:url'
import { random, writeFixture } from '../tailwind4/lib.mjs'
import { bundle, here, VERSION } from './tool.mjs'

const checkout = process.argv[2]
if (!checkout) throw new Error('usage: node stylesheets.mjs <tailwindcss checkout> [count [seed [name]]]')
const count = Number(process.argv[3] ?? 2000)
const src = path.resolve(checkout, 'packages/@tailwindcss-upgrade/src')

const tool = pathToFileURL(await bundle({
  checkout, entry: 'stylesheets', name: 'stylesheets',
  plugins: [{
    name: 'entry',
    setup(build) {
      build.onResolve({ filter: /^stylesheets$/ }, () => ({ path: 'stylesheets', namespace: 'entry' }))
      build.onLoad({ filter: /.*/, namespace: 'entry' }, () => ({ loader: 'js', resolveDir: src, contents: `
        export { migrateContents } from './codemods/css/migrate.ts'
        export { sortBuckets } from './codemods/css/sort-buckets.ts'
        export { formatNodes } from './codemods/css/format-nodes.ts'
        export { Stylesheet } from './stylesheet.ts'
        export { __unstable__loadDesignSystem as load } from '@tailwindcss/node'
        export { installed } from './utils/version.ts'
        export { default as postcss } from 'postcss'
      ` }))
      build.onLoad({ filter: /utils\/version\.ts$/ }, () => ({ loader: 'js', contents: `
        export const installed = { version: 3 }
        export const isMajor = (version) => installed.version === version
        export const isGreaterThan = (version) => installed.version > version
      ` }))
    },
  }],
}))
// It keeps some things for the version that is installed, so each version has its own
const { migrateContents, sortBuckets, formatNodes, Stylesheet, postcss, load } = await import(tool)
const four = await import(`${tool}?4`)
four.installed.version = 4

const pick = random(Number(process.argv[4] ?? 4711))
const any = (list) => list[Math.floor(pick() * list.length)]
const some = (most, make) => Array.from({ length: Math.floor(pick() * (most + 1)) }, make)
const maybe = (chance, text) => (pick() < chance ? text : '')

// ---- Stylesheets ----

const names = ['a', 'b', 'c', 'btn', 'card', 'btn-primary', 'sm\\:x', 'w-1\\/2']
const cls = () => '.' + any(names)
const compound = () => any([
  cls, cls, cls, cls,
  () => cls() + cls(), () => cls() + cls() + cls(), () => 'a' + cls(), () => '*' + cls(), () => cls() + ':hover', () => cls() + '::before',
  () => cls() + `:not(${cls()})`, () => `:is(${cls()},${maybe(0.5, ' ')}${compound()})`, () => cls() + `:has(> ${cls()})`, () => cls() + '[data-x="1,2"]',
  () => 'h1', () => '#id', () => '*', () => ':root', () => '::selection', () => '#id' + cls(), () => '[x]', () => ':where(h1, h2)',
])()
const selector = () => compound() + some(1.6, () => any([' ', ' > ', '>', ' + ', ' ~ ', '\n  ']) + compound()).join('')
const selectors = () => selector() + some(1.4, () => any([',', ', ', ',\n', ',\n\n  ']) + selector()).join('')
const value = () => any(['red', '1px solid', 'theme(colors.red.500)', "theme('colors.red.500')", 'theme("spacing[2.5]")', "theme('colors.red.500 / 50%')", 'calc(100% - theme(spacing.4))', "theme('spacing.unknown', 1px)", 'var(--x)', 'theme(--color-red-500)', "url(data:image/png;base64,iVBORw0==)", '"a;b"', 'theme(screens.md)', 'theme(borderRadius.DEFAULT)', '0 0 #0000'])
const decl = () => any(['color', 'margin', '--x', 'COLOR', 'background', '*zoom', 'width', '--border-color']) + any([':', ': ', ' : ', ':  ']) + value() + maybe(0.1, any([' !important', '!important']))
const apply = () => '@apply ' + some(3, () => any(['flex', 'shadow', 'shadow-sm', 'hover:!flex', '!flex', 'rounded', 'btn', 'bg-[--x]', 'outline-none', 'focus:ring', 'flex-grow', 'bg-gradient-to-r', 'max-w-screen-md', '[color:red]', 'overflow-ellipsis', 'bg-red-500/[.5]']) + any([' ', ' ', '  ', '\n    '])).join('') + 'p-4' + maybe(0.2, any([' !important', ' #{!important}', '!important']))
const space = () => any(['', ' ', '\n', '\n', '\n  ', '\n\n', '\n\n  ', '\n\n\n', '  '])
const comment = () => any(['/* c */', '/* one */', '/*! two */', '/* three\n   lines */', '/**/', '/* .a { color: red } */'])
const conditions = () => any(['@media (min-width: 640px)', '@media screen(md)', '@media screen(foo)', '@media screen(unknown)', '@media print', '@screen md', '@screen lg', '@screen foo', '@supports (display: grid)', '@container (width > theme(screens.md))', '@media (min-width: theme(screens.sm))', '@media (width >= theme(screens.md)) and (width < theme(screens.lg))'])

const inRule = (depth) => {
  const parts = some(3, () => any([decl, decl, decl, apply, comment, ...(depth > 0 ? [() => rule(depth - 1), () => `${conditions()} {${inRule(depth - 1)}}`] : [])])())
  return parts.map((part, i) => space() + part + (/^\/\*|\}$/.test(part) ? '' : i === parts.length - 1 ? any([';', ';', '']) : ';')).join('') + space()
}
const rule = (depth = 1) => selectors() + any([' ', '', '\n']) + '{' + inRule(depth) + '}'
const group = (depth) => some(3, () => space() + any([rule, rule, rule, rule, comment, comment, ...(depth > 0 ? [() => `${conditions()} {${group(depth - 1)}}`, () => `@variants ${any(['hover', 'hover, focus', 'responsive'])} {${group(depth - 1)}}`, () => `@responsive {${group(depth - 1)}}`, () => '@font-face { font-family: x; src: url(x.woff) }', () => '@keyframes x { from { color: red } 50% { color: blue } }', () => `@layer ${any(['utilities', 'components', 'base'])} {${group(depth - 1)}}`, () => '@media print {}', () => 'color: red;', () => '@include x;'] : [])])()).join('') + space()

const directives = [
  '@tailwind base;', '@tailwind components;', '@tailwind utilities;', '@tailwind base;', '@tailwind components;', '@tailwind utilities;', '@tailwind screens;', '@tailwind variants;',
  '@import "tailwindcss/base";', "@import 'tailwindcss/components';", '@import "tailwindcss/utilities";', '@import "tailwindcss/tailwind.css";', '@import "tailwindcss";', '@import "tailwindcss/base" layer(base);', '@import "tailwindcss" prefix(x);', '@import "tailwindcss/preflight";',
]
const statements = [
  '@import "./a.css";', '@import "there";', "@import 'there.css' layer(x);", '@import "./there" screen;', '@import url(x.css);', '@import url("https://example.com/x.css") print;', '@import "b.css" layer(utilities) supports(display: grid);', '@import "../x"  print;',
  '@charset "UTF-8";', '@layer a, b;', '@config "./tailwind.config.js";', '@source "../x";', '@plugin "x";', '@custom-variant dark (&:is(.dark *));', '@namespace svg url(x);',
  '@theme { --color-x: red; }', '@theme { --border-color: red; }', '@theme { --x: 1; --border-color: red }', '@utility foo { color: red }', '@utility foo { &:hover { margin: 0 } }', '@utility btn { padding: 1px; }', '@plugin "y" { a: b }', '@property --x { syntax: "*" }',
]
const top = () => any([
  () => any(directives), () => any(directives), () => any(directives), () => any(statements), () => any(statements), rule, rule, comment, comment,
  () => `@layer ${any(['utilities', 'components', 'utilities', 'components', 'base', 'x'])}${maybe(0.9, ' ')}{${group(1)}}`,
  () => `@layer ${any(['utilities', 'components'])} {${group(2)}}`,
  () => `@variants ${any(['hover', 'group-hover, focus'])} {${group(1)}}`, () => `@responsive {${group(1)}}`, () => `${conditions()} {${group(1)}}`,
  () => '@font-face { font-family: x }', () => '@keyframes y { to { color: theme(colors.blue.500) } }',
])()
const stylesheet = () => maybe(0.2, space()) + [top(), ...some(9, top)].map((part) => part + space()).join('')

// ---- What the project has ----

const prefix = 'tw'
const css = `
@tw-bucket theme {

@theme {
  --font-sans: Inter, sans-serif;

  --border-color: #abc;
  --radius-DEFAULT: 0.25rem;
}
}

@tw-bucket custom-variant {
@custom-variant dark (&:is(.dark *));
}
`
const base = '/project'
const kinds = [
  { design: '@import "tailwindcss";', config: {}, migration: null },
  { design: '@import "tailwindcss";', config: {}, migration: { sources: [], plugins: [], css: '' }, root: true },
  { design: '@import "tailwindcss"; @theme { --border-color: #abc; }', config: { theme: { screens: { foo: { max: '123px' }, lg: '1000px' }, borderColor: { DEFAULT: '#abc' } } }, root: true, migration: {
    sources: [{ base, pattern: './src/**/*.{html,js}' }, { base, pattern: '../other/*.html' }],
    plugins: [{ base, path: '@tailwindcss/typography', options: null }, { base, path: './plugin.js', options: { name: "it's", list: ['a', 1, true, null, 'b\\c'], n: 1.5, off: false, none: null } }],
    css,
  } },
  { design: `@import "tailwindcss" prefix(${prefix});`, config: { prefix: 'tw-', theme: { borderColor: { DEFAULT: 'currentcolor' }, screens: { foo: [{ min: '1px', max: '2px' }, { raw: 'print' }] } } }, newPrefix: prefix, migration: { sources: [], plugins: [], css }, root: true },
  { design: null }, // no config belongs to it
  { v4: true, design: '@import "tailwindcss";' },
]
const layers = [[], [], [], ['utilities'], ['components'], ['x']]
for (const kind of kinds) kind.system = kind.design ? await (kind.v4 ? four.load : load)(kind.design, { base: here }) : null

const cases = []
let failed = 0
for (let i = 0; i < count; i++) {
  const text = stylesheet(), at = Math.floor(pick() * kinds.length), layer = Math.floor(pick() * layers.length), kind = kinds[at]
  let result = null
  try {
    const sheet = new Stylesheet(postcss.parse(text), `${base}/css/app.css`)
    sheet.isTailwindRoot = Boolean(kind.root)
    if (layers[layer].length) sheet.parents.add({ item: new Stylesheet(postcss.parse('')), meta: { layers: layers[layer] } })
    const config = kind.config ? `${base}/tailwind.config.js` : null
    const { root } = await (kind.v4 ? four.migrateContents : migrateContents)(sheet, { designSystem: kind.system, userConfig: kind.config ?? null, newPrefix: kind.newPrefix ?? null, configFilePath: config, jsConfigMigration: kind.migration ?? null })
    result = (await postcss([sortBuckets(), formatNodes()]).process(root, { from: undefined })).css
  } catch (error) {
    failed++
    if (process.env.ERRORS) console.log(JSON.stringify(text), error.message.split('\n')[0])
  }
  cases.push([text, at, layer, result])
}
console.log(`${cases.length} stylesheets, ${failed} failed, ${cases.filter(([text, , , result]) => text === result).length} the same`)
writeFixture(process.argv[5] ?? 'upgrade-stylesheets', { version: VERSION, kinds: kinds.map(({ system, ...kind }) => kind), layers, cases })
