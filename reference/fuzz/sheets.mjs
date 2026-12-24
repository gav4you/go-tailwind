// Random stylesheets for Tailwind 3: layers, @apply, theme() and plain CSS.
import { lines, words } from './random.mjs'

const NAMES = words('btn card tag nav x-1 a_b')

const SELECTORS = lines(`
  .NAME
  .NAME
  .NAME
  .NAME:hover
  .NAME::before
  .NAME .icon
  .NAME > .icon
  .NAME + .NAME
  .NAME, .OTHER
  .NAME.active
  .NAME.NAME
  a.NAME
  .NAME:not(.OTHER)
  .NAME:not(:first-child)
  .dark .NAME
  .group:hover .NAME
  :is(.NAME, .OTHER) a
  #app .NAME
  .NAME[data-x="a,b"]
  .NAME:nth-child(2n + 1)
  .NAME\\:x
  .w-1\\/2
  .p-4
  .hover\\:NAME:hover
  h1
  h1, h2
  *
  a:hover
  :root
  ::before, ::after
  [hidden]
  ul > li::marker
`)

const NESTED = lines(`
  &:hover
  &.active
  & .x
  & > p
  .x &
  &::after
  &:hover, &:focus
  .y
  > a
  &-lg
  & + &
`)

const VALUES = lines(`
  color: red
  color: RED
  color: theme(colors.red.500)
  color: theme('colors.red.500')
  color: theme("colors.red.500 / 50%")
  color: theme('colors.red.500' / 50%)
  color: theme(colors.red.500/0.5)
  color: theme(colors.red.500 / var(--o))
  color: theme(colors.nothing, blue)
  background-color: theme('colors.blue[500]')
  background: url("a;b.png") no-repeat
  background: url(data:image/png;base64,iVBORw0KGgo=)
  background: linear-gradient(to right, theme('colors.red.500'), theme('colors.blue.500 / 20%') 50%)
  margin: theme(spacing.4)
  margin: theme('spacing[2.5]') auto
  margin: -1px
  padding: calc(theme(spacing.4) + 1px)
  padding: calc(100% - (theme('spacing.4') * 2))
  padding: 1px 2px 3px
  width: calc(100%-1px)
  font-family: theme('fontFamily.sans')
  font-size: theme(fontSize.lg)
  font: 12px/1.5 "A B", serif
  font-weight: 700
  box-shadow: theme('boxShadow.md'), 0 0 1px red
  box-shadow: 0 0 1px rgba(0,0,0,.5)
  display: flex
  display: grid
  display: none !important
  position: sticky
  user-select: none
  appearance: none
  backdrop-filter: blur(1px)
  mask-image: url(a.png)
  mask: url(a.png) center / contain no-repeat
  transition: transform .2s ease-in-out, color 1s
  transform: translate(1px, 2px) rotate(3deg)
  animation: spin 1s linear infinite
  grid-template-areas: "a b" "c d"
  grid-template-columns: [a] 1fr [b] minmax(0, 1fr)
  text-decoration: underline dotted red
  text-decoration-skip-ink: none
  text-size-adjust: 100%
  hyphens: auto
  tab-size: 4
  width: fit-content
  width: stretch
  min-height: 100dvh
  inset: 0
  place-items: center
  flex: 1 1 0%
  order: 1
  align-self: flex-end
  justify-content: space-between
  background-clip: text
  box-decoration-break: clone
  print-color-adjust: exact
  image-rendering: crisp-edges
  writing-mode: vertical-rl
  content: ""
  content: "a\\"b"
  content: '\\201C'
  --x: 1px
  --x: theme(colors.red.500)
  --y: { a: b }
  --z:
  --Foo:  a  b
  --w: var(--x, 1px)
  color: red !important
  color: red!important
  opacity: .5
  aspect-ratio: 16 / 9
  fill: currentColor
  *zoom: 1
  filter: progid:DXImageTransform.Microsoft.gradient(enabled=false)
  -webkit-line-clamp: 2
  -webkit-box-orient: vertical
  width: min(100%, theme(screens.md))
  color: var(--c, theme(colors.red.500))
  color: rgb(from red r g b / 50%)
  scroll-margin: 1px
`)

const APPLY = words(`flex block hidden p-4 px-2 py-1 -mt-2 m-auto text-red-500 bg-blue-500/50 bg-white text-lg/7 text-sm font-bold rounded-lg border border-t-2
  border-gray-200 shadow-md shadow-red-500/20 ring-2 ring-offset-2 ring-blue-300 space-x-4 divide-y underline w-1/2 w-[13px] h-full max-w-md transition duration-150
  ease-in-out translate-x-1 rotate-45 blur-sm backdrop-blur from-red-500 to-blue-500 bg-gradient-to-r truncate sr-only grid grid-cols-[1fr_2fr] gap-2 items-center
  hover:underline hover:bg-red-500 focus:ring-2 focus:outline-none md:p-8 md:hover:p-1 lg:flex dark:bg-black dark:hover:text-white group-hover:p-3 before:block
  before:content-['x'] first:mt-0 disabled:opacity-50 max-md:hidden [&>p]:mt-2 [color:red] !p-2 hover:!p-3 placeholder:italic file:p-1 supports-[display:grid]:grid
  data-[x=y]:p-1 aria-checked:p-2 print:hidden container animate-spin peer-checked:p-1 marker:text-red-500 space-y-reverse motion-safe:p-1 rtl:p-2`)

const HEADS = lines(`
  @media print
  @media (min-width: 640px)
  @media (min-width: theme(screens.md))
  @media screen(md)
  @media screen and (max-width: theme('screens.lg'))
  @media (width >= 600px) and (hover: hover)
  @screen md
  @screen lg
  @supports (display: grid)
  @supports not (backdrop-filter: blur(1px))
  @container (min-width: 400px)
  @container side (min-width: theme(spacing.96))
  @layer mine
  @variants hover, focus
  @responsive
`)

const OTHER = lines(`
  @font-face { font-family: "A"; src: url(a.woff2) format("woff2"), url(a.woff); font-display: swap }
  @keyframes spin { from { transform: rotate(0deg) } to { transform: rotate(360deg) } }
  @keyframes fade { 0%, 50% { opacity: 0 } 100% { opacity: 1 } }
  @page { margin: 1cm }
  @layer base, components;
  @layer mine;
  @charset "utf-8";
  @namespace svg url(http://www.w3.org/2000/svg);
  @property --p { syntax: "<length>"; inherits: false; initial-value: 0px }
  @counter-style x { system: cyclic; symbols: "-"; suffix: " " }
`)

const COMMENTS = ['/* note */', '/**/', '/* a\n * b\n */', '/*! keep */', '/* } */', '/* @apply p-1; */']

/**
 * Returns a stylesheet, and adds the classes it defines to names.classes. known
 * is a list of classes that its @apply may use besides those above.
 */
export function stylesheet(r, names) {
  const own = r.list(1, 3, () => r.pick(NAMES))
  // How it is written: line breaks and spaces, the end of a block
  const [line, step, colon, last, open] = r.pick([
    ['\n', '  ', ': ', ';', ' {'], ['\n', '  ', ': ', ';', ' {'], ['\n', '\t', ': ', '', '\n{'], ['', '', ':', '', '{'], [' ', '', ': ', ';', ' {'],
    ['\n', '    ', ' : ', ' ;', '{'], ['\r\n', '  ', ': ', ';', ' {'],
  ])
  const prefixed = (name) => (names.prefix && r.chance(0.95) ? name.replace(/^((?:[^[\]]*:)?!?)(-?)(?!\[)([^:]*(?:\[.*)?)$/, `$1$2${names.prefix}$3`) : name)
  const separated = (name) => (names.separator === ':' ? name : name.replace(/:(?![^[]*\])/g, names.separator))

  const apply = () => {
    const list = r.list(1, 4, () => r.choose([
      [12, () => separated(prefixed(r.pick(APPLY)))],
      [names.classes.length && 2, () => r.pick(names.classes)],
      [1, () => r.pick(own)],
      [0.15, () => 'missing'],
    ]))
    return `@apply ${list.join(r.chance(0.9) ? ' ' : r.pick(['  ', '\n    ', '\t']))}${r.chance(0.08) ? ' !important' : ''}`
  }
  const mistyped = (s, at = r.upTo(s.length)) => s.slice(0, at) + (r.chance(0.7) ? r.pick([...':()[]/!;"']) : '') + s.slice(at + r.upTo(1))
  const selector = () => {
    const s = r.pick(SELECTORS).replaceAll('NAME', () => r.pick(own)).replaceAll('OTHER', () => r.pick(NAMES))
    return r.chance(0.005) ? mistyped(s) : s
  }
  const comment = () => r.pick(COMMENTS)

  const block = (head, items, indent) => {
    const inner = indent + step
    const text = items.map((item) => (item === '' ? '' : line + inner + item)).join('')
    return `${head}${open}${text}${line}${indent}}`
  }
  const declarations = (indent, depth) => {
    const list = r.list(depth ? 1 : 0, 4, () => r.choose([
      [9, () => r.pick(VALUES).replace(': ', colon) + ';'],
      [4, () => apply() + ';'],
      [0.5, comment],
      [depth < 2 && 1.2, () => rule(indent + step, depth + 1, r.pick(NESTED))],
      [depth < 2 && 0.7, () => block(r.pick(HEADS), declarations(indent + step + step, depth + 1), indent + step)],
      [0.2, () => '@slot;'],
    ]))
    const at = list.length - 1
    if (at >= 0 && list[at].endsWith(';') && !last) list[at] = list[at].slice(0, -1)
    return list
  }
  const rule = (indent, depth = 0, head = selector()) => block(head, declarations(indent, depth), indent)
  const rules = (indent, max) => r.list(0, max, () => r.choose([
    [8, () => rule(indent)],
    [1.5, () => block(r.pick(HEADS), rules(indent + step, 2), indent)],
    [0.7, comment],
    [0.7, () => r.pick(OTHER)],
  ]))

  const parts = r.list(1, 5, () => r.choose([
    [5, () => rule('')],
    [6, () => block(`@layer ${r.pick(['components', 'components', 'components', 'utilities', 'utilities', 'utilities', 'base'])}`, rules(step, 3), '')],
    [1.5, () => block(r.pick(HEADS), rules(step, 2), '')],
    [0.7, comment],
    [0.7, () => r.pick(OTHER)],
  ]))
  // Tailwind wants the directive of each layer that is used, and gives an error without it
  const needs = (name) => r.chance(0.97) && parts.some((part) => part.startsWith(`@layer ${name}${open}`))
  const directives = [...(needs('base') || r.chance(0.04) ? ['@tailwind base;'] : []), ...(needs('components') || r.chance(0.6) ? ['@tailwind components;'] : []), '@tailwind utilities;', ...(r.chance(0.05) ? ['@tailwind variants;'] : [])]
  if (r.chance(0.7)) parts.unshift(...directives)
  else if (r.chance(0.7)) parts.push(...directives)
  else for (const d of directives) parts.splice(r.upTo(parts.length), 0, d)
  names.classes.push(...own)
  return parts.join(r.pick([line, line + line, '\n'])) + (r.chance(0.8) ? '\n' : '')
}
