// Random text for the square brackets in a class name: values and selectors.
// Most of it is valid CSS, written in all the ways that a parser has to read.
import { lines, words } from './random.mjs'

const NUMBERS = words('0 1 2 3 10 16 50 100 0.5 .5 1.5 1.50 2.25 33.3333 -1 -.5 +3 1e3 .5e2 007 0.0 1000000')
const UNITS = words('px px px rem rem % % em vw svh dvw cqw ch fr deg turn rad ms s x dpi PX pt')
const IDENTS = words(`red RED currentColor transparent auto none inherit initial solid thin medium center top left bottom to right in srgb
  oklch from infinite linear ease-in span full min-content sans-serif Arial opacity foo foo-bar a é infinity pi NaN and not normal bold`)
const STRINGS = words(`'x' "x" 'a_b' "a_b" 'a\\'b' '' "" 'a,b' "(" ')' '\\201C' 'a:b' "//" "/*x*/" 'é' '\\_'`)
const COLORS = words('#fff #0088cc #08c8 #0088CC80 #FFFFFF #12 red blue rebeccapurple transparent currentColor')
const VARIABLES = words('--x --y --my_var --my-var --a --color-red-500 --spacing-4 --X --é --1')
const PATHS = words(`spacing.4 spacing[2.5] spacing.4.5 colors.red.500 colors.red.500/50% colors.red.500_/_50% 'colors.red.500' "spacing.4" width.1/2
  fontFamily.sans fontSize.lg[1].lineHeight borderRadius.DEFAULT nothing.here colors.red screens.md 'spacing.4',1px spacing.nope,var(--x)`)
const URLS = words(`foo.png 'a_b.png' "a_b.png" https://a.b/c_d.png data:image/png;base64,iVBORw0KGgo= a\\_b.png /img/hero-pattern.svg ./a.png?x=1&y=2 #id '' a.png#b,c`)
const HINTS = words(`length color percentage number integer angle url image position size bg-size shadow vector ratio family-name generic-name
  absolute-size relative-size line-width weight any lookup foo --x`)
const NOISE = [...`__\\()[]{}'"\`;:,/&@!.#%*+-<>=~|$^?0`]

/** Maybe adds, drops or doubles a character. */
function scratch(r, text, chance) {
  if (!r.chance(chance)) return text
  const at = r.upTo(text.length)
  return text.slice(0, at) + r.choose([[3, () => r.pick(NOISE)], [2, () => ''], [1, () => text.slice(at, at + 1).repeat(2)]]) + text.slice(at + r.upTo(1))
}

const between = (r) => r.pick(['_', '_', '_', '__'])
const comma = (r) => r.pick([',', ',', ',_', '_,_', '_,'])

// Some have more digits than the six that the minifier writes
const number = (r) => (r.chance(0.15) ? String(r.upTo(99999999) / 10 ** r.upTo(9)) : r.pick(NUMBERS))
const dimension = (r) => (r.chance(0.12) ? number(r) : number(r) + r.pick(UNITS))
const variable = (r, depth) => `var(${r.pick(VARIABLES)}${r.chance(0.3) ? comma(r) + (r.chance(0.15) ? '' : one(r, depth - 1)) : ''})`

function sum(r, depth) {
  const term = () => r.choose([
    [5, () => dimension(r)],
    [2, () => number(r)],
    [2, () => variable(r, depth)],
    [1, () => `theme(${r.pick(PATHS)})`],
    [0.5, () => r.pick(['infinity', 'pi', 'e', '-infinity'])],
    [depth > 0 && 2, () => `(${sum(r, depth - 1)})`],
    [depth > 0 && 1, () => math(r, depth - 1)],
  ])
  const operator = () => {
    const sign = r.pick(['+', '-', '*', '/', '+', '-'])
    return r.pick([`_${sign}_`, sign, sign, `_${sign}`, `${sign}_`])
  }
  return r.list(1, 3, term).reduce((all, next) => all + operator() + next)
}
const math = (r, depth) => r.choose([
  [5, () => `calc(${sum(r, depth)})`],
  [2, () => `${r.pick(['min', 'max', 'MAX', 'hypot'])}(${r.list(1, 3, () => sum(r, depth)).join(comma(r))})`],
  [2, () => `clamp(${r.list(3, 3, () => sum(r, depth)).join(comma(r))})`],
  [1, () => `${r.pick(['round', 'mod', 'rem', 'pow', 'atan2'])}(${r.chance(0.3) ? 'up' + comma(r) : ''}${r.list(2, 2, () => sum(r, depth)).join(comma(r))})`],
  [1, () => `${r.pick(['sin', 'abs', 'sqrt', 'exp', '-webkit-calc'])}(${sum(r, depth)})`],
])
const color = (r, depth) => r.choose([
  [4, () => r.pick(COLORS)],
  [3, () => {
    const parts = r.list(3, 3, () => r.choose([[5, () => r.pick(['0', '10', '128', '20%', '0.3', '120deg', '.5turn', 'none'])], [1, () => variable(r, 0)], [depth > 0 && 0.5, () => math(r, 0)]]))
    const alpha = r.pick(['.5', '50%', 'var(--a)', '1', '<alpha-value>'])
    const list = r.chance(0.6)
      ? parts.join('_') + (r.chance(0.4) ? r.pick(['_/_', '/', '_/']) + alpha : '')
      : (r.chance(0.3) ? [...parts, alpha] : parts).join(comma(r))
    return `${r.pick(words('rgb rgba hsl hsla hwb lab lch oklab oklch'))}(${r.chance(0.12) ? `from_${r.pick(COLORS)}_` : ''}${r.chance(0.1) ? variable(r, 0) : list})`
  }],
  [1, () => `color-mix(in_${r.pick(['srgb', 'oklab', 'oklch', 'hsl_longer_hue'])}${comma(r)}${color(r, 0)}${r.chance(0.5) ? '_50%' : ''}${comma(r)}${color(r, 0)})`],
  [0.5, () => `color(display-p3_1_0_.5${r.chance(0.5) ? '/50%' : ''})`],
  [0.5, () => `light-dark(${color(r, 0)}${comma(r)}${color(r, 0)})`],
])
const image = (r, depth) => r.choose([
  [3, () => `url(${r.pick(URLS)})`],
  [3, () => `${r.pick(['', '', 'repeating-', '-webkit-'])}${r.pick(['linear', 'radial', 'conic'])}-gradient(${r.pick(['', 'to_right,', '45deg,', 'circle_at_top,', 'from_90deg,', 'in_oklch,'])}${r.list(2, 3, () => color(r, depth) + r.pick(['', '', '_10%', '_10%_20%', '_1px'])).join(comma(r))})`],
  [1, () => `image-set(${r.pick(['"a.png"_1x', "url(a.png)_2x,'b.png'_1x"])})`],
])

/** One part of a value. */
function one(r, depth) {
  return r.choose([
    [5, () => dimension(r)],
    [3, () => r.pick(IDENTS)],
    [3, () => color(r, depth)],
    [3, () => variable(r, depth)],
    [3, () => math(r, depth)],
    [1.5, () => `theme(${r.pick(PATHS)})`],
    [1.2, () => r.pick(STRINGS)],
    [1, () => image(r, depth)],
    [0.5, () => `${number(r)}${r.pick(['/', '_/_'])}${number(r)}`],
    [0.4, () => r.pick(VARIABLES)],
    [0.4, () => `env(${r.pick(['safe-area-inset-top', 'x,1px'])})`],
    [0.4, () => `minmax(${dimension(r)}${comma(r)}${r.pick(['1fr', 'auto', 'max-content'])})`],
    [0.3, () => `repeat(${r.pick(['2', 'auto-fit'])},${dimension(r)})`],
    [0.3, () => `[${r.pick(['full-start', 'a_b'])}]`],
    [0.3, () => `cubic-bezier(${r.list(4, 4, () => r.pick(['0', '.4', '1', '-0.2'])).join(comma(r))})`],
    [0.3, () => `${r.pick(['translate', 'foo', 'attr', 'fit-content', 'counter', 'steps', '--alpha', '--spacing', '--theme'])}(${depth > 0 ? several(r, depth - 1) : number(r)})`],
  ])
}
/** Parts beside each other, or a list with commas. */
function several(r, depth) {
  return r.choose([
    [6, () => one(r, depth)],
    [3, () => r.list(2, 4, () => one(r, depth)).join(between(r))],
    [2, () => r.list(2, 3, () => r.list(1, 3, () => one(r, depth)).join('_')).join(comma(r))],
    [0.5, () => r.list(2, 3, () => one(r, depth)).join(r.pick(['/', '_/_']))],
  ])
}

/** The value of an arbitrary utility, with its brackets. */
export function value(r) {
  const hint = r.chance(0.18) ? r.pick(HINTS) + ':' : ''
  return `[${hint}${scratch(r, several(r, 2), 0.1)}]`
}

const PSEUDOS = words(`:hover :focus-visible :first-child ::before ::after ::file-selector-button ::-webkit-scrollbar-thumb :nth-child(2n+1) :nth-child(2n_+_1)
  :nth-child(odd) :nth-last-child(-n+3) :nth-of-type(3) :lang(en) :dir(rtl) :root :host ::part(x) :empty :nth-child(2_of_.x) ::slotted(p) :focus:hover`)
const ATTRIBUTES = words(`[data-x] [data-x=y] [data-x='a_b'] [data-x="a_b"] [aria-sort=ascending] [open] [href^='http'] [class*="x_y"] [type='button'_i] [lang|=en] [data-size=1.5]`)
const TYPES = words('p a svg h1 .x .dark .a\\_b .a\\:b .group .peer #id * .w-1\\/2 custom-element svg|a *|a')
const AT_RULES = words(`@media_print @media(min-width:100px) @media_(min-width:100px)_and_(max-width:200px) @media_screen,print @media(width>=600px) @media(400px<=width<=700px)
  @supports(display:grid) @supports_not_(display:grid) @supports_(display:grid)_or_(gap:1px) @container(min-width:100px) @container_side_(width>400px) @container_style(--x:1)
  @layer_x @page @starting-style @media_(hover:hover)_and_(pointer:fine) @scope_(.x) @media(prefers-color-scheme:dark)`)

/** A part of a selector without spaces: a type and what goes with it. */
function compound(r, depth) {
  const parts = r.list(r.chance(0.7) ? 1 : 0, 2, () => r.choose([
    [4, () => r.pick(PSEUDOS)],
    [2, () => r.pick(ATTRIBUTES)],
    [2, () => r.pick(TYPES.filter((t) => t[0] === '.' || t[0] === '#'))],
    [depth > 0 && 3, () => `:${r.pick(['is', 'not', 'where', 'has', 'is', 'not', '-webkit-any', 'host', 'nth-child'])}(${r.list(1, 2, () => complex(r, depth - 1)).join(comma(r))})`],
  ])).join('')
  return parts
}
function complex(r, depth) {
  return r.list(1, r.chance(0.6) ? 1 : 3, () => (r.chance(0.5) ? r.pick(TYPES) : '') + compound(r, depth) || r.pick(TYPES))
    .reduce((all, next) => all + r.pick(['_', '_', '>', '_>_', '+', '~', '_~_']) + next)
}

// A broken attribute, or a | in a wrong place, stays as it is in go4wind. The
// original finds a new meaning for most, such as [*|class] in [class*\"x y"].
const intact = (text) => (text.match(/\[.*?(\]|$)/g) ?? []).every((a) => ATTRIBUTES.includes(a)) &&
  !text.replace(/\[.*?\]|(svg|\*)\|a/g, '').includes('|')

/** The selector or at-rule of an arbitrary variant, with its brackets. */
export function selector(r) {
  const text = r.choose([
    [6, () => '&' + compound(r, 1)],
    [3, () => `&${r.pick(['_', '>', '_>_', '+', '~', '_+_'])}${complex(r, 1)}`],
    [3, () => `${complex(r, 1)}${r.pick(['_', '>', '_+_', '~'])}&${compound(r, 0)}`],
    [2, () => r.list(2, 3, () => `&${compound(r, 1)}`).join(comma(r))],
    [2, () => r.pick(AT_RULES)],
    [1, () => `${r.pick(AT_RULES)}{&${compound(r, 0)}}`],
    [1, () => complex(r, 1)],
    [0.7, () => `:is(${complex(r, 1)})_&`],
  ])
  const damaged = scratch(r, text, 0.08)
  return `[${intact(damaged) ? damaged : text}]`
}
