// Records what npm tailwindcss makes of go4wind's stylesheet for long texts,
// `go4wind/typography.css`, which is in Tailwind's own CSS: typography.json.gz.
//
// When this stops, Tailwind has got one of the classes itself.
//
// Run: cd reference/tailwind4 && npm ci && node typography.mjs
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { DEFAULT as TAILWIND, SHEETS, load, loadDesignSystem, recordCases, writeFixture } from './lib.mjs'

const folder = path.join(path.dirname(fileURLToPath(import.meta.url)), '../../tailwind4/css/go4wind')
SHEETS['go4wind/typography.css'] = path.join(folder, 'typography.css')
SHEETS['go4wind/extra.css'] = path.join(folder, 'extra.css')

const TYPOGRAPHY = '@import "go4wind/typography.css";'
const words = (text) => text.trim().split(/\s+/)
const plain = await loadDesignSystem(TAILWIND), added = await loadDesignSystem(TAILWIND + TYPOGRAPHY)
const known = new Set(plain.getClassList().map(([name]) => name))
const CLASSES = added.getClassList().map(([name]) => name).filter((name) => !known.has(name))
const VARIANTS = added.getVariants().map(({ name }) => name).filter((name) => name.startsWith('prose-'))
if (CLASSES.length !== 29 || VARIANTS.length !== 34) throw new Error(`${CLASSES.length} classes and ${VARIANTS.length} variants`)

const ON_TEXT = [
  ...VARIANTS.map((name) => `${name}:underline`),
  ...words(`prose-a:text-blue-600 prose-a:hover:text-blue-500 hover:prose-a:text-blue-500 dark:prose-a:text-blue-400 md:prose-a:font-bold! prose-headings:mt-0 prose-h2:mt-4 prose-h2:first:mt-0
    prose-code:before:content-none prose-inline-code:after:content-none prose-inline-code:rounded prose-inline-code:bg-gray-100 prose-li:marker:text-red-500 prose-ol:prose-li:p-1 prose-a:prose-inline-code:p-1
    group-hover:prose-a:p-1 has-prose-a:p-1 not-prose-a:p-1 in-prose-a:p-1 group-prose-a:p-1 *:prose-a:p-1 prose-a:*:p-1 prose-a/x:p-1 prose-img:rounded-xl prose-img:m-0 prose-x:p-1 supports-[display:grid]:prose-pre:grid`),
]
const ALL = [...CLASSES, ...words('md:prose-lg lg:prose-xl dark:prose-invert hover:prose-red print:prose-sm prose! md:prose-lg! max-md:prose-base group-hover:prose-blue prose/50 prose-lg/7 prose-3xl not-prose lead -prose'), ...ON_TEXT]
const MIXED = words(`prose prose-lg prose-slate prose-red prose-invert container mx-auto m-3 my-2 mt-1 p-4 max-w-none max-w-3xl text-sm text-lg/7 text-red-500 leading-7 font-bold relative float-left block flex border bg-white
  space-y-4 divide-y @container [--tw-prose-links:red] [--tw-prose-body:red] [color:red] md:prose-lg md:max-w-none dark:prose-invert dark:text-white prose-a:text-blue-600 *:m-0 **:p-0`)

const cases = [
  ['every class', TAILWIND + TYPOGRAPHY, ALL],
  ...CLASSES.map((name) => [name, TAILWIND + TYPOGRAPHY, [name]]),
  ['with the classes of Tailwind', TAILWIND + TYPOGRAPHY, MIXED],
  ['before Tailwind', TYPOGRAPHY + TAILWIND, MIXED],
  ['none of them used', TAILWIND + TYPOGRAPHY, words('flex p-1 hover:underline dark:bg-red-500')],
  ['without Tailwind', TYPOGRAPHY + '@tailwind utilities;', ALL],
  ['a prefix', `@import "tailwindcss" prefix(tw); ${TYPOGRAPHY}`, [...CLASSES, ...ON_TEXT].flatMap((name) => [name, `tw:${name}`])],
  ['important', `@import "tailwindcss" important; ${TYPOGRAPHY}`, MIXED],
  ['a layer and a media query', `${TAILWIND} @import "go4wind/typography.css" layer(text) screen;`, MIXED],
  ['twice', TAILWIND + TYPOGRAPHY + TYPOGRAPHY, MIXED],
  ['with the extra classes', `${TAILWIND} @import "go4wind/extra.css"; ${TYPOGRAPHY}`, [...MIXED, 'prose-a:underline-position-under', 'grid-cols-auto-fill-64']],
  ['with the plugin', `${TAILWIND} @plugin "@tailwindcss/typography"; ${TYPOGRAPHY}`, words('prose prose-lg dark:prose-invert prose-a:underline prose-inline-code:underline')],
  ['a theme of the project', `${TAILWIND} ${TYPOGRAPHY} @theme { --color-gray-700: #333; --color-red-600: initial; --color-slate-*: initial; }`, words('prose prose-red prose-slate prose-gray')],
  ['a theme that is written into the classes', `@theme inline { --color-gray-700: var(--ink); --color-gray-900: tan; } @tailwind utilities; ${TYPOGRAPHY}`, words('prose prose-red')],
  ['a theme that starts from nothing', `${TAILWIND} ${TYPOGRAPHY} @theme { --*: initial; --color-lagoon: teal; }`, words('prose prose-lg prose-red dark:prose-invert prose-a:text-lagoon')],
  ['additions', `${TAILWIND} ${TYPOGRAPHY} @utility prose { --tw-prose-links: var(--color-blue-600); --tw-prose-invert-links: var(--color-blue-400); }
    @utility prose { :where(& img) { position: relative; margin: 0; } } @utility prose { max-width: 80ch; margin-inline: auto; } @utility prose-lg { :where(& p) { margin-block: 1em; } }
    @utility prose-brand { --tw-prose-links: var(--color-pink-600); --tw-prose-invert-links: var(--color-pink-500); } @custom-variant prose-caption (:where(& caption));`,
    [...MIXED, ...words('prose-brand dark:prose-brand prose-caption:text-sm')]],
  ['additions with variants', `${TAILWIND} ${TYPOGRAPHY} @utility prose { @variant prose-inline-code { background-color: var(--color-gray-100); border-radius: 0.25rem; &::before, &::after { content: none; } } }
    @utility prose { @apply prose-a:text-blue-600 dark:prose-a:text-blue-400 prose-headings:font-serif; } @utility prose-lg { @variant dark { @variant prose-pre { background: none; } } }`, MIXED],
  ['@apply', `${TAILWIND} ${TYPOGRAPHY} .article { @apply prose lg:prose-xl dark:prose-invert prose-a:text-blue-600 prose-inline-code:before:content-none; } .a { & .b { @apply prose-sm max-w-none; } }`, []],
  ['a reference', `@reference "tailwindcss"; @reference "go4wind/typography.css"; .article { @apply prose prose-slate; }`, ['prose']],
]

const taken = [...CLASSES, ...ON_TEXT].filter((name) => plain.candidatesToCss([name])[0] !== null)
if (taken.length) throw new Error(`Tailwind has these itself: ${taken.join(' ')}`)
const [without, unused] = await Promise.all([TAILWIND, TAILWIND + TYPOGRAPHY].map(async (css) => (await load(css)).build([...known])))
if (without !== unused) throw new Error('the import alone changes the stylesheet')

writeFixture('typography', { cases: await recordCases(cases) })
