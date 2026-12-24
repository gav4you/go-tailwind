// The class names and variants that Tailwind suggests in editors, for unusual
// stylesheets. Those of the default one are in classes.json.gz.
import { loadDesignSystem } from './lib.mjs'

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

/**
 * What editors suggest for each of the stylesheets. Of the class names in
 * `classes`, those in `empty` have no CSS all the same.
 */
export async function classLists() {
  const lists = []
  for (const sheet of STYLESHEETS) {
    const css = `@import "tailwindcss/utilities";\n${sheet}`
    const design = await loadDesignSystem(css)
    const prefix = design.theme.prefix ? `${design.theme.prefix}:` : ''
    const classes = design.getClassList().map(([name]) => name)
    const made = design.candidatesToCss(classes.map((name) => prefix + name))
    lists.push({
      css,
      classes,
      empty: classes.filter((_, i) => made[i] === null),
      variants: design.getVariants().flatMap(({ name, values, hasDash }) =>
        values.length === 0 ? [name] : values.map((value) => `${name}${hasDash ? '-' : ''}${value}`)),
    })
  }
  return lists
}
