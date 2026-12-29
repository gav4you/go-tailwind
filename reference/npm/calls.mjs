// Calls the functions of the packages tailwindcss and @tailwindcss/oxide with the same arguments
// in Tailwind's own and in go4wind's, and compares all answers.
//
//   node reference/npm/calls.mjs FOLDER_WITH_TAILWIND FOLDER_WITH_GO4WIND [-v]
//
// Both folders have the two packages installed, the second as docs/node.md says.
import fs from 'node:fs'
import { createRequire } from 'node:module'
import os from 'node:os'
import path from 'node:path'
import { pathToFileURL } from 'node:url'

const [theirs, ours] = process.argv.slice(2, 4).map((dir) => createRequire(path.resolve(dir, 'any.js')))
const verbose = process.argv.includes('-v')
const node = await Promise.all([theirs, ours].map((require) => import(pathToFileURL(require.resolve('@tailwindcss/node')).href)))
const both = [theirs, ours].map((require, i) => ({ ...require('tailwindcss'), ...require('@tailwindcss/oxide'), node: node[i], require }))
const TAILWIND = path.dirname(theirs.resolve('tailwindcss/package.json'))

// Where go4wind gives a better answer on purpose, see docs/canonicalize.md. With Tailwind, an
// answer can depend on what was asked before
const better = (what) => what === '-mt-[3px]' || /"text-.*("leading-|line-height)/.test(what)

let bad = 0
const report = (name, total, all) => {
  const other = name.startsWith('canonicalize') ? all.filter(([what]) => !better(what)) : all
  const known = all.length - other.length
  bad += other.length
  console.log(`${other.length ? 'OTHER' : 'same '} ${name.padEnd(46)} ${total - all.length} of ${total}${known ? `, and ${known} better on purpose` : ''}`)
  for (const [what, a, b] of other.slice(0, verbose ? 40 : 4)) {
    console.log(`   ${what}\n      Tailwind ${short(a)}\n      go4wind  ${short(b)}`)
  }
}
// As JSON, with the names of objects in order and without those that are undefined
const plain = (value) =>
  JSON.stringify(value, (_, value) => {
    // Tailwind has a declaration without a value where a font has no features. It writes none
    if (Array.isArray(value)) value = value.filter((node) => node?.kind !== 'declaration' || node.value !== undefined)
    if (typeof value === 'bigint') return `${value}n`
    if (value instanceof Map) return [...value]
    if (!value || typeof value !== 'object' || Array.isArray(value)) return value
    return Object.fromEntries(Object.entries(value).filter(([, value]) => value !== undefined).sort(([a], [b]) => (a < b ? -1 : 1)))
  })
const short = (value) => plain(value)?.slice(0, 420)
const attempt = (run) => {
  try {
    return run()
  } catch (error) {
    return { error: error.message }
  }
}
/** Calls a function for each input, in both, and compares the answers. */
function each(name, inputs, call) {
  const other = []
  for (const input of inputs) {
    const [a, b] = both.map((one) => attempt(() => call(one, input)))
    if (plain(a) !== plain(b)) other.push([typeof input === 'string' ? input : JSON.stringify(input), a, b])
  }
  report(name, inputs.length, other)
}
/** Compares two lists. */
function lists(name, [a, b]) {
  const key = (value) => plain(value)
  const all = Math.max(a.length, b.length)
  const other = []
  for (let i = 0; i < all; i++) if (key(a[i]) !== key(b[i])) other.push([`at ${i}`, a[i], b[i]])
  report(name, all, other)
}

const load = {
  loadStylesheet: async (id, base) => {
    const file = id === 'tailwindcss' ? path.join(TAILWIND, 'index.css') : id.startsWith('tailwindcss/') ? path.join(TAILWIND, id.slice(12).replace(/(\.css)?$/, '.css')) : path.resolve(base, id)
    return { path: file, base: path.dirname(file), content: fs.readFileSync(file, 'utf8') }
  },
}

// ---- The design system of three stylesheets
const custom = `@import "tailwindcss";
@theme {
  --color-brand: #0ea5e9;
  --color-brand-500: oklch(0.7 0.15 200);
  --spacing-gutter: 2rem;
  --text-huge: 10rem;
  --text-huge--line-height: 1;
  --breakpoint-3xl: 120rem;
  --animate-wiggle: wiggle 1s infinite;
  @keyframes wiggle { 50% { rotate: 3deg; } }
}
@theme inline { --font-body: var(--my-font); }
@utility tab-* { tab-size: --value(--tab-size-*, integer, [integer]); }
@utility content-auto { content-visibility: auto; }
@utility scrollbar-hidden { &::-webkit-scrollbar { display: none; } }
@custom-variant theme-midnight (&:where([data-theme="midnight"] *));
@custom-variant any-hover { @media (any-hover: hover) { &:hover { @slot; } } }`
const sheets = { plain: '@import "tailwindcss";', prefix: '@import "tailwindcss" prefix(tw);', important: '@import "tailwindcss" important;', custom }
const systems = {}
for (const [name, css] of Object.entries(sheets)) {
  systems[name] = await Promise.all(both.map((one) => one.__unstable__loadDesignSystem(css, { base: TAILWIND, ...load })))
  both.forEach((one, i) => (one[name] = systems[name][i]))
}

const VARIANTS = ['hover', 'focus', 'sm', 'md', 'max-lg', 'min-[600px]', 'max-[50rem]', 'dark', 'group-hover', 'group-hover/name', 'peer-focus-visible', 'not-hover', 'not-first', 'has-checked', 'has-[>img]', 'in-focus', 'in-[.x]', 'data-active', 'data-[state=open]', 'aria-checked', 'aria-[sort=ascending]', 'nth-3', 'nth-[2n+1]', 'supports-grid', 'supports-[display:grid]', '@sm', '@max-md', '@min-[400px]', '@lg/main', '[&_p]', '[@media(width>=100px)]', 'before', 'after', 'file', 'placeholder', '*', '**', 'group-data-open', 'group-has-[a]', 'starting', 'print', 'rtl', 'ltr', 'motion-safe', 'inert', 'open', 'noscript', 'pointer-coarse', 'theme-midnight', 'any-hover', 'nope', 'max-sm', 'landscape', 'even', 'last-of-type', 'first-line', 'marker', 'backdrop', 'selection', 'details-content']
const list = systems.custom[0].getClassList().map(([name]) => name)
const some = (n, start = 0) => list.filter((_, i) => i % n === start)
const made = [
  ...some(37).flatMap((name, i) => [`${VARIANTS[i % VARIANTS.length]}:${name}`, `${VARIANTS[(i * 7) % VARIANTS.length]}:${VARIANTS[(i * 3) % VARIANTS.length]}:${name}!`]),
  ...VARIANTS.map((variant) => `${variant}:flex`),
  ...['bg-red-500/50', 'bg-red-500/[37%]', 'bg-red-500/(--x)', 'bg-[#123]', 'bg-[#123]/20', 'bg-(--brand)', 'bg-(color:--brand)', 'bg-[url(/a.png)]', 'bg-[length:var(--x)]', 'text-sm/6', 'text-sm/[17px]', 'text-[1.5rem]', 'text-[color:var(--a)]', 'text-huge', 'w-1/2', 'w-3/7', 'w-[calc(100%-2rem)]', 'w-13.5', '-mt-4', '-mt-[3px]', 'mt-gutter', 'p-px', 'p-0.25', 'p-0.3', 'grid-cols-[1fr_2fr]', 'grid-cols-13', '[mask-type:luminance]', '[--x:1px]', '[color:red]/50', 'content-["a_b"]', "content-['\\_']", 'tab-4', 'tab-[8]', 'tab-x', 'font-body', 'animate-wiggle', 'rounded-t-[4px]', 'shadow-[0_0_3px_red]', 'shadow-red-500/20', 'ring-3', 'ring-offset-2', 'outline-hidden', 'flex!', '!flex', 'nothing', 'bg-nothing', '', ':', 'hover:', 'a:b:c', 'bg-[]', 'w-[', 'bg-red-500/', 'z-1.5', 'line-clamp-7', 'translate-x-1/2', '-translate-x-full', 'scale-105', 'from-10%', 'from-red-500/50', 'bg-linear-45', 'bg-linear-to-r/oklch', 'bg-conic/decreasing', 'mask-t-from-50%', 'inset-shadow-xs', 'text-shadow-lg/20', 'group', 'peer', 'group/name', '@container', '@container/main', '@container-normal', 'space-x-reverse', 'field-sizing-content', 'size-full', 'min-h-dvh', 'max-w-3xl', 'max-w-screen-3xl', 'break-words', 'flex-grow', 'overflow-ellipsis', 'bg-gradient-to-r', 'order-first', 'col-span-full', 'aspect-16/9', 'columns-3xs', 'delay-75', 'duration-[2s]', 'ease-in-out', 'will-change-[top,left]', 'origin-[20%_30%]', 'fill-none', 'stroke-2', 'stroke-red-500', 'underline-offset-[3px]', 'decoration-brand/20', 'accent-brand-500'],
]
const classes = [...some(5), ...made]
const inPrefix = classes.filter((_, i) => i % 6 === 0).flatMap((name) => [name, `tw:${name}`])

lists('getClassList()', systems.custom.map((d) => d.getClassList()))
lists('getClassList(), with a prefix', systems.prefix.map((d) => d.getClassList()))
const variants = systems.custom.map((d) => d.getVariants())
lists('getVariants()', variants)
lists('getVariants(), selectors()', variants.map((all) => all.flatMap((variant) => [{}, ...variant.values.map((value) => ({ value })), { value: '[&_p]' }, { value: '3', modifier: 'name' }, { modifier: 'name' }].map((args) => [variant.name, args, attempt(() => variant.selectors(args))]))))
for (const [sheet, names] of [['plain', classes], ['custom', classes], ['prefix', inPrefix], ['important', made]]) {
  const more = sheet === 'plain' ? '' : `, ${sheet}`
  lists(`candidatesToCss()${more}`, systems[sheet].map((d) => d.candidatesToCss(names).map((css, i) => [names[i], css])))
  lists(`getClassOrder()${more}`, systems[sheet].map((d) => ranks(d.getClassOrder(names))))
  each(`parseCandidate()${more}`, names, (one, name) => [...one[sheet].parseCandidate(name)])
  each(`printCandidate()${more}`, names, (one, name) => [...one[sheet].parseCandidate(name)].map((c) => one[sheet].printCandidate(c)))
}
lists('candidatesToAst()', systems.custom.map((d) => d.candidatesToAst(made).map((tree, i) => [made[i], tree])))
each('compileAstNodes()', made, (one, name) => [...one.custom.parseCandidate(name)].map((c) => one.custom.compileAstNodes(c)))
each('parseVariant()', VARIANTS, (one, name) => one.custom.parseVariant(name))
each('printVariant()', VARIANTS.filter((name) => name !== 'nope'), (one, name) => one.custom.printVariant(one.custom.parseVariant(name)))
each('getVariantOrder()', [''], (one) => (one.custom.parseCandidate('sm:hover:flex'), one.custom.parseCandidate('dark:md:flex'), [...one.custom.getVariantOrder()].map(([variant, order]) => [one.custom.printVariant(variant), order]).filter(([name]) => ['sm', 'md', 'hover', 'dark'].includes(name)).sort((a, b) => a[1] - b[1]).map(([name]) => name)))
const paths = ['--color-red-500', 'colors.red.500', '--color-red-500/50%', 'spacing.4', '--spacing', 'spacing', 'fontSize.sm', 'fontFamily.sans', 'screens.md', '--breakpoint-md', '--breakpoint-3xl', 'colors.brand', 'colors.brand-500', '--color-nope', 'nope', 'borderRadius.lg', '--radius-lg', 'fontSize.huge', 'fontSize.huge[1].lineHeight', 'transitionTimingFunction.in-out', 'width.1/2', 'maxWidth.3xl', 'animation.wiggle', 'colors.red', '--font-body', 'boxShadow.md']
each('resolveThemeValue()', paths.flatMap((name) => [[name], [name, true], [name, false]]), (one, args) => one.custom.resolveThemeValue(...args))
const USED = 16 // whether a class name was built that has it, which other calls change
lists('theme.entries()', systems.custom.map((d) => [...d.theme.entries()].map(([name, { value, options }]) => [name, value, options & ~USED])))
each('theme.get()', ['--color-red-500', '--spacing', '--nope', '--text-sm--line-height'], (one, name) => one.custom.theme.get([name]))
const namespaces = ['--color', '--text', '--spacing', '--font', '--breakpoint', '--animate', '--nope', '--radius']
each('theme.keysInNamespaces()', [...namespaces.map((name) => [name]), namespaces], (one, names) => one.custom.theme.keysInNamespaces(names))
each('theme.namespace()', namespaces, (one, name) => one.custom.theme.namespace(name))
const names = [['red-500', ['--color']], ['brand', ['--text', '--color']], ['sm', ['--text']], ['huge', ['--text']], ['body', ['--font']], ['nope', ['--color']], [null, ['--spacing']], [null, ['--nope', '--radius-lg']]]
each('theme.resolve()', names.flatMap((args) => [args, [...args, 1]]), (one, args) => one.custom.theme.resolve(...args))
each('theme.resolveValue()', names, (one, args) => one.custom.theme.resolveValue(...args))
each('theme.resolveWith()', names, (one, args) => one.custom.theme.resolveWith(...args, ['--line-height', '--letter-spacing']))
each('theme.getKeyframes()', ['plain', 'custom'], (one, name) => one[name].theme.getKeyframes().map(({ kind, name, params, nodes }) => [kind, name, params, nodes.length]))
each('theme in another thread', ['custom'], (one, name) => { const copy = structuredClone(one[name].theme); return [Object.keys(copy).sort(), copy.values.size, copy.keyframes.size, copy.prefix] })
each('theme.prefix', ['plain', 'prefix'], (one, name) => one[name].theme.prefix)

const old = [...made, ...'bg-gradient-to-r break-words flex-grow flex-shrink-0 overflow-ellipsis [display:flex] [color:red] [color:#ef4444] w-[16px] w-[1rem] p-[4px] mt-[-4px] m-[calc(1rem*2)] !flex hover:!flex bg-[var(--x)] bg-[--x] [&:hover]:flex [@media(width>=40rem)]:flex data-[open]:flex aria-[checked="true"]:flex start-1 end-2 text-[0.875rem] leading-[1.5rem] text-sm/[1.25rem] bg-red-500/[50%] bg-red-500/[0.5] opacity-[0.5] z-[10] order-[1] rounded-[4px] bg-[#fff] bg-[white] h-[100%] w-[50%] max-w-[1280px] [&>p]:flex [&_p]:flex [p]:flex group-[&:hover]:flex supports-[display:grid]:flex min-w-[100vw] -mt-[0px] mt-[0px] grid-cols-[repeat(3,minmax(0,1fr))] tracking-[0.025em] duration-[150ms] [transition-duration:150ms] inset-x-[0px] translate-x-[50%] font-[700] border-[1px] border-[2px] text-[#ef4444] [font-weight:700] [margin:1rem] [margin-top:1rem] [padding:8px]'.split(' ')]
for (const options of [undefined, { rem: 16 }, { rem: 16, logicalToPhysical: true }]) {
  each(`canonicalizeCandidates()${options ? ', ' + JSON.stringify(options) : ''}`, old, (one, name) => one.custom.canonicalizeCandidates([name], options))
}
const together = ['w-4 h-4', 'mt-2 mb-2', 'mt-2 mb-2 ml-2 mr-2', 'px-2 py-2', 'p-2 px-2', 'w-4 h-4 mt-1', 'pt-1 pb-1 pl-2 pr-2', 'border-t border-b', 'rounded-tl-lg rounded-tr-lg', 'overflow-x-auto overflow-y-auto', 'text-sm leading-6', 'text-sm/6 leading-6', 'inset-x-0 inset-y-0', 'top-0 left-0 right-0 bottom-0', 'gap-x-2 gap-y-2', 'hover:w-4 hover:h-4', 'w-4! h-4!', 'w-[10px] h-[10px]', 'scale-x-50 scale-y-50', 'size-4 w-4', 'mx-1 my-1 p-2 flex', 'underline underline', 'w-4 h-5', 'min-w-1 min-h-1', 'truncate', 'overflow-hidden text-ellipsis whitespace-nowrap'].map((text) => text.split(' '))
for (const options of [{ collapse: true }, { collapse: true, rem: 16 }, { collapse: true, rem: 16, logicalToPhysical: true }, { collapse: false }]) {
  each(`canonicalizeCandidates() of lists, ${JSON.stringify(options)}`, together, (one, names) => one.custom.canonicalizeCandidates(names, options))
}

// ---- compile()
const inputs = {
  import: '@import "tailwindcss";',
  theme: '@import "tailwindcss/theme" theme(static);\n@tailwind utilities;',
  source: '@import "tailwindcss" source("../src");\n@source "./more/*.html";\n@source not "./less";\n@source inline("{hover:,}underline");',
  none: '@import "tailwindcss" source(none);',
  apply: '@import "tailwindcss";\n.a { @apply flex hover:bg-red-500/50; }',
  nesting: '@tailwind utilities;\n.a { .b & { color: red } &:hover { color: theme(--color-red-500, blue) } }',
  css: '.a { color: red }',
  custom,
  badApply: '@import "tailwindcss";\n.a { @apply nope; }',
  badCss: '.a { color: red',
  badTheme: '@theme { color: red }',
  badPrefix: '@import "tailwindcss" prefix(1x);',
  badUtility: '@utility a:b { color: red }',
  badVariant: '@custom-variant a/b (&);',
  badValue: '.a { color: theme(--nope) }',
}
const sets = [[], ['flex'], ['flex', 'underline', 'bg-red-500/50'], made.slice(0, 400), ['nope']]
{
  const seen = await Promise.all(
    both.map((one) =>
      Promise.all(
        Object.entries(inputs).map(async ([name, css]) => {
          try {
            const compiler = await one.compile(css, { base: TAILWIND, from: path.join(TAILWIND, 'in.css'), ...load })
            const { features, root, sources } = compiler
            const built = sets.map((set) => compiler.build(set))
            const decoded = compiler.buildSourceMap()
            const map = JSON.parse(one.node.toSourceMap(decoded).raw)
            const mappings = [...new Set(decoded.mappings.map(plain))].sort()
            return [name, { features, root, sources, built, map, mappings: [mappings.length, ...mappings] }]
          } catch (error) {
            return [name, { error: error.message.replace(/^\S+:\d+:\d+: /, '') }] // go4wind says where in all of them
          }
        }),
      ),
    ),
  )
  for (const key of ['error', 'features', 'root', 'sources', 'built', 'mappings', 'map']) lists(`compile(), ${key}`, seen.map((all) => all.map(([name, result]) => [name, result[key]])))
}

{
  const strip = (nodes) => JSON.parse(JSON.stringify(nodes, (key, value) => (key === 'src' || key === 'dst' ? undefined : value)))
  const rule = (selector, ...nodes) => ({ kind: 'rule', selector, nodes })
  const at = (name, params, ...nodes) => ({ kind: 'at-rule', name, params, nodes })
  const decl = (property, value, important = false) => ({ kind: 'declaration', property, value, important })
  const trees = {
    empty: [],
    css: [rule('.a', decl('color', 'red'))],
    apply: [at('@import', '"tailwindcss"'), rule('.a', at('@apply', 'flex hover:underline'), decl('margin', '--spacing(2)', true)), { kind: 'comment', value: '! x' }],
    utilities: [at('@theme', '', decl('--color-a', 'red')), at('@tailwind', 'utilities')],
  }
  const seen = await Promise.all(both.map((one) => Promise.all(Object.entries(trees).map(async ([name, tree]) => {
    const compiler = await one.compileAst(structuredClone(tree), { base: TAILWIND, ...load })
    return [name, compiler.features, compiler.root, strip(compiler.build(['flex', 'bg-a/50', 'hover:p-2']))]
  }))))
  lists('compileAst()', seen)
}

// ---- What @tailwindcss/node adds
{
  const folder = fs.mkdtempSync(path.join(TAILWIND, '..', '.calls-'))
  fs.writeFileSync(path.join(folder, 'other.css'), '.other { @apply flex; background: url(./x.png) }')
  fs.writeFileSync(path.join(folder, 'plugin.cjs'), "module.exports = require('tailwindcss/plugin')(({ addUtilities }) => addUtilities({ '.from-plugin': { color: 'red' } }))")
  const css = '@import "tailwindcss";\n@import "./other.css";\n@plugin "./plugin.cjs";'
  const seen = await Promise.all(both.map(async ({ node }) => {
    const seen = []
    const compiler = await node.compile(css, { base: folder, from: path.join(folder, 'in.css'), shouldRewriteUrls: true, onDependency: (file) => seen.push(path.relative(folder, file)) })
    const built = compiler.build(['from-plugin', 'flex'])
    const ast = ['url(./a.png)', 'url("../b.png") no-repeat', 'image-set(url(c.png) 1x, "d.png" 2x)', 'url(/e.png)', 'url(data:x)', 'url(https://a/b)', 'red'].map((value) => ({ kind: 'declaration', property: 'background', value, important: false }))
    await node.rewriteUrlsInAst({ ast: [{ kind: 'rule', selector: 'a', nodes: ast }], base: () => '/a/b', root: '/a/c/d' })
    return [['css', built], ['addresses', ast], ['files', [...new Set(seen)].filter((file) => !file.includes('tailwindcss')).sort()], ...[true, false].map((minify) => ['optimize', node.optimize(built, { minify }).code]), ['names', Object.keys(node).filter((name) => name !== 'default').sort()]]
  }))
  lists('@tailwindcss/node, compile() and optimize()', seen)
  fs.rmSync(folder, { recursive: true })
}

// ---- Scanner
const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'scan-'))
const write = (name, text) => (fs.mkdirSync(path.dirname(path.join(dir, name)), { recursive: true }), fs.writeFileSync(path.join(dir, name), text))
write('package.json', '{}')
write('.gitignore', 'ignored\n')
write('src/index.html', '<p class="flex hover:underline bg-[url(/a.png)]">')
write('src/app.vue', `<template><p :class="{ 'text-red-500': on, grid }"></p></template>`)
write('src/ä.jsx', 'export default () => <p className={`p-4 ${on ? "mt-1/2" : ""}`}>\u{1F600}</p>')
write('src/style.css', '.a { color: red }')
write('ignored/a.html', '<p class="table">')
write('lib/deep/b.rb', '%w[block inline]')
write('node_modules/dep/index.js', '"sticky"')
const globs = { all: '**/*', html: './src/*.html', dirs: 'src', brace: 'src/*.{html,vue}', dep: 'node_modules/dep', missing: 'nothing/**', deep: 'lib/**/*.rb' }
const cases = [...Object.values(globs).map((pattern) => [{ base: dir, pattern, negated: false }]), [{ base: dir, pattern: '**/*', negated: false }, { base: dir, pattern: 'src/*.vue', negated: true }], [{ base: path.join(dir, 'src'), pattern: '../lib/**/*', negated: false }], []]
const sorted = (all) => [...all].sort((a, b) => (plain(a) < plain(b) ? -1 : 1))
each('Scanner, scan()', cases, ({ Scanner }, sources) => sorted(new Scanner({ sources }).scan()))
for (const key of ['files', 'globs', 'normalizedSources']) {
  each(`Scanner, ${key}`, cases, ({ Scanner }, sources) => {
    const scanner = new Scanner({ sources })
    scanner.scan()
    return sorted(scanner[key])
  })
}
const texts = ['html', 'vue', 'jsx'].map((extension, i) => ({ extension, content: fs.readFileSync(path.join(dir, ['src/index.html', 'src/app.vue', 'src/ä.jsx'][i]), 'utf8') }))
each('Scanner, scanFiles()', texts, ({ Scanner }, input) => sorted(new Scanner({}).scanFiles([input])))
each('Scanner, getCandidatesWithPositions()', texts, ({ Scanner }, input) => new Scanner({}).getCandidatesWithPositions(input))
fs.rmSync(dir, { recursive: true })

// ---- What other files of the package export
for (const name of ['tailwindcss/colors', 'tailwindcss/defaultTheme', 'tailwindcss/plugin', 'tailwindcss/lib/util/flattenColorPalette']) {
  each(name, [''], ({ require }) => {
    const module = require(name)
    if (name.endsWith('plugin')) return [typeof module, module(() => {}, { theme: {} }), Object.keys(module.withOptions(() => () => {}, () => ({}))()).filter((name) => name !== '__options').sort()] // that of version 3 has this one too
    if (name.endsWith('Palette')) return (module.default ?? module)({ a: '#fff', b: { DEFAULT: 'red', 500: 'blue', c: { d: 'x' } } })
    return JSON.parse(JSON.stringify(module.default ?? module))
  })
}
each('names that the package exports', [''], (one) => Object.keys(one.require('tailwindcss')).sort())
console.log(bad ? `\n${bad} answers differ` : '\nAll answers are the same')
process.exitCode = bad ? 1 : 0

/** The numbers of a class order may be others, as long as they sort in the same way. */
function ranks(order) {
  const known = [...new Set(order.map(([, at]) => at).filter((at) => at !== null))].sort((a, b) => (a < b ? -1 : a > b ? 1 : 0))
  const rank = new Map(known.map((at, i) => [at, i]))
  return order.map(([name, at]) => [name, at === null ? null : rank.get(at)])
}
