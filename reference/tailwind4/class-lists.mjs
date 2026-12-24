// The class names and variants that Tailwind suggests in editors, for unusual
// stylesheets. Those of the default one are in classes.json.gz.
import { __unstable__loadDesignSystem as loadDesignSystem } from 'tailwindcss'
import { loadStylesheet } from './lib.mjs'
import { run, sourceOf } from './modules.mjs'

const words = (s) => s.trim().split(/\s+/)

// All that the utilities look up in the theme
const NAMESPACES = words(`
  --accent-color --animate --aspect --backdrop-blur --backdrop-brightness --backdrop-contrast --backdrop-grayscale
  --backdrop-hue-rotate --backdrop-invert --backdrop-opacity --backdrop-saturate --backdrop-sepia --background-color
  --background-image --blur --border-color --border-spacing --border-width --box-shadow-color --breakpoint --brightness
  --caret-color --color --columns --container --content --contrast --cursor --divide-color --divide-width --drop-shadow
  --drop-shadow-color --ease --fill --flex-basis --font --font-weight --gap --gradient-color-stop-positions --grayscale
  --grid-auto-columns --grid-auto-rows --grid-column --grid-column-end --grid-column-start --grid-row --grid-row-end
  --grid-row-start --grid-template-columns --grid-template-rows --height --hue-rotate --inset --inset-shadow --invert
  --leading --line-clamp --list-style-image --list-style-type --margin --max-height --max-width --min-height --min-width
  --object-position --opacity --order --outline-color --outline-offset --outline-width --padding --perspective
  --perspective-origin --placeholder-color --radius --ring-color --ring-offset-color --ring-offset-width --ring-width
  --rotate --saturate --scale --scroll-margin --scroll-padding --sepia --shadow --size --skew --space --spacing --stroke
  --stroke-width --text --text-color --text-decoration-color --text-decoration-thickness --text-indent --text-shadow
  --text-shadow-color --text-underline-offset --tracking --transform-origin --transition-delay --transition-duration
  --transition-property --translate --width --z-index
`)
const everywhere = (declarations) => NAMESPACES.map(declarations).join('\n')

const STYLESHEETS = [
  '',
  '@theme prefix(tw) { --spacing: 1px; --color-red: red; --breakpoint-sm: 1px; }',
  `@theme { ${everywhere((n) => `${n}: 1px;`)} }`,
  `@theme { ${everywhere((n) => `${n}-zq: 1px; ${n}-1_5: 1px; ${n}-a_b: 1px; ${n}-x--y: 2px;`)} }`,
  '@theme { --width-1\\/2: 1px; --width-7\\/8: 1px; --color-9\\/4: red; --inset-3\\/7: 1px; }',
  `@theme {
    --breakpoint-xs: 1px; --breakpoint-2xl: 99px; --breakpoint-sm: 3px; --breakpoint: 7px; --breakpoint-a--b: 7px;
    --container-tiny: 5px;
  }`,
  `@theme {
    --spacing: 1px; --spacing-big: 9px; --text-tiny: 1px; --text-tiny--line-height: 1; --tab-size-github: 8;
    --my-one: 1; --my-2_5: 2; --my-one--two: 3;
  }
  @utility plain { color: red; }
  @utility tab-* { tab-size: --value(--tab-size-*); tab-size: --value(integer); }
  @utility quoted-* { a: --value('one', "two"); b: --value('one'); }
  @utility my-* { a: --value(--my, --spacing); }
  @utility number-* { a: --spacing(--value(number)); }
  @utility integer-* { a: --spacing(--value(integer)); }
  @utility both-* { a: calc(--spacing(--value(number, [length])) * -1); b: --spacing(--value('word')); }
  @utility modified-* { a: --value('x') --modifier('y', --my-*); }
  @utility default-* { a: --value(--default(4), number); }
  @utility bg-* { x: --value('own'); }
  @utility -minus-* { x: --value('own', integer); }
  @utility half-1\\/2 { x: y; }
  @utility text-* { font-size: --value(--text-*, [length]); line-height: --value(--text-*--line-height); }
  @custom-variant hocus (&:hover, &:focus);
  @custom-variant wide (@media (width > 1px));
  @custom-variant theme-dark { &:where(.dark *) { @slot; } }
  @custom-variant before-it (&::before);`,
]

const plugin = ({ addBase, addUtilities, addComponents, addVariant, matchUtilities, matchComponents, matchVariant, theme }) => {
  const set = (property) => (value) => ({ [property]: value })
  addBase({ '.based': { color: 'red' } })
  addUtilities({ '.plain-one': { color: 'red' }, '.empty-one': {}, '.first, .second:hover .third': { color: 'blue' } })
  addUtilities([{ '.flex': { gap: '1px' } }, { '.overflow-ellipsis': { x: 'y' } }, { '.applied': { '@apply flex': {} } }])
  addComponents({ '.btn': { padding: '1px', '.inside': { color: 'red' } }, '.btn-none': { color: null } })
  matchUtilities({ sized: set('x') }, { values: { 2: '2', 10: '10', DEFAULT: '4', 1.5: '1.5', '1/2': '50%', big: '99', __BARE_VALUE__: ({ value }) => value } })
  matchUtilities({ signed: set('x') }, { values: { a: '1px', DEFAULT: '3px', 0: '0' }, supportsNegativeValues: true, modifiers: { one: '1' } })
  matchUtilities({ odd: set('x') }, { values: { none: null, number: 5, list: ['1', '2'], object: { a: 'b' }, yes: true, no: false, empty: '' } })
  matchUtilities({ blank: () => ({}), sometimes: (value) => (value === 'a' ? { x: value } : {}) }, { values: { a: 'a', b: 'b' } })
  matchUtilities({ valueless: set('x') })
  matchUtilities({ bg: set('x') }, { values: { own: '1', red: '2' } })
  matchUtilities({ bg: set('y') }, { values: { own: '1', other: '2' }, type: ['length', 'color'] })
  matchUtilities({ hue: set('color') }, { values: theme('colors'), type: 'color' })
  matchUtilities({ spaced: set('gap') }, { values: theme('spacing') })
  matchUtilities({ order: set('z') }, { values: ['a', 'b'] })
  matchComponents({ card: (value) => ({ padding: value, '.card-title': { margin: value } }) }, { values: { sm: '1px', lg: '2px' } })
  addVariant('hocus', ['&:hover', '&:focus'])
  addVariant('wide', '@media (width > 1px)')
  addVariant('object', { '&:hover': { '@slot': {} } })
  addVariant('merged', ':merge(.group):hover &')
  matchVariant('child', (value) => `&:nth-child(${value})`, { values: { 10: '10', 2: '2', last: '-1', DEFAULT: '2n' } })
  matchVariant('free', (value) => `&:is(${value})`)
  matchVariant('unnamed', (value) => `&:is(${value})`, { values: { '': 'a', b: 'c' } })
  matchVariant('listed', (value) => `&:is(${value})`, { values: ['a', 'b'] })
  matchVariant('aria', (value) => `&:is(${value})`, { values: { mine: 'x' } })
  matchVariant('group', (value) => `&:is(${value})`, { values: { mine: 'x' } })
  matchVariant('peer-with', (value) => `:merge(.peer):is(${value}) ~ &`, { values: { a: 'x' } })
  matchVariant('at', (value) => `@media (x: ${value})`, { values: { a: 'x' } })
}

const config = {
  prefix: 'tw',
  darkMode: ['class', '.night'],
  theme: {
    colors: { brand: { 500: '#123456', DEFAULT: 'red', dark: { 1: 'blue' } }, simple: 'red' },
    screens: { tablet: '700px', tall: { raw: '(min-height: 800px)' }, between: { min: '1px', max: '2px' } },
    extend: {
      spacing: { 13: '3.25rem', 1.75: '7px', '1/7': '14%' },
      containers: { card: '300px' },
      fontSize: { tiny: ['1px', '2px'], huge: ['3px', { lineHeight: '4px', letterSpacing: '5px' }] },
      fontFamily: { fancy: ['Fancy', 'serif'] },
      borderRadius: { blob: '40% 60%' },
      boxShadow: { soft: '0 0 1px red' },
      zIndex: { 60: '60', modal: '1000' },
      maxWidth: { page: '90rem' },
      animation: { wiggle: 'wiggle 1s' },
      keyframes: { wiggle: { to: { opacity: 1 } } },
      gridTemplateColumns: { layout: '1fr 2fr' },
      transitionProperty: { height: 'height' },
      lineHeight: { extra: '3' },
      opacity: { half: '0.5' },
      backgroundImage: { hero: 'url(x.png)' },
      dropShadow: { glow: ['0 0 1px red', '0 0 2px red'] },
      aria: { sorted: 'sort="ascending"' },
      data: { active: 'ui~="active"' },
      supports: { grid: 'display: grid' },
    },
  },
  plugins: [({ matchUtilities, theme }) => {
    matchUtilities({ in: (value) => ({ inset: value }) }, { values: theme('spacing'), supportsNegativeValues: true })
  }],
}

const module = (kind, id, value) => ({ kind, id, from: '', base: '', source: sourceOf(value) })
const SMALL = '@theme { --spacing: 1px; --color-red: red; --breakpoint-sm: 1px; --container-tiny: 5px; }'
const WITH_MODULES = [
  [`${SMALL} @plugin "plugin"; @utility sized-* { x: --value('mine'); } @custom-variant child (&:x);`, module('plugin', 'plugin', plugin)],
  [`${SMALL} @config "config";`, module('config', 'config', config)],
]

// The variants of the theme. Tailwind suggests them as they are before a config
// changes the theme, which is of no use.
const FROM_THEME = {
  min: '--breakpoint', max: '--breakpoint',
  '@': '--container', '@min': '--container', '@max': '--container',
}

/**
 * What editors suggest for each of the stylesheets. Of the class names in
 * `classes`, those in `empty` have no CSS all the same.
 */
export async function classLists() {
  const lists = []
  for (const [sheet, ...modules] of [...STYLESHEETS.map((sheet) => [sheet]), ...WITH_MODULES]) {
    const css = `@import "tailwindcss/utilities";\n${sheet}`
    const loadModule = async (id) => ({ path: '', base: '', module: run(modules.find((m) => m.id === id).source) })
    const design = await loadDesignSystem(css, { base: '', loadStylesheet, loadModule })
    const prefix = design.theme.prefix ? `${design.theme.prefix}:` : ''
    const classes = design.getClassList().map(([name]) => name)
    const made = design.candidatesToCss(classes.map((name) => prefix + name))
    lists.push({
      css,
      ...(modules.length > 0 && { modules }),
      classes,
      empty: classes.filter((_, i) => made[i] === null),
      variants: design.getVariants().flatMap(({ name, values, hasDash }) => {
        if (FROM_THEME[name]) values = [...design.theme.namespace(FROM_THEME[name]).keys()].filter((key) => key !== null)
        return values.length === 0 ? [name] : values.map((value) => `${name}${hasDash ? '-' : ''}${value}`)
      }),
    })
  }
  return lists
}
