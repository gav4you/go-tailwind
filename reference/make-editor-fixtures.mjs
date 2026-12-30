// Records what Tailwind's own language server for editors answers for some files: suggestions,
// the CSS under the mouse, colors, problems and their repairs, links and code lenses, for
// Tailwind 3 and 4. go4wind lsp answers the same, and more.
//
// Run: cd reference && npm ci && npm ci --prefix tailwind4 && node make-editor-fixtures.mjs
// Writes ../testdata/editors.json.gz:
//   {server, projects: [{name, version, settings, files, saved, answers, classes, variants}]}
//   In a file, ¦ is a place where suggestions were asked for. The server doesn't see it.
//   answers has for each file: problems, hovers, colors, links, lenses, repairs, suggestions.
//   classes are all that are suggested for a class attribute, [name, color, detail, CSS].
// With a number it writes only one in so many classes, 1 for all of them. The committed file
// has one in 20.
import { spawn } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import { pathToFileURL } from 'node:url'
import { gzipSync } from 'node:zlib'

const [step = 20, only] = process.argv.slice(2)
const here = import.meta.dirname
const MARK = '¦'

const SETTINGS = {
  classAttributes: ['class', 'className', 'ngClass', 'class:list', '.*ClassName', 'enter-from'],
  classFunctions: ['clsx', 'cva', 'tw', 'styles', '[a-z]+\\.look'],
  includeLanguages: { templ: 'html' },
  experimental: { classRegex: ['Class\\("([^"]*)"'] },
}

// The pages are the same for both versions, but for what is written in another way
const pages = (v) => ({
  'page.html': `<!DOCTYPE html>
<html>
<body class="bg-white p-4 p-6 hover:p-2">
  <p class="text-brand bg-brand/20 md:hover:underline w-[17px] w-[16px] btn"></p>
  <p class='${MARK}'></p>
  <p class="flex ${MARK}"></p>
  <p class="flex hover:${MARK}"></p>
  <p class="bg-red-500/${MARK}"></p>
  <p class="p-${MARK}4 no-such-class js-open"></p>
  <p class="${v === 4 ? `p-4!${MARK}` : `!p-4${MARK}`}"></p>
  <p title="p-4 ${MARK}"></p>
  <p class="text-[#abcdef] bg-[url(a.png)] from-red-500 via-transparent to-black/50 text-current"></p>
  <p class="group peer/a group-hover:block peer-checked/a:flex dark:bg-black sm:p-1 sm:p-2 md:p-1"></p>
  <p class="text-sm/6 leading-6 text-lg font-bold font-[600] shadow shadow-lg shadow-red-500/50"></p>
  <p class="border border-t-2 border-red-500 ring-2 ring-offset-2 divide-x space-x-4 rounded-lg"></p>
  <p class="
    mt-4
    mt-8
    hidden block
  "></p>
  <!-- <p class="p-4 p-6"></p> -->
  <a class="absolute inset-0 -mt-4 translate-x-1/2 rotate-45 animate-spin transition duration-300"></a>
  <a class="grid grid-cols-3 gap-[10px] col-span-2 aspect-video line-clamp-3 truncate"></a>
  <a class="[mask-type:luminance] [--gap:4px] before:content-['a'] [&>p]:p-4 supports-[display:grid]:grid"></a>
  <a class="container mx-auto max-w-screen-md sr-only"></a>
</body>
<style>
  .in-page { @apply p-4 ${MARK}; color: theme(colors.red.500); }
</style>
<script>
  const x = '<p class="p-4 p-8">'
  clsx('p-4 ${MARK}', { 'm-4': true })
</script>
</html>
`,
  'page.tsx': `import { clsx } from 'clsx'

export function Page({ open, className }: { open: boolean; className: string }) {
  return (
    <div className="p-4 p-6">
      <p className={\`flex \${open ? 'block' : 'hidden'} text-red-500\`} />
      <p className={open ? 'bg-brand ${MARK}' : 'bg-white'} />
      <p className={clsx('m-4 m-6', open && 'underline', { 'text-sm': open })} />
      <p className={cva('text-lg', { variants: { size: { small: 'p-1 p-2' } } })} />
      <p className={'w-[16px]'} title="p-4 p-6" />
      <p className={tw\`border-2 border-brand\`} />
      {/* <p className="p-4 p-6" /> */}
      <p title={styles('p-1 p-2', { 'text-sm': open }) + ui.look('m-1 m-2') + look('m-3 m-5')} />
      <Card titleClassName="p-3 p-5" title-class="m-3 m-5" />
    </div>
  )
}
`,
  'page.vue': `<template>
  <p class="p-4 p-6" :class="{ 'text-brand': open, 'text-red-500': !open }"></p>
  <p :class="['m-1', open ? 'm-2 ${MARK}' : 'm-3']"></p>
  <p enter-from="p-1 p-2" :enter-from="open ? 'm-1 m-2' : 'text-brand'"></p>
</template>
<style lang="postcss" scoped>
.a { @apply p-4 text-brand; }
</style>
`,
  'page.svelte': `<script>let open = true</script>
<p class="p-4 {open ? 'text-brand' : 'text-red-500'} p-6" class:underline={open}></p>
<p class="${MARK}"></p>
`,
  'page.templ': `package main

templ page(open bool) {
	<p class="p-4 p-6"></p>
	<p class={ "text-brand", templ.KV("text-red-500", open) }></p>
	<p class="${MARK}"></p>
}
`,
  'page.go': `package main

var page = P(Class("p-4 p-6 text-brand ${MARK}"), Text("p-4"))
`,
})

// These two are for a page and for a stylesheet with @reference, but in projects of their own:
// Tailwind's server answers for a page with any stylesheet that it finds.
const PREFIXED = {
  'input.css': `@import "tailwindcss" prefix(tw) important;
@theme {
  --color-brand: #3f3cbb;
}
@utility btn {
  padding: 1rem;
}
`,
}

const CONFIGURED = {
  'input.css': `@import "tailwindcss";
@config "./tailwind.config.js";
@plugin "./plugin.js";
`,
  'tailwind.config.js': `module.exports = {
  theme: {
    extend: {
      colors: { brand: { DEFAULT: '#3f3cbb', light: 'rgb(200 200 255)' }, plain: 'red' },
      spacing: { gutter: '1.5rem' },
      screens: { '3xl': '120rem' },
    },
  },
}
`,
  'plugin.js': `module.exports = function ({ addUtilities, addComponents, addVariant, matchUtilities, matchVariant, theme }) {
  addUtilities({ '.from-plugin': { color: theme('colors.brand.DEFAULT'), padding: '4px' } })
  addComponents({ '.card': { margin: '1px', '&:hover': { margin: '2px' }, '@media print': { margin: '0' } } })
  addVariant('hocus', ['&:hover', '&:focus'])
  matchUtilities({ tint: (value) => ({ backgroundColor: value }) }, { values: theme('colors'), type: 'color' })
  matchVariant('nth', (value) => \`&:nth-child(\${value})\`, { values: { 1: '1', 2: '2' } })
}
`,
}

// saved has what is on the disk where that is not what is open in the editor, because
// Tailwind's server passes over a project with mistakes in its stylesheets
const PROJECTS = [
  {
    name: 'theme',
    version: 4,
    files: {
      'input.css': `@import "tailwindcss";

@source "./other";
@source not "./vendor";
@source "./a/{b,c}/*.html";
@source inline("{hover:,}underline");
@source inline("{red,green,blue}-{50,{100..900..100},950}");
@source not inline("hidden-one");
@source not inline("sr-only");

@theme {
  --color-brand: #3f3cbb;
  --color-soft: oklch(0.8 0.1 280 / 50%);
  --color-own: var(--color-brand);
  --breakpoint-3xl: 120rem;
  --spacing-gutter: 1.5rem;
  --text-huge: 6rem;
  --text-huge--line-height: 1.1;
  --animate-wiggle: wiggle 1s ease-in-out infinite;
  @keyframes wiggle {
    50% { transform: rotate(3deg); }
  }
}

@theme inline {
  --color-inline: var(--color-brand);
}

@utility tab-* {
  tab-size: --value(integer);
}

@utility content-auto {
  content-visibility: auto;
}

@utility pair-* {
  margin: --value(--spacing-*);
  line-height: --modifier(--leading-*, integer);
}

@custom-variant theme-dark (&:where([data-theme="dark"], [data-theme="dark"] *));
@custom-variant any-hover {
  @media (any-hover: hover) {
    &:hover {
      @slot;
    }
  }
}

@layer components {
  .btn {
    @apply rounded px-4 py-2 font-bold;
  }
}
.card {
  @apply p-4 text-brand hover:text-red-500;
}
`,
      ...pages(4),
    },
    open: ['input.css', 'page.html', 'page.tsx', 'page.vue', 'page.svelte', 'page.templ', 'page.go'],
  },
  {
    name: 'sheets',
    version: 4,
    files: {
      'input.css': `@import "tailwindcss";
@theme {
  --color-brand: #3f3cbb;
}
`,
      'part.css': `@reference "./input.css";

.a {
  @apply p-4 no-such-class;
  @apply p-4 p-6;
  color: theme(colors.red.500);
  color: theme(colors.red.555);
  color: theme(--color-brand);
  color: --theme(--color-red-500);
  color: --theme(--color-red-501);
  color: var(--color-brand);
  color: var(--color-nothing);
  padding: --spacing(4);
  background: --alpha(var(--color-brand) / 50%);
  margin: theme(spacing.4);
  width: theme(width.screen);
  height: theme(${MARK});
  width: --theme(${MARK});
  width: var(--${MARK});
  @variant dark {
    color: red;
  }
  @variant ${MARK}
}
@media (width >= theme(--breakpoint-md)) {
  .b { @apply ${MARK} }
}
@${MARK}
.c {
  @${MARK}
}
@utility own-* {
  color: --value(${MARK});
  color: ${MARK}
}
@layer ${MARK}
@theme {
  --${MARK}
}
@theme ${MARK}
`,
      'wrong.css': `@import "tailwindcss" source(nothing);
@import "tailwindcss" source();
@import "tailwindcss" theme(static);
@tailwind base;
@tailwind components;
@tailwind utilities;
@tailwind utility;
@variant old (&:hover);
@source none;
@source ./a;
@source "C:\\\\a";
@source;
@screen md {
  .a { color: red; }
}
@screen nothing {
  .a { color: red; }
}
@config "./tailwind.config.js";
@plugin "./plugin.js";
@source "./a/b";
@config "./${MARK}";
@source "./${MARK}";
@plugin "./sub/${MARK}";
`,
      'plugin.js': `module.exports = function () {}\n`,
      'sub/plugin.js': `module.exports = function () {}\n`,
      'sub/page.html': `<p class="p-4"></p>\n`,
    },
    saved: { 'part.css': '@reference "./input.css";\n', 'wrong.css': '@reference "./input.css";\n' },
    open: ['part.css', 'wrong.css'],
  },
  {
    name: 'prefix',
    version: 4,
    files: {
      ...PREFIXED,
      'page.html': `<p class="tw:p-4 tw:p-6 p-4 tw:hover:text-brand tw:btn"></p>
<p class="${MARK}"></p>
<p class="tw:${MARK}"></p>
<p class="tw:hover:${MARK}"></p>
<p class="hover:${MARK}"></p>
<p class="tw:bg-brand/${MARK}"></p>
`,
    },
    open: ['page.html'],
  },
  {
    name: 'prefix-sheet',
    version: 4,
    files: {
      ...PREFIXED,
      'part.css': `@reference "./input.css";
.a {
  @apply tw:p-4 tw:text-brand;
  color: var(--tw-color-brand);
  color: theme(--color-brand);
}
`,
    },
    saved: { 'part.css': '@reference "./input.css";\n' },
    open: ['part.css'],
  },
  {
    name: 'config',
    version: 4,
    files: {
      ...CONFIGURED,
      'page.html': `<p class="text-brand text-brand-light p-gutter 3xl:p-4 from-plugin card hocus:p-4 tint-brand nth-2:p-4"></p>
<p class="${MARK}"></p>
<p class="nth-${MARK}"></p>
`,
    },
    open: ['page.html'],
  },
  {
    name: 'config-sheet',
    version: 4,
    files: {
      ...CONFIGURED,
      'part.css': `@reference "./input.css";
.a {
  color: theme(colors.brand.light);
  color: theme(colors.brand);
  color: theme(colors.brand.lite);
  margin: theme(spacing.gutter);
  @apply card from-plugin;
}
`,
    },
    saved: { 'part.css': '@reference "./input.css";\n' },
    open: ['part.css'],
  },
  {
    name: 'three',
    version: 3,
    files: {
      'tailwind.config.js': `module.exports = {
  content: ['./*.{html,tsx,vue,svelte,templ,go}'],
  darkMode: 'class',
  blocklist: ['blocked', 'hover:sr-only'],
  theme: {
    extend: {
      colors: { brand: { DEFAULT: '#3f3cbb', light: 'rgb(200 200 255 / 0.5)' }, plain: 'red', from: ({ opacityValue }) => \`rgb(1 2 3 / \${opacityValue})\` },
      spacing: { gutter: '1.5rem', 'a.b': '3px' },
      screens: { '3xl': '120rem', tall: { raw: '(min-height: 800px)' }, between: { min: '100px', max: '200px' } },
      animation: { wiggle: 'wiggle 1s ease-in-out infinite' },
      keyframes: { wiggle: { '50%': { transform: 'rotate(3deg)' } } },
    },
  },
  plugins: [
    function ({ addUtilities, addComponents, addVariant, matchUtilities, matchVariant, theme }) {
      addUtilities({ '.content-auto': { 'content-visibility': 'auto' } })
      addComponents({ '.card': { margin: '1px', '&:hover': { margin: '2px' }, '@media print': { margin: '0' } } })
      addVariant('hocus', ['&:hover', '&:focus'])
      addVariant('theme-dark', '&:where([data-theme="dark"] *)')
      matchUtilities({ tab: (value) => ({ tabSize: value }) }, { values: { 1: '1', 2: '2' } })
      matchVariant('nth', (value) => \`&:nth-child(\${value})\`, { values: { 1: '1', 2: '2' } })
    },
  ],
}
`,
      'input.css': `@tailwind base;
@tailwind components;
@tailwind utilities;

@layer components {
  .btn {
    @apply rounded px-4 py-2 font-bold;
  }
}
.card-2 {
  @apply p-4 text-brand hover:text-red-500;
}
`,
      'part.css': `.a {
  @apply p-4 no-such-class;
  @apply p-4 p-6;
  color: theme(colors.red.500);
  color: theme('colors.red.555');
  color: theme('colors.brand.light');
  color: theme('colors.brand');
  color: theme('colors.brnd');
  color: theme(colors);
  color: config('theme.colors.brand.light');
  color: config('content');
  margin: theme(spacing.4);
  margin: theme('spacing[1.5]');
  margin: theme('spacing.1.5');
  margin: theme('spacing[a.b]');
  width: theme(width.screen);
  height: theme(${MARK});
  height: theme('colors.${MARK}');
  height: theme('colors.red.${MARK}');
  height: theme('spacing.${MARK}');
  height: config('${MARK}');
}
@media screen(md) {
  .b { @apply ${MARK} }
}
@${MARK}
.c {
  @${MARK}
}
@layer ${MARK}
@tailwind ${MARK}
@screen ${MARK}
`,
      'wrong.css': `@tailwind preflight;
@tailwind component;
@tailwind variants;
@tailwind screens;
@tailwind utilities;
@variants hover, nothing {
  .a { color: red; }
}
@responsive {
  .a { color: red; }
}
@screen md {
  .a { color: red; }
}
@screen medium {
  .a { color: red; }
}
@config "./tailwind.config.js";
@config "./${MARK}";
`,
      ...pages(3),
    },
    saved: { 'part.css': '', 'wrong.css': '' },
    open: ['input.css', 'part.css', 'wrong.css', 'page.html', 'page.tsx', 'page.vue', 'page.svelte', 'page.templ', 'page.go'],
  },
  {
    name: 'three-prefix',
    version: 3,
    files: {
      'tailwind.config.js': `module.exports = {
  content: ['./*.html'],
  prefix: 'tw-',
  separator: '_',
  important: '#app',
}
`,
      'input.css': `@tailwind base;
@tailwind components;
@tailwind utilities;
`,
      'page.html': `<p class="tw-p-4 tw-p-6 p-4 hover_tw-text-red-500 -tw-mt-4 md_tw-container"></p>
<p class="${MARK}"></p>
<p class="hover_${MARK}"></p>
<p class="tw-bg-red-500/${MARK}"></p>
`,
    },
    open: ['page.html'],
  },
]

const LANGUAGES = {
  '.html': 'html',
  '.css': 'css',
  '.templ': 'templ',
  '.go': 'go',
  '.tsx': 'typescriptreact',
  '.vue': 'vue',
  '.svelte': 'svelte',
}

const CAPABILITIES = {
  workspace: { configuration: true, workspaceFolders: true, didChangeConfiguration: { dynamicRegistration: true } },
  textDocument: {
    publishDiagnostics: { relatedInformation: true, tagSupport: { valueSet: [1, 2] } },
    completion: {
      completionItem: { snippetSupport: true, documentationFormat: ['markdown', 'plaintext'] },
      completionList: { itemDefaults: ['editRange', 'data'] },
    },
    codeAction: { codeActionLiteralSupport: { codeActionKind: { valueSet: ['quickfix'] } } },
    hover: { contentFormat: ['markdown', 'plaintext'] },
  },
}

class Client {
  constructor(dir, settings) {
    Object.assign(this, { dir, settings, next: 1, waiting: new Map(), problems: new Map() })
    const program = path.join(here, 'node_modules/@tailwindcss/language-server/bin/tailwindcss-language-server')
    this.child = spawn(process.execPath, [program, '--stdio'], { cwd: dir, stdio: ['pipe', 'pipe', 'inherit'] })
    let data = Buffer.alloc(0)
    this.child.stdout.on('data', (more) => {
      data = Buffer.concat([data, more])
      for (;;) {
        const end = data.indexOf('\r\n\r\n')
        if (end < 0) return
        const length = Number(/Content-Length: (\d+)/i.exec(data.subarray(0, end).toString())[1])
        if (data.length < end + 4 + length) return
        const message = JSON.parse(data.subarray(end + 4, end + 4 + length).toString())
        data = data.subarray(end + 4 + length)
        this.receive(message)
      }
    })
  }
  uri(name) {
    return pathToFileURL(path.join(this.dir, name)).href
  }
  send(message) {
    const text = JSON.stringify({ jsonrpc: '2.0', ...message })
    this.child.stdin.write(`Content-Length: ${Buffer.byteLength(text)}\r\n\r\n${text}`)
  }
  request(method, params) {
    const id = this.next++
    this.send({ id, method, params })
    return new Promise((resolve, reject) => this.waiting.set(id, { resolve, reject }))
  }
  receive(message) {
    if (message.method === undefined) {
      const { resolve, reject } = this.waiting.get(message.id)
      this.waiting.delete(message.id)
      return message.error ? reject(new Error(message.error.message)) : resolve(message.result)
    }
    if (message.method === 'textDocument/publishDiagnostics') this.problems.set(message.params.uri, message.params.diagnostics)
    if (process.env.DEBUG) console.log(message.method, JSON.stringify(message.params).slice(0, 300))
    if (message.id === undefined) return
    let result = null
    if (message.method === 'workspace/configuration') {
      const all = { editor: { tabSize: 2 }, tailwindCSS: this.settings }
      result = message.params.items.map(({ section }) => (section ? all[section] ?? null : all))
    }
    this.send({ id: message.id, result })
  }
  async start() {
    const uri = pathToFileURL(this.dir).href
    await this.request('initialize', {
      processId: process.pid,
      rootUri: uri,
      rootPath: this.dir,
      workspaceFolders: [{ uri, name: 'project' }],
      capabilities: CAPABILITIES,
    })
    this.send({ method: 'initialized', params: {} })
  }
  // open opens a file and waits for its problems
  async open(name, text) {
    const uri = this.uri(name)
    this.send({ method: 'textDocument/didOpen', params: { textDocument: { uri, languageId: LANGUAGES[path.extname(name)], version: 1, text } } })
    for (let i = 0; !this.problems.has(uri); i++) {
      if (i === 400) throw new Error(`${uri}: no answer`)
      await new Promise((resolve) => setTimeout(resolve, 50))
    }
    if (process.env.DEBUG) console.log(name, this.problems.get(uri).length)
    return { uri }
  }
  async stop() {
    await this.request('shutdown')
    this.send({ method: 'exit' })
    this.child.kill()
  }
}

// positions has where each index of a text is
function positions(text) {
  const all = []
  let line = 0
  let character = 0
  for (const c of text.split('')) {
    all.push({ line, character })
    if (c === '\n') [line, character] = [line + 1, 0]
    else character++
  }
  return [...all, { line, character }]
}

const range = (r) => [r.start.line, r.start.character, r.end.line, r.end.character]

async function record({ name, version, files, saved = {}, open }) {
  const base = version === 4 ? path.join(here, 'tailwind4') : here
  const dir = fs.mkdtempSync(path.join(base, '.editors-'))
  // Paths are written as they would be in a folder /project
  const neutral = (value) => JSON.parse(JSON.stringify(value).replaceAll(pathToFileURL(dir).href, 'file:///project').replaceAll(dir, '/project'))
  const client = new Client(dir, SETTINGS)
  try {
    for (const [file, text] of Object.entries(files)) {
      fs.mkdirSync(path.dirname(path.join(dir, file)), { recursive: true })
      fs.writeFileSync(path.join(dir, file), saved[file] ?? text.replaceAll(MARK, ''))
    }
    await client.start()
    const answers = {}
    let classes, variants
    // The names of all classes and variants, and what the server says about each class
    const suggestAll = async ({ items, itemDefaults }) => {
      variants = items.filter((item) => item.kind === 9)
      classes = []
      for (const [i, item] of items.filter((item) => item.kind !== 9).entries()) {
        if (i % step !== 0) continue
        const { detail, documentation } = await client.request('completionItem/resolve', { ...item, documentation: undefined, data: itemDefaults.data })
        classes.push([item.label, item.documentation ?? null, detail ?? null, documentation?.value ?? null])
      }
    }
    if (open.some((file) => !file.endsWith('.css'))) {
      // They are asked for in a page without classes, before all others. Once the server has
      // looked for a shorter name, it shows var(--color-x) for the colors of an @theme inline,
      // which no build does.
      const textDocument = await client.open('first.html', '<p class=""></p>')
      await suggestAll(await client.request('textDocument/completion', { textDocument, position: { line: 0, character: 10 }, context: { triggerKind: 1 } }))
    }
    for (const file of open) {
      const text = files[file].replaceAll(MARK, '')
      const at = positions(text)
      const textDocument = await client.open(file, text)
      const { uri } = textDocument
      const answer = { problems: [], repairs: [], hovers: [], colors: [], links: [], lenses: [], suggestions: [] }

      for (const problem of client.problems.get(uri)) {
        const { code, message, severity, tags, relatedInformation } = problem
        answer.problems.push({ code, message, severity, tags, range: range(problem.range), related: relatedInformation?.map((r) => [r.message, ...range(r.location.range)]) })
        const actions = await client.request('textDocument/codeAction', { textDocument, range: problem.range, context: { diagnostics: [problem] } })
        answer.repairs.push(
          actions.map(({ title, kind, edit }) => ({ title, kind, edits: Object.values(edit.changes).flatMap((edits) => edits.map((e) => [e.newText, ...range(e.range)])) }))
        )
      }
      const seen = new Set()
      for (const { index } of text.matchAll(/[^\s"'\`<>(){};=,]+/g)) {
        const hover = await client.request('textDocument/hover', { textDocument, position: at[index] })
        if (!hover || seen.has(JSON.stringify(hover.range))) continue
        seen.add(JSON.stringify(hover.range))
        answer.hovers.push({ range: range(hover.range), contents: hover.contents })
      }
      for (const { range: r, color } of await client.request('textDocument/documentColor', { textDocument })) {
        answer.colors.push([...range(r), color.red, color.green, color.blue, color.alpha])
      }
      for (const link of await client.request('textDocument/documentLink', { textDocument })) {
        answer.links.push([link.target, ...range(link.range)])
      }
      for (const lens of (await client.request('textDocument/codeLens', { textDocument })) ?? []) {
        answer.lenses.push([lens.command.title, ...range(lens.range)])
      }
      const marks = [...files[file].matchAll(new RegExp(MARK, 'g'))].map((m, i) => m.index - i)
      for (const index of marks) {
        const list = await client.request('textDocument/completion', { textDocument, position: at[index], context: { triggerKind: 1 } })
        const range_ = list?.itemDefaults?.editRange
        const items = list?.items ?? []
        const isAll = items.length > 5000
        if (isAll && !classes) await suggestAll(list)
        answer.suggestions.push({
          at: [at[index].line, at[index].character],
          incomplete: list?.isIncomplete,
          range: range_ && range(range_),
          count: items.length,
          // All classes are recorded once
          items: (isAll ? [...items.slice(0, 3), ...items.filter((item) => item.kind !== 9).slice(0, 3)] : items).map(({ data, command, ...item }) => item),
        })
      }
      answers[file] = answer
    }
    return neutral({ name, version, settings: SETTINGS, files, saved, answers, variants: variants?.map(({ data, command, ...item }) => item), classes })
  } finally {
    await client.stop().catch(() => {})
    fs.rmSync(dir, { recursive: true, force: true })
  }
}

const { version: server } = JSON.parse(fs.readFileSync(path.join(here, 'node_modules/@tailwindcss/language-server/package.json'), 'utf8'))
const projects = []
for (const project of PROJECTS) {
  if (only && !only.split(',').includes(project.name)) continue
  projects.push(await record(project))
}
const packed = gzipSync(JSON.stringify({ server, projects }), { level: 9 })
packed[9] = 0xff // the same on every system
fs.mkdirSync(path.join(here, '../testdata'), { recursive: true })
fs.writeFileSync(path.join(here, `../testdata/editors${step == 20 && !only ? '' : `-${step}`}.json.gz`), packed)
for (const { name, answers, classes } of projects) {
  console.log(name, classes?.length, Object.entries(answers).map(([file, a]) => `${file}: ${Object.values(a).map((x) => x.length)}`).join('  '))
}
