// Random configs for Tailwind 3, as the source of a tailwind.config.js. They
// use what go4wind reads without a JavaScript engine.
import { createRequire } from 'node:module'
import { daisyUI } from './daisyui.mjs'
import { variant } from './nodes.mjs'
import { lines, words } from './random.mjs'

const require = createRequire(import.meta.url)

const LENGTHS = lines(`
  1px
  0
  0px
  0.6875rem
  1.5rem
  .5em
  -3px
  10%
  50vw
  auto
  calc(100% - 1px)
  calc(100% - var(--w))
  min(1px, 2px)
  var(--w)
  var(--w, 1px)
  fit-content
`)

const COLORS = lines(`
  #0f766e
  #FFF
  #abc
  #12345680
  #1238
  red
  Tomato
  transparent
  currentColor
  inherit
  rgb(1 2 3)
  rgb(1, 2, 3)
  rgb(1 2 3 / 40%)
  rgba(1,2,3,.5)
  rgba(1, 2, 3, var(--a))
  hsl(10 20% 30%)
  hsl(210deg, 40%, 50%)
  hsla(0.5turn, 40%, 50%, 0.3)
  rgb(var(--c) / <alpha-value>)
  rgba(var(--c), <alpha-value>)
  hsl(var(--c) / <alpha-value>)
  rgb(var(--c))
  hsl(var(--c-1), var(--c-2), var(--c-3))
  var(--c)
  var(--c, #fff)
  oklch(0.7 0.1 200)
  oklch(0.7 0.1 200 / <alpha-value>)
  color-mix(in srgb, red, blue)
  color(display-p3 1 0 0)
`)

const COLOR_FUNCTIONS = lines(`
  ({ opacityValue }) => opacityValue === undefined ? 'rgb(var(--f))' : \`rgb(var(--f) / \${opacityValue})\`
  ({ opacityVariable, opacityValue }) => { if (opacityValue !== undefined) { return \`rgba(var(--f), \${opacityValue})\` } if (opacityVariable !== undefined) { return \`rgba(var(--f), var(\${opacityVariable}, 1))\` } return 'rgb(var(--f))' }
  ({ opacityValue = 1 }) => \`hsl(1 2% 3% / \${opacityValue})\`
  () => '#123456'
`)

const KEYS = words(`DEFAULT foo foo foo-bar foo-bar big sm xl 1 2 4 13 72 0 2.5 2.75 0.3 1/3 5/7 a/b x_y a.b 50% px full A item-2 é -1 [x] 'q' a:b`)

/** Text for a value in JavaScript. */
const quote = (text) => (text.includes("'") || text.includes('\\') ? `"${text.replace(/["\\]/g, '\\$&')}"` : `'${text}'`)
const key = (name) => (/^[a-zA-Z_$][\w$]*$|^(0|[1-9]\d*)$/.test(name) ? name : quote(name))
const object = (entries) => (entries.length ? `{ ${entries.map(([name, value]) => (value === undefined ? name : `${key(name)}: ${value}`)).join(', ')} }` : '{}')

/** The class names that start with these take the values of a section. */
const ROOTS = {
  spacing: words('p px pt ps m mx mt ms gap gap-x space-x space-y inset inset-x top start w h size min-w max-h basis translate-x translate-y scroll-m scroll-pt indent border-spacing'),
  colors: words('bg text border border-t border-x divide ring ring-offset from via to fill stroke shadow outline accent caret decoration placeholder'),
  borderRadius: words('rounded rounded-t rounded-bl rounded-s rounded-ee'),
  borderWidth: words('border border-x border-t border-s divide-x divide-y'),
  fontSize: ['text'], fontFamily: ['font'], fontWeight: ['font'], lineHeight: ['leading', 'text-sm/x'], letterSpacing: ['tracking'],
  boxShadow: ['shadow'], dropShadow: ['drop-shadow'], blur: ['blur', 'backdrop-blur'], opacity: words('opacity bg-opacity backdrop-opacity bg-red-500/x'),
  zIndex: ['z'], order: ['order'], flex: ['flex'], flexGrow: ['grow'], width: ['w'], height: ['h'], maxWidth: ['max-w'], margin: ['m', 'mx'],
  gridTemplateColumns: ['grid-cols'], gridColumn: ['col'], gridRowStart: ['row-start'], aspectRatio: ['aspect'], lineClamp: ['line-clamp'],
  transitionProperty: ['transition'], transitionDuration: ['duration'], transitionTimingFunction: ['ease'], rotate: ['rotate'], scale: words('scale scale-x'),
  backgroundImage: ['bg'], backgroundSize: ['bg'], backgroundPosition: ['bg'], content: ['content'], cursor: ['cursor'], columns: ['columns'],
  animation: ['animate'], listStyleType: ['list'], objectPosition: ['object'], strokeWidth: ['stroke'], willChange: ['will-change'],
  backgroundColor: ['bg'], textColor: ['text'], borderColor: ['border'], ringColor: ['ring'], ringWidth: ['ring'], outlineWidth: ['outline'],
  textDecorationThickness: ['decoration'], hueRotate: ['hue-rotate'], divideWidth: ['divide-x'], placeholderColor: ['placeholder'], fill: ['fill'],
}
/** The plugins from npm that go4wind has in Go: with what options, and the class names that take the values of a section that only the plugin has. */
export const PACKAGES = {
  'tailwindcss-animate': { options: [''], sections: {
    animationDelay: ['delay'], animationDuration: ['duration'], animationTimingFunction: ['ease'], animationFillMode: ['fill-mode'], animationDirection: ['direction'],
    animationOpacity: words('fade-in fade-out'), animationTranslate: words('slide-in-from-top slide-in-from-right slide-out-to-bottom slide-out-to-left'),
    animationScale: words('zoom-in zoom-out'), animationRotate: words('spin-in spin-out'), animationRepeat: ['repeat'],
  } },
  '@tailwindcss/container-queries': { options: [''], sections: { containers: ['@'] } },
  '@tailwindcss/aspect-ratio': { options: [''], sections: { aspectRatio: words('aspect-w aspect-h aspect') } },
  '@tailwindcss/forms': { options: ['', "({ strategy: 'class' })", "({ strategy: 'base' })"] },
  '@tailwindcss/typography': { options: ['', "({ className: 'wysiwyg' })", "({ target: 'legacy' })"] },
  'flowbite/plugin': { options: ['', '({ charts: true })', '({ datatables: true, wysiwyg: true, forms: false })', '({ tooltips: false })'] },
  'tailwind-scrollbar': { options: ['', '({ nocompatible: true })', "({ preferredStrategy: 'pseudoelements' })"] },
  'tailwindcss-rtl': { options: ['', '({ forms: true })', "({ forms: 'class' })"], sections: {
    borderRadius: words('rounded-ts rounded-be'), divideWidth: ['divide-s'], space: words('space-s -space-s'), translate: words('translate-s translate-e -translate-e'),
  } },
  daisyui: { options: [''] },
}
/** The class names and the variants that a plugin adds. */
const added = {}
function add(name) {
  const { createContext } = require('tailwindcss/lib/lib/setupContextUtils')
  const make = (plugins) => createContext(require('tailwindcss/resolveConfig')({ content: [], corePlugins: [], plugins, daisyui: { logs: false } }))
  const variants = (context) => context.getVariants().flatMap(({ name, values, hasDash }) => (values.length ? values : ['DEFAULT']).map((value) => (value === 'DEFAULT' ? name : name + (hasDash ? '-' : '') + value)))
  const context = make([require(name)]), before = variants(make([]))
  return (added[name] ??= { classes: context.getClassList().filter((c) => typeof c === 'string'), variants: variants(context).filter((v) => !before.includes(v)) })
}
const COLOR_SECTIONS = words('colors backgroundColor textColor borderColor ringColor placeholderColor fill')
/** Tailwind joins a list in place of one of these, and then crashes on the text. */
const JOINED = words('fontSize fontFamily boxShadow transitionProperty backgroundImage backgroundSize cursor animation')

/**
 * Returns a config and what it adds, for classNames:
 * {source, names: {values, variants, classes, prefix, separator}}. packages are the
 * plugins from npm that it can have, and addedBy returns what one of them adds.
 * functions says whether colours can be functions.
 */
export function config(r, { packages: all = PACKAGES, addedBy = add, functions = true } = {}) {
  const names = { values: [], variants: [], classes: [], prefix: '', separator: ':' }
  const packages = r.chance(0.3) ? [...new Set(r.list(1, 2, () => r.pick(Object.keys(all))))] : []
  const length = () => quote(r.pick(LENGTHS))
  // tailwindcss-rtl writes a function in the spacing as its source
  const color = () => (r.chance(0.1) && functions && !packages.includes('tailwindcss-rtl') ? r.pick(COLOR_FUNCTIONS) : quote(r.pick(COLORS)))
  const entries = (max, value) => {
    const used = new Set(r.list(1, max, () => r.pick(KEYS)))
    return [...used].map((name) => [name, value(name)])
  }

  // Functions in an object as the DEFAULT colour would end up in the CSS as JavaScript
  const colors = () => entries(3, (name) =>
    r.chance(0.3) && name !== 'DEFAULT' ? object(entries(3, () => (r.chance(0.1) ? object([['deep', color()]]) : color())))
      : r.chance(0.08) ? r.pick(['colors.zinc', 'colors.sky[500]', 'colors.white', '{ ...colors.rose, DEFAULT: colors.rose[500] }', 'defaultTheme.colors.black']) : color())
  const VALUE = {
    fontSize: () => r.choose([
      [2, length],
      [2, () => `[${length()}, ${r.pick(["'1.5'", '1.5', "'20px'", "'var(--l)'"])}]`],
      [2, () => `[${length()}, ${object([['lineHeight', "'1.1'"], ['letterSpacing', "'-.01em'"], ['fontWeight', r.pick(["'500'", '700'])]].filter(() => r.chance(0.6)))}]`],
      [0.5, () => `[${length()}]`],
    ]),
    fontFamily: () => r.pick(["['Inter', 'sans-serif']", "'Inter, sans-serif'", `['"Open Sans"', 'serif']`, "['Inter', { fontFeatureSettings: '\"cv11\"' }]", "['Inter, x', { fontVariationSettings: '\"opsz\" 32' }]", "['var(--font)']", "['Inter', ...defaultTheme.fontFamily.sans]", "['Fira Code', ...defaultTheme.fontFamily.mono].join(', ')"]),
    fontWeight: () => r.pick(["'450'", '650', "'bolder'", "'var(--w)'"]),
    boxShadow: () => r.pick(["'0 1px 2px red'", "'0 1px 2px 0 rgb(0 0 0 / 0.05)'", "['0 1px 2px red', 'inset 0 0 1px var(--c)']", "'none'", "'0 0 #0000'", "'var(--s)'", "'0 0 0 1px rgba(0,0,0,.1), 0 2px 4px #000'"]),
    dropShadow: () => r.pick(["'0 1px 1px red'", "['0 1px 1px red', '0 2px 2px blue']", "'0 0 #0000'"]),
    opacity: () => r.pick(["'0.33'", '0.5', "'50%'", "'var(--o)'", '0', '1']),
    zIndex: () => r.pick(["'60'", '70', "'-1'", "'auto'", "'var(--z)'"]),
    flex: () => r.pick(["'2 2 0%'", "'0 0 auto'", '1']),
    animation: () => r.pick(["'spin 2s linear infinite'", "'fade 1s, pulse 2s'", "'fade 1s'", "'none'", "'var(--a)'"]),
    transitionProperty: () => r.pick(["'height'", "'opacity, transform'", "'none'", "'width, height'"]),
    transitionDuration: () => r.pick(["'50ms'", "'2s'", "'0s'"]),
    transitionTimingFunction: () => r.pick(["'cubic-bezier(1, 0, 0, 1)'", "'steps(3)'", "'linear'"]),
    gridTemplateColumns: () => r.pick(["'1fr 2fr'", "'repeat(auto-fit, minmax(0, 1fr))'", "'[full] 1fr'", "'subgrid'"]),
    gridColumn: () => r.pick(["'span 20 / span 20'", "'1 / -1'"]),
    aspectRatio: () => r.pick(["'4 / 3'", "'1.5'", '2']),
    rotate: () => r.pick(["'7deg'", "'0.1turn'"]),
    hueRotate: () => r.pick(["'7deg'"]),
    scale: () => r.pick(["'1.7'", '2', "'.5'"]),
    backgroundImage: () => r.pick(["'url(a.png)'", "'linear-gradient(to right, red, blue)'", "'none'", `"url('a b.png')"`, "'var(--i)'"]),
    backgroundSize: () => r.pick(["'50%'", "'10px 20px'"]),
    backgroundPosition: () => r.pick(["'top 1px left 2px'", "'center'"]),
    content: () => r.pick([`'"x"'`, `"'\\\\201C'"`, "'none'", "'attr(data-x)'"]),
    cursor: () => r.pick(["'url(a.cur), pointer'", "'grab'"]),
    columns: () => r.pick(["'5'", "'10rem'", '3']),
    lineClamp: () => r.pick(["'8'", '9']),
    listStyleType: () => r.pick(["'square'", `'"- "'`]),
    objectPosition: () => r.pick(["'1px 2px'"]),
    willChange: () => r.pick(["'left, top'"]),
    order: () => r.pick(["'20'", '30']),
    flexGrow: () => r.pick(["'3'", '4']),
  }

  // A section of the theme: the text of its value
  const section = (name, extend) => {
    if (r.chance(0.04) && (extend || !JOINED.includes(name))) {
      const list = r.list(1, 4, COLOR_SECTIONS.includes(name) ? color : VALUE[name] ?? length)
      // Tailwind joins the list of backgroundColor too, which is that of colors otherwise: bg-0 has the
      // first letter. Of a function that would be its source
      if (!extend && ['colors', 'backgroundColor'].includes(name)) list[0] = quote(r.pick(COLORS))
      names.values.push([ROOTS[name], [...list.keys()]])
      return `[${list.join(', ')}]`
    }
    const list = COLOR_SECTIONS.includes(name) ? colors() : entries(3, VALUE[name] ?? length)
    const flat = list.flatMap(([k, v]) => (v?.startsWith?.('{ ') && COLOR_SECTIONS.includes(name)
      ? [...v.matchAll(/(?:^\{|,) (\w+|'[^']+'|"[^"]+"): /g)].map((m) => m[1].replace(/^['"]|['"]$/g, '')).map((k2) => (k2 === 'DEFAULT' ? k : `${k}-${k2}`))
      : [k]))
    names.values.push([ROOTS[name], flat])
    const plain = object(list)
    const other = r.pick(['spacing', 'colors', 'width', 'opacity', 'borderRadius', 'screens'])
    return r.choose([
      [12, () => plain],
      [1, () => `() => (${plain})`],
      [1, () => `({ theme }) => (${object([[`...theme('${other}')`], ...list])})`],
      [1, () => `(theme) => (${object([...list, ['more', `theme('${r.pick(['spacing.4', 'spacing[2.5]', 'colors.red.500', 'colors.red.500 / 50%', 'width.1/2', 'nothing'])}'${r.chance(0.4) ? ", '9px'" : ''})`]])})`],
      [0.5, () => `({ colors }) => (${object([['mine', 'colors.lime[300]'], ['all', 'colors.sky'], ...list])})`],
      [0.7, () => object([[`...defaultTheme.${name}`], ...list])],
      [0.5, () => `(theme, { negative }) => (${object([...list, ["...negative(theme('spacing'))"]])})`],
      [0.5, () => `({ theme, breakpoints }) => (${object([...list, ["...breakpoints(theme('screens'))"]])})`],
    ])
  }

  const screens = () => {
    const list = [...new Set(r.list(1, 3, () => r.pick(['tablet', 'desk', 'xs', 'sm', 'md', 'lg', '3xl', 'tall', 'a-b', '1200'])))]
    names.variants.push(...list, ...list.map((name) => 'max-' + name))
    return object((r.chance(0.15) ? [['...defaultTheme.screens']] : []).concat(list.map((name) => [name, r.choose([
      [6, () => quote(r.pick(['420px', '600px', '900px', '50em', '80rem', '1200.5px']))],
      [1, () => `{ min: '${r.pick(['500px', '700px'])}' }`],
      [1, () => `{ max: '${r.pick(['1023px', '639px'])}' }`],
      [1, () => "{ min: '640px', max: '767px' }"],
      [0.7, () => "{ raw: '(orientation: portrait)' }"],
      [0.7, () => "[{ min: '668px', max: '767px' }, { min: '868px' }]"],
    ])])))
  }

  const container = () => object([
    ['center', 'true'],
    ['padding', r.pick(["'2rem'", "{ DEFAULT: '1rem', sm: '2rem', '2xl': '6rem' }", "{ '400px': '2rem', lg: '3rem' }"])],
    ['screens', r.pick(["{ sm: '600px', lg: '984px' }", "['400px', '500px']", "[{ name: 'lg', min: '30em' }, '400px', '20rem']"])],
  ].filter(() => r.chance(0.5)))

  // A style object for a plugin
  const style = (depth = 0) => object(r.list(1, 3, () => r.choose([
    [5, () => r.pick([['color', "'red'"], ['backgroundColor', color().startsWith('(') ? "'blue'" : quote(r.pick(COLORS.filter((c) => !c.includes('<'))))], ['padding', "'.5rem 1rem'"],
      ['borderRadius', '4'], ['fontWeight', '600'], ['lineHeight', '1.5'], ["'--x'", '0'], ['display', "['-webkit-box', 'flex']"], ["'scrollbar-width'", "'none'"], ['WebkitFontSmoothing', "'auto'"],
      ['top', '0'], ['zIndex', '5'], ['flex', '1'], ['width', "'10px !important'"], ['userSelect', "'none'"], ["'@apply p-1 hover:underline'", '{}'], ['msTouchAction', "'none'"], ['float', "'left'"]])],
    [depth < 2 && 2, () => [`'${r.pick(['&:hover', '& .x', '.dark &', '&::before', '> svg', '&-lg', '@media (min-width: 640px)', '@supports (display: grid)', '&:hover, &.on', ':is(&, .y)', '.a', '@media print'])}'`, style(depth + 1)]],
  ])).map(([k, v]) => [k.replace(/^'|'$/g, ''), v]))

  const own = () => {
    const name = r.pick(['btn', 'card', 'tag', 'x-1', 'a_b', 'btn-lg', 'flex', 'p-4'])
    names.classes.push(name)
    return name
  }
  const selector = () => {
    const name = own()
    return r.choose([
      [6, () => `.${name}`],
      [1, () => `.${name}:hover`],
      [1, () => `.${name}, .${own()}`],
      [1, () => `.${name} > .icon`],
      [0.5, () => `.${name}.${name}`],
      [0.5, () => `a.${name}`],
      [0.5, () => `.dark .${name}`],
    ])
  }
  const plugin = () => r.choose([
    [2, () => `({ addUtilities }) => { addUtilities(${object(r.list(1, 3, () => [selector(), style()]))}${r.chance(0.2) ? ", { respectImportant: false }" : r.chance(0.1) ? ', { respectPrefix: false }' : ''}) }`],
    [2, () => `({ addComponents, theme }) => { addComponents(${object(r.list(1, 3, () => [selector(), style()]))}) }`],
    [1, () => `({ addBase }) => { addBase(${object([[r.pick(['h1', 'a:hover', ':root', '*', 'h1, h2']), style()]])}) }`],
    [2, () => {
      const root = r.pick(['tab', 'glow', 'x-y', 'bg'])
      const values = entries(3, length)
      names.values.push([[root], [...values.map(([k]) => k), '[3px]', '[color:red]']])
      return `({ matchUtilities, theme }) => { matchUtilities({ ${key(root)}: (value${r.chance(0.3) ? ', { modifier }' : ''}) => (${r.pick(['{ tabSize: value }', "{ '--glow': value, '&:hover': { width: value } }", '{ margin: `calc(${value} * 2)` }'])}) }, ${object([
        ['values', r.chance(0.2) ? "theme('spacing')" : object(values)],
        ...(r.chance(0.3) ? [['supportsNegativeValues', 'true']] : []),
        ...(r.chance(0.4) ? [['type', r.pick(["'length'", "'color'", "['color', 'any']", "'any'", "['length', 'percentage']"])]] : []),
        ...(r.chance(0.2) ? [['modifiers', r.pick(["'any'", "{ x: '1px' }"])]] : []),
        ...(r.chance(0.1) ? [['respectImportant', 'false']] : []),
      ])}) }`
    }],
    [2, () => {
      const name = r.pick(['hocus', 'optional', 'on', 'a-b'])
      names.variants.push(name)
      return `({ addVariant }) => { addVariant('${name}', ${r.pick(["'&:optional'", "['&:hover', '&:focus']", "'@media (inverted-colors: inverted)'", "'@supports (display: grid) { &:hover }'", "'.on &'", "'& > *'", "'&::part(x)'", "() => '.fn &'", "':merge(.group):optional &'", "'@media print { @supports (a: b) { &:hover } }'", "'&'"])}${r.chance(0.2) ? `, { before: ${r.pick(["'hover'", "'first-letter'", "['focus', 'even']", "'nothing'", '[]'])} }` : ''}) }`
    }],
    [1, () => {
      const name = r.pick(['kids', 'or-so', 'x'])
      names.variants.push(name)
      return `({ addVariant, e, postcss }) => { addVariant('${name}', ${variant(r, name)}) }`
    }],
    [1, () => {
      const name = r.pick(['nth', 'tall'])
      names.variants.push(`${name}-1`, `${name}-odd`, `${name}-[7]`, name)
      return `({ matchVariant }) => { matchVariant('${name}', (value${r.chance(0.3) ? ', { modifier }' : ''}) => ${r.pick(['`&:nth-child(${value})`', '`@media (min-height: ${value})`', '[`&:nth-child(${value})`, `&:nth-last-child(${value})`]'])}, { values: { 1: '1', odd: 'odd'${r.chance(0.3) ? ", DEFAULT: '2n'" : ''} }${r.chance(0.3) ? ', sort: (a, z) => (parseInt(a.value) || 0) - (parseInt(z.value) || 0)' : ''} }) }`
    }],
  ])

  const theme = () => {
    const sections = Object.keys(ROOTS)
    const extend = [...new Set(r.list(0, 4, () => r.choose([[2, () => 'spacing'], [3, () => 'colors'], [8, () => r.pick(sections)]])))].map((name) => [name, section(name, true)])
    if (r.chance(0.25)) extend.push(['screens', screens()])
    if (r.chance(0.12)) {
      names.variants.push('supports-grid', 'data-open', 'aria-asc')
      extend.push(['supports', "{ grid: 'display: grid' }"], ['data', `{ open: 'state="open"' }`], ['aria', `{ asc: 'sort="ascending"' }`])
    }
    if (r.chance(0.2)) extend.push(['keyframes', "{ fade: { '0%, 50%': { opacity: 0 }, to: { opacity: '1', transform: 'none' } }, spin: { to: { rotate: '1turn' } } }"])
    const replace = r.chance(0.25) ? [[r.pick(sections.filter((name) => !extend.some(([e]) => e === name)))].map((name) => [name, section(name)])[0]] : []
    if (r.chance(0.12)) replace.push(['screens', screens()])
    if (r.chance(0.15)) {
      names.classes.push('container')
      replace.push(['container', container()])
    }
    for (const [name, value] of Object.entries(settingsOf)) {
      if (![...replace, ...extend].some(([other]) => other === name)) (r.chance(0.3) ? replace : extend).push([name, value])
    }
    return object([...replace, ...(extend.length ? [['extend', object(extend)]] : [])])
  }

  // What the plugins from npm add
  const settingsOf = {}
  const daisy = packages.includes('daisyui') && daisyUI(r)
  if (daisy) names.values.push([ROOTS.colors, daisy.colors], [ROOTS.borderRadius, ['box', 'btn', 'badge']])
  for (const name of packages) {
    const { classes, variants } = addedBy(name)
    const prefix = () => (name === 'daisyui' && r.chance(0.9) ? daisy.prefix : '')
    names.classes.push(...r.list(5, 25, () => prefix() + r.pick(classes)))
    if (variants.length) names.variants.push(...r.list(2, 6, () => r.pick(variants)))
    for (const [section, roots] of Object.entries(PACKAGES[name].sections ?? {})) {
      const list = r.chance(0.1)
      const values = list ? r.list(1, 3, length).map((value, i) => [i, value]) : entries(3, length)
      if (section === 'containers') names.variants.push('@[30rem]', '@[17px]/x', ...values.map(([k]) => '@' + k), ...values.map(([k]) => `@${k}/main`))
      else names.values.push([roots, [...values.map(([k]) => k), '[3px]', '[var(--x)]', '[1.5]']])
      if (r.chance(0.4)) settingsOf[section] = list ? `[${values.map(([, value]) => value).join(', ')}]` : object(values)
    }
    if (name === '@tailwindcss/typography' && r.chance(0.5)) settingsOf.typography = `{ ${r.pick(['DEFAULT', 'lg', 'foo'])}: { css: ${r.chance(0.3) ? `[${style()}, ${style()}]` : style()} } }`
  }

  const settings = [["content", "['./index.html']"]]
  if (r.chance(0.3)) settings.push(['darkMode', r.pick(["'class'", "'media'", "'selector'", "['class', '.night']", "['selector', '[data-mode=\"dark\"]']", "['variant', '&:not(.light *)']", "['variant', ['&:is(.dark *)', '@media (prefers-color-scheme: dark) { &:not(.light *) }']]", 'false',
    "['class', ['.dark', '.night']]", "['variant', () => ['.dark &', '.night &']]", "['variant', ({ modifySelectors, separator }) => { modifySelectors(({ className }) => `.dark .dark\\\\${separator}${className}`) }]"])])
  if (r.chance(0.12)) settings.push(['important', r.pick(['true', "'#app'", "'.a > .b'", 'false'])])
  if (r.chance(0.12)) settings.push(['prefix', `'${(names.prefix = r.pick(['tw-', 'x', 'a_', 'tw-']))}'`])
  if (r.chance(0.05)) settings.push(['separator', `'${(names.separator = r.pick(['_', '__', '--', '/']))}'`])
  if (r.chance(0.1)) settings.push(['corePlugins', r.pick(['{ preflight: false }', '{ textOpacity: false, backgroundOpacity: false, borderOpacity: false }', "{ float: false, padding: false }", '{ container: false }', "['padding', 'margin', 'backgroundColor', 'display']"])])
  if (r.chance(0.07)) settings.push(['blocklist', "['flex', 'p-4', 'hover:underline']"])
  if (r.chance(0.07)) settings.push(['safelist', r.pick(["['underline', 'md:p-1']", "[{ pattern: /^bg-(red|blue)-(100|200)$/, variants: ['lg', 'hover'] }]", "['p-1 p-2', { pattern: /^-?m[tb]-(1|px)$/ }]"])])
  if (r.chance(0.1)) settings.push(['future', r.pick(["'all'", '{ hoverOnlyWhenSupported: true }', '{ respectDefaultRingColorOpacity: true }', '{ disableColorOpacityUtilitiesByDefault: true }', '{ relativeContentPathsByDefault: true }'])])
  if (r.chance(0.1)) settings.push(['experimental', r.pick(["'all'", '{ optimizeUniversalDefaults: true }', '{ generalizedModifiers: true }'])])
  if (r.chance(0.8)) settings.push(['theme', theme()])
  const plugins = [...packages.map((name) => `require('${name}')${r.pick(PACKAGES[name].options)}`), ...(r.chance(0.35) ? r.list(1, 2, plugin) : [])]
  if (plugins.length) settings.push(['plugins', `[${plugins.join(', ')}]`])
  if (daisy) settings.push(['daisyui', daisy.options])
  if (r.chance(0.05)) settings.push(['presets', r.pick(['[]', "[{ theme: { extend: { spacing: { foo: '7px' } } }, darkMode: 'class' }]"])])
  names.values = names.values.map(([roots, list]) => [roots, list.map(String)])
  const source = `module.exports = {\n${settings.map(([name, value]) => `  ${key(name)}: ${value},\n`).join('')}}\n`
  const modules = [['defaultTheme', /\bdefaultTheme\./], ['colors', /(?<!')\bcolors\./]].filter(([, use]) => use.test(source))
  return { source: modules.map(([name]) => `const ${name} = require('tailwindcss/${name}')\n`).join('') + source, names }
}
