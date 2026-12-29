// Makes random projects for Tailwind 3, and records what the tailwindcss in
// reference/node_modules makes of each: a config, a stylesheet and a page with
// class names. The same count and seed give the same projects.
//
// To compare go4wind on other ones than those in the fixture:
//   node tailwind3.mjs <count> <seed> /tmp/tailwind3.json.gz
//   TAILWIND3_CASES=/tmp/tailwind3.json.gz go test -run TestRandomProjects ../../go4wind
// One project alone, by the name that the test gives it, such as 7-1234:
//   node tailwind3.mjs 7-1234 /tmp/tailwind3.json.gz
// The projects of earlier recordings once more, such as those of the fixture:
//   node tailwind3.mjs ../../testdata/random/tailwind3.json.gz [more...] /tmp/tailwind3.json.gz
import fs from 'node:fs'
import { createRequire } from 'node:module'
import { gunzipSync, gzipSync } from 'node:zlib'
import { changed3, restorer } from './changes.mjs'
import { rewriter } from './damage.mjs'
import { nextMinify } from './next.mjs'
import { minify, mistaken } from './peers.mjs'
import { answer, random, runAll } from './random.mjs'

const require = createRequire(import.meta.url)

// What damage can put into any place of a stylesheet, see damage.mjs
const RULES = ['@', '@media', '@charset "x"', '@layer a{', '@layer components{', '@apply flex', '@tailwind utilities', '@screen md{', '@variants hover{', '@responsive{', 'theme(', 'screen(']
// With one of these a stylesheet is for Tailwind 4. Damage can make one of `@variants`.
const FOR_4 = /@(?:theme|utility|variant|custom-variant|source|plugin|reference)(?![\w-])/

/** Returns project number index of a seed: {name, config, css, extension, content}. */
async function project(seed, index) {
  const name = `${seed}-${index}`
  const changes = random(seed ^ 0x6a09e667, index) // so that the other projects stay the same
  if (changes.chance(0.06)) return { name, ...changed3(changes) }
  const { classNames } = await import('./classes.mjs')
  const { config } = await import('./configs.mjs')
  const { stylesheet } = await import('./sheets.mjs')
  const r = random(seed, index)
  const { source, names } = r.chance(0.75) ? config(r) : { source: '', names: { values: [], variants: [], classes: [], prefix: '', separator: ':' } }
  let css = r.chance(0.55) ? stylesheet(r, names) : `${r.chance(0.04) ? '@tailwind base;\n' : ''}@tailwind components;\n@tailwind utilities;\n`
  const other = random(~seed, index) // so that the stylesheets that are not rewritten stay the same
  if (other.chance(0.25)) {
    const rewritten = rewriter(other.next, RULES)(css)
    if (!FOR_4.test(rewritten)) css = rewritten
  }
  const className = classNames(r, names)
  const around = r.pick([
    (list) => `<p class="${list.join(' ')}"></p>\n`,
    (list) => `<p class='${list.join('\n')}'>\n`,
    (list) => list.join('\n') + '\n',
    (list) => `const a = ${JSON.stringify(list)}\n`,
    (list) => `cls := "${list.join(' ')}"\n`,
    (list) => `<div className={\`${list.join(' ')} \${x}\`}>\n`,
  ])
  const extension = r.pick(['html', 'html', 'html', 'js', 'templ', 'go', 'vue', 'svelte', 'md'])
  const content = r.list(1, 4, () => around(r.list(1, 12, className))).join('')
  return { name, config: source, css, extension, content }
}

let runs = 0, restore

/**
 * Adds what Tailwind gives for a project: the CSS of each pipeline, and of its
 * command with --minify. error is for those that have none, or cliError for the
 * command if that says something else.
 */
async function build(p) {
  const postcss = require('postcss')
  const tailwindcss = require('tailwindcss')
  const { formatNodes } = require('tailwindcss/lib/cli/build/utils.js')
  const { loadAutoprefixer, loadPostcssImport } = require('tailwindcss/lib/cli/build/deps.js')
  // Plugins can change the config, and the theme that Tailwind itself has
  restore ??= restorer(require('tailwindcss/stubs/config.full'), require('tailwindcss/defaultTheme'), require('tailwindcss/colors'))
  const tailwind = () => {
    restore()
    const module = { exports: {} }
    if (p.config) new Function('module', 'require', p.config)(module, require)
    // The page is given as text, so that nothing has to be written
    const content = { files: [{ raw: p.content, extension: p.extension }] }
    // With the config and the stylesheet of the last run, Tailwind would go on with what
    // it has from that one, and leave the rules in @layer where they are
    return tailwindcss({ ...module.exports, content, run: runs++ })
  }
  const run = (css, ...plugins) => postcss(plugins).process(css, { from: undefined })
  let built, crashed = false
  const attempt = async (error, make) => {
    try {
      await make()
    } catch (e) {
      // Not an answer but a crash, for example "Cannot read properties of
      // undefined", a class name such as `[&}]:flex` that stops the build,
      // @apply rules that go round in a circle until the selector is too deep, or
      // `@supports (:x)` without a property
      crashed ||= /^(Type|Range|Reference|Syntax)Error$/.test(e.constructor.name) || /unbalanced|nesting depth|Unknown node type/.test(e.message)
      p[error] = e.message.replace(/^tailwindcss: /, '')
    }
  }
  await attempt('error', async () => {
    built = await run(p.css, tailwind())
    p.postcss = built.css
    p.next = nextMinify(require('lightningcss'), built.css)
  })
  await attempt('cliError', async () => {
    const imported = await run(p.css, loadPostcssImport())
    if (!built || imported.css !== p.css) built = await run(imported.root, tailwind())
    p.cli = (await run(built.root.clone(), formatNodes, loadAutoprefixer())).css
    p.minified = await minify(unprinted(built.root), 'defaults', loadAutoprefixer())
    if (p.minified === null || mistaken(p.cli, p.minified)) delete p.minified
  })
  if (p.cliError === p.error) delete p.cliError
  return crashed ? null : p
}

/**
 * A copy that was never printed, as in the command. postcss remembers the spaces that
 * it printed something with, and cssnano counts them.
 */
function unprinted(root) {
  const copy = root.clone({ rawCache: undefined })
  copy.walk((node) => { delete node.rawCache })
  return copy
}

const [, script, first, ...rest] = process.argv
process.env.BROWSERSLIST_IGNORE_OLD_DATA = '1'
console.warn = () => {} // Tailwind has something to say about most projects
if (first === 'answer') {
  answer(async (i) => build(await project(+rest[0], i)))
} else {
  const out = rest.pop()
  const one = /^(\d+)-(\d+)$/.exec(first)
  let cases = []
  if (one) cases.push(await build(await project(+one[1], +one[2])))
  else if (/^\d+$/.test(first)) cases = await runAll(script, rest, +first)
  else {
    for (const file of [first, ...rest]) {
      for (const { name, config, css, extension, content } of JSON.parse(gunzipSync(fs.readFileSync(file))).cases) {
        cases.push(await build({ name, config, css, extension, content }))
      }
    }
  }
  cases = cases.filter((p) => p) // without those that crash it
  const { version } = require('tailwindcss/package.json')
  fs.writeFileSync(out, gzipSync(JSON.stringify({ version, cases }), { level: 9 }))
}
