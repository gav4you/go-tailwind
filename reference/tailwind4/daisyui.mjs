// Records what npm tailwindcss makes of daisyUI 5, which package tailwind4 has
// in Go: daisyui.json.gz.
//
// Run: cd reference/tailwind4 && npm ci && node daisyui.mjs
import daisyui from 'daisyui'
import theme from 'daisyui/theme'
import { __unstable__loadDesignSystem as loadDesignSystem } from 'tailwindcss'
import { loadStylesheet, recordCases, writeFixture } from './lib.mjs'

const modules = { daisyui, 'daisyui/theme': theme }
const loadModule = async (id, base) => ({ path: id, base, module: modules[id] })

const words = (text) => text.trim().split(/\s+/)

const TAILWIND = '@import "tailwindcss";'
const names = async (css) => (await loadDesignSystem(css, { base: '', loadStylesheet, loadModule })).getClassList().map(([name]) => name)
const known = new Set(await names(TAILWIND))
/** All class names that daisyUI adds. */
const added = async (options) => (await names(`${TAILWIND} @plugin "daisyui"${options};`)).filter((name) => !known.has(name))
const ALL = await added('')
const PREFIXED = await added(' { prefix: "d-"; }')
if (ALL.length < 400 || PREFIXED.length < 400) throw new Error('these are not all')

const SOME = words('btn-primary card-title modal-backdrop drawer-toggle join glass rounded-box bg-primary')
const VARIANTS = words(`btn hover:btn md:btn-primary dark:card focus:input lg:drawer-open group-hover:badge btn! !card max-md:menu
  is-drawer-open:w-64 is-drawer-close:hidden max-md:is-drawer-open:btn is-drawer-open:is-drawer-close:flex not-is-drawer-open:flex
  bg-primary/50 text-primary-content/20 border-base-300 rounded-field rounded-t-selector rounded-box/2 from-accent ring-error
  btn-primary/50 btn-[3] btn-foo btn-2xl skeleton/2 *:badge [&>a]:link alert before:tooltip sm:steps-horizontal`)

const cases = [
  ['every class', `${TAILWIND} @plugin "daisyui";`, ALL],
  ['every class with a prefix', `${TAILWIND} @plugin "daisyui" { prefix: "d-"; }`, [...PREFIXED, 'btn', 'd-is-drawer-open:btn', 'd-is-drawer-close:d-btn', 'is-drawer-open:d-btn']],
  ['the prefix of Tailwind', `@import "tailwindcss" prefix(tw); @plugin "daisyui";`, [...SOME, ...VARIANTS].flatMap((name) => [name, `tw:${name}`])],
  ['both prefixes', `@import "tailwindcss" prefix(tw); @plugin "daisyui" { prefix: d_; }`, SOME.flatMap((name) => [name, `tw:${name}`, `tw:d_${name}`])],
  ['important', '@import "tailwindcss" important; @plugin "daisyui";', SOME],
  ['variants', `${TAILWIND} @plugin "daisyui";`, VARIANTS],
  ['empty braces', '@plugin "daisyui" {} @tailwind utilities;', SOME],
  ['a theme of Tailwind', `@theme { --color-primary: red; --color-base-100: blue; --radius-box: 9px; --breakpoint-md: 10px; } @plugin "daisyui"; @tailwind utilities;`, [...SOME, 'bg-base-100/10', 'md:btn-primary']],
  ['theme()', '@plugin "daisyui"; .a { a: theme(colors.primary); b: theme(borderRadius.box); c: theme(colors.base-100 / 50%); d: --theme(--color-primary, red); }', []],
  ['@apply', `${TAILWIND} @plugin "daisyui"; .a { @apply btn btn-primary hover:btn-secondary; } .b { @apply modal-backdrop rounded-box bg-primary/50; & a { @apply link link-hover; } }`, []],
  ['a reference', `@reference "tailwindcss"; @plugin "daisyui"; @plugin "daisyui/theme" { name: x; } .a { @apply btn md:btn-lg; }`, SOME],
  ['utilities of the project', '@plugin "daisyui"; @utility join { color: red; } @utility btn-primary { @apply badge; --x: 1; } @tailwind utilities;', SOME],
  ['other variants of the project', '@plugin "daisyui"; @custom-variant dark (&:where([data-theme=dark], [data-theme=dark] *)); @custom-variant is-drawer-open (&.open); @tailwind utilities;', [...VARIANTS, 'dark:btn', 'dark:bg-base-100']],
  ['twice', '@plugin "daisyui"; @plugin "daisyui" { prefix: d-; themes: false; } @tailwind utilities;', SOME.flatMap((name) => [name, `d-${name}`])],

  ...[
    'include: button, modal',
    'include: "button, card ,modal"',
    'include: button, rootscrolllock, modal; exclude: button',
    'include: nothing',
    'include: ""',
    'include: null; exclude: false',
    'exclude: button',
    'exclude: rootscrollgutter',
    'exclude: rootscrolllock, rootscrollgutter',
    'exclude: "properties, rootcolor", svg, scrollbar, glass, join',
    'exclude: themecontroller',
    'exclude: themecontroller; themes: all',
    'themes: all',
    'themes: false',
    'themes: null',
    'themes: light',
    'themes: "light" --default',
    'themes: light --default',
    'themes: dark --default --prefersdark',
    'themes: "night --prefersdark --default"',
    'themes: dark --prefersdark',
    'themes: light--default',
    'themes: unknown --default',
    'themes: unknown --default --prefersdark',
    'themes: unknown --default, also-unknown --prefersdark, nord',
    'themes: dracula --prefersdark, light --default --prefersdark, light, nord --default',
    'themes:\n    light --default,\n    dark --prefersdark,\n    winter',
    'themes: light  --default, dark\t--prefersdark',
    'root: ".app"',
    'root: .app, .other; themes: light --default, dark --prefersdark',
    'root: ":host"; themes: all; prefix: my-',
    'root: ":root:has(.x)"; themes: dark --default --prefersdark; exclude: themecontroller',
    'logs: false; prefix: ""',
    'prefix: d-; include: button, rating, "modal", drawer; themes: light',
    'prefix: d-; exclude: rootscrolllock, rootscrollgutter',
    'prefix: 1',
    'unknown: 1',
  ].map((options) => [options, `@plugin "daisyui" { ${options}; } @tailwind utilities;`, options.includes('prefix') ? SOME.flatMap((name) => [name, `d-${name}`, `my-${name}`]) : SOME]),

  ...[
    '',
    'name: "mine"; default: true; prefersdark: true; color-scheme: dark; --color-primary: red; --radius-box: 0.5rem; --depth: 0',
    'name: "mine"; --color-primary: oklch(50% 0.1 200)',
    'name: mine; default: false; prefersdark: false; color-scheme: "light"; --a: 1, 2; --b: "x, y"; --c: 1.50; --d: true; --e: false; --f: null; color: red; fontSize: 1px',
    'name: "two words"; default: "false"; prefersdark: "false"',
    'name: "\u00e9t\u00e9 \u{1f33c}.1"; --x: 1',
    'name: 2024',
    'name: null; default: null',
    'name: a, b',
    'name: "light"; default: true; --color-primary: blue; --mine: 3',
    'name: dark; prefersdark: true; color-scheme: light',
    'name: "nord"; color-scheme: null',
    'name: "x"; root: ".app"; default: true; prefersdark: true',
    'name: "x"; themecontroller: false',
    'name: "x"; themecontroller: "false"; default: true',
    'name: "x"; themecontroller: null',
    '--color-primary: red; name: "x"; color-scheme: dark; --color-secondary: blue',
  ].map((options) => [`theme: ${options}`, `@plugin "daisyui/theme"${options && ` { ${options}; }`};`, []]),
  ['themes of the project', `@plugin "daisyui" { themes: nord --default, flow, flow-dark --prefersdark; }
    @plugin "daisyui/theme" { name: "flow"; --color-primary: red; }
    @plugin "daisyui/theme" { name: "flow-dark"; default: true; prefersdark: true; --color-primary: blue; } @tailwind utilities;`, SOME],
]
writeFixture('daisyui', { cases: await recordCases(cases, loadModule) })
