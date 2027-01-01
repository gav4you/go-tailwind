// Records what npm tailwindcss makes of Tailwind's official plugins, of
// tailwindcss-animate and of tailwindcss-rtl, which package tailwind4 has in Go:
// plugins.json.gz.
//
// Run: cd reference/tailwind4 && npm ci && node plugins.mjs
import { recordCases, writeFixture } from './lib.mjs'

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
const ANIMATE = words(`animate-in animate-out animate-spin fade-in fade-in-0 fade-in-5 fade-in-33 fade-in-50 fade-in-100 fade-in-101 fade-in-[0.33]
  fade-in-(--o) fade-in-(number:--o) fade-in-50/50 fade-out fade-out-0 fade-out-[var(--o)] zoom-in zoom-in-0 zoom-in-95 zoom-in-97 zoom-in-[.97]
  zoom-out zoom-out-150 spin-in spin-in-12 spin-in-13 spin-in-[17deg] -spin-in-12 spin-out spin-out-180 slide-in-from-top slide-in-from-top-0
  slide-in-from-top-2 slide-in-from-top-1/2 slide-in-from-top-5/6 slide-in-from-top-full slide-in-from-top-13 slide-in-from-top-px
  slide-in-from-top-[48%] slide-in-from-top-[calc(1px+2px)] slide-in-from-top-(--x) -slide-in-from-top-2 slide-in-from-bottom slide-in-from-bottom-10
  slide-in-from-left-px slide-in-from-left-1/2 slide-in-from-right-0.5 slide-in-from-right-1.25 slide-out-to-top slide-out-to-top-[48%]
  slide-out-to-bottom slide-out-to-bottom-2/4 slide-out-to-left-1/3 slide-out-to-right-96 slide-out-to-right-97 duration duration-0 duration-150
  duration-200 duration-1000 duration-1234 duration-[17ms] duration-(--d) duration-initial delay delay-0 delay-75 delay-150 delay-1234 delay-[1s]
  ease ease-in ease-out ease-in-out ease-linear ease-initial ease-[cubic-bezier(1,2,3,4)] running paused fill-mode-none fill-mode-both
  fill-mode-forwards fill-mode-backwards fill-mode-[x] fill-mode-x direction-normal direction-reverse direction-alternate-reverse direction-[x]
  repeat-0 repeat-1 repeat-2 repeat-infinite repeat-[3] md:animate-in hover:fade-in-50 data-[state=open]:animate-in data-[state=closed]:animate-out
  data-[side=bottom]:slide-in-from-top-2 data-[state=closed]:slide-out-to-left-1/2 group-hover:zoom-in-95 motion-reduce:paused animate-in! !fade-in
  *:animate-out transition transition-all transition-colors`)
const CONTAINERS = words(`@container @container/main @container/side-bar @container/[x_y] @container-normal @container-normal/main @container-size
  @container-size/main @container-[size] @container-[inline-size]/main md:@container hover:@container/main @container! -@container @lg:flex @lg/main:flex
  @lg/side-bar:underline @xs:flex @sm:flex @md:flex @7xl:flex @3xs:flex @8xl:flex @min-lg:flex @max-lg:flex @max-lg/main:flex @[500px]:flex @[17.5rem]:flex
  @[17.5rem]/main:flex @[.5em]:flex @[1e3px]:flex @[100]:flex @[abc]:flex @min-[300px]:flex @max-[300px]:flex hover:@lg:flex @lg:hover:flex @sm:@lg:flex
  md:@lg:flex @lg:md:flex dark:@lg/main:hover:flex group-hover:@lg:flex @lg:-mt-1 @lg:mt-[3px] @lg:before:flex @lg:@container @lg/a:flex @lg/b:flex
  @lg/a10:flex @lg/a2:flex @lg/B:flex @lg/[x]:flex @lg/(--x):flex not-@lg:flex @lg:flex!`)
const RTL = words(`text-start text-end ms-4 ps-4 start-0 end-1/2 rounded-s rounded-e-lg border-s border-e-2 float-start clear-end
  rounded-ts rounded-te-lg rounded-bs-none rounded-be-full rounded-ts-4xl rounded-te-2 rounded-ts-[5px] rounded-be-(--r) -rounded-ts-lg rounded-bs-big
  space-s space-s-2 space-s-0 space-s-0.5 space-s-1.25 space-s-1.3 space-s-97 space-s-1000000 space-s-px -space-s-2 -space-s-px space-s-[3px] -space-s-[3px] space-s-(--x) space-s-1/2 space-s-big space-s-reverse space-s-02 space-s-2.50
  divide-s divide-s-0 divide-s-2 divide-s-3 divide-s-2.5 divide-s-[3px] divide-s-(--w) -divide-s-2 divide-s-thin divide-s-reverse divide-s-1/2
  origin-start origin-end origin-top-start origin-top-end origin-bottom-start origin-bottom-end bg-start bg-end bg-top-start bg-top-end bg-bottom-start bg-bottom-end bg-start-[3px] bg-start/50
  translate-s translate-s-4 translate-e-4 translate-e-0 translate-e-2.5 translate-e-2.6 translate-e-97 -translate-s-4 -translate-e-1/2 translate-e-1/2 translate-e-3/7 translate-e-full -translate-s-full translate-s-px
  translate-e-[calc(100%-1rem)] -translate-e-[3px] translate-e-(--x) translate-e-big translate-x-4 -translate-y-1 md:origin-start hover:bg-end group-hover:translate-e-4 peer-checked:translate-e-5 rtl:bg-start before:origin-end
  *:translate-e-4 origin-start! !space-s-2 md:divide-s form-select form-input space-x-2 divide-x`)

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

  ['animate', '@import "tailwindcss"; @plugin "tailwindcss-animate";', ANIMATE],
  ['animate without a theme', '@plugin "tailwindcss-animate"; @tailwind utilities;', ANIMATE],
  ['animate with another theme', `@import "tailwindcss"; @theme { --opacity-33: 0.33; --scale-97: 97%; --spacing: 1px; --spacing-13: 13rem; --rotate-13: 13deg; --translate-97: 97vw;
    --transition-duration-1234: 1.234s; --transition-delay-1234: 4s; --ease-in: steps(2); --ease-odd: linear(0, 1); --animate-in: x 1s; --opacity-5: initial; }
    @plugin "tailwindcss-animate"; @utility paused { color: red; }`, [...ANIMATE, 'ease-odd']],
  ['animate with a prefix', '@import "tailwindcss" prefix(tw); @plugin "tailwindcss-animate";', ANIMATE.flatMap((c) => [c, `tw:${c}`])],
  ['animate that is important', '@import "tailwindcss" important; @plugin "tailwindcss-animate";', ANIMATE],
  ['animate with options', '@import "tailwindcss"; @plugin "tailwindcss-animate" { a: b; }', ANIMATE],
  ['animate in @apply', `@import "tailwindcss"; @plugin "tailwindcss-animate"; .menu { @apply animate-in fade-in-0 zoom-in-95 duration-200 data-[side=top]:slide-in-from-bottom-2; }
    .menu[data-state="closed"] { @apply animate-out fade-out-0 hover:paused; }`, []],
  ['animate as a reference', '@reference "tailwindcss"; @plugin "tailwindcss-animate"; .a { @apply animate-in slide-in-from-left-1/2; }', []],
  ['theme() with animate', '@import "tailwindcss"; @plugin "tailwindcss-animate"; .a { b: theme(animationTranslate.DEFAULT); c: theme(animationDelay.75); d: theme(animationOpacity.50); e: theme(animationScale.95); f: theme(keyframes.enter.from.opacity) }', []],

  ['container queries', '@import "tailwindcss"; @plugin "@tailwindcss/container-queries";', CONTAINERS],
  ['container queries with other sizes', '@import "tailwindcss"; @theme { --container-lg: 33rem; --container-8xl: 88rem; --container-odd: big; --container-sm: initial; } @plugin "@tailwindcss/container-queries";', [...CONTAINERS, '@odd:flex']],
  ['container queries without a theme', '@plugin "@tailwindcss/container-queries"; @tailwind utilities;', CONTAINERS],
  ['container queries with a prefix', '@import "tailwindcss" prefix(tw); @plugin "@tailwindcss/container-queries";', CONTAINERS.flatMap((c) => [c, `tw:${c}`])],
  ['container queries with options', '@import "tailwindcss"; @plugin "@tailwindcss/container-queries" { a: b; }', CONTAINERS],
  ['container queries in @apply', '@import "tailwindcss"; @plugin "@tailwindcss/container-queries"; .card { @apply @container/card flex @lg:hover:flex @sm/main:underline @[3rem]:flex; }', ['@lg:flex']],

  ['rtl', '@import "tailwindcss"; @plugin "tailwindcss-rtl";', RTL],
  ['rtl without a theme', '@plugin "tailwindcss-rtl"; @tailwind utilities;', RTL],
  ['rtl with another theme', `@import "tailwindcss"; @theme { --spacing: 3px; --spacing-big: 9rem; --spacing-97: 97vw; --radius-big: 40px; --radius-2: 2px; --radius-lg: initial; --divide-width-thin: 0.5px; --border-width-thin: 0.25px;
    --translate-big: 77%; --translate-97: 9px; --space-big: 1ch; } @plugin "tailwindcss-rtl";`, RTL],
  ['rtl with no spacing', '@import "tailwindcss"; @theme { --spacing: initial; --radius-*: initial; } @plugin "tailwindcss-rtl";', RTL],
  ['rtl with a prefix', '@import "tailwindcss" prefix(tw); @plugin "tailwindcss-rtl";', RTL.flatMap((c) => [c, `tw:${c}`])],
  ['rtl that is important', '@import "tailwindcss" important; @plugin "tailwindcss-rtl";', RTL],
  ['rtl in @apply', `@import "tailwindcss"; @plugin "tailwindcss-rtl"; .knob { @apply translate-e-0 origin-start rounded-ts-lg md:translate-e-5 ms-2; } .list { @apply space-s-2 divide-s; }`, []],
  ['rtl as a reference', '@reference "tailwindcss"; @plugin "tailwindcss-rtl" { forms: true; } .a { @apply bg-start -translate-s-2; }', []],
  ['rtl and utilities of the project', '@import "tailwindcss"; @plugin "tailwindcss-rtl"; @utility bg-start { color: red; } @utility space-s-* { --x: --value(integer); }', RTL],
  ...['true', 'false', 'base', 'class', '"base"', '"true"', 'null', 'other', '1', 'base, class'].map((value) => [`rtl with forms: ${value}`, `@import "tailwindcss"; @plugin "@tailwindcss/forms"; @plugin "tailwindcss-rtl" { forms: ${value}; }`, RTL]),
  ['rtl with options that do nothing', '@import "tailwindcss"; @plugin "tailwindcss-rtl" { foo: 1, 2; }', RTL],

  ['all of them', `@import "tailwindcss"; @plugin "@tailwindcss/forms"; ${TYPOGRAPHY}; @plugin "@tailwindcss/aspect-ratio"; @plugin "tailwindcss-animate";`, [...prose('prose'), ...FORMS, ...ASPECT, ...ANIMATE]],
  ['twice', `@import "tailwindcss"; ${TYPOGRAPHY}; ${TYPOGRAPHY} { className: text; } @plugin "@tailwindcss/forms"; @plugin "@tailwindcss/forms";`, ['prose', 'text', 'text-lg', 'prose-lg', 'form-input']],
]

writeFixture('plugins', { cases: await recordCases(cases) })
