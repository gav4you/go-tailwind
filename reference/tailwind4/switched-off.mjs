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
]

writeFixture('switched-off', { cases: await recordCases(cases.map(([name, css, classes]) => [name, TAILWIND + css, classes])) })
