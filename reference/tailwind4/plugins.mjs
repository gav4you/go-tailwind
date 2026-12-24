// Records what npm tailwindcss makes of Tailwind's official plugins, which
// package tailwind4 has in Go: plugins.json.gz.
//
// Run: cd reference/tailwind4 && npm ci && node plugins.mjs
import { createRequire } from 'node:module'
import { compile } from 'tailwindcss'
import { loadStylesheet, writeFixture } from './lib.mjs'

const require = createRequire(import.meta.url)
const loadModule = async (id, base) => ({ path: id, base, module: require(id) })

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
writeFixture('plugins', { cases: recorded })
