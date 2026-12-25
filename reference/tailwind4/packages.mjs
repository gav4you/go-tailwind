// Records what npm tailwindcss makes of the stylesheets of tw-animate-css and
// shadcn, which package tailwind4 has built in: packages.json.gz.
//
// Run: cd reference/tailwind4 && npm ci && node packages.mjs
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { DEFAULT as TAILWIND, SHEETS, loadDesignSystem, recordCases, writeFixture } from './lib.mjs'

const folder = path.join(path.dirname(fileURLToPath(import.meta.url)), '../../tailwind4/css')
SHEETS['tw-animate-css'] = path.join(folder, 'tw-animate-css/tw-animate.css')
SHEETS['tw-animate-css/prefix'] = path.join(folder, 'tw-animate-css/tw-animate-prefix.css')
SHEETS['shadcn/tailwind.css'] = path.join(folder, 'shadcn/tailwind.css')

const ANIMATE = '@import "tw-animate-css";'
const SHADCN = '@import "shadcn/tailwind.css";'
const PREFIX = '@import "tailwindcss" prefix(tw);'

const words = (text) => text.trim().split(/\s+/)
const names = async (css) => (await loadDesignSystem(css)).getClassList().map(([name]) => name)
/** All class names that the stylesheets add. */
const added = async (css, imports) => {
  const known = new Set(await names(css))
  const all = (await names(css + imports)).filter((name) => !known.has(name))
  if (all.length < 300) throw new Error('these are not all')
  return all
}
const withPrefix = (list) => list.map((name) => `tw:${name}`)

// The class list of Tailwind has no name for a value that can be any number, and none
// for one in brackets
const VALUES = words(`
  fade-in-0 fade-in-33 fade-in-2.5 fade-in-101 fade-in-[0.37] fade-in-[37%] fade-in-(--x) fade-in-half fade-out-12 fade-out-[.2]
  zoom-in-0 zoom-in-97 zoom-in-150 zoom-in-[1.7] zoom-in-[170%] -zoom-in-50 -zoom-in-[2] zoom-out-95 zoom-out-(--x) -zoom-out-95 zoom-in-1/2
  spin-in-12 spin-in-[1rad] spin-in-(--x) -spin-in -spin-in-90 spin-in-1.5 spin-out-360 -spin-out-[2turn] spin-in-1/2
  blur-in-0 blur-in-7 blur-in-sm blur-in-[3px] blur-in-(--x) blur-out-3xl blur-out-none shadow-in-lg shadow-in-[0_0_1px_red] shadow-out-2xl shadow-out-none shadow-in-red-500
  slide-in-from-top-2 slide-in-from-top-0.5 slide-in-from-top-1/2 slide-in-from-top-2/3 slide-in-from-top-[3px] slide-in-from-top-[12%] slide-in-from-top-(--x) slide-in-from-top-7
  -slide-in-from-top-2 -slide-in-from-top-1/3 -slide-in-from-top-[3px] slide-in-from-left-52 slide-in-from-right-105 slide-in-from-start-1.25 slide-in-from-start-2 -slide-in-from-end-2
  slide-in-from-bottom-full slide-in-from-bottom-px slide-in-from-bottom-none slide-out-to-top-48 slide-out-to-left-1/2 slide-out-to-right-[calc(100%-1px)] -slide-out-to-start-3 slide-out-to-end-0.75
  animation-duration-300 animation-duration-[2s] animation-duration-(--x) animation-duration-initial animation-delay-150 animation-delay-[2s] animation-delay-1.5
  delay-100 delay-90 delay-[1s] delay-(--x) duration-200 duration-[2s] ease-in-out ease-[steps(2)] repeat-0 repeat-3 repeat-infinite repeat-[2.5] repeat-1.5 direction-reverse direction-[normal]
  fill-mode-both fill-mode-forwards fill-mode-(--x) running paused play-state-paused play-state-[running] play-state-initial
  scroll-fade-4 scroll-fade-1.5 scroll-fade-[20px] scroll-fade-[5%] scroll-fade-t-8 scroll-fade-t-[1rem] scroll-fade-b-12 scroll-fade-s-3 scroll-fade-s-[10%] scroll-fade-e-[2em] scroll-fade-l-4 scroll-fade-x-4
  shimmer-color-red-500/50 shimmer-color-red-500/2.5 shimmer-color-black/[7%] shimmer-color-[#123456] shimmer-color-[#123456]/30 shimmer-color-current shimmer-color-(--x) shimmer-color-(color:--x)/20
  shimmer-duration-1500 shimmer-duration-[2s] shimmer-spread-6 shimmer-spread-[4ch] shimmer-spread-[10%] shimmer-angle-45 shimmer-angle-[45deg] -shimmer-angle-45
  animate-in/50 fade-in/50 shimmer/50 no-scrollbar/50`)

const PLAIN = words(`animate-in animate-out animate-accordion-down animate-accordion-up animate-collapsible-down animate-collapsible-up animate-caret-blink animate-none
  fade-in fade-out zoom-in zoom-out spin-in spin-out blur-in blur-out shadow-in shadow-out slide-in-from-top slide-out-to-bottom scroll-fade scroll-fade-x scroll-fade-t scroll-fade-none
  shimmer shimmer-once shimmer-reverse shimmer-none no-scrollbar`)

const STATES = words('open closed checked unchecked selected disabled active horizontal vertical')
const VARIANTS = [
  ...STATES.flatMap((state) => [`data-${state}:flex`, `not-data-${state}:p-1`, `group-data-${state}:p-2`, `peer-data-${state}/x:p-3`, `has-data-${state}:p-4`, `in-data-${state}:p-5`, `*:data-${state}:p-6`, `data-${state}:before:p-7`]),
  ...PLAIN.flatMap((name) => [`data-open:${name}`, `md:dark:${name}`, `hover:${name}!`]),
  ...words('data-open:data-active:m-1 data-active:data-open:m-1 group-data-open/menu:hover:m-2 max-sm:data-closed:m-3 motion-reduce:data-open:animate-none data-[state=open]:m-4 data-inset:m-5 data-open/x:m-6'),
]

// Class names as the components of shadcn/ui have them
const COMPONENTS = words(`
  data-open:animate-in data-closed:animate-out data-closed:fade-out-0 data-open:fade-in-0 data-closed:zoom-out-95 data-open:zoom-in-95 duration-100 duration-200
  data-[side=bottom]:slide-in-from-top-2 data-[side=left]:slide-in-from-right-2 data-[side=right]:slide-in-from-left-2 data-[side=top]:slide-in-from-bottom-2 data-[side=inline-start]:slide-in-from-right-2
  data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0 data-[state=closed]:zoom-out-95 data-[state=open]:zoom-in-95 data-[state=closed]:duration-300 data-[state=open]:duration-500
  data-[state=closed]:slide-out-to-right data-[state=open]:slide-in-from-right data-[state=closed]:slide-out-to-bottom-10 data-[motion^=from-]:animate-in data-[motion^=from-]:fade-in data-[motion=from-end]:slide-in-from-right-52 data-[motion=to-start]:slide-out-to-left-52
  group-data-[viewport=false]/navigation-menu:data-open:zoom-in-95 origin-(--radix-popover-content-transform-origin) max-h-(--radix-select-content-available-height) data-open:animate-accordion-down data-closed:animate-accordion-up
  bg-background text-foreground border-border bg-popover text-popover-foreground ring-foreground/10 bg-primary/90 text-muted-foreground border-input ring-ring/50 outline-ring/50 bg-sidebar rounded-sm rounded-md rounded-lg rounded-xl
  data-active:bg-background data-active:text-foreground data-horizontal:flex-col data-vertical:w-px data-horizontal:h-px data-checked:bg-primary data-unchecked:bg-input data-disabled:pointer-events-none data-disabled:opacity-50 data-selected:bg-muted
  focus-visible:border-ring focus-visible:ring-ring/50 focus-visible:ring-[3px] aria-invalid:ring-destructive/20 dark:aria-invalid:ring-destructive/40 dark:bg-input/30 dark:data-active:bg-input/30 has-[>svg]:px-3 [&_svg:not([class*='size-'])]:size-4
  no-scrollbar animate-caret-blink animate-pulse scroll-my-1 supports-backdrop-filter:backdrop-blur-xs`)
const THEME = `
@custom-variant dark (&:is(.dark *));
@theme inline {
  --color-background: var(--background); --color-foreground: var(--foreground); --color-popover: var(--popover); --color-popover-foreground: var(--popover-foreground);
  --color-primary: var(--primary); --color-muted: var(--muted); --color-muted-foreground: var(--muted-foreground); --color-destructive: var(--destructive);
  --color-border: var(--border); --color-input: var(--input); --color-ring: var(--ring); --color-sidebar: var(--sidebar); --font-sans: var(--font-sans);
  --radius-sm: calc(var(--radius) * 0.6); --radius-md: calc(var(--radius) * 0.8); --radius-lg: var(--radius); --radius-xl: calc(var(--radius) * 1.4);
}
:root { --background: oklch(1 0 0); --foreground: oklch(0.145 0 0); --border: oklch(0.922 0 0); --ring: oklch(0.708 0 0); --radius: 0.625rem; }
.dark { --background: oklch(0.145 0 0); --foreground: oklch(0.985 0 0); --border: oklch(1 0 0 / 10%); --ring: oklch(0.556 0 0); }
@layer base {
  * { @apply border-border outline-ring/50; }
  body { @apply bg-background text-foreground; }
  html { @apply font-sans; }
}`

const cases = [
  ['every class of tw-animate-css', TAILWIND + ANIMATE, await added(TAILWIND, ANIMATE)],
  ['every class of shadcn', TAILWIND + SHADCN, await added(TAILWIND, SHADCN)],
  ['other values', TAILWIND + ANIMATE + SHADCN, VALUES],
  ['variants', TAILWIND + ANIMATE + SHADCN, VARIANTS],
  ['a theme of shadcn/ui', `${TAILWIND}\n${ANIMATE}\n${SHADCN}${THEME}`, COMPONENTS],
  ['the packages before Tailwind', `${SHADCN}\n${ANIMATE}\n${TAILWIND}${THEME}`, [...COMPONENTS, ...PLAIN]],
  ['none of them used', TAILWIND + ANIMATE + SHADCN, ['flex']],
  ['without Tailwind', ANIMATE + SHADCN, PLAIN],

  ['every class with a prefix', `${PREFIX} @import "tw-animate-css/prefix";`, await added(PREFIX, '@import "tw-animate-css/prefix";').then(withPrefix)],
  ['a prefix', `${PREFIX} @import "tw-animate-css/prefix"; ${SHADCN}`, [...PLAIN, ...withPrefix([...PLAIN, ...VALUES, ...VARIANTS])]],
  ['a prefix and the other file', `${PREFIX} ${ANIMATE} ${SHADCN}`, withPrefix([...PLAIN, ...VALUES])],
  ['the file for a prefix without one', `${TAILWIND} @import "tw-animate-css/prefix";`, VALUES],

  ['important', `@import "tailwindcss" important; ${ANIMATE} ${SHADCN}`, PLAIN],
  ['important after the packages', `${ANIMATE} ${SHADCN} @import "tailwindcss" important;`, PLAIN],
  ['a layer', `${TAILWIND} @import "tw-animate-css" layer(animate); @import "shadcn/tailwind.css" layer(shadcn);`, PLAIN],
  ['a media query', `${TAILWIND} @import "tw-animate-css" screen; @import "shadcn/tailwind.css" supports(display: grid) (width >= 10px);`, PLAIN],
  ['a static theme', `${TAILWIND} @import "tw-animate-css" theme(static); @import "shadcn/tailwind.css" theme(static);`, ['flex']],
  ['a theme by reference', `${TAILWIND} @import "tw-animate-css" theme(reference); @import "shadcn/tailwind.css" theme(reference);`, PLAIN],
  ['twice', TAILWIND + ANIMATE + SHADCN + ANIMATE + SHADCN, PLAIN],
  ['other values in the theme', `${TAILWIND} ${ANIMATE} ${SHADCN} @theme { --animate-in: spin 1s; --percentage-42: 0.42; --spacing: 3px; --blur-huge: 99px; --color-shine: gold; --color-red-500: initial; --default-transition-duration: 1s; }`,
    [...PLAIN, ...words('fade-in-42 zoom-in-42 slide-in-from-top-3 blur-in-huge shimmer-color-shine shimmer-color-red-500 scroll-fade-3 shimmer-spread-3')]],
  ['utilities and variants of the project', `${TAILWIND} ${ANIMATE} ${SHADCN} @utility fade-in { color: red; } @utility shimmer { @apply fade-in underline; } @utility slide-in-from-top-* { top: --value(integer); } @custom-variant data-open (&.is-open); @custom-variant dark (&:where(.dark, .dark *));`,
    [...PLAIN, 'data-open:fade-in', 'group-data-open:flex', 'slide-in-from-top-2', 'slide-in-from-top-1/2', 'dark:shimmer']],
  ['@apply', `${TAILWIND} ${ANIMATE} ${SHADCN} .a { @apply animate-in fade-in-0 zoom-in-95 data-closed:animate-out dark:shimmer; } .b { @apply scroll-fade-t no-scrollbar; & i { @apply slide-in-from-top-2 hover:slide-in-from-left-1/2; } } @media print { .c { @variant data-open { @apply shimmer; } } }`, []],
  ['a reference', `@reference "tailwindcss"; @reference "tw-animate-css"; @reference "shadcn/tailwind.css"; .a { @apply animate-in data-open:shimmer; }`, PLAIN],
  ['functions', `${TAILWIND} ${ANIMATE} ${SHADCN} .a { a: --theme(--animate-in); b: --theme(--percentage-50); c: theme(--animate-out); d: var(--animate-in); e: --spacing(2); }`, []],
]
writeFixture('packages', { cases: await recordCases(cases) })
