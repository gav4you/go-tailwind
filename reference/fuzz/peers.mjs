// What the scripts share that record the packages that npm tailwindcss has bundled
// in one file, for its command.
import fs from 'node:fs'
import Module, { createRequire } from 'node:module'
import path from 'node:path'
import { gunzipSync, gzipSync } from 'node:zlib'
import { angles } from './angles.mjs'
import { answer, runAll } from './random.mjs'

const require = createRequire(new URL('../package.json', import.meta.url))
const postcss = require('postcss')
process.env.BROWSERSLIST_IGNORE_OLD_DATA = '1'

/**
 * Loads a new copy of them, after change has changed their code. It calculates as on x64
 * everywhere.
 */
export function peers(change = (code) => code) {
  const file = require.resolve('tailwindcss/peers/index.js')
  const module = new Module(file)
  module.filename = file
  module.paths = Module._nodeModulePaths(path.dirname(file))
  module.angles = angles
  const math = `'use strict'; var Math = Object.assign(Object.create(globalThis.Math), module.angles);`
  module._compile(math + change(fs.readFileSync(file, 'utf8')), file)
  return module.exports
}

/**
 * Loads cssnano with the options of Tailwind's command. It has a mistake: a regular
 * expression that finds what needs quotes in an address goes on where it was the
 * last time, so some lose them. Not here.
 */
function cssnano() {
  const wrong = `var escapeChars = /([\\s\\(\\)"'])/g;`
  const { lazyCssnano } = peers((code) => {
    if (code.split(wrong).length !== 2) throw new Error('cssnano has changed')
    return code.replace(wrong, () => `${wrong} escapeChars.test = (s) => /[\\s\\(\\)"']/.test(s);`)
  })
  return lazyCssnano()({ preset: ['default', { cssDeclarationSorter: false }] })
}

/** Whether cssnano makes a mistake in this stylesheet that go4wind doesn't repeat (NOTES.md, "The minifier for Tailwind 3"). */
export function mistaken(css, minified) {
  const rules = (end) => [...css.matchAll(/(@[^@;{}]+)([;{]|$)/g)].filter((m) => (m[2] || ';') === end).map((m) => m[1].trim().replace(/\s+/g, ' '))
  // Without escapes, comments and attributes
  const simple = css.replace(/\\([\da-f]{1,6}\s?|[^])/gi, '_').replace(/\/\*[^]*?\*\/|\[[^\]]*\]/g, '')
  // Without comments and addresses. cssnano takes /*! a */ for three values
  const short = css.replace(/\/\*(?!!)[^]*?\*\//g, ' ').replace(/url\([^)]*\)/gi, 'url')
  // Without the comments that stay, /*! a */
  const others = minified.replace(/\/\*![^]*?\*\//g, '')
  let comment = false
  try {
    postcss.parse(minified).walkRules((rule) => {
      comment ||= ((rule.raws.selector?.raw ?? rule.selector) + rule.raws.between).includes('/*')
    })
  } catch {
    comment = others.includes('/*') // some class names make CSS that postcss can't read
  }
  return (
    // A comment that stays in a selector can become one of its own, so that
    // browsers skip the rule
    comment ||
    // The same in a rule with a selector such as @a, which can come first and make an at-rule of it
    (/[^\s;{}]\s*@[^;{}]*\{/.test(simple) && /@[^;{}]*\/\*/.test(minified)) ||
    // Styles that a statement of the same name follows are lost: @layer a{b{c:d}}@layer a;
    rules(';').some((statement) => rules('{').includes(statement)) ||
    // A namespace that is empty, "|" in a class and the like, and zeros: |a, .b|c
    /(^|[^\w*|\x80-\uffff-])\|(?!\|)|[.#:][\w-]+\||\0.*\|/.test(simple) ||
    // [a/**/|b] becomes [ab], and so does [a|/**/b] at times
    /\*\/\|(?!=)|\|\/\*/.test(css) ||
    // The third value and those after it are lost, which is invalid anyway
    /(?<![\w-])(-\w+-)?columns\s*:\s*([^\0-\x20;{}]+[\0-\x20]+){2}[^\0-\x20;{}!]/i.test(short) ||
    // What is in parentheses behind an attribute is lost only at the end, so a comment there can keep
    // a rule that is there twice: [a](b/**/)
    /\]\s*\([^()]*\/\*/.test(css) ||
    // An image with an unescaped ' in a string in '', which ends the string
    /url\('data:image\/svg\+xml;charset=utf-8,(?:[^'\\]|\\[^])*'[^)]/.test(minified) ||
    // go4wind can't write hosts such as é.com in ASCII
    /\/\/[^\s()/]*[^\x00-\x7f]/.test(css) ||
    // Older versions of Node leave the ".." in http://a.b/c/.d/../e and file:///C:a/../b, and the "^" in //a.b/^
    (parseInt(process.versions.node) < 24 && /\/\.[^\s"'()/.][^\s"'()]*\/\.\.?(?![^\s"'()/?#])|file:\/*[a-z]:[^\s"'()/]|\/\/[^\s"'()?#]*\^/i.test(css)) ||
    // Attributes with a name of white space, and ratios of what are no numbers
    ['[undefined', 'NaN'].some((wrong) => minified.includes(wrong) && !css.includes(wrong))
  )
}

// A copy of cssnano for each, because it remembers what the first browsers support
const copies = {}
/**
 * Minifies a stylesheet as Tailwind's command does, for some browsers, after other
 * plugins. The result is null where cssnano stops with an error.
 */
export async function minify(css, browsers, ...plugins) {
  copies[browsers] ??= cssnano()
  process.env.BROWSERSLIST = browsers
  try {
    return (await postcss([...plugins, copies[browsers]]).process(css, { from: undefined, map: false })).css
  } catch {
    return null
  }
}

/**
 * Does what the arguments of the script say. examples returns the cases with the
 * examples, random makes random case number i for a seed, and again records one
 * from a file. A case is null when there is nothing to compare.
 */
export async function record({ examples, random, again }) {
  const [, script, first, ...rest] = process.argv
  const { version } = require('tailwindcss/package.json')
  const write = (file, cases) => {
    cases = cases.filter((c) => c)
    fs.writeFileSync(file, gzipSync(JSON.stringify({ version, cases }), { level: 9 }))
    console.log(cases.length, 'random cases')
  }
  if (first === 'answer') return answer((i) => random(+rest[0], i))
  if (rest.length === 2) return write(rest[1], await runAll(script, [rest[0]], +first))
  const cases = await examples()
  fs.writeFileSync(first, JSON.stringify({ version, cases }, null, 1) + '\n')
  console.log(cases.length, 'examples')
  for (const file of rest) write(file, await Promise.all(JSON.parse(gunzipSync(fs.readFileSync(file))).cases.map(again)))
}
