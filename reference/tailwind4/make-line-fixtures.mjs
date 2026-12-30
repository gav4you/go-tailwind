// Records how eslint-plugin-better-tailwindcss breaks long lists of class names into lines, with
// its option preferSingleLine, in HTML, Vue, Svelte, JSX and CSS with random lists.
// go4wind sort -wrap has the same form.
//
// ESLint is not in package.json, because only this script needs it:
//   cd reference/tailwind4 && npm ci && npm install --no-save --ignore-scripts eslint@10.17.0 \
//     @eslint/css@2.0.1 eslint-plugin-better-tailwindcss@4.12.0 @html-eslint/parser@0.70.0 svelte@5.63.1 \
//     svelte-eslint-parser@1.13.0 vue-eslint-parser@10.5.1 tailwind-csstree@0.4.4
//   node make-line-fixtures.mjs
// Writes ../../testdata/class-order/lines.json.gz:
//   {plugin, stylesheets, files: [{name, stylesheet, wrap, input, output}]}
// With a seed and a number after it, it takes that many files of each kind, and writes
// lines-SEED.json.gz for GO4WIND_LINES=lines-SEED.json.gz go test ./go4wind -run TestSortWrapAsESLint
import fs from 'node:fs'
import path from 'node:path'
import { gzipSync } from 'node:zlib'
import css from '@eslint/css'
import * as html from '@html-eslint/parser'
import { ESLint } from 'eslint'
import plugin from 'eslint-plugin-better-tailwindcss'
import * as svelte from 'svelte-eslint-parser'
import { tailwind4 } from 'tailwind-csstree'
import * as vue from 'vue-eslint-parser'
import { random } from '../fuzz/random.mjs'

const [seed = 0, count = 8] = process.argv.slice(2).map(Number)
const here = import.meta.dirname
const version = JSON.parse(fs.readFileSync(path.join(here, 'node_modules/eslint-plugin-better-tailwindcss/package.json'), 'utf8')).version

const STYLESHEETS = [
  '@import "tailwindcss";\n@utility btn {\n  padding: 1px;\n}\n',
  '@import "tailwindcss" prefix(tw);\n@utility btn {\n  padding: 1px;\n}\n',
]
const dir = fs.mkdtempSync(path.join(here, 'node_modules', '.wrap-'))
STYLESHEETS.forEach((text, i) => fs.writeFileSync(path.join(dir, i + '.css'), text))
process.on('exit', () => fs.rmSync(dir, { recursive: true }))

const NAMES = `p-4 px-2 pt-1 p-[3px] btn m-4 -mx-2 mt-auto flex grid hidden block text-sm text-[13px] leading-6 text-red-500 text-black/50
bg-white bg-red-500/20 bg-[url(a:b.png)] w-full w-[calc(100%-1px)] h-screen rounded-lg border border-t-4 border-gray-200 font-bold items-center
justify-between gap-4 absolute z-10 opacity-50 transition-colors duration-200 underline uppercase tracking-wide cursor-pointer overflow-hidden
shadow-lg space-x-4 grid-cols-[1fr_2fr] [mask-type:luminance] [--gap:4px]`.trim().split(/\s+/)
const UNKNOWN = ['js-open', 'custom-name', 'card', 'group', 'peer/a']
const VARIANTS = ['', '', '', '', '', '', '', 'sm:', 'lg:', 'hover:', 'focus:', 'dark:', 'sm:hover:', 'group-hover:', 'dark:md:', '[&>p]:', '[&:hover]:', 'data-[open]:', 'peer-checked/a:',
  'before:', 'supports-[display:grid]:', 'nope:']

function lists(r, prefix) {
  const names = (known) => {
    const all = new Set()
    for (const variant of r.list(2, r.pick([4, 9, 20]), () => r.pick(VARIANTS))) {
      all.add(!known && r.chance(0.1) ? r.pick(UNKNOWN) : prefix + (known && variant === 'nope:' ? '' : variant) + r.pick(NAMES))
    }
    const mixed = []
    for (const name of all.add(prefix + 'italic').add(prefix + 'mb-1')) mixed.splice(r.upTo(mixed.length), 0, name)
    return mixed
  }
  const spaced = (all) => all.map((name, i) => (i ? r.pick([' ', ' ', ' ', ' ', '  ', '\n', '\n    ', '\n\t']) : '') + name).join('')
  return {
    ...r,
    L: () => r.pick(['', '', '', ' ', '\n  ']) + spaced(names(false)) + r.pick(['', '', '', ' ', '\n']),
    A: () => spaced(names(true)),
  }
}

// → is one level.
const FILES = {
  'a.html': ({ L, pick }) => `<!doctype html>
<html lang="en" class="${L()}">
<body class='${L()}'>
→<div id="a" class="${L()}" data-x="1"><p class="${L()}">text</p></div>
→<div
→→class="${L()}"
→>
→→<section>
→→→<p>${pick(['A', 'A longer', 'One that is longer still, for a'])} text and <b class="${L()}">more</b></p>
→→</section>
→→<input type="text" title="a" class="${L()}" disabled>
→</div>
</body>
</html>
`,
  'a.vue': ({ L }) => `<template>
→<div class="${L()}">
→→<p id="a" class="${L()}">x</p>
→→<p
→→→class="${L()}"
→→/>
→</div>
</template>
`,
  'a.svelte': ({ L }) => `<div class="${L()}">
→<p id="a" class="${L()}">x</p>
→{#if open}
→→<p class="${L()}">x</p>
→{/if}
</div>
`,
  'a.jsx': ({ L }) => `export function Card() {
→return (
→→<div className="${L()}">
→→→<p id="a" className="${L()}">x</p>
→→→<p
→→→→className={\`${L()}\`}
→→→/>
→→</div>
→)
}
`,
  'a.css': ({ A }) => `.a {
→@apply ${A()};
→color: red;
→&:hover {
→→@apply ${A()};
→}
}
@media (width > 1px) {
→.b {
→→@apply ${A()};
→}
}
`,
}

const languages = {
  '.html': { languageOptions: { parser: html } },
  '.vue': { languageOptions: { parser: vue } },
  '.svelte': { languageOptions: { parser: svelte } },
  '.jsx': { languageOptions: { parserOptions: { ecmaFeatures: { jsx: true } } } },
  '.css': { plugins: { css }, language: 'css/css', languageOptions: { customSyntax: tailwind4, tolerant: true } },
}

async function fixed({ name, stylesheet, wrap, input }, indent) {
  const by = (rules) => {
    const config = {
      files: ['**/*' + path.extname(name)],
      settings: { 'better-tailwindcss': { entryPoint: path.join(dir, stylesheet + '.css'), cwd: here } },
      ...languages[path.extname(name)],
    }
    config.plugins = { ...config.plugins, 'better-tailwindcss': plugin }
    config.rules = Object.fromEntries(Object.entries(rules).map(([rule, options]) => ['better-tailwindcss/' + rule, ['error', options]]))
    return new ESLint({ cwd: dir, fix: true, overrideConfigFile: true, overrideConfig: [config] })
  }
  // The first two rules and the last one never agree on an @apply, so they come one after the other
  const first = by({ 'enforce-consistent-class-order': { order: 'official' }, 'no-unnecessary-whitespace': { allowMultiline: true } })
  const then = by({ 'enforce-consistent-line-wrapping': { printWidth: wrap, preferSingleLine: true, indent: indent === '\t' ? 'tab' : indent.length, tabWidth: 4 } })
  let text = input
  for (const eslint of [first, then]) {
    for (let i = 0, last; text !== last; i++) {
      if (i > 5) throw new Error('no end: ' + text)
      const [result] = await eslint.lintText((last = text), { filePath: path.join(dir, name) })
      const wrong = result.messages.filter((m) => m.fatal || !m.ruleId)
      if (wrong.length) throw new Error(name + ': ' + JSON.stringify(wrong) + '\n' + text)
      text = result.output ?? text
    }
  }
  return text
}

// Whether a list is on lines that has about as many characters on one as are allowed. In some
// languages the plugin counts one more, and it leaves a space after @apply.
const isClose = ({ output, wrap }) =>
  [...output.matchAll(/^(.*(?:class(?:Name)?=["'`{]+|@apply)) ?\n(?=([^"'`;]+))/gm)].some(
    ([, before, names]) => Math.abs(before.replaceAll('\t', '    ').length + names.trim().replace(/\s+/g, ' ').length + 1 - wrap) < 2,
  )

const files = []
const r = random(seed)
for (const [name, template] of Object.entries(FILES)) {
  for (let i = 0; i < count; ) {
    const stylesheet = r.chance(0.3) ? 1 : 0
    const indent = r.pick(['\t', '  ', '    '])
    const file = { name, stylesheet, wrap: r.pick([40, 60, 80, 80, 100, 120]) }
    file.input = template(lists(r, stylesheet ? 'tw:' : '')).replaceAll('→', indent)
    file.output = await fixed(file, indent)
    if (isClose(file)) continue
    files.push(file)
    i++
  }
}
const packed = gzipSync(JSON.stringify({ plugin: version, stylesheets: STYLESHEETS, files }, null, 1), { level: 9 })
packed[9] = 0xff // the system that packed it: none
const out = path.join(here, seed ? `lines-${seed}.json.gz` : '../../testdata/class-order/lines.json.gz')
fs.writeFileSync(out, packed)
console.log(files.length, 'files')
process.exit(0)
