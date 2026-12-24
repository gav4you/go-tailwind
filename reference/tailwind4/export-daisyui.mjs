// Writes the styles and themes of daisyUI 5 as data for its port in Go:
// ../../tailwind4/daisyui/*.json. They are what daisyUI gives to Tailwind, one
// of its parts on a line, with marks for the option prefix: § is where the
// prefix goes, and ¶ is a space if there is one.
//
// Run: cd reference/tailwind4 && npm ci && node export-daisyui.mjs
import assert from 'node:assert'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { nestCssLayers } from 'daisyui/functions/nestCssLayers.js'
import { removeScrollLockSetters } from 'daisyui/functions/removeScrollLockSetters.js'
import themeOrder from 'daisyui/functions/themeOrder.js'
import { base, components, utilities } from 'daisyui/imports.js'
import themes from 'daisyui/theme/object.js'

const target = path.join(path.dirname(fileURLToPath(import.meta.url)), '../../tailwind4/daisyui')
fs.mkdirSync(target, { recursive: true })

const json = (object) => `{\n${Object.entries(object).map(([key, value]) => `${JSON.stringify(key)}:${JSON.stringify(value)}`).join(',\n')}\n}\n`

function write(name, text) {
  fs.writeFileSync(path.join(target, `${name}.json`), text)
  console.log(`${name}.json: ${Object.keys(JSON.parse(text)).length} parts, ${Buffer.byteLength(text)} bytes`)
}

/** Writes the styles that the parts give to a function of Tailwind. */
function writeStyles(name, parts, add, change) {
  const styles = (prefix) => json(Object.fromEntries(Object.entries(parts).map(([name, part]) => {
    const given = []
    part({ [add]: (styles) => given.push(change(styles)), prefix })
    assert.strictEqual(given.length, 1, name)
    return [name, given[0]]
  })))
  const marked = styles('§').replace(/(?<=[{,]") (?=[>+~])/g, '¶')
  for (const prefix of ['', 'd-', 'my_']) {
    assert.strictEqual(marked.replaceAll('§', prefix).replaceAll('¶', prefix && ' '), styles(prefix))
  }
  write(name, marked)
}

writeStyles('base', base, 'addBase', (styles) => styles)
writeStyles('components', components, 'addComponents', nestCssLayers)
writeStyles('utilities', utilities, 'addUtilities', nestCssLayers)

// These are the components without what only two of the base styles read
const unlocked = (styles) => nestCssLayers(removeScrollLockSetters(styles))
const locking = Object.entries(components).filter(([, part]) => {
  let differs
  part({ addComponents: (styles) => { differs = JSON.stringify(unlocked(styles)) !== JSON.stringify(nestCssLayers(styles)) }, prefix: '' })
  return differs
})
writeStyles('components-no-scroll-lock', Object.fromEntries(locking), 'addComponents', unlocked)

assert.deepStrictEqual(themeOrder.toSorted(), Object.keys(themes).toSorted())
write('themes', json(Object.fromEntries(themeOrder.map((name) => [name, themes[name]]))))
