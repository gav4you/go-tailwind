// Makes random class names for Tailwind 4, and records the CSS that the
// tailwindcss in reference/tailwind4 makes of them. The same count and seed
// give the same names. (reference/tailwind4/stylesheets.mjs does this for
// stylesheets, and texts.mjs, trees.mjs and patterns.mjs for the scanner.)
//
// Each case has 30 names. To compare the Go port on them:
//   node tailwind4.mjs <count> <seed> /tmp/tailwind4.json.gz
//   TAILWIND4_STYLESHEETS=/tmp/tailwind4.json.gz go test -run TestStylesheets ../../tailwind4
import fs from 'node:fs'
import { gzipSync } from 'node:zlib'
import { suggestions } from '../tailwind4/classes.mjs'
import { DEFAULT, VERSION, loadDesignSystem } from '../tailwind4/lib.mjs'
import { runAll } from '../tailwind4/oracle.mjs'
import { lines, random, words } from './random.mjs'
import { selector, value } from './values.mjs'

const system = await loadDesignSystem()
const SUGGESTED = await suggestions()
const FUNCTIONAL = [...system.utilities.keys('functional')]
const STATIC = [...system.utilities.keys('static')]
const variantsOf = (system) => system.getVariants().flatMap(({ name, values, hasDash }) =>
  values.length ? values.map((v) => name + (hasDash ? '-' : '') + v) : [name])
const VARIANTS = variantsOf(system)
// Those that take another variant, such as `not`, and those that take a value
const kinds = (kind) => [...system.variants.keys()].filter((root) => system.variants.kind(root) === kind)
const COMPOUND = kinds('compound')
const WITH_VALUE = kinds('functional')

// Plugins from npm that package tailwind4 has in Go, with what each of them adds
const without = (known) => (list) => list.filter((name) => !known.has(name))
const newClasses = without(new Set(SUGGESTED.map(({ name }) => name)))
const newRoots = without(new Set(FUNCTIONAL))
const newVariants = without(new Set(VARIANTS))
export const PLUGINS = await Promise.all(lines(`
  "tailwindcss-animate"
  "@tailwindcss/container-queries"
  "@tailwindcss/aspect-ratio"
  "@tailwindcss/forms"
  "@tailwindcss/forms" { strategy: class }
  "@tailwindcss/typography"
  "@tailwindcss/typography" { className: wysiwyg }
  "@tailwindcss/typography" { target: legacy }
  "tailwindcss-rtl"
  "tailwindcss-rtl" { forms: true }
  "daisyui" { logs: false }
  "daisyui" { logs: false; prefix: d- }
`).map(async (text) => {
  const css = `@plugin ${text};`
  const system = await loadDesignSystem(DEFAULT + css)
  return {
    css,
    classes: newClasses(system.getClassList().map(([name]) => name)),
    roots: newRoots([...system.utilities.keys('functional')]),
    variants: newVariants(variantsOf(system)),
  }
}))

const NAMES = words(`0 1 2 4 5 7 10 12.5 16 50 95 100 110 999 1000 01 +1 -1 0.5 1.25 .5 1.23 1/2 2/3 0/5 1.5/2 16/9 1/2/3 50% 12.5% 10px
  px full auto none screen svh dvw lh min max fit DEFAULT inherit current transparent black white red red-500 red-55 slate-950 primary foo foo-bar foo_bar foo.bar
  xs sm md xl 2xl 9xl 3xs sans mono bold tight wide top bottom-right center start t x tr linear in-out spin video square dense subgrid cover a é A`)
const MODIFIERS = words(`0 5 12.5 33.33 50 100 101 .5 50% foo foo-bar sm none tight 6 7.5 oklab srgb hsl longer increasing
  [0.5] [50%] [12.34%] [1] [13px] [var(--o)] [var(--o,1)] [--o] [length:1px] [] [foo_bar] [in_oklab] (--o) (--o,1) (x) ()`)
const VARIABLES = words('(--x) (--my_var) (color:--x) (length:--x) (--x,10px) (percentage:--x) (image:--x) (foo:--x) (family-name:--x) (--x/50) (x) ()')
const PROPERTIES = words('color width margin background transition font grid-area content transform --x --my_var -webkit-mask mask-image animation filter translate Color x_y')
const VARIANT_VALUES = words(`[600px] [40rem] [10.5rem] [calc(1px+2px)] [var(--x)] [theme(screens.sm)] [--theme(--breakpoint-md)] [display:grid] [display:_grid] [grid] [--x]
  [selector(a:not(.b))] [not_(display:grid)] [(display:grid)_and_(gap:1px)] [width>=400px] [>400px] [scroll-state(stuck:top)] [style(--x:1)] [min-width:100px]
  [x] [sort=ascending] [sort="a_b"] [state='open'] [x=a_i] [size=1.5] [2n+1] [2n_+_1_of_.x] [odd] [:checked] [>img] [+_p] [p] (--x) sm md 2xl foo 3 1.5 -1 grid checked`)

const SHEETS = [
  [6, '@import "tailwindcss/theme" layer(theme); @import "tailwindcss/utilities";'],
  [1, '@import "tailwindcss/theme" theme(inline); @import "tailwindcss/utilities";'],
  [1, '@import "tailwindcss/theme" theme(static) layer(theme); @import "tailwindcss/utilities" layer(utilities);'],
  [1, '@import "tailwindcss/theme"; @import "tailwindcss/utilities" important;'],
  [1, '@tailwind utilities;'],
]
// What some stylesheets have besides
const EXTRAS = lines(`
  @theme { --color-primary: #123456; --color-foo: rgb(1 2 3 / 50%); --spacing: 5px; --radius-foo: 3px }
  @theme { --*: initial; --color-red-500: red; --breakpoint-sm: 30rem; --breakpoint-md: 700px; --text-foo: 1rem; --text-foo--line-height: 2 }
  @theme inline { --color-primary: var(--p); --font-foo: "Open Sans", serif; --font-foo--font-feature-settings: "cv11"; --container-foo: 20rem }
  @theme { --animate-foo: foo 1s infinite; @keyframes foo { to { rotate: 1turn } } --ease-foo: steps(3); --shadow-foo: 0 1px red; --blur-foo: 3px }
  @utility foo { color: red; &:hover { color: blue } }
  @utility tab-* { tab-size: --value(integer, [number]); color: --modifier([color], --color-*) }
  @custom-variant foo (&:where(.foo, .foo *));
  @custom-variant dark (&:is(.dark *));
  @custom-variant foo { @media (width > 1px) { &:hover { @slot; } } }
`)

function classes(r, extras, plugins) {
  const [added, roots, variants] = ['classes', 'roots', 'variants'].map((kind) => plugins.flatMap((plugin) => plugin[kind]))
  const root = () => (extras.includes('tab-*') && r.chance(0.1) ? 'tab' : r.pick(roots.length && r.chance(0.3) ? roots : FUNCTIONAL))
  const plain = () => r.choose([
    [5, () => { const { name, modifiers } = r.pick(SUGGESTED); return name + (modifiers.length && r.chance(0.2) ? '/' + r.pick(modifiers) : '') }],
    [8, () => `${root()}-${value(r)}`],
    [2, () => `${root()}-${r.pick(NAMES)}`],
    [1, () => `${root()}-${r.pick(VARIABLES)}`],
    [1, () => r.pick(r.chance(0.7) ? STATIC : FUNCTIONAL)],
    [1, () => `[${r.pick(PROPERTIES)}:${value(r).slice(1)}`],
    [extras.includes('@utility foo') && 1, () => 'foo'],
    [added.length && 8, () => r.pick(added)],
  ])
  const utility = () => {
    const name = (r.chance(0.06) ? '-' : '') + plain() + (r.chance(0.15) ? '/' + r.pick(MODIFIERS) : '')
    return r.chance(0.06) ? (r.chance(0.7) ? name + '!' : '!' + name) : name
  }
  const variant = (depth = 2) => r.choose([
    [6, () => r.pick(VARIANTS)],
    [variants.length && 6, () => r.pick(variants)],
    [3, () => selector(r)],
    [3, () => { const name = r.pick(WITH_VALUE); return name + (name === '@' ? '' : '-') + r.pick(VARIANT_VALUES) }],
    // Not more than two in one another: there the port needs a lot of memory
    [depth > 0 && 3, () => `${r.pick(COMPOUND)}-${variant(depth - 1)}`],
    [0.3, () => r.pick(NAMES)],
  ]) + (r.chance(0.06) ? '/' + r.pick(['x', 'item', '[x]', '50', '(--x)', '']) : '')
  return r.list(30, 30, () => [...r.list(0, r.chance(0.5) ? 0 : 3, () => variant()), utility()].join(':'))
}

/** Makes cases of 30 class names each, and has npm tailwindcss compile them. */
export function compiledClassNames(count, seed) {
  return runAll(Array.from({ length: count }, (_, i) => {
    const r = random(seed, i)
    const plugins = r.chance(0.3) ? r.list(1, 2, () => r.pick(PLUGINS)) : []
    const extras = r.chance(0.3) ? r.list(1, 2, () => r.pick(EXTRAS)).join('\n') : ''
    const css = r.choose(SHEETS.map(([weight, sheet]) => [weight, () => [sheet, ...plugins.map((plugin) => plugin.css), extras].join('\n')]))
    return { test: `${seed}-${i}`, css, base: '/base', sheets: [], builds: [{ candidates: classes(r, extras, plugins) }], plugins: plugins.length > 0 }
  }))
}

if (process.argv[1]?.endsWith('tailwind4.mjs')) {
  const [, , count, seed, out] = process.argv
  fs.writeFileSync(out, gzipSync(JSON.stringify({ version: VERSION, cases: await compiledClassNames(+count, +seed) })))
}
