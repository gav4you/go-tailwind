// Records what npm tailwindcss makes of the forms in a theme that mean something else after
// `@import "go4wind/theme.css"`. Without that import go4wind has to write the same:
// switched-off.json.gz.
//
// Run: cd reference/tailwind4 && npm ci && node switched-off.mjs
import { DEFAULT as TAILWIND, recordCases, writeFixture } from './lib.mjs'

const words = (text) => text.trim().split(/\s+/)

const cases = [
  // Utilities that a theme leaves out: tailwind4/left_out.go
  ['a utility', '@theme { --utility-container: initial; }', words('container flex')],
  ['utilities', '@theme { --utility-float-*: initial; --utility-*-red-*: initial; }', words('float-left bg-red-500 flex')],
  ['utilities with a value', '@theme { --utility-float: none; --utility-x: 1px; }', words('float-left p-4')],
  ['utilities with a wrong value', '@theme { --utility-float-*: none; }', words('float-left')],

  // Values for a variant: tailwind4/theme_variants.go
  ['a theme for dark', '@theme { --color-surface: white; } @theme dark { --color-surface: black; }', words('bg-surface shadow-md dark:flex')],
  ['a theme for dark only', '@theme dark { --color-surface: black; --shadow-md: 0 1px red; }', words('bg-surface shadow-md')],
  ['a theme for a selector', '@theme data-[theme=ocean] ocean:dark static { --color-surface: teal; }', words('bg-surface')],
  ['a theme for dark with animations', '@theme dark { --animate-pop: pop 1s; @keyframes pop { to { scale: 1 } } }', words('animate-pop')],
]

writeFixture('switched-off', { cases: await recordCases(cases.map(([name, css, classes]) => [name, TAILWIND + css, classes])) })
