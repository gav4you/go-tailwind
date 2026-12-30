// The order that Tailwind has for class names, which Prettier's plugin and editors sort by, for
// stylesheets that change it. Each list has the names, and the place of each among the others
// in it, or -1 for a name that Tailwind doesn't know. make-fixtures.mjs records some. For others,
// as many for each stylesheet as the first number says:
//   node class-order.mjs 1000 7 /tmp/lists.json.gz
//   GO4WIND_CLASS_ORDER=/tmp/lists.json.gz go test ./tailwind4 -run TestClassOrder
import fs from 'node:fs'
import { gzipSync } from 'node:zlib'
import { suggestedVariants, suggestions, utilities, variants } from './classes.mjs'
import { loadDesignSystem, random, VERSION } from './lib.mjs'

const STYLESHEETS = [
  '@import "tailwindcss";',
  '@import "tailwindcss" prefix(tw) important;',
  `@import "tailwindcss";
@theme {
  --breakpoint-xs: 20rem; --breakpoint-wide: 90rem; --breakpoint-px: 700px; --container-tiny: 5rem;
  --color-brand: red; --color-brand-500: blue; --spacing-page: 9rem; --text-tiny: 1px; --animate-own: own 1s;
}`,
  `@import "tailwindcss";
@custom-variant open (&[open], .open &);
@custom-variant dark (&:is(.dark *));
@custom-variant print-wide { @media print { @media (min-width: 9in) { @slot; } } }
@utility own { color: red; }
@utility own-two { color: red; &:hover { margin: 1px; } }
@utility all-of-it { --a: 1; padding: 1px; margin: 1px; display: flex; width: 1px; }
@utility tab-* { tab-size: --value(integer); }
@utility box-* { width: --value([length], --spacing-*); height: --value([length], --spacing-*); }
@utility p-4 { padding: 9px; }
@layer components { .card { margin: 1px; } }
@layer utilities { .late { zoom: 1; } }`,
  `@import "tailwindcss/theme" layer(theme);
@import "tailwindcss/utilities";
.btn { padding: 1px; }`,
]

const SPECIAL = `group peer dark group/a peer/b own own-two all-of-it tab-4 box-4 box-[3px] card late btn js-x unknown ... …
  [color:red] [color:blue] [color:red]/50 [--a:b] [mask-type:luminance] p-[3px] -m-[3px] text-[red] text-[3px] bg-red-500/[.3] w-(--w) w-[calc(1px+2px)]
  p-4 px-4 pt-4 flex! !flex bg-brand bg-brand-500 p-page text-tiny animate-own tw:flex tw:p-4 tw:hover:p-4 open:flex print-wide:flex xs:flex wide:flex px:flex @tiny:flex`.trim().split(/\s+/)

export async function classOrder(seed = 1, count = 60) {
  const next = random(seed)
  const pick = (list) => list[Math.floor(next() * list.length)]
  const pools = [
    (await suggestions()).map((s) => s.name),
    await suggestedVariants(),
    SPECIAL,
    await utilities(30000, seed),
    await variants(10000, seed),
  ]
  const cases = []
  for (const css of STYLESHEETS) {
    const system = await loadDesignSystem(css)
    const lists = Array.from({ length: count }, () => {
      const names = Array.from({ length: 2 + Math.floor(next() * 20) }, () => {
        const name = pick(pools[Math.floor(next() ** 2 * pools.length)])
        return css.includes('prefix(') && next() < 0.8 ? `tw:${name}` : name
      }).filter((name) => !/\s/.test(name))
      if (next() < 0.2) names.push(pick(names))
      return names
    })
    cases.push({
      css,
      lists: lists.map((names) => {
        const places = system.getClassOrder(names).map(([, place]) => place)
        const known = [...new Set(places.filter((place) => place !== null))].sort((a, b) => (a < b ? -1 : 1))
        return [names.join(' '), places.map((place) => known.indexOf(place)).join(' ')]
      }),
    })
  }
  return cases
}

if (process.argv[1]?.endsWith('class-order.mjs')) {
  const [, , count, seed, out] = process.argv
  fs.writeFileSync(out, gzipSync(JSON.stringify({ version: VERSION, cases: await classOrder(+seed, +count) })))
}
