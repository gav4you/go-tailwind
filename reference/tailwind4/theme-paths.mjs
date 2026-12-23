// Every path that `theme(…)` can have into the theme of Tailwind 3, which
// Tailwind 4 still reads, and some that it does not have.
import defaultTheme from 'tailwindcss/defaultTheme'
import colors from 'tailwindcss/colors'

const section = (name) => {
  const values = name === 'colors' ? colors : defaultTheme[name]
  return (typeof values === 'function' ? values({ theme: section, colors }) : values) ?? {}
}

const OTHER = ['DEFAULT', 'foo', 'x.y', 'red-500', 'xs', 'sm.1', 'sm[1].lineHeight', 'sm[1].letterSpacing', '4', 'a.DEFAULT']

export function themePaths() {
  const paths = new Set()
  const visit = (value, keys) => {
    const last = keys.at(-1)
    paths.add(keys.join('.'))
    if (keys.length > 1) {
      paths.add(`${keys.slice(0, -1).join('.')}[${last}]`)
      if (last.includes('-')) paths.add([...keys.slice(0, -1), ...last.split('-')].join('.'))
    }
    if (value && typeof value === 'object') {
      for (const key of Object.keys(value)) if (key !== '__BARE_VALUE__') visit(value[key], [...keys, key])
    }
  }
  const { warn } = console
  console.warn = () => {} // about the colors with an old name
  for (const name of Object.keys(defaultTheme)) {
    visit(section(name), [name])
    for (const other of OTHER) paths.add(`${name}.${other}`)
  }
  console.warn = warn
  for (const p of ['color.red.500', 'text.xs', 'font.sans', 'DEFAULT', 'shadow', 'radius.lg', 'containers.xs', 'container',
    'container.xs', 'width[1/2]', 'width.1/2', 'fontFamily.sans[0]', 'fontFamily.sans.0', 'fontFamily.sans[01]', 'fontFamily.sans[99]',
    'fontSize.xs[0]', 'fontSize.xs[1]', 'fontSize.xs.lineHeight', 'fontSize.xs-lineHeight']) paths.add(p)
  return [...paths]
}

const VARIABLES = `
  --color-red-500: #f00; --color-red: tomato; --color-foo-bar: blue; --color-foo: green; --color-x: rgb(1 2 3 / <alpha-value>);
  --spacing: 5px; --spacing-4: 99px; --spacing-foo: 1px; --margin-1_5: 15px; --width-foo: 3px; --height: 9px; --container-xs: 1rem;
  --text-xs: 1px; --text-xs--line-height: 2px; --text-xs--letter-spacing: 3px; --text-sm: 4px; --text-foo: 5px;
  --font-sans: Foo; --font-sans--font-feature-settings: "cv11"; --leading-foo: 9; --tracking-foo: 1em; --breakpoint-foo: 99rem;
  --shadow: 0 0 red; --shadow-md: 0 0 blue; --radius: 7px; --radius-lg: 8px; --blur: 1px; --blur-xs: 2px; --opacity-50: 0.55;
  --accent-color-red: pink; --accent-color-red-500: hotpink; --border-width-2: 22px; --aspect-video: 1/2; --ease-in: linear; --animate-spin: x;
  --default-transition-duration: 9ms; --default-border-width: 5px; --default-ring-color: gold; --a-DEFAULT: 1;`

/** The stylesheets that the paths are looked up with. */
export const THEMES = [
  '',
  '@import "tailwindcss/theme";',
  `@theme {${VARIABLES}}`,
  `@theme default {${VARIABLES}}`,
  '@theme default prefix(tw) { --color-red-500: #f00; --text-xs: 1px; --text-xs--line-height: 2px; --spacing-4: 9px; }',
]

/** A stylesheet that uses each path; the Go test makes the same one. */
export const lookUp = (theme, paths) =>
  theme + '\n' + paths.map((p, i) => `.p${i} { a: theme(${p}, none); }\n`).join('')
