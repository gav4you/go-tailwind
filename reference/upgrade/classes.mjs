// Records what Tailwind's upgrade tool makes of many class names of Tailwind 3: all of its
// own, some of them with variants and marks, arbitrary values, and names from real
// projects. The oracle for TestUpgradeManyClasses.
//
// Run: cd reference/upgrade && npm ci && (cd .. && npm ci) && node classes.mjs <checkout>
//   <checkout>: a git checkout of tailwindlabs/tailwindcss, see tool.mjs
// Writes ../../testdata/tailwind4/upgrade-classes.json.gz.
import fs from 'node:fs'
import path from 'node:path'
import { createRequire } from 'node:module'
import { pathToFileURL } from 'node:url'
import { random, writeFixture } from '../tailwind4/lib.mjs'
import { bundle, here } from './tool.mjs'

const checkout = process.argv[2]
if (!checkout) throw new Error('usage: node classes.mjs <tailwindcss checkout>')
const src = path.resolve(checkout, 'packages/@tailwindcss-upgrade/src')

const { migrateCandidate, load, installed } = await import(pathToFileURL(await bundle({
  checkout, entry: 'classes', name: 'classes',
  plugins: [{
    name: 'entry',
    setup(build) {
      build.onResolve({ filter: /^classes$/ }, () => ({ path: 'classes', namespace: 'entry' }))
      build.onLoad({ filter: /.*/, namespace: 'entry' }, () => ({ loader: 'js', resolveDir: src, contents: `
        export { migrateCandidate } from './codemods/template/migrate.ts'
        export { __unstable__loadDesignSystem as load } from '@tailwindcss/node'
        export { installed } from './utils/version.ts'
      ` }))
      build.onLoad({ filter: /utils\/version\.ts$/ }, () => ({ loader: 'js', contents: `
        export const installed = { version: 3 }
        export const isMajor = (version) => installed.version === version
        export const isGreaterThan = (version) => installed.version > version
      ` }))
    },
  }],
})))

// ---- Class names ----

const require = createRequire(path.join(here, '../package.json'))
const resolveConfig = require('tailwindcss/resolveConfig')
const { createContext } = require('tailwindcss/lib/lib/setupContextUtils')
const own = createContext(resolveConfig({ content: [] })).getClassList()
const variants = [
  'hover', 'focus', 'dark', 'md', 'lg', 'max-md', 'sm', 'print', 'first', 'last', 'odd', 'before', 'after', 'marker', 'placeholder',
  'file', 'selection', 'first-letter', '*', 'group-hover', 'peer-checked', 'group-hover/name', 'peer-focus/name', 'rtl', 'ltr', 'open',
  'motion-safe', 'motion-reduce', 'contrast-more', 'portrait', 'backdrop', 'disabled', 'aria-checked', 'aria-[sort=ascending]',
  'data-[size=large]', 'data-[open]', 'data-[--x]', 'supports-[display:grid]', 'supports-[--test]', 'min-[320px]', 'max-[640px]', '[&_p]', '[&>*]', '[&:hover]',
  '[@media(min-width:900px)]', '[@supports(display:grid)]', '[&:nth-child(3)]', '[p]', 'group-[.is-open]', 'group-[]', 'group-[]/name',
  'group-[:nth-of-type(3)_&]', 'peer-[]', 'peer-[.is-dirty]', 'peer-[:nth-of-type(3)_&]/name', 'group-aria-checked', 'group-data-[open]', 'has-[:checked]',
  'group-has-[a]', 'peer-has-[:checked]', 'forced-colors', 'focus-within', 'focus-visible', 'visited', 'even', 'only', 'empty', 'required', 'theme(screens.md)', '[&[data-open]]',
]
const values = {
  p: ['[3px]', '[--x]', '[var(--x)]', '[theme(spacing.4)]', '[calc(100%-1rem)]', '[calc(100%_-_1rem)]', '[_1px]', '[1rem]', '[theme(spacing[2.5])]'],
  '-m': ['[3px]', '[--x]', '[var(--x)]', '[1rem]', '[theme(spacing.4)]'],
  mt: ['[-3px]', '[calc(100vh-theme(spacing.4))]', '[--x,1px]', '[ --x]', '[_--x]', '[length:--x]', '[min(1rem,2vw)]'],
  w: ['[calc(100%-theme(spacing.16))]', '[50%]', '[--sidebar-width]', '[fit-content]', '[100dvh]', '[33.333%]', '[calc(var(--a)*-1)]'],
  bg: [
    '[#0088cc]', '[#fff]', '[color:--x]', '[--x]', '[url(a_b.png)]', "[url('/img/x.png')]", '[rgb(1,2,3)]', '[rgb(1_2_3/50%)]', '[theme(colors.red.500)]',
    '[theme(colors.red.500/50%)]', '[theme(colors.red.500/.12)]', '[center_top_1rem]', '[length:200px_100px]', '[--x]/50', '[#fff]/[.05]', '[#fff]/[--o]', 'red-500/[--o]',
    'red-500/[.12]', 'red-500/[12%]', 'red-500/50', 'red-500/[0.5]', 'black/[0.08]', 'white/5', '[size:--x]', '[image:--x]', '[position:--x]',
  ],
  text: ['[14px]', '[--x]', '[length:--x]', '[color:--x]', '[#123]', 'sm/6', 'sm/[17px]', 'lg/[--l]', '[14px]/[20px]', 'red-500/20', '[color:var(--x)]', 'sm/tight', 'base/loose'],
  'grid-cols': ['[1fr_2fr]', '[1fr,2fr]', '[repeat(2,minmax(0,1fr))]', '[auto,1fr]', '[--x]', '[200px,minmax(900px,_1fr),100px]', '[subgrid]'],
  'grid-rows': ['[auto,1fr,auto]', '[1fr_auto]'],
  object: ['[25%,75%]', '[50%_50%]'],
  shadow: ['[0_0_2px_red]', '[inset_0_1px_0_theme(colors.white/10%)]', '[--x]', 'red-500/50', '[0_35px_60px_-15px_rgba(0,0,0,0.3)]', 'black/10', '[inset_0_-1px_1px_theme(colors.blue.500/20%),0_1px_theme(colors.red.500/30%)]'],
  rounded: ['[3px]', 't-[3px]', '[--x]', 'tl-sm', 't-sm', 's', 'e-lg'],
  z: ['[100]', '[--x]', '[-1]'],
  opacity: ['[.67]', '[0.5]', '15', '[--x]', '[67%]'],
  border: ['[3px]', '[--x]', '[length:--x]', '[color:--x]', 't-[#123]', 'x-[5px]', 'b-red-500/50', '[#e5e7eb]', '[theme(borderColor.DEFAULT)]'],
  ring: ['[3px]', '[--x]', '[color:--x]', 'offset-[3px]', 'offset-[--x]', 'red-500/50', 'offset-red-500'],
  outline: ['[3px]', '[--x]', '[color:--x]', 'offset-[3px]', '[#123]'],
  font: ['[450]', '[--x]', "['Open_Sans']", '[family-name:--x]', '[weight:--x]'],
  leading: ['[1.5]', '[3rem]', '[--x]', '[24px]'],
  tracking: ['[.25em]', '[-0.01em]', '[--x]'],
  flex: ['[2_2_0%]', '[--x]', '[1]', '[1_0_auto]'],
  order: ['[13]', '[--x]'], col: ['[16/17]', 'span-[13]', 'start-[2]', '[1/-1]'], row: ['span-[5]', '[1/3]'],
  aspect: ['[4/3]', '[16/9]', '[--x]'], columns: ['[10rem]'], inset: ['[3px]', 'x-[--x]', '[calc(50%-2px)]'], top: ['[117px]', '[calc(100%+1rem)]', '[-10px]'],
  translate: ['x-[17rem]', 'y-[-50%]', 'x-[--x]', 'x-[calc(100%+1px)]'], rotate: ['[17deg]', '[--x]', '[-45deg]'], scale: ['[1.7]', 'x-[-1]', '[--x]'], skew: ['y-[17deg]'],
  transition: ['[height]', '[width,height]', '[--x]'], duration: ['[2000ms]', '[--x]', '[.3s]'], ease: ['[cubic-bezier(0.95,0.05,0.795,0.035)]', '[steps(4)]'], delay: ['[2000ms]'],
  animate: ['[wiggle_1s_ease-in-out_infinite]', '[--x]', '[spin_3s_linear_infinite]'], blur: ['[2px]', '[--x]'], 'backdrop-blur': ['[2px]'], brightness: ['[1.75]', '[--x]'],
  content: ["['']", '["x"]', '[attr(data-x)]', '[--x]', "['hello_world']", "['\\201C']"], fill: ['[#243c5a]', '[--x]', 'red-500/50'], stroke: ['[#243c5a]', '[2px]', '[--x]', '[length:--x]'],
  'will-change': ['[top,left]'], cursor: ['[url(hand.cur),_pointer]'], list: ['[upper-roman]', "[url('x.png')]"], 'list-image': ['[url(checkmark.png)]', '[--x]'], from: ['[#243c5a]', '[10%]', '[--x]', 'red-500/50', '10%'], via: ['[#243c5a]'], to: ['[50%]'],
  space: ['x-[3px]', 'y-[--x]'], divide: ['x-[3px]', 'red-500/50', '[#123]'], accent: ['[#123]', '[--x]'], caret: ['[#50d71e]'], indent: ['[50%]'], decoration: ['[3px]', '[from-font]', '[color:--x]'],
  'underline-offset': ['[3px]'], size: ['[3px]', '[--x]'], 'max-w': ['[50%]', '[--x]', '[theme(screens.lg)]', '[theme(screens.lg)]!', 'screen-lg', 'screen-xl', 'screen-2xl', '[theme(maxWidth.prose)]'], 'min-h': ['[50%]', '[calc(100vh-4rem)]', '[100dvh]'], 'max-h': ['[80vh]'], gap: ['[3px]', 'x-[1rem]'], basis: ['[14.2857143%]'],
}
const arbitrary = [
  ...Object.entries(values).flatMap(([root, all]) => all.map((value) => `${root}-${value}`)),
  '[mask-type:luminance]', '[--scroll-offset:56px]', '[--x:--y]', '[color:--x]', '[color:_red_]', '[color:theme(colors.red.500)]', '[color:theme(colors.red.500/50%)]', '[animation-timeline:--x]',
  '[view-timeline-name:--x]', '[text-wrap:balance]', '[font-variant-numeric:tabular-nums]', '[-webkit-tap-highlight-color:transparent]', '[scrollbar-gutter:stable]', '[anchor-name:--a]', '[display:flex]',
  '[width:calc(100%-theme(spacing.4))]', '[transform:translateX(--x)]', '[clip-path:circle(50%)]', '[mask-image:linear-gradient(to_bottom,black,transparent)]', '[&_p]:mt-4', '[line-height:0]', '[margin:0_auto]',
]
const real = fs.readFileSync(path.join(here, '../../testdata/candidates-hit.txt'), 'utf8').split('\n').filter(Boolean)
const words = ['flex', 'shadow', 'ring', 'blur', 'rounded', 'outline', 'border', 'container', 'duration', 'transform', 'filter', 'group', 'peer', 'group/name', 'peer/name', 'prose', 'text', 'bg', 'a-b', '...', 'x:y', 'hover:', ':flex', 'tw-', 'flex-', '-flex', 'w-1/2', 'w-1/7', 'text-', 'inset-shadow', 'inset-shadow-sm']

const pick = random(2026)
const any = (list) => list[Math.floor(pick() * list.length)]
/** A list of class names: the ones above, and a random part with variants. */
function names(count, part) {
  const list = [...words, ...real, ...arbitrary, ...own.filter(() => pick() < part)]
  for (let i = 0; i < count; i++) {
    const name = pick() < 0.4 ? any(arbitrary) : pick() < 0.3 ? any(own.filter((c) => /^-?(shadow|ring|rounded|blur|outline|drop|backdrop|flex|max-w-screen|bg-(left|right)|object|overflow|decoration|break|bg-gradient)/.test(c))) : any(own)
    const before = Array.from({ length: pick() < 0.4 ? 1 : pick() < 0.7 ? 2 : 3 }, () => any(variants) + ':').join('')
    list.push(before + (pick() < 0.15 ? '!' : '') + name)
  }
  return [...new Set(list)]
}

/** The same names with the prefix of version 3. */
const withPrefix = (prefix, list) => list.map((name) => {
  const [, before, marks, rest] = /^((?:.*:(?![^[]*\]))?)([!-]*)(.*)$/s.exec(name)
  return rest[0] === '[' ? name : before + marks + prefix + rest
})

const theme = `
@theme {
  --breakpoint-tablet: 640px;
  --breakpoint-lg: 1000px;
  --color-brand: #0088cc;
  --color-super-red: red;
  --color-red-500: #f00;
  --shadow: 0 0 1px red;
  --radius-sm: 3px;
  --blur: 9px;
  --spacing-card: 1.5rem;
  --default-ring-width: 5px;
  --opacity-disabled: 38%;
  --text-tiny: 10px;
  --font-display: Oswald;
}
`
const camel = ['bg-superRed', 'text-superRed/50', 'bg-brand/disabled', 'opacity-disabled', 'p-card', 'max-w-screen-tablet', 'tablet:flex', 'max-lg:flex', 'font-display', 'text-tiny', 'border-superRed', 'hover:bg-superRed/disabled', 'ring', 'ring-superRed']

const records = [
  // First, because the tool remembers what it once knew about version 3
  { css: '@import "tailwindcss";', version: 4, names: names(1200, 0.05) },
  { css: '@import "tailwindcss";', version: 3, names: names(3500, 0.15) },
  { css: '@import "tailwindcss" prefix(tw);', version: 3, prefix: 'tw-', names: withPrefix('tw-', names(1200, 0.05)) },
  { css: `@import "tailwindcss";${theme}`, version: 3, names: [...camel, ...names(1200, 0.05)] },
]

const start = Date.now()
await Promise.all(records.map(async (record) => {
  record.design = await load(record.css, { base: here })
}))
for (const record of records) {
  installed.version = record.version
  const { design, names } = record
  const config = record.prefix ? { prefix: record.prefix } : null
  delete record.design
  const changed = {}
  let failed = 0
  for (const name of names) {
    let now
    try {
      now = await migrateCandidate(design, config, name)
    } catch (error) {
      failed++
      now = null // in the tool the whole file stays as it is then
    }
    if (now !== name) changed[name] = now
  }
  record.changed = changed
  console.log(record.css.slice(0, 40).replaceAll('\n', ' '), record.version, names.length, 'names,', Object.keys(changed).length, 'changed,', failed, 'failed', Date.now() - start, 'ms')
}
writeFixture('upgrade-classes', { records })
