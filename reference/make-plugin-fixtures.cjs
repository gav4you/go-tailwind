// What Tailwind 3 makes with the plugins that go4wind has too, beside those with
// a script of their own: the oracle for TestPlugins in tailwind/. Writes
// testdata/plugins.json:
//   [{ name, plugins: [name or [name, options]], config, css, classes, want }]
// Every class that a plugin adds is in the case with its name; the other cases
// have variants, values in brackets and settings.
// Run: cd reference && node make-plugin-fixtures.cjs
const fs = require('fs'), path = require('path')
const postcss = require('postcss'), tailwind = require('tailwindcss'), resolveConfig = require('tailwindcss/resolveConfig')
const { createContext } = require('tailwindcss/lib/lib/setupContextUtils')
const { dependencies } = require('./package.json')

const animate = 'tailwindcss-animate', queries = '@tailwindcss/container-queries', ratio = '@tailwindcss/aspect-ratio', clamp = '@tailwindcss/line-clamp', flowbite = 'flowbite/plugin'
for (const name of ['tailwindcss', animate, queries, ratio, clamp, 'flowbite']) {
  if (require(name + '/package.json').version !== dependencies[name]) throw new Error('run npm ci first')
}

const utilities = '@tailwind utilities;', all = '@tailwind base;\n@tailwind components;\n@tailwind utilities;'
const own = { corePlugins: [] } // only the classes of the plugin
const variants = (classes) => classes.split(' ').flatMap((c) => ['hover:', 'md:', 'dark:', 'data-[state=open]:', 'group-hover:', '!'].map((v) => v + c)).join(' ')
const cases = [
  // ---- tailwindcss-animate ----
  { plugins: [animate], config: own },
  { name: 'animate: with the classes of Tailwind', plugins: [animate], classes: `animate-in animate-out animate-spin duration duration-0 duration-150 duration-1000 delay-75 ease ease-in ease-in-out ease-linear
    transition opacity-50 fade-in fade-in-50 fade-out-80 zoom-in-95 slide-in-from-top-2 -slide-in-from-top-2 slide-in-from-left-1/2 slide-out-to-right-full running paused repeat-1 repeat-infinite` },
  { name: 'animate: variants', plugins: [animate], classes: variants('animate-in fade-out-0 zoom-in-95 slide-in-from-bottom-10 duration-300 running') },
  { name: 'animate: values in brackets', plugins: [animate], classes: `fade-in-[0.33] fade-out-[var(--o)] zoom-in-[.97] zoom-out-[97%] spin-in-[17deg] spin-out-[-0.2turn] slide-in-from-top-[48%]
    slide-in-from-left-[calc(1rem+2px)] slide-out-to-bottom-[3px] slide-out-to-left-[var(--x)] duration-[2s] duration-[350ms] duration-[var(--d)] delay-[0.1s] delay-[1500ms] ease-[cubic-bezier(0.95,0.05,0.795,0.035)]
    ease-[steps(4,jump-end)] fill-mode-[both] direction-[alternate] repeat-[3] repeat-[2.5] fade-in-[] zoom-in-1.5 fade-in-33` },
  { name: 'animate: theme', plugins: [animate], config: { theme: {
    transitionDelay: { slow: '2s' },
    extend: {
      animationDelay: { 75: '76ms', later: '3s' }, animationDuration: { DEFAULT: '1s', 0: '1ms' }, animationTimingFunction: { odd: 'steps(2)' }, animationTranslate: { most: '80%' },
      animationRepeat: { 3: '3' }, transitionDuration: { 5: '5ms' }, opacity: { 33: '.33' }, spacing: { 13: '3.25rem' }, scale: { 97: '.97' }, rotate: { 17: '17deg' },
      keyframes: { 'accordion-down': { from: { height: 0 }, to: { height: 'var(--radix-accordion-content-height)' } }, exit: { to: { color: 'red' } } },
      animation: { 'accordion-down': 'accordion-down 0.2s ease-out' },
    },
  } }, classes: `animate-in animate-out animate-accordion-down delay-slow delay-75 delay-later delay-100 duration-0 duration-5 duration-75 ease-odd ease-in slide-in-from-top-most slide-in-from-top-13 slide-out-to-left-13 repeat-3
    fade-in-33 zoom-in-97 spin-in-17` },
  { name: 'animate: prefix and important', plugins: [animate], config: { prefix: 'tw-', important: true }, classes: 'tw-animate-in tw-animate-out tw-fade-in-50 tw-duration-200 hover:tw-zoom-in !tw-running animate-in tw-animate-spin -tw-slide-in-from-top-2' },
  { name: 'animate: important as a selector', plugins: [animate], config: { important: '#app' }, classes: 'animate-in slide-out-to-top-1 md:paused' },
  { name: 'animate: @apply', plugins: [animate], css: '.menu { @apply animate-in fade-in-0 zoom-in-95 duration-200; }\n.menu[data-state="closed"] { @apply animate-out fade-out-0 hover:paused; }\n@tailwind utilities;', classes: 'flex' },

  // ---- container queries ----
  { plugins: [queries], config: own },
  { name: 'container queries: every size', plugins: [queries], classes: ['xs', 'sm', 'md', 'lg', 'xl', '2xl', '3xl', '4xl', '5xl', '6xl', '7xl'].map((s) => `@${s}:underline @${s}/side:flex`).reverse().join(' ') },
  { name: 'container queries: containers', plugins: [queries], classes: `@container @container/main @container/side-bar @container/[x_y] @container/ @container-normal @container-normal/main @container-[size] @container-[size]/main @container-[inline-size]
    @container-size @container-md container md:@container hover:@container/main !@container -@container` },
  { name: 'container queries: values in brackets', plugins: [queries], classes: `@[500px]:flex @[17.5rem]:flex @[17.5rem]/main:flex @[.5em]:flex @[10cqw]:flex @[618px]:underline @[20rem]:flex @[1e3px]:flex @[100]:flex @[abc]:flex
    @[calc(1px+2px)]:flex @[var(--x)]:flex @[-5px]:flex @[]:flex @-[500px]:flex @-lg:flex @:flex @/main:flex @none:flex @[theme(spacing.96)]:flex @[1.5.2rem]:flex @[500px]/[a_b]:flex` },
  { name: 'container queries: other variants', plugins: [queries], classes: `hover:@lg:flex @lg:hover:flex @lg:hover:underline @sm:@lg:flex @lg:@sm:flex md:@lg:flex @lg:md:flex max-md:@lg:flex dark:@lg/main:hover:flex group-hover:@lg:flex @lg:group-hover/a:flex
    !@lg:flex @lg:!flex -@lg:mt-1 @lg:-mt-1 @lg:mt-[3px] @lg:[color:red] @lg:before:flex @lg:[&>p]:flex supports-[display:grid]:@lg:flex @lg:space-x-1 @lg:animate-spin @lg:container @lg:@container` },
  { name: 'container queries: order of names', plugins: [queries], classes: ['b', 'a', 'B', 'A', 'a1', 'a10', 'a2', 'a02', 'a-b', 'a_b', 'ab', 'aB', 'Ab', 'AB', '10', '9', '09', '1', 'main', 'main-2', 'main-10', 'main_2', 'Main', 'z', 'Z', 'side', 'side-bar', 'sidebar', 'x.y', 'x-y', 'x1y', 'x01y']
    .map((n) => `@lg/${n}:flex`).join(' ') + ' @lg:flex @md/z:flex @xl/a:flex @[32rem]/a5:flex @[32rem]:underline @[32px]/a:flex' },
  { name: 'container queries: theme', plugins: [queries], config: { theme: { containers: { tall: '30em', half: '.5rem', small: '100px', odd: 'big', none: '0px', fraction: '33.3333%' } } },
    classes: '@tall:flex @half:flex @small:flex @odd:flex @none:flex @fraction:flex @lg:flex @small/odd:flex' },
  { name: 'container queries: more sizes', plugins: [queries], config: { theme: { extend: { containers: { '8xl': '88rem', lg: '33rem', '1/2': '50%', 'a.b': '7px' } } } }, classes: '@8xl:flex @lg:flex @xs:flex @7xl:flex @:flex @1/2:flex @a.b:flex @1/2/main:flex' },
  { name: 'container queries: prefix and important', plugins: [queries], config: { prefix: 'tw-', important: '#app' }, classes: 'tw-@container @container tw-@container/main @lg:tw-flex @lg/main:hover:tw-flex tw-@lg:flex' },
  { name: 'container queries: separator', plugins: [queries], config: { separator: '_' }, classes: '@lg_flex @lg/main_hover_flex @[10px]_flex' },
  { name: 'container queries: @apply', plugins: [queries], css: '.card { @apply @container/card flex @lg:hover:flex @sm/main:underline @[3rem]:flex; }\n@tailwind utilities;', classes: '@lg:flex' },

  // ---- aspect ratio ----
  { plugins: [ratio], config: own },
  { name: 'aspect ratio: with the classes of Tailwind', plugins: [ratio], css: '@tailwind components;\n@tailwind utilities;', classes: `aspect-w-16 aspect-h-9 aspect-w-[4.5] aspect-h-[var(--h)] aspect-w-17 aspect-none aspect-auto aspect-video aspect-16 aspect-[4/3] lg:aspect-none hover:aspect-w-1
    !aspect-h-2 !aspect-none md:aspect-w-4 md:aspect-h-3 relative absolute -aspect-w-1` },
  { name: 'aspect ratio: theme', plugins: [ratio], config: { corePlugins: { aspectRatio: false }, theme: { aspectRatio: { 1: '1', 21: '21', wide: '2.39' } } }, css: '@tailwind components;', classes: 'aspect-w-21 aspect-w-wide aspect-h-1 aspect-h-9 aspect-wide' },
  { name: 'aspect ratio: more sizes', plugins: [ratio], config: { theme: { extend: { aspectRatio: { 21: '21', '4/3': '4 / 3' } } } }, css: '@tailwind components;\n@tailwind utilities;', classes: 'aspect-w-21 aspect-h-9 aspect-4/3 aspect-w-4/3 aspect-21' },
  { name: 'aspect ratio: prefix and important', plugins: [ratio], config: { prefix: 'tw-', important: true }, css: '@tailwind components;', classes: 'tw-aspect-w-16 tw-aspect-h-9 tw-aspect-none sm:tw-aspect-none aspect-none' },

  // ---- line clamp, which Tailwind drops as a plugin of PostCSS ----
  { name: 'line clamp', plugins: [clamp], config: { theme: { extend: { lineClamp: { 8: '8' } } } }, classes: 'line-clamp-2 line-clamp-8 line-clamp-[9] line-clamp-none' },

  // ---- flowbite ----
  { name: 'flowbite', plugins: [flowbite], config: { corePlugins: { preflight: false } }, css: all, classes: 'bg-blue-700 text-gray-900 shadow-sm-light h-modal dark:bg-gray-800 tooltip-arrow toggle-bg selectedCell datatable-top' },
  { name: 'flowbite: everything', plugins: [[flowbite, { charts: true, datatables: true, wysiwyg: true }]], config: { corePlugins: { preflight: false }, darkMode: 'media', safelist: ['p-1'] }, css: all,
    classes: 'dark:p-2 selectedCell datatable-wrapper datatable-top datatable-dropdown datatable-search datatable-input datatable-sorter datatable-ascending datatable-pagination datatable-table apexcharts-canvas apexcharts-tooltip apexcharts-xaxistooltip apexcharts-legend-text' },
  { name: 'flowbite: only charts', plugins: [[flowbite, { charts: true, forms: false, tooltips: false }]], config: own },
  { name: 'flowbite: theme', plugins: [[flowbite, { datatables: true }]], css: all, config: { corePlugins: { preflight: false }, prefix: 'tw-', theme: {
    colors: { gray: { 400: 'rgb(var(--g) / <alpha-value>)', 500: '#123', 700: 'gray' }, blue: { 600: 'hsl(1 2% 3%)' } },
    fontSize: { sm: ['11px', { lineHeight: '3' }], base: '12px' }, spacing: { 3: '3px' }, fontWeight: { medium: 501 }, boxShadow: { md: ['0 0 1px red', '0 0 2px blue'] },
  } }, classes: 'tw-datatable-wrapper datatable-wrapper tw-datatable-input datatable-input tw-datatable-top tw-datatable-selector tw-text-gray-400' },
  // A project that has Flowbite's scripts in its content, and go4wind without the package. The color is one that Flowbite's guide adds
  { name: 'flowbite: its scripts', plugins: [flowbite], config: { content: ['./index.html', './node_modules/flowbite/**/*.js'], theme: { extend: { colors: { primary: { 300: '#a4cafe', 600: '#1c64f2', 700: '#1a56db', 800: '#1e429f' } } } } },
    css: '@tailwind components;\n@tailwind utilities;', classes: 'p-0.5' },

  { name: 'all of them', plugins: [animate, queries, ratio], css: '@tailwind components;\n@tailwind utilities;', classes: '@container animate-in duration-300 @lg:animate-out @lg:aspect-none aspect-w-1 @lg:aspect-w-2 @lg:duration-500 flex @lg:flex' },
]

process.chdir(__dirname) // for the content in node_modules
;(async () => {
  const out = []
  for (let { name, plugins, config = {}, css = '@tailwind components;\n' + utilities, classes } of cases) {
    const withPlugins = { content: [], ...config, plugins: plugins.map((p) => (Array.isArray(p) ? require(p[0])(p[1]) : require(p))) }
    if (!classes) {
      name ??= plugins[0]
      classes = createContext(resolveConfig(withPlugins)).getClassList().join(' ')
    }
    classes = classes.trim().split(/\s+/)
    const { css: want } = await postcss([tailwind({ ...withPlugins, content: [...withPlugins.content, { raw: classes.join('\n') }] })]).process(css, { from: undefined })
    out.push(JSON.stringify({ name, plugins, config, css, classes: classes.join(' '), want }))
    console.log(name + ':', classes.length, 'classes,', want.length)
  }
  fs.writeFileSync(path.join(__dirname, '..', 'testdata', 'plugins.json'), '[\n' + out.join(',\n') + '\n]\n')
})()
