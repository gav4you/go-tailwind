// Random class names for Tailwind 3, most of them valid.
import { createRequire } from 'node:module'
import { lines, words } from './random.mjs'
import { selector, value } from './values.mjs'

const require = createRequire(import.meta.url)
const { createContext } = require('tailwindcss/lib/lib/setupContextUtils')
const context = createContext(require('tailwindcss/resolveConfig')({ content: [] }))

/** Every utility with the values of the default theme. */
const UTILITIES = context.getClassList().flat().filter((name) => typeof name === 'string')
/** What a utility with a value starts with, such as `bg` and `grid-cols`. */
const ROOTS = [...context.candidateRuleMap.keys()].filter((name) => name !== '*' && !UTILITIES.includes(name))
  .concat(words('border border-x border-y border-t border-r border-b border-l border-s border-e rounded rounded-t rounded-tl rounded-s shadow ring outline blur drop-shadow flex grow shrink transition table grid'))
/** Every variant of the default theme, with its values. */
const VARIANTS = context.getVariants().flatMap(({ name, values, hasDash }) =>
  values.length ? values.map((value) => (value === 'DEFAULT' ? name : name + (hasDash ? '-' : '') + value)) : [name])

const NAMED = words(`0 1 2 3 4 5 7 10 12 50 75 95 100 110 200 500 900 1/2 2/3 11/12 0.5 1.5 2.5 1.25 .5 -1 px full auto none screen
  min max fit DEFAULT inherit current transparent black white red red-500 red-50 slate-950 gray-55 foo foo-bar foo_bar foo.bar a/b xs sm md
  2xl 7xl sans mono thin bold tight loose wide top left center t b tr x y cols col row in out spin both video square`)

const ARBITRARY = lines(`
  [10px]
  [1.5rem]
  [50%]
  [0]
  [1]
  [-5px]
  [.5]
  [1e3px]
  [45deg]
  [200ms]
  [1.5s]
  [2fr]
  [16/9]
  [16_/_9]
  [1/2]
  [red]
  [RED]
  [#fff]
  [#0088cc]
  [#08c8]
  [#0088CC80]
  [rgb(1_2_3)]
  [rgb(1,2,3)]
  [rgba(1,2,3,.5)]
  [rgb(1_2_3_/_0.5)]
  [hsl(1_2%_3%/50%)]
  [hsl(120deg,10%,20%)]
  [hsla(0.5turn_10%_20%_/_0.3)]
  [rgb(var(--c))]
  [rgb(var(--c)_/_var(--a))]
  [rgb(var(--c),var(--a))]
  [oklch(0.5_0.1_180)]
  [color-mix(in_srgb,red,blue)]
  [currentcolor]
  [currentColor]
  [transparent]
  [inherit]
  [var(--x)]
  [var(--x,10px)]
  [var(--my_var)]
  [--x]
  [--x_y]
  [color:var(--x)]
  [color:--x]
  [length:var(--x)]
  [percentage:var(--x)]
  [size:var(--x)]
  [position:var(--x)]
  [position:200px_100px]
  [image:var(--x)]
  [url:var(--x)]
  [number:var(--x)]
  [family-name:var(--x)]
  [generic-name:var(--x)]
  [absolute-size:var(--x)]
  [relative-size:var(--x)]
  [line-width:var(--x)]
  [shadow:var(--x)]
  [any:var(--x)]
  [lookup:var(--x)]
  [foo:var(--x)]
  [--x:var(--y)]
  [url(foo.png)]
  [url('a_b.png')]
  [url(https://a.b/c_d.png)]
  [url:https://a.b/c]
  [url('a.png'),url("b.png")]
  [linear-gradient(to_right,red,blue)]
  [radial-gradient(circle,red,blue_50%)]
  [image-set('a.png'_1x)]
  [thin]
  [medium]
  [larger]
  [xx-small]
  [center]
  [top_left]
  [center_top_1rem]
  [50%_50%]
  [0_0_10px_red]
  [inset_0_1px_red]
  [0_1px_2px_rgb(0_0_0/0.5),0_0_#fff]
  [0_1px_2px]
  [10px_20px]
  [1_2_3]
  [auto_1fr]
  [minmax(0,1fr)_auto]
  [repeat(2,minmax(0,1fr))]
  [[full-start]_1fr_[full-end]]
  [calc(1px+2px)]
  [calc(1px_+_2px)]
  [calc(100%-1rem)]
  [calc(100%-(1rem+2px)*3)]
  [calc(var(--a)*-1)]
  [calc(theme(spacing.4)-1px)]
  [calc(100%-theme(spacing[2.5]))]
  [min(1px,2px)]
  [max(1px,2px)]
  [clamp(1px,2vw+1px,3px)]
  [theme(spacing.4)]
  [theme(colors.red.500)]
  [theme(colors.red.500/50%)]
  [theme('colors.red.500')]
  [theme(colors.red.500_/_50%)]
  ['hello_world']
  ["x"]
  ['a\\_b']
  ['\\201C']
  [a\\_b]
  [a,b]
  [Arial]
  ["Open_Sans"]
  ['Open_Sans',sans-serif]
  [600]
  [.5e2]
  [fit-content(10px)]
  [span_2]
  [span_2_/_span_3]
  [none]
  [auto]
  [opacity,transform]
  [cubic-bezier(0.4,0,0.2,1)]
  [steps(4,end)]
  [spin_1s_linear_infinite]
  [attr(data-x)]
  [counter(a)_'._']
  [min-content]
  [max-content_1fr]
  [env(safe-area-inset-top)]
  [calc(env(safe-area-inset-top)+1px)]
  []
  [_]
  [_10px_]
  [10px;color:red]
  [10px}]
  [a{b}]
  [(]
  [[a]]
  [a]b]
  [10px!important]
  [é]
  [a:b]
  [a:b:c]
`)

const MODIFIERS = words(`0 5 10 25 50 75 100 101 12.5 .5 50% foo tight 6 7 none
  [0.5] [.5] [50%] [12.34%] [1] [0] [13px] [1.5] [var(--o)] [var(--o,1)] [--o] [theme(opacity.50)] [] [foo_bar]`)

const PROPERTIES = lines(`
  [color:red]
  [mask-type:luminance]
  [--x:1px]
  [--my_var:a_b]
  [margin:calc(1px+2px)]
  [color:theme(colors.red.500)]
  [background:url(a_b.png)]
  [transition:color_.1s,opacity_1s]
  [grid-area:1/2/3/4]
  [content:"a_b"]
  [content:'a:b']
  [-webkit-user-select:none]
  [user-select:none]
  [display:flex]
  [timeline-scope:--x]
  [width:--x]
  [a:b:c]
  [color:]
  [:red]
  [Color:red]
  [font:12px/1.5_"A_B"]
  [color:red;]
`)

const NAMES = words('color width margin background transition font grid-area content transform --x --my_var -webkit-mask mask-image animation filter')

const SELECTORS = lines(`
  [&:hover]
  [&.x]
  [.x_&]
  [.x_&:hover]
  [&_p]
  [&>p]
  [&>*]
  [&_.a,&_.b]
  [&:nth-child(3)]
  [&:nth-child(2n+1)]
  [&:not(:first-child)]
  [&:is(.a,.b)]
  [:is(.a,.b)_&]
  [&[data-x]]
  [&[data-x='a_b']]
  [&::before]
  [&::-webkit-scrollbar]
  [&:hover::before]
  [&+&]
  [&_&]
  [html.dark_&]
  [@media_print]
  [@media(min-width:100px)]
  [@media_screen_and_(max-width:500px)]
  [@media_screen]
  [@media_screen{&:hover}]
  [@supports(display:grid)]
  [@supports_not_(display:grid)]
  [@container(min-width:100px)]
  [@page]
  [@layer_x]
  [p]
  [:hover]
  [.a\\_b_&]
  [&\\:x]
  [&:hover
  []
`)

/** Values for the variants that take one, by the name of the variant. */
const VALUES = {
  group: words(`[.x] [&.x] [.x_&] [:hover] [&:hover] [:nth-of-type(3)_&] [.a,.b] [&:not(.x)] [p] [&_&] [&.x_&:hover] [&:is(.x_&)] [&[x='a_b']_&_p]`),
  has: words('[:checked] [>img] [+_p] [.a,.b] [&:hover] [a:not(.x)] [img] [&_&]'),
  aria: words('[sort=ascending] [sort="a_b"] [label] [x=a_i] [current=page]'),
  data: words('[x] [state=open] [state="open"] [x=a_b] [size=1.5] [x=a_i]'),
  supports: words('[display:grid] [not(display:grid)] [(display:grid)_and_(gap:1px)] [grid] [--x] [backdrop-filter] [selector(:has(a))] [display:_grid]'),
  screen: words('[600px] [40rem] [10.5em] [calc(1px+2px)] [var(--x)] [theme(screens.sm)] [foo]'),
}
VALUES.peer = VALUES.group
const WITH_VALUE = [...['group', 'peer', 'has', 'aria', 'data', 'supports'].map((name) => [name, VALUES[name]]),
  ...['group-has', 'peer-has'].map((name) => [name, VALUES.has]), ...['group-aria', 'peer-aria'].map((name) => [name, VALUES.aria]),
  ...['group-data', 'peer-data'].map((name) => [name, VALUES.data]), ['min', VALUES.screen], ['max', VALUES.screen]]

/**
 * Returns a function that makes class names for a project. names has what its
 * config and stylesheet add: {values: [[roots, names], ...], variants, classes,
 * prefix, separator}.
 */
export function classNames(r, names = {}) {
  const { values = [], variants = [], classes = [], prefix = '', separator = ':' } = names
  const variant = () =>
    r.choose([
      [8, () => r.pick(VARIANTS)],
      [variants.length && 4, () => r.pick(variants)],
      [2, () => { const [name, list] = r.pick(WITH_VALUE); return `${name}-${r.pick(list)}` }],
      [1, () => r.pick(SELECTORS)],
      [1, () => selector(r)],
      [0.2, () => r.pick(NAMED)],
    ]) + (r.chance(0.06) ? `/${r.pick(['x', 'item', '[x]', '50', ''])}` : '')
  const plain = () =>
    r.choose([
      [8, () => r.pick(UTILITIES)],
      [3, () => `${r.pick(ROOTS)}-${r.pick(ARBITRARY)}`],
      [4, () => `${r.pick(ROOTS)}-${value(r)}`],
      [values.length && 5, () => { const [roots, list] = r.pick(values); return `${r.pick(roots)}-${r.pick(list)}`.replace(/-DEFAULT$/, '') }],
      [1.5, () => `${r.pick(ROOTS)}-${r.pick(NAMED)}`],
      [0.3, () => r.pick(ROOTS)],
    ])
  const utility = () => {
    if (classes.length && r.chance(0.2)) return r.pick(classes)
    if (r.chance(0.06)) return r.chance(0.6) ? r.pick(PROPERTIES) : `[${r.pick(NAMES)}:${value(r).slice(1)}`
    let name = plain() + (r.chance(0.12) ? `/${r.pick(MODIFIERS)}` : '')
    const minus = r.chance(0.07)
    if (prefix && r.chance(0.9)) name = r.chance(0.8) ? `${minus ? '-' : ''}${prefix}${name}` : `${prefix}${minus ? '-' : ''}${name}`
    else if (minus) name = '-' + name
    return name
  }
  return () => r.list(0, r.chance(0.5) ? 0 : 3, variant).concat((r.chance(0.07) ? '!' : '') + utility()).join(separator)
}
