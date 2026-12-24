// The class names that the fixtures are made from.
import { loadDesignSystem, random } from './lib.mjs'

/** The utilities that Tailwind suggests in editors, and the modifiers they take. */
export async function suggestions() {
  const list = (await loadDesignSystem()).getClassList()
  return list.map(([name, { modifiers }]) => ({ name, modifiers: modifiers ?? [] }))
}

/** The variants that Tailwind suggests in editors, each with a few utilities. */
export async function suggestedVariants() {
  const utilities = ['flex', 'p-4', 'bg-red-500/50', 'before:content-["x"]', 'space-x-2', 'divide-y',
    '[color:red]', 'text-lg/7', 'shadow-lg!', 'container', 'translate-x-1/2', 'animate-spin']
  const variants = (await loadDesignSystem()).getVariants().flatMap(({ name, values, hasDash }) =>
    values.length ? values.map((value) => name + (hasDash ? '-' : '') + value) : [name])
  return variants.flatMap((v) => utilities.map((u) => `${v}:${u}`))
}

const words = (s) => s.split(/\s+/).filter(Boolean)

const NAMED = words(`0 1 2 3 4 5 7 10 12 24 50 75 90 95 100 110 125 180 200 250 300 500 700 900 999 1000 1e3 01 007 -1 +1
  0.5 1.5 2.25 2.3 0.25 0.125 .5 1. 1.25 12.5 33.33 99.75 1/2 2/3 3/4 0/5 5/0 1.5/2 1/2.5 -1/2 1/-2 a/b 16/9 1/2/3 100/50
  50% 0% 5% 12.5% 100% 101% -5% 1.25% 10px 1rem
  px full auto none screen svw lvw dvw svh lvh dvh lh min max fit DEFAULT initial inherit current currentColor transparent
  black white red red-500 red-50 red-950 red-55 blue-400 slate-500 zinc-500 gray-500 mauve-500 primary foo foo-bar foo_bar foo.bar
  xs sm md lg xl 2xl 3xl 4xl 7xl 9xl 2xs 3xs screen-md breakpoint-lg sans serif mono thin light normal medium bold black
  tight snug loose tighter wide widest top bottom left right center start end t b l r x y s e tr tl br bl top-left bottom-right
  linear in out in-out ease spin ping pulse bounce video square dense row col subgrid cover contain local fixed scroll
  shape size colors opacity shadow transform discrete visible hidden clip ellipsis wrap nowrap balance pretty wavy dashed
  dotted solid double 3d flat dramatic near distant midrange inner outer from to via stops radial conic on off
  hue saturation luminosity add subtract intersect exclude alpha luminance match type-alpha both`)

const ARBITRARY = words(`[10px] [1.5rem] [50%] [12.5%] [0] [1] [-5px] [+3] [.5] [1.50] [1e3px] [10PX] [45deg] [0.5turn] [200ms] [1.5s] [2fr] [3x] [300dpi]
  [16/9] [16_/_9] [1/2] [red] [RED] [#fff] [#0088cc] [#08c8] [#0088CC80] [rgb(1_2_3)] [rgb(1,2,3)] [rgba(1,2,3,.5)] [hsl(1_2%_3%/50%)]
  [oklch(0.5_0.1_180)] [color-mix(in_srgb,red,blue)] [color-mix(in_oklab,var(--a)_50%,transparent)] [light-dark(red,blue)] [currentcolor] [transparent] [inherit]
  [var(--x)] [var(--x,10px)] [var(--x,)] [var(--x,_)] [var(--my_var)] [--x] [color:var(--x)] [length:var(--x)] [percentage:var(--x)] [size:var(--x)] [position:var(--x)]
  [image:var(--x)] [url:var(--x)] [number:var(--x)] [integer:var(--x)] [angle:var(--x)] [ratio:var(--x)] [family-name:var(--x)] [generic-name:var(--x)]
  [absolute-size:var(--x)] [relative-size:var(--x)] [line-width:var(--x)] [vector:var(--x)] [shadow:var(--x)] [weight:var(--x)] [bg-size:var(--x)] [foo:var(--x)] [--x:var(--y)]
  [url(foo.png)] [url('a_b.png')] [url(https://a.b/c_d.png)] [linear-gradient(to_right,red,blue)] [image-set('a.png'_1x)] [thin] [medium] [large] [larger] [xx-small]
  [center] [top_left] [center_top_1rem] [50%_50%] [0_0_10px_red] [inset_0_1px_red] [0_1px_2px_rgb(0_0_0/0.5),0_0_#fff] [10px_20px] [1_2_3] [auto_1fr] [minmax(0,1fr)_auto]
  [calc(1px+2px)] [calc(1px_+_2px)] [calc(100%-1rem)] [calc(var(--a)*-1)] [min(1px,2px)] [max(1px,2px)] [clamp(1px,2vw,3px)] [clamp(1px,2vw+1px,3px)] [round(up,1px,2px)] [mod(5,3)]
  [theme(spacing.4)] [theme(colors.red.500)] [theme(colors.red.500/50%)] [--theme(--color-red-500)] [--spacing(4)] [--alpha(red/50%)] [--spacing(1.5)] [calc(--spacing(4)+1px)]
  ['hello_world'] ["x"] ['a\\_b'] [a\\_b] [a,b] [Arial] ["Open_Sans"] [Open_Sans,sans-serif] [600] [1000] [.5e2] [infinity] [e] [pi] [fit-content(10px)] [span_2] [span_2_/_span_3] [none] [auto] [all] [opacity,transform]
  [cubic-bezier(0.4,0,0.2,1)] [steps(4,end)] [spin_1s_linear_infinite] [] [_] [_10px_] [10px;color:red] [10px}] [a{b}] [)] [(] [[a]] [a]b] [!important] [10px!important]
  (--x) (color:--x) (length:--x) (--x,10px) (--x,_) (percentage:--x) (image:--x) (foo:--x) (family-name:--x) (number:--x) (x) () (--) (--x/50)`)

const MODIFIERS = words(`0 1 5 25 50 100 101 12.5 33.33 2.5 1.234 .5 50% foo foo-bar sm lg none tight 6 7.5 oklab oklch srgb hsl longer increasing decreasing shorter in to
  [0.5] [.5] [50%] [12.34%] [1] [0] [13px] [1.5] [var(--o)] [var(--o,1)] [--o] [length:1px] [] [foo_bar] [in_oklab] (--o) (--o,1) (x) ()`)

/** Every utility with values and modifiers that it does and does not take. */
export async function utilities(count, seed) {
  const ds = await loadDesignSystem()
  const next = random(seed)
  const pick = (list) => list[Math.floor(next() * list.length)]
  const functional = [...ds.utilities.keys('functional')]
  const fixed = [...ds.utilities.keys('static')]
  const out = new Set()
  for (const root of functional) {
    out.add(root)
    for (const value of ARBITRARY) out.add(`${root}-${value}`)
    for (const value of NAMED) out.add(`${root}-${value}`)
  }
  for (const root of fixed) {
    out.add(root)
    out.add(`-${root}`)
    out.add(`${root}/${pick(MODIFIERS)}`)
    out.add(`${root}-${pick(NAMED)}`)
    out.add(`${root}-${pick(ARBITRARY)}`)
  }
  const plain = [...out]
  while (out.size < count) {
    const base = pick(plain)
    const kind = next()
    if (kind < 0.7) out.add(`${base}/${pick(MODIFIERS)}`)
    else if (kind < 0.8) out.add(`${base}!`)
    else if (kind < 0.85) out.add(`!${base}`)
    else if (kind < 0.95) out.add(`-${base}`)
    else out.add(`${base}/${pick(MODIFIERS)}/${pick(MODIFIERS)}`)
  }
  return [...out]
}

const VARIANT_VALUES = words(`hover focus active first last odd even checked disabled open first-of-type focus-visible focus-within dark sm md 2xl foo 0 1 2 3.5 10 -1 1/2 50%
  aria-checked aria-[sort=x] data-active data-[state=open] data-[a=b_c] data-[a='b'] has-checked has-[a] not-hover group-hover peer-checked in-hover supports-grid
  nth-2 nth-[2n+1] nth-last-3 nth-of-type-2 nth-last-of-type-[3] before after placeholder file marker rtl ltr print portrait motion-safe starting pointer-coarse noscript inert user-valid
  [&:hover] [.is-x] [:hover] [&.a] [&_p] [.a_&] [>img] [+img] [~img] [p] [@media_print] [@media(width>1px)] [@supports(display:grid)] [data-x] [state=open] [state='open'] [a=b] [foo] [2n+1] [2n_+_1_of_.x] [:nth-child(3)] [&:nth-child(3)]
  [600px] [40rem] [10.5rem] [calc(1px+2px)] [var(--x)] [theme(screens.sm)] [--theme(--breakpoint-md)] [display:grid] [display:_grid] [grid] [--x] [selector(a:not(.b))] [not_(display:grid)] [(display:grid)_and_(gap:1px)] [font-format(opentype)]
  [] [_] [&] [:not(&)] [a,b] [&:hover,&:focus] [:is(a,b)] [::before] [&::before] [&>*] [*] (--x) (x) () [width>=400px] [>400px] [scroll-state(stuck:top)]`)

/** Every variant with values and modifiers, in compounds and stacks. */
export async function variants(count, seed) {
  const ds = await loadDesignSystem()
  const next = random(seed)
  const pick = (list) => list[Math.floor(next() * list.length)]
  const roots = [...ds.variants.keys()]
  const used = ['flex', 'p-4', 'bg-red-500/50', "before:content-['x']", 'space-x-2', 'container', '[color:red]', '[--x:1px]', 'mt-1!']
  const single = new Set()
  for (const root of roots) {
    const kind = ds.variants.kind(root)
    single.add(root)
    if (kind !== 'static') for (const value of VARIANT_VALUES) single.add(root === '@' ? `@${value}` : `${root}-${value}`)
    else single.add(`${root}-${pick(VARIANT_VALUES)}`)
  }
  for (const value of VARIANT_VALUES) if (value[0] === '[') single.add(value)
  const plain = [...single]
  const out = new Set()
  for (const variant of plain) out.add(`${variant}:${used[out.size % 3]}`)
  while (out.size < count) {
    const kind = next()
    let variant = pick(plain)
    if (kind < 0.25) variant = `${variant}/${pick(['foo', 'a', '50', '[x]', '[a_b]', '(--x)', '', 'foo/bar'])}`
    else if (kind < 0.5) variant = `${pick(['group', 'peer', 'not', 'has', 'in', 'group-not', 'not-group', 'peer-has', 'group-peer', 'has-not', 'in-not', 'not-has', 'group-in', 'max', 'min', '@max', '@min'])}-${variant}`
    else if (kind < 0.9) variant = `${variant}:${pick(plain)}`
    else variant = `${variant}:${pick(plain)}:${pick(plain)}`
    out.add(`${variant}:${pick(used)}`)
  }
  return [...out]
}
