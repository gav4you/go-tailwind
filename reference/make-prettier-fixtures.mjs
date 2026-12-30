// Records what Prettier does to files with its plugin for Tailwind, which puts class names in
// order: HTML, Vue, Angular, Handlebars, JavaScript, TypeScript, CSS, SCSS and Less, with
// random lists of class names, for Tailwind 3 and 4. go4wind sort does the same, and it reads
// more kinds of files.
//
// Run: cd reference && npm ci && npm ci --prefix tailwind4 && node make-prettier-fixtures.mjs
// Writes ../testdata/class-order/files.json.gz:
//   {plugin, prettier, config, stylesheet, files: [{version, name, input, output}]}
//   Prettier made input without the plugin, and output from input with it. So they differ in
//   class names only.
// For other files, as many of each kind as the first number says:
//   node make-prettier-fixtures.mjs 100 7 /tmp/files.json.gz
//   GO4WIND_SORTED=/tmp/files.json.gz go test ./go4wind -run TestSortPrettier
import fs from 'node:fs'
import path from 'node:path'
import { gzipSync } from 'node:zlib'
import prettier from 'prettier'
import * as plugin from 'prettier-plugin-tailwindcss'
import { random } from './fuzz/random.mjs'

const here = import.meta.dirname
const [count = 3, seed = 0] = process.argv.slice(2, 4).map(Number)
const to = process.argv[4] ?? path.join(here, '../testdata/class-order/files.json.gz')
const versionOf = (name) => JSON.parse(fs.readFileSync(path.join(here, 'node_modules', name, 'package.json'), 'utf8')).version

const CONFIG = `module.exports = {
  content: [],
  theme: { extend: { colors: { brand: '#123456' } } },
  plugins: [({ addComponents }) => addComponents({ '.btn': { padding: '1px' }, '.card': { margin: '1px' } })],
}
`
const STYLESHEET = `@import "tailwindcss";
@theme {
  --color-brand: #123456;
}
@utility btn {
  padding: 1px;
}
@layer components {
  .card {
    margin: 1px;
  }
}
`

// Names of one line are for the same, so that a list has only one of them for each variant:
// functions such as twMerge go by the order of the others
const GROUPS = `
p-4 px-2 pt-1 p-[3px] btn
m-4 -mx-2 mt-auto card
flex grid hidden block inline-flex
text-sm text-lg text-[13px] leading-6 leading-none
text-brand text-red-500 text-black/50 text-[#abc]
bg-brand bg-white bg-red-500/20 bg-[url(a.png)]
w-full w-1/2 w-[calc(100%-1px)]
h-4 h-screen
rounded rounded-lg rounded-t-md
border border-2 border-t-4
border-brand border-gray-200
font-bold font-medium
items-center items-start
justify-between justify-end
gap-4 gap-x-2
absolute relative sticky
z-10 z-[5]
opacity-50 opacity-0
transition transition-colors
duration-200 duration-300
underline line-through
uppercase lowercase
tracking-wide tracking-tight
cursor-pointer cursor-default
overflow-hidden overflow-x-auto
shadow shadow-lg
space-x-4 divide-x
grid-cols-2 grid-cols-[1fr_2fr]
[mask-type:luminance]
[--gap:4px]
js-open
custom-name
group
peer/a
prose
`.trim().split('\n').map((line) => line.split(' '))
const VARIANTS = ['', '', '', '', '', '', 'sm:', 'lg:', 'hover:', 'focus:', 'dark:', 'sm:hover:', 'group-hover:', 'dark:md:', '[&>p]:', 'data-[open]:', 'peer-checked/a:', 'first:', 'before:', 'nope:']

const UNKNOWN = /nope|js-open|custom|group$|peer\/a$|prose|^\.{3}$|…/

function lists(r, version) {
  const isTailwinds = (name) => !UNKNOWN.test(name) && !(version === 4 && name.endsWith('card')) // a class in @layer components is no utility there
  const list = (min, max) => {
    const taken = new Set()
    const names = []
    for (const at of r.list(min, max, () => r.upTo(GROUPS.length - 1))) {
      const variant = r.pick(VARIANTS)
      const name = variant + r.pick(GROUPS[at])
      if (!taken.has(variant + at)) names.push(name)
      taken.add(variant + at)
    }
    return names
  }
  const spaced = (names) => names.map((name, i) => (i ? r.pick([' ', ' ', ' ', '  ']) : '') + name).join('')
  const some = (isInCode) => {
    const names = list(1, 9)
    if (r.chance(0.1) && !(isInCode && names.length === 1)) names.push(r.pick(names)) // twice, but Prettier takes the quotes off a key that is left with one name
    if (r.chance(0.04)) names.splice(r.upTo(names.length), 0, r.pick(['...', '…']))
    // go4wind leaves a list without one of Tailwind's names alone, and in code also words that could be a sentence
    const isClear = !isInCode || names.every(isTailwinds) || names.some((name) => isTailwinds(name) && /[-:/[]/.test(name))
    if (!isClear || !names.some(isTailwinds)) names.push('mt-1')
    return spaced(names)
  }
  return {
    ...r,
    /** The value of an attribute. */
    L: () => (r.chance(0.1) ? ' ' : '') + some() + (r.chance(0.1) ? ' ' : ''),
    /** Names for between quotes in code. There go4wind leaves space at the start and the end. */
    S: () => some(true),
    /** Those for @apply. */
    A: () => spaced(list(1, 7).filter((name) => !UNKNOWN.test(name)).concat('italic')),
  }
}

const html = ({ L, A }) => `<!doctype html>
<html class="${L()}">
<head><title>flex p-4 text-sm</title>
<style>
.a { @apply ${A()}; }
</style>
</head>
<body class='${L()}'>
<div id="a" class="${L()}" data-x="1"><p class="${L()}">p-4 flex text</p></div>
<svg class="${L()}" viewBox="0 0 1 1"><path class="${L()}" d="M0 0"/></svg>
<input type="text" class="${L()}" disabled>
<a href="#" title="a" CLASS="${L()}">x</a>
<my-element class="${L()}"></my-element>
</body></html>`

const vue = ({ L, S, A }) => `<script setup lang="ts">
import { ref } from "vue"
const open = ref(false)
</script>

<template>
  <div class="${L()}" :class="{ '${S()}': open, '${S()}': !open }">
    <p :class="['${S()}', open ? '${S()}' : '${S()}']">x</p>
    <p :class="'${S()}'" /><p :class="\`${S()} \${open} ${S()}\`" />
    <p v-bind:class="open && '${S()}'" /><p :class="[open && \`${S()}\`, { '${S()}': open }]" />
    <MyCard class="${L()}" @click="open = !open" />
  </div>
</template>

<style scoped>
.a { @apply ${A()}; }
</style>`

const angular = ({ L, S }) => `<section class="${L()}" [ngClass]="{ '${S()}': open, '${S()}': !open }">
<p [ngClass]="'${S()}'" (click)="open = !open">x</p>
<p [ngClass]="['${S()}', '${S()}']"></p>
<p [ngClass]="open ? '${S()}' : '${S()}'"></p>
<app-card class="${L()}"></app-card>
</section>`

const handlebars = ({ L, S }) => `<div class="${L()}">
<p class="${S()} {{if this.open "a" "b"}} ${S()}">{{this.text}}</p>
<p class="{{this.size}} ${S()} x-{{this.size}} ${S()}"></p>
<MyCard @open={{true}} class="${L()}" />
</div>`

const jsx = (typed) => ({ L, S }) => `import { cn, cva } from "./cn"
const text = "flex is a word"
const button = cva("${S()}", { variants: { size: { sm: "${S()}", lg: "${S()}" } } })
export function Card({ open, className }${typed ? ': { open: boolean; className?: string }' : ''}) {
  return (
    <div className="${S()}">
      <p className={"${S()}"}>flex p-4 text</p>
      <p className={open ? "${S()}" : '${S()}'} />
      <p className={open && "${S()}"} />
      <p className={\`${S()}\`} />
      <p className={\`${S()} \${open ? "${S()}" : ""} ${S()}\`} />
      <p className={["${S()}", open && "${S()}"].join(" ")} />
      <p className={cn("${S()}", open ? "${S()}" : "${S()}", { "${S()}": open }, className)} />
      <Card className="${S()}" open />
      <p class="${L()}" />
    </div>
  )
}`

const css = (more) => ({ A, L }) => `@tailwind utilities;
.a { @apply ${A()}; color: red }
.b { @apply ${A()} !important; }
@media (min-width: 1px) { .c:hover, .d { @apply ${A()} } }
@layer components {
  .e { @apply ${A()}; @apply ${A()}; }
}
/* .f { @apply p-4 flex } */
.g::before { content: "p-4 flex"; @apply
  ${A()}; }
${more?.({ A, L }) ?? ''}`
const scss = ({ A }) => `$size: 4px;
.h { &:hover { @apply ${A()}; } .i & { @apply ${A()} #{!important}; } }
// .j { @apply p-4 flex; }
@mixin k($a) { @apply ${A()}; width: $a }`
const less = ({ A }) => `@size: 4px;
.h { &:hover { @apply ${A()}; } }
// .j { @apply p-4 flex; }
.k(@a) { @apply ${A()}; width: @a }`

const KINDS = {
  'a.html': html,
  'a.vue': vue,
  'a.component.html': angular,
  'a.hbs': handlebars,
  'a.jsx': jsx(false),
  'a.tsx': jsx(true),
  'a.css': css(),
  'a.scss': css(scss),
  'a.less': css(less),
}

const functions = ['cn', 'cva']
const files = []
for (const version of [3, 4]) {
  const dir = fs.mkdtempSync(path.join(here, version === 4 ? 'tailwind4' : '.', 'prettier-'))
  const setting = version === 4 ? { tailwindStylesheet: path.join(dir, 'main.css') } : { tailwindConfig: path.join(dir, 'tailwind.config.cjs') }
  fs.writeFileSync(path.join(dir, 'main.css'), STYLESHEET)
  fs.writeFileSync(path.join(dir, 'tailwind.config.cjs'), CONFIG)
  try {
    for (const [at, [name, make]] of Object.entries(KINDS).entries()) {
      for (let i = 0; i < count; i++) {
        const options = { filepath: path.join(dir, name), printWidth: 1e4, ...(name === 'a.component.html' && { parser: 'angular' }) }
        const text = make(lists(random(seed, version * 1e6 + at * 1e5 + i), version))
        const input = await prettier.format(await prettier.format(text, options), options)
        const output = await prettier.format(input, { ...options, ...setting, plugins: [plugin], tailwindFunctions: functions })
        files.push({ version, name, input, output })
      }
    }
  } finally {
    fs.rmSync(dir, { recursive: true })
  }
}

const packed = gzipSync(
  JSON.stringify({ plugin: versionOf('prettier-plugin-tailwindcss'), prettier: versionOf('prettier'), config: CONFIG, stylesheet: STYLESHEET, files }),
  { level: 9 },
)
packed[9] = 0xff // the system it was made on, which is not part of the data
fs.mkdirSync(path.dirname(to), { recursive: true })
fs.writeFileSync(to, packed)
console.log(files.length, 'files,', files.filter((f) => f.input !== f.output).length, 'change,', packed.length, 'bytes')
