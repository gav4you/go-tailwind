// Records what npm tailwindcss makes of plugins:
//   plugins.json.gz    Tailwind's official ones, which package tailwind4 has in Go
//   packages.json.gz   the packages in gotwjs/testdata, for its JavaScript engine
//
// Run: cd reference/tailwind4 && npm ci && node plugins.mjs
import Module, { createRequire } from 'node:module'
import path from 'node:path'
import { compile } from 'tailwindcss'
import { loadStylesheet, root, writeFixture } from './lib.mjs'

process.env.NODE_PATH = path.dirname(root) // the packages in gotwjs/testdata find tailwindcss there
Module._initPaths()

const words = (text) => text.trim().split(/\s+/)

const SIZES = ['', '-sm', '-base', '-lg', '-xl', '-2xl', '-invert']
const PALETTES = words(`gray slate zinc neutral stone red orange amber yellow lime green emerald teal cyan sky blue
  indigo violet purple fuchsia pink rose`)
const ELEMENTS = words(`headings h1 h2 h3 h4 h5 h6 p a blockquote figure figcaption strong em kbd code pre ol ul li dl
  dt dd table thead tr th td img picture video hr lead`)

const prose = (name) => [
  ...SIZES.map((size) => name + size),
  ...PALETTES.map((palette) => `${name}-${palette}`),
  ...ELEMENTS.map((element) => `${name}-${element}:underline`),
  ...words(`md:${name}-lg dark:${name}-invert hover:${name}-a:text-blue-600 ${name}-a:hover:text-red-500
    group-hover:${name}-headings:mt-4 ${name}-img:rounded-xl/50 not-${name} ${name}! !${name} ${name}/50 ${name}-foo
    max-w-none lead ${name}-code:before:content-none ${name}-headings:${name}-a:flex`),
]
const FORMS = words(`form-input form-textarea form-select form-multiselect form-checkbox form-radio md:form-input
  hover:form-checkbox form-input! form-foo focus:ring-2 border-gray-300 rounded-md`)
const ASPECT = words(`aspect-w-16 aspect-h-9 aspect-w-1 aspect-h-1 aspect-none aspect-w-17 aspect-w-[3] aspect-h-[calc(2+1)]
  md:aspect-none lg:aspect-w-4 hover:aspect-h-3 aspect-w-4/3 aspect-w-4! aspect-video aspect-square aspect-3/2 aspect-[4/3] -aspect-w-4
  aspect-w group-hover:aspect-w-2`)

const TYPOGRAPHY = '@plugin "@tailwindcss/typography"'
const cases = [
  ['typography', `@import "tailwindcss"; ${TYPOGRAPHY};`, prose('prose')],
  ['typography by another name', `@import "tailwindcss"; ${TYPOGRAPHY} { className: wysiwyg; }`, [...prose('wysiwyg'), 'prose']],
  ['typography for old browsers', `@import "tailwindcss"; ${TYPOGRAPHY} { target: legacy; }`, prose('prose')],
  ['typography with options that do nothing', `@import "tailwindcss"; ${TYPOGRAPHY} { target: "modern"; className: null; foo: 1, 2; }`, prose('null')],
  ['typography with a prefix', `@import "tailwindcss" prefix(tw); ${TYPOGRAPHY};`, prose('tw:prose').flatMap((c) => [c, c.replaceAll('tw:', '')])],
  ['typography that is important', `@import "tailwindcss" important; ${TYPOGRAPHY};`, prose('prose')],
  ['typography in @apply', `@import "tailwindcss"; ${TYPOGRAPHY}; .a { @apply prose prose-slate lg:prose-xl prose-a:text-blue-600; }`, []],
  ['typography with another theme', `@theme { --color-gray-700: red; --breakpoint-md: 10px; } ${TYPOGRAPHY}; @tailwind utilities;`, prose('prose')],
  ['typography as a reference', `@reference "tailwindcss"; ${TYPOGRAPHY}; .a { @apply prose; }`, []],
  ['typography and utilities of the project', `@import "tailwindcss"; ${TYPOGRAPHY}; @utility prose { color: red; } @utility prose-lg { --x: 1; }`, prose('prose')],
  ['theme() with typography', `@import "tailwindcss"; ${TYPOGRAPHY}; .a { b: theme(typography.sm.css.0.fontSize); c: theme(typography.gray.css.--tw-prose-body); d: theme(typography.DEFAULT.css.1.--tw-prose-kbd-shadows) }`, []],

  ['forms', '@import "tailwindcss"; @plugin "@tailwindcss/forms";', FORMS],
  ['forms for elements', '@import "tailwindcss"; @plugin "@tailwindcss/forms" { strategy: base; }', FORMS],
  ['forms for classes', '@import "tailwindcss"; @plugin "@tailwindcss/forms" { strategy: "class"; }', FORMS],
  ['forms for neither', '@import "tailwindcss"; @plugin "@tailwindcss/forms" { strategy: none; }', FORMS],
  ['forms for null', '@import "tailwindcss"; @plugin "@tailwindcss/forms" { strategy: null; }', FORMS],
  ['forms without a theme', '@plugin "@tailwindcss/forms"; @tailwind utilities;', FORMS],
  ['forms with other colors', '@import "tailwindcss"; @theme { --color-gray-500: #123456; --color-blue-600: rgb(1 2 3 / <alpha-value>); } @plugin "@tailwindcss/forms";', FORMS],
  ['forms with a variable', '@import "tailwindcss"; @theme { --color-gray-500: var(--foo); --color-blue-600: var(--bar); } @plugin "@tailwindcss/forms";', FORMS],
  ['forms with no colors', '@import "tailwindcss"; @theme { --color-*: initial; } @plugin "@tailwindcss/forms";', FORMS],
  ['forms with a prefix', '@import "tailwindcss" prefix(tw); @plugin "@tailwindcss/forms";', FORMS.flatMap((c) => [c, `tw:${c}`])],
  ['forms as a reference', '@reference "tailwindcss"; @plugin "@tailwindcss/forms"; .a { @apply form-input; }', []],

  ['aspect-ratio', '@import "tailwindcss"; @plugin "@tailwindcss/aspect-ratio";', ASPECT],
  ['aspect-ratio with other sizes', '@import "tailwindcss"; @theme { --aspect-17: 17; --aspect-4: 5; } @plugin "@tailwindcss/aspect-ratio";', ASPECT],
  ['aspect-ratio with options', '@import "tailwindcss"; @plugin "@tailwindcss/aspect-ratio" { a: b; }', ASPECT],
  ['aspect-ratio with a prefix', '@import "tailwindcss" prefix(tw); @plugin "@tailwindcss/aspect-ratio";', ASPECT.map((c) => `tw:${c}`)],

  ['all of them', `@import "tailwindcss"; @plugin "@tailwindcss/forms"; ${TYPOGRAPHY}; @plugin "@tailwindcss/aspect-ratio";`, [...prose('prose'), ...FORMS, ...ASPECT]],
  ['twice', `@import "tailwindcss"; ${TYPOGRAPHY}; ${TYPOGRAPHY} { className: text; } @plugin "@tailwindcss/forms"; @plugin "@tailwindcss/forms";`, ['prose', 'text', 'text-lg', 'prose-lg', 'form-input']],
]

const ANIMATE = words(`animate-in animate-out fade-in fade-in-50 fade-in-[.33] fade-out-0 zoom-in zoom-in-95 zoom-out-[2.5] spin-in
  -spin-in-45 spin-out-[12deg] slide-in-from-top slide-in-from-top-2 slide-in-from-bottom-[48%] slide-in-from-left-1/2 -slide-in-from-left-4
  slide-out-to-right-full slide-out-to-left-px duration-300 duration-[17ms] delay-150 ease-in ease-out ease-linear direction-reverse
  direction-alternate fill-mode-forwards fill-mode-none running paused repeat-0 repeat-infinite repeat-[7] data-[state=open]:animate-in
  data-[state=closed]:fade-out-0! motion-reduce:animate-none md:slide-in-from-top-[10%] animate-spin fade-in/50 zoom-in-foo`)
const CONTAINER = words(`@container @container/main @container-normal @container-normal/main @xs:flex @lg:underline @lg/main:underline
  @[17.5rem]:underline @[17.5rem]/main:flex @[40em]:p-1 hover:@md:flex @md:hover:flex @max-md:flex @min-[10px]:flex @foo:flex`)
const packages = [
  ['tailwindcss-animate', '@import "tailwindcss"; @plugin "tailwindcss-animate";', ANIMATE],
  ['tailwindcss-animate with a prefix', '@import "tailwindcss" prefix(tw) important; @plugin "tailwindcss-animate";', ANIMATE.flatMap((c) => [c, `tw:${c}`])],
  ['tailwindcss-animate with a theme', '@theme { --spacing: 3px; --spacing-2: 5px; --opacity-50: 0.4; --default-transition-duration: 1s; } @plugin "tailwindcss-animate"; @tailwind utilities; .a { @apply animate-in slide-in-from-top-2; }', ANIMATE],
  ['container queries', '@import "tailwindcss"; @plugin "@tailwindcss/container-queries";', CONTAINER],
  ['container queries with a theme', '@theme { --container-md: 10px; --container-foo: 20px; } @plugin "@tailwindcss/container-queries"; @tailwind utilities;', CONTAINER],
  ['both', '@import "tailwindcss"; @plugin "tailwindcss-animate"; @plugin "@tailwindcss/container-queries";', [...ANIMATE, ...CONTAINER, ...ANIMATE.map((c) => `@lg:${c}`)]],
]

await record('plugins', cases, createRequire(import.meta.url))
await record('packages', packages, createRequire(new URL('../../gotwjs/testdata/', import.meta.url)))

async function record(name, cases, require) {
  const loadModule = async (id, base) => ({ path: id, base, module: require(id) })
  const recorded = []
  for (const [test, css, candidates] of cases) {
    const record = { test, css, base: '', builds: [{ candidates }] }
    recorded.push(record)
    try {
      const compiled = await compile(css, { base: '', loadStylesheet, loadModule })
      record.features = compiled.features
      record.root = compiled.root
      record.sources = compiled.sources
      record.builds[0].css = compiled.build(candidates)
    } catch (error) {
      record.error = error.message
    }
    console.log(test, record.error ?? record.builds[0].css.length)
  }
  writeFixture(name, { cases: recorded })
}
