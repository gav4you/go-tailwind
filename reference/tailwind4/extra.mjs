// Records what npm tailwindcss makes of the classes that go4wind has besides Tailwind's,
// for its stylesheet `go4wind/extra.css` is in Tailwind's own CSS: extra.json.gz.
//
// It fails when Tailwind itself has one of them. Then that one can go from
// tailwind4/css/go4wind/extra.css and docs/extra-classes.md, if it means the same.
//
// Run: cd reference/tailwind4 && npm ci && node extra.mjs
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { DEFAULT as TAILWIND, SHEETS, load, loadDesignSystem, recordCases, writeFixture } from './lib.mjs'

const folder = path.join(path.dirname(fileURLToPath(import.meta.url)), '../../tailwind4/css')
SHEETS['go4wind/extra.css'] = path.join(folder, 'go4wind/extra.css')
SHEETS['tw-animate-css'] = path.join(folder, 'tw-animate-css/tw-animate.css')
SHEETS['shadcn/tailwind.css'] = path.join(folder, 'shadcn/tailwind.css')

const EXTRA = '@import "go4wind/extra.css";'
const words = (text) => text.trim().split(/\s+/)
const names = async (css) => (await loadDesignSystem(css)).getClassList().map(([name]) => name)

const known = new Set(await names(TAILWIND))
const ADDED = (await names(TAILWIND + EXTRA)).filter((name) => !known.has(name))

// The class list has no name for a value that can be any number, and none for one in brackets
const VALUES = words(`
  m-inherit -tracking-inherit inherit shadow-up-md/20 shadow-left-lg/[0.5] shadow-right-2xs font-450 font-1000 font-45.5 font-x
  tap-highlight-black/10 tap-highlight-red-500/2.5 tap-highlight-red-500/[0.3] tap-highlight-[#123456] tap-highlight-[#123456]/20 tap-highlight-(--x) tap-highlight-(color:--x)/20 tap-highlight-current
  p-safe-or-4 p-safe-or-1.25 p-safe-or-4.1 px-safe-or-[10px] py-safe-or-(--x) pt-safe-or-px pr-safe-or-45 pb-safe-or-[1.25rem] pl-safe-or-0 pb-safe-or-x p-safe-offset-4 px-safe-offset-2.5 pb-safe-offset-[calc(1rem+2px)]
  m-safe-or-4 mx-safe-offset-[1ch] mb-safe-or-13 -mb-safe inset-safe-or-4 inset-x-safe-offset-4 inset-y-safe-or-[5%] top-safe-or-3 right-safe-offset-3 bottom-safe-or-(--x) left-safe-or-1/2
  grid-cols-auto-fill-45 grid-cols-auto-fill-[180px] grid-cols-auto-fill-(--w) grid-cols-auto-fit-7.5 grid-cols-auto-fit-[20%] grid-area-1/1 grid-area-2/3 grid-area-[header] grid-area-[1/2/3/4] grid-area-1
  grid-template-areas-['header_header'_'nav_main'] grid-template-areas-(--x) contain-intrinsic-size-45 contain-intrinsic-size-[380px_1200px] contain-intrinsic-size-auto-45 contain-intrinsic-size-auto-[1px]
  overflow-clip-margin-3.5 overflow-clip-margin-[content-box_4px] anchor-name-[--menu] anchor-name-[--a,_--b] position-anchor-[--menu] position-area-[block-end] position-area-[top_x-start] position-try-[flip-block,_flip-inline]
  animation-timing-function-[steps(4)] animation-timing-function-(--x) animation-timeline-[scroll(root_inline)] animation-timeline-[--page] animation-range-[entry_0%_cover_40%] view-transition-name-[header] view-transition-name-(--x) view-transition-class-[card]
  word-spacing-7 word-spacing-0.5 word-spacing-[0.08em] -word-spacing-7 -word-spacing-[0.4ch] -word-spacing-(--x) underline-position-[under_left] paint-order-[stroke_fill]
  text-stroke-2 text-stroke-1.5 text-stroke-[0.05em] text-stroke-red-500/50 text-stroke-red-500/7.5 text-stroke-[red] text-stroke-[length:--x] text-stroke-(color:--x) text-stroke-(length:--x) text-stroke-x
  corner-[superellipse(1.5)] corner-t-(--x) corner-ss-[bevel] stroke-dasharray-4 stroke-dasharray-[4_2] stroke-dashoffset-12 -stroke-dashoffset-12 -stroke-dashoffset-[25%] stroke-dashoffset-(--x) stroke-opacity-35 stroke-opacity-2.5 stroke-opacity-(--x) fill-opacity-100 fill-opacity-[.2]
  writing-mode-[vertical-rl] direction-x pb-safe/50 content-visibility-auto/50 corner-round/50`)

const STATIC = words(`rounded-inherit rounded-t-inherit max-h-inherit gap-inherit leading-inherit tracking-inherit font-inherit cursor-inherit font-size-inherit font-weight-inherit transition-fade shadow-up-md
  spin-button-none text-security-disc touch-callout-none tap-highlight-transparent user-drag-none p-safe px-safe pb-safe mb-safe inset-x-safe bottom-safe grid-cols-auto-fill-64 content-visibility-auto contain-intrinsic-size-auto-40
  overflow-anchor-none overflow-clip-margin-2 column-span-all position-area-bottom-span-right position-try-flip-block interpolate-size-allow animation-timeline-scroll animation-timing-function-linear view-transition-name-none
  small-caps font-variant-ligatures-none text-box-trim-both text-box-edge-cap word-spacing-1 text-stable decoration-skip-ink-none writing-mode-vertical-rl direction-rtl corner-squircle corner-t-bevel stroke-linecap-round fill-rule-evenodd`)

const PARTS = words('clear-icon picker-icon slider-thumb slider-track slider-fill color-swatch hover-none standalone view-transition-group view-transition-image-pair view-transition-old view-transition-new')
const VARIANTS = [
  ...PARTS.flatMap((name) => [`${name}:hidden`, `${name}:before:p-1`, `hover:${name}:bg-red-500`, `${name}:hover:opacity-50!`, `not-${name}:p-2`, `group-${name}:p-3`, `has-${name}:p-4`, `md:dark:${name}:m-[3px]`, `${name}/x:p-5`]),
  ...STATIC.flatMap((name) => [`md:${name}`, `hover:${name}!`]),
  ...words('motion-reduce:view-transition-old:animate-none *:grid-area-1/1 supports-[corner-shape:squircle]:corner-squircle standalone:max-md:pb-safe-or-4 not-hover-none:group-hover:opacity-100'),
]

// Tailwind has these. What a class changes in part has to come after what changes all of it
const MIXED = words(`p-2 px-2 py-2 pt-2 pr-2 pb-2 pl-2 ps-2 p-safe px-safe py-safe pt-safe pr-safe pb-safe pl-safe p-safe-or-4 px-safe-or-4 py-safe-offset-4 pb-safe-or-4 m-1 mx-1 my-1 mb-1 m-safe mx-safe my-safe mb-safe
  inset-1 inset-x-1 inset-y-1 top-1 bottom-1 inset-safe inset-x-safe inset-y-safe top-safe bottom-safe order-1 col-span-2 row-start-2 grid-area-1/1 grid-cols-3 grid-cols-auto-fill-64
  rounded-lg rounded-t-md rounded-tl-sm rounded-inherit rounded-t-inherit corner-squircle corner-s-round corner-t-bevel corner-tl-notch corner-ss-scoop corner-br-square
  text-sm text-lg/7 font-size-inherit leading-6 leading-inherit font-bold font-450 font-weight-inherit font-sans font-inherit tracking-wide tracking-inherit shadow-md shadow-up-md shadow-red-500 text-wrap text-stable
  animate-spin animation-timing-function-linear animation-timeline-view animation-range-entry transition transition-fade duration-300 text-red-500 text-stroke-2 text-stroke-red-500 paint-order-stroke appearance-none spin-button-none
  underline decoration-2 decoration-skip-ink-none underline-offset-2 underline-position-under tabular-nums small-caps overflow-clip overflow-clip-margin-2 stroke-2 stroke-red-500 stroke-opacity-50 fill-red-500 fill-opacity-50 w-1/2 h-4 w-inherit h-inherit size-inherit size-4`)

const cases = [
  ['every class', TAILWIND + EXTRA, ADDED],
  ['other values', TAILWIND + EXTRA, VALUES],
  ['variants', TAILWIND + EXTRA, VARIANTS],
  ['with the classes of Tailwind', TAILWIND + EXTRA, MIXED],
  ['before Tailwind', EXTRA + TAILWIND, MIXED],
  ['none of them used', TAILWIND + EXTRA, words('flex p-1 hover:underline dark:bg-red-500')],
  ['without Tailwind', EXTRA, STATIC],
  ['without the theme of Tailwind', `@import "tailwindcss/utilities.css"; ${EXTRA} @theme { --spacing: 4px; }`, [...STATIC, ...VALUES]],
  ['a prefix', `@import "tailwindcss" prefix(tw); ${EXTRA}`, [...STATIC, ...VALUES, ...VARIANTS].flatMap((name) => [name, `tw:${name}`])],
  ['important', `@import "tailwindcss" important; ${EXTRA}`, STATIC],
  ['a layer and a media query', `${TAILWIND} @import "go4wind/extra.css" layer(extra) screen;`, STATIC],
  ['twice', TAILWIND + EXTRA + EXTRA, STATIC],
  ['with the other packages', `${TAILWIND} @import "tw-animate-css"; @import "shadcn/tailwind.css"; ${EXTRA}`, [...STATIC, ...words('animate-in fade-in-0 animation-duration-300 repeat-3 direction-reverse direction-rtl running scroll-fade-t shimmer')]],
  ['a theme of the project', `${TAILWIND} ${EXTRA} @theme { --spacing: 3px; --spacing-gutter: 2rem; --container-card: 18rem; --ease-bounce: cubic-bezier(1, 2, 3, 4); --color-brand: gold; --grid-template-areas-page: "a a" "b c"; --radius-inherit: 1px; --shadow-up-md: 0 -9px red; --color-red-500: initial; }`,
    [...STATIC, ...words('pb-safe-or-gutter pb-safe-or-4 mb-safe-offset-gutter grid-cols-auto-fill-card grid-cols-auto-fit-gutter animation-timing-function-bounce text-stroke-brand text-stroke-brand/20 tap-highlight-brand tap-highlight-red-500 grid-template-areas-page')]],
  ['a theme that starts from nothing', `${TAILWIND} ${EXTRA} @theme { --*: initial; --spacing: 4px; --color-lagoon: teal; }`, [...STATIC, ...VALUES, 'text-stroke-lagoon', 'pb-4']],
  ['a theme without spacing', `${TAILWIND} ${EXTRA} @theme { --spacing: initial; --spacing-4: 1rem; }`, STATIC],
  ['utilities and variants of the project', `${TAILWIND} ${EXTRA} @utility pb-safe { padding-bottom: 1px; } @utility corner-* { width: --value(integer); } @custom-variant hover-none (&.no-hover); @utility bar { @apply pb-safe-or-4 slider-thumb:size-4; }`,
    words('pb-safe pb-safe-or-4 corner-3 corner-squircle hover-none:flex bar md:bar')],
  ['@apply', `${TAILWIND} ${EXTRA} .a { @apply p-safe spin-button-none corner-squircle hover-none:opacity-100; } .b { @apply slider-thumb:size-4; & i { @apply text-stroke-red-500/50 md:grid-cols-auto-fill-64; } } @media print { .c { @variant standalone { @apply rounded-inherit; } } }`, []],
  ['a reference', `@reference "tailwindcss"; @reference "go4wind/extra.css"; .a { @apply pb-safe-or-4 clear-icon:hidden; }`, STATIC],
]

const plain = await loadDesignSystem(TAILWIND)
const all = [...new Set([...ADDED, ...VALUES, ...STATIC, ...VARIANTS])]
const taken = all.filter((name) => plain.candidatesToCss([name])[0] !== null)
if (taken.length) throw new Error(`Tailwind has these itself: ${taken.join(' ')}`)
const [without, unused] = await Promise.all([TAILWIND, TAILWIND + EXTRA].map(async (css) => (await load(css)).build([...known])))
if (without !== unused) throw new Error('the import alone changes the stylesheet')

writeFixture('extra', { cases: await recordCases(cases) })
