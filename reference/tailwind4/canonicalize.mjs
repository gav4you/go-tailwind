// Records what Tailwind's canonicalizer makes of random lists of class names and of names
// that people rarely write, with five stylesheets: the oracle for TestCanonicalize.
//
// Run: cd reference/tailwind4 && npm ci && node canonicalize.mjs <checkout>
//   <checkout>: a git checkout of tailwindlabs/tailwindcss. go4wind already has the
//   corrections that Tailwind made to its canonicalizer after 4.3.5, so it is made with
//     git clone https://github.com/tailwindlabs/tailwindcss && cd tailwindcss
//     git checkout v4.3.5
//     git cherry-pick bb212718 50fa2e81 9db5a3f1 388a9da6 97cd43bc c562ea3b d87e3328
//   From the next release of Tailwind on, that release is enough.
// Writes ../../testdata/tailwind4/canonicalize.json.gz. With a number after the checkout
// it takes that seed and many more lists, and writes canonicalize-SEED.json.gz for
//   GO4WIND_CANONICALIZE=canonicalize-SEED.json.gz go test ./tailwind4 -run TestCanonicalize$
import esbuild from 'esbuild'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { pathToFileURL } from 'node:url'
import { loadModule, loadStylesheet, readFixture, writeFixture } from './lib.mjs'

const [checkout, seed] = process.argv.slice(2)
if (!checkout) throw new Error('usage: node canonicalize.mjs <tailwindcss checkout> [seed]')
const src = path.resolve(checkout, 'packages/tailwindcss/src')

// ---- Tailwind ----

const work = fs.mkdtempSync(path.join(os.tmpdir(), 'tw4-canonicalize-'))
const outfile = path.join(work, 'tailwind.mjs')
const caches = 'STATIC_UTILITIES_KEY, UTILITY_PROPERTIES_KEY, DYNAMIC_UTILITIES_KEY'
await esbuild.build({
  stdin: {
    contents: `export { __unstable__loadDesignSystem } from './index'
      export { createSignatureOptions, ${caches} } from './canonicalize-candidates'
      export { compare } from './utils/compare'
      export { segment } from './utils/segment'`,
    resolveDir: src,
    loader: 'ts',
  },
  bundle: true, format: 'esm', platform: 'node', target: 'node22', outfile, logLevel: 'warning',
  plugins: [{
    name: 'caches',
    setup: (build) => build.onLoad({ filter: /canonicalize-candidates\.ts$/ }, ({ path }) =>
      ({ loader: 'ts', contents: `${fs.readFileSync(path, 'utf8')}\nexport { ${caches} }` })),
  }],
})
const tw = await import(pathToFileURL(outfile))

// The result depends on the lists before, because Tailwind keeps the class names that it
// comes across. This forgets them again, so that each list is for itself.
function forgetful(system, options) {
  const { prefix } = system.theme
  const full = (name) => (prefix && !name.startsWith(prefix) ? `${prefix}:${name}` : name)
  system.canonicalizeCandidates([full('p-1'), full('flex')], options)
  const key = tw.createSignatureOptions(system, options)
  const [byValue, properties, dynamic] = [tw.STATIC_UTILITIES_KEY, tw.UTILITY_PROPERTIES_KEY, tw.DYNAMIC_UTILITIES_KEY].map((name) => system.storage[name].get(key))
  const known = new Set([...properties.keys()].map(full))
  const added = []
  const { set } = properties
  properties.set = function (name, value) {
    added.push(name)
    return set.call(this, name, value)
  }
  return () => {
    for (const name of added.splice(0)) {
      if (!known.has(full(name))) {
        for (const [property, values] of properties.get(name)) for (const value of values) byValue.get(property).get(value).delete(full(name))
      }
      properties.delete(name)
    }
    dynamic.clear()
  }
}

// ---- class names ----

let state = Number(seed ?? 1)
const random = (n) => {
  state = (Math.imul(state, 1664525) + 1013904223) >>> 0
  return Math.floor((state / 2 ** 32) * n)
}
const pick = (list) => list[random(list.length)]
const some = (least, more, of) => Array.from({ length: least + random(more) }, of)
const shuffle = (list) => {
  for (let i = list.length; i > 1; ) {
    const j = random(i--)
    ;[list[i], list[j]] = [list[j], list[i]]
  }
  return list
}

const [suggested, , unusual] = readFixture('classes').lists.map((list) => list.classes)
const families = Object.values(Object.groupBy(suggested, (name) => name.replace(/^-/, '').split('-')[0]))

const sizes = ['0', '1', '2', '4', '4', '4', '2.5', 'px', '[5px]', '[16px]', '[1rem]', '[1.5em]', '(--x)', '[calc(1rem+2px)]', 'auto', '[theme(spacing.4)]', '1/2', '[50%]']
const colors = ['0', '2', '4', '[3px]', 'red-500', 'red-500/50', 'solid', '[#f00]', '(--c)', 'transparent']
// Class names that mostly have the same value, so that they can be put together
const alike = (names, values, dash = '-') => {
  const value = pick(values)
  return some(2, 4, () => pick(names) + dash + (random(4) ? value : pick(values)))
}
const sides = ['', 'x', 'y', 't', 'r', 'b', 'l', 's', 'e']
const groups = [
  () => alike(sides.map((side) => pick(['m', 'p', 'scroll-m', 'scroll-p', '-m']) + side), sizes),
  () => alike(['w', 'h', 'size', 'min-w', 'min-h', 'max-w', 'max-h', 'block', 'inline'], sizes),
  () => alike(['inset', 'inset-x', 'inset-y', 'top', 'left', 'right', 'bottom', 'inset-s', 'inset-e', 'start', 'end', '-top', '-left'], sizes),
  () => alike(['border', ...['x', 'y', 't', 'r', 'b', 'l', 's', 'e'].map((side) => `border-${side}`)], colors),
  () => alike(['rounded', ...['t', 'r', 'b', 'l', 'tl', 'tr', 'bl', 'br', 's', 'e', 'ss'].map((side) => `rounded-${side}`)], ['lg', 'none', 'full', '[4px]', 'sm']),
  () => [
    pick(['text-sm', 'text-base', 'text-[14px]', 'text-[0.875rem]', 'text-lg/7', 'text-xl', 'text-(length:--s)']),
    pick(['leading-7', 'leading-none', '[line-height:28px]', '[line-height:1.75rem]', 'leading-[1.5]', '[line-height:1.5]', 'leading-tight', '[line-height:27px]']),
    ...some(0, 2, () => pick(['font-bold', '[font-weight:700]', 'tracking-tight'])),
  ],
  ...[
    ['overflow-hidden', 'overflow-x-hidden', 'overflow-y-hidden', 'text-ellipsis', 'whitespace-nowrap', 'truncate', 'overflow-ellipsis', 'overflow-x-auto', 'overflow-y-auto', '[overflow:hidden]', '[text-overflow:ellipsis]', 'overscroll-x-none', 'overscroll-y-none'],
    ['gap-x-2', 'gap-y-2', 'gap-2', '[row-gap:0.5rem]', '[column-gap:0.5rem]', 'gap-[2px]', 'gap-x-[2px]', 'gap-y-[2px]', 'space-x-2', 'space-y-2'],
    ['items-center', 'justify-items-center', 'place-items-center', 'content-center', 'justify-center', 'place-content-center', 'self-center', 'justify-self-center', 'place-self-center', '[align-items:center]'],
    ['translate-x-2', 'translate-y-2', 'translate-2', 'scale-x-50', 'scale-y-50', 'scale-50', '-translate-x-1/2', '-translate-y-1/2', '-translate-1/2', 'skew-x-6', 'skew-y-6', 'rotate-45', 'transform'],
    ['duration-150', '[transition-duration:150ms]', 'ease-in', 'transition', 'transition-all', 'transition-colors', 'delay-100', '[transition-delay:0.1s]', 'ease-[cubic-bezier(0.4,0,1,1)]', 'duration-[150ms]'],
    ['sr-only', 'relative', '-m-px', 'p-0', 'w-px', 'h-px'],
  ].map((names) => () => some(2, 3, () => pick(names))),
  () => some(2, 4, () => pick(pick(families))),
  () => alike([''], pick(families), ''),
  () => some(1, 3, () => pick(unusual)),
]
const variants = ['', '', '', '', 'hover:', 'md:', 'dark:md:', '[&:hover]:', 'group-hover:', 'focus:', '[&_p]:', 'data-[open]:']
const hasVariant = (name) => /[:!]/.test(name.replace(/\[.*?\]/g, '')) && !name.startsWith('[')
const list = () => shuffle(some(1, 3, () => {
  const before = pick(variants)
  const after = random(8) ? '' : '!'
  return pick(groups)().map((name) => (hasVariant(name) ? name : before + name + after))
}).flat())

const count = seed ? 4000 : 700
const stylesheets = [
  { css: '@import "tailwindcss";', options: { collapse: true, logicalToPhysical: true } },
  { css: '@import "tailwindcss";', options: { collapse: false, logicalToPhysical: false, rem: 16 } },
  {
    css: `@import "tailwindcss";
      @theme { --spacing: 4px; --color-red-500: #f00; --color-brand: #ff0000; --color-c: var(--color-red-500); --radius-lg: 4px; --spacing-card: 16px; --text-sm: 14px; --opacity-half: 50%; --breakpoint-tab: 600px; }
      @theme inline { --color-bg: var(--background); --color-card: #fff; --spacing-inl: 1rem; --width-w9: 48rem; }
      :root { --background: white; }
      @utility btn { padding: 1rem; margin-top: 4px; margin-bottom: 4px; display: flex; }
      @utility mx-same { margin-left: 4px; margin-right: 4px; }
      @utility tabx-* { tab-size: --value(integer, [*], 'one'); line-height: --modifier(--leading-*, 'x', number); }
      @utility fancy-* { padding-top: --spacing(--value(number)); padding-bottom: --spacing(--value(number)); }
      @custom-variant hocus (&:hover, &:focus);
      @custom-variant theme-dark (&:where([data-theme=dark], [data-theme=dark] *));
      @variant dark (&:is(.dark *));`,
    more: ['btn', 'mx-same', 'mx-[4px]', 'mx-1', 'my-1', 'tabx-4', 'tabx-[4]', 'tabx-one/4', 'fancy-2', 'py-2', 'fancy-[8px]', 'bg-bg', 'bg-(--background)', 'bg-card', 'bg-[#fff]', 'bg-white', 'text-c', 'text-brand', 'p-card', 'p-4', 'm-inl', 'opacity-half', 'opacity-50', 'hocus:flex', '[&:hover,&:focus]:flex', 'tab:flex', 'min-tab:flex', 'min-[600px]:flex', 'theme-dark:flex'],
    options: { collapse: true, logicalToPhysical: true, rem: 16 },
  },
  {
    css: `@import "tailwindcss" prefix(tw);
      @theme { --spacing-card: 1rem; --color-brand: #f00; }
      @utility btn { padding: 1rem; }`,
    more: ['btn', 'p-card', 'p-4', 'bg-brand', 'bg-[#f00]', '[color:var(--tw-color-brand)]', 'p-[--spacing(4)]'],
    options: { collapse: true, logicalToPhysical: true },
  },
  {
    css: `@layer theme, base, components, utilities;
      @import "tailwindcss/theme.css" layer(theme) theme(inline);
      @import "tailwindcss/utilities.css" layer(utilities) important;
      @plugin "@tailwindcss/typography";
      @plugin "@tailwindcss/forms";
      @theme { --spacing: initial; --spacing-1: 0.25rem; --spacing-2: 0.5rem; --spacing-4: 1rem; }`,
    more: ['prose', 'prose-sm', 'prose-a:flex', '[&_a]:flex', 'form-input', 'p-1', 'px-1', 'py-1', 'p-[0.25rem]', 'mt-2', 'mb-2'],
    options: { collapse: true, logicalToPhysical: true },
  },
]

// For what the random lists don't come across
const cases = String.raw`
  w-[1cm] w-[1mm] w-[1q] w-[1pc] w-[72pt] w-[1in]
  w-[calc(1cm+1px)] w-[calc(1in/0)] w-[calc(1px*2px)] w-[calc(2px/1px)] w-[calc(0*var(--x))] w-[calc(0px*var(--x))] w-[calc(var(--x)*0px)] w-[calc(1*var(--x))]
  w-[calc(var(--x)+1px+2px)] w-[calc((var(--x)+2px)+3px)] w-[calc(2*(3*var(--x)))] w-[calc(3px+(var(--x)+2px))] w-[calc((1px+var(--x))+(2px+var(--y)))] w-[calc(2rem+(1px+var(--x)))] w-[calc(2*(var(--x)+3px))] w-[calc((var(--x)*2)*3)]
  rotate-[100grad] rotate-[3.14159rad] rotate-[0.5turn] rotate-[90deg] [voice-pitch:1khz] [transition-delay:100ms] [transition-delay:0.1s] delay-[1000ms]
  [content:\'\\'] content-['\26_x'] content-['a_b'] content-[url('a_b.png')] content-[url(a_b.png)] [&_.a\+b]:flex [&_.\31_0]:flex [&_.\66oo]:flex [&_.\66_oo]:flex [&_.\000066oo]:flex [&_.\-a]:flex [&_.-\31]:flex
  \66lex [--a\62:1px] [col\6Fr:red] before:content-['\201C'] bg-[url('a\_b.png')] w-[var(--a\_b)] w-[calc(1px_+_foo('a\"b_c'))] w-[foo('a\'b',(1px))] w-[foo((a),'b_c')]
  bg-[theme(_colors.red.500_)] w-[theme(_spacing.4)] w-[theme('spacing.4',_1px)] w-[calc(1px-theme(spacing.4))] bg-[theme(colors.red.500/50%/2)] bg-[theme(colors.red.500/.5)]
  w-[calc(var(--spacing)*4)] w-[calc(var(--spacing)*4+1px)] w-[calc(var(--spacing)-4)] w-[calc(var(--spacing)*x)] w-[calc(var(--spacing)*4*2)]
  bg-[length:20px] bg-[color:red] text-[length:14px] text-[color:#fff] text-[color:var(--x)] border-[length:2px] bg-[position:10px]
  has-focus/x:flex has-[:focus]/x:flex group-has-[:checked]:flex not-[:hover]:flex not-[.a_.b]:flex [&:not(:hover)]:flex [&:not(.a_.b)]:flex [&:is(.a,.b)]:flex [&:is(.a)]:flex [:is(.a_&)]:flex [@media_print]:flex [@media_not_print]:flex [@media_not_all_and_(hover)]:flex
  [&>*]:flex [&_*]:flex [&>[data-a]]:flex [&_[data-a]]:flex [.dark_&]:flex [.a_.b_&]:flex [&_&:hover]:flex [&:nth-child(2n+1)]:flex [&:nth-child(even)]:flex [&:nth-last-child(3)]:flex [&:nth-of-type(odd)]:flex
  border-t-2 border-r-2 border-b-2 border-l-2 border-x-2 border-y-2 border-s-2 border-e-2 border-2 [border-top-width:2px] [border-right-width:2px] [border-bottom-width:2px] [border-left-width:2px] [border-inline-width:2px]
  mt-1 mr-1 mb-1 ml-1 mx-1 my-1 ms-1 me-1 [margin-top:0.25rem] [margin-left:0.25rem] [margin-bottom:0.25rem] [margin-right:0.25rem] [margin-inline:0.25rem]
  text-sm leading-[1.25rem] tracking-tight font-bold
  text-[14px] leading-[20px]
`.trim().split('\n').map((line) => line.trim().split(' '))

// ---- recording ----

const records = []
for (const { css, more = [], options, only } of [...stylesheets, { ...stylesheets[0], only: cases }]) {
  const system = await tw.__unstable__loadDesignSystem(css, { base: '/', loadStylesheet, loadModule })
  const forget = forgetful(system, options)
  const { prefix } = system.theme
  let lists = only ? [...only, ...only.flat().map((name) => [name])] : Array.from({ length: count }, list)
  if (more.length) lists.push(...more.map((name) => [name]), ...Array.from({ length: count / 5 }, () => shuffle([...some(1, 3, () => pick(more)), ...list()])))
  if (!only) lists.push(...some(count, 1, () => [pick(unusual)]), ...some(count, 1, () => [pick(suggested)]))
  if (prefix) lists = lists.map((names) => names.map((name) => `${prefix}:${name}`))
  const run = (names) => {
    forget()
    return system.canonicalizeCandidates(names, options)
  }
  const kept = { classes: [], results: [], sorted: [] }
  let left = 0
  for (const [list, names] of new Map(lists.map((names) => [names.join(' '), names]))) {
    // Its command takes names with an open bracket and those after it as one name
    if (tw.segment(list, ' ').length !== names.length) continue
    const result = run(names)
    // Where Tailwind gives another result for another order, or for its own result,
    // go4wind always finds the shortest list
    const others = names.length > 1 ? [names.toReversed(), result] : []
    if (!only && others.some((names) => run(names).toSorted().join() !== result.toSorted().join())) {
      left++
      continue
    }
    const order = new Map(system.getClassOrder(result))
    kept.classes.push(list)
    kept.results.push(result.join(' '))
    kept.sorted.push(result.toSorted((a, b) => {
      const [x, y] = [order.get(a), order.get(b)]
      if (x === y) return tw.compare(a, b)
      if (x === null || y === null) return x === null ? -1 : 1
      return x < y ? -1 : 1
    }).join(' '))
  }
  const changed = kept.classes.filter((names, i) => names !== kept.results[i]).length
  console.log(`${kept.classes.length} lists, ${changed} changed, ${left} left out because the order counts`)
  records.push({ css, options, ...kept })
}
fs.rmSync(work, { recursive: true })
writeFixture(seed ? `canonicalize-${seed}` : 'canonicalize', { records })
