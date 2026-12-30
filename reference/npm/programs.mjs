// Runs programs that call Tailwind themselves, such as plugins for ESLint and editors, with
// Tailwind's packages and with those of go4wind in their place, and compares what they say.
//
//   go run ./tools/npm -version 1.2.0 -systems host -o /tmp/npm
//   node reference/npm/programs.mjs /tmp/npm /tmp/programs [names, or none for all]
import { spawn } from 'node:child_process'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { update } from './installed.mjs'
import { settingsFor, startRegistry } from './registry.mjs'
import { swap } from './swap.mjs'

const [packages, folder, ...names] = process.argv.slice(2)
const css = '@import "tailwindcss";\n@theme { --color-brand: #0ea5e9; }\n@utility tab-4 { tab-size: 4; }\n'
const jsx = `export default function App({ on }) {
  return (
    <main className="p-4 flex hover:underline sm:p-2 nope text-brand bg-[#fff] w-4 h-4 flex-shrink-0">
      <p className={on ? 'text-sm font-bold underline mt-2' : "md:flex block flex tab-4 mt-[4px]"}>Hi</p>
    </main>
  )
}
`
const config3 = `module.exports = { content: ['./*.jsx'], theme: { extend: { colors: { brand: '#0ea5e9' } } }, plugins: [require('tailwindcss/plugin')(({ addUtilities }) => addUtilities({ '.tab-4': { tabSize: '4' } }))] }\n`
const eslint = (plugin, rules, settings) => `import plugin from '${plugin}'
const { rules } = plugin
export default [{ files: ['**/*.jsx'], languageOptions: { parserOptions: { ecmaFeatures: { jsx: true } } }, plugins: { it: plugin }, settings: ${JSON.stringify(settings)}, rules: ${JSON.stringify(rules)} }]
`
const lint = ['eslint', '-f', 'json', 'app.jsx']

// Talks to the language server as an editor does
const editor = `import { spawn } from 'node:child_process'
import fs from 'node:fs'
import { pathToFileURL } from 'node:url'
const server = spawn('node_modules/.bin/tailwindcss-language-server', ['--stdio'], { stdio: ['pipe', 'pipe', 'inherit'] })
let last = 0, text = Buffer.alloc(0)
const waiting = new Map(), said = {}
const send = (message) => { const body = JSON.stringify({ jsonrpc: '2.0', ...message }); server.stdin.write('Content-Length: ' + Buffer.byteLength(body) + '\\r\\n\\r\\n' + body) }
const ask = (method, params) => new Promise((resolve) => { waiting.set(++last, resolve); send({ id: last, method, params }) })
server.stdout.on('data', (chunk) => {
  text = Buffer.concat([text, chunk])
  for (;;) {
    const end = text.indexOf('\\r\\n\\r\\n')
    const size = end < 0 ? 0 : Number(/Content-Length: (\\d+)/.exec(text.toString('latin1', 0, end))[1])
    if (end < 0 || text.length < end + 4 + size) return
    const message = JSON.parse(text.toString('utf8', end + 4, end + 4 + size))
    text = text.subarray(end + 4 + size)
    if (message.method === 'textDocument/publishDiagnostics') said.diagnostics = message.params.diagnostics
    if (message.id !== undefined && message.method) send({ id: message.id, result: message.method === 'workspace/configuration' ? message.params.items.map(({ section }) => (section === 'editor' ? { tabSize: 2 } : { classAttributes: ['class', 'className'], validate: true, lint: { cssConflict: 'warning', invalidApply: 'error', suggestCanonicalClasses: 'warning', usedBlocklistedClass: 'warning' }, experimental: {}, files: { exclude: [] } })) : null })
    else if (waiting.has(message.id)) waiting.get(message.id)(message.result ?? message.error)
  }
})
const uri = pathToFileURL(process.cwd()).href
await ask('initialize', { processId: process.pid, rootUri: uri, workspaceFolders: [{ uri, name: 'app' }], capabilities: { workspace: { configuration: true, workspaceFolders: true }, textDocument: { completion: { completionItem: { documentationFormat: ['markdown'] } }, hover: { contentFormat: ['markdown'] }, colorProvider: {}, publishDiagnostics: {} } }, initializationOptions: {} })
send({ method: 'initialized', params: {} })
const file = uri + '/app.jsx', code = fs.readFileSync('app.jsx', 'utf8')
send({ method: 'textDocument/didOpen', params: { textDocument: { uri: file, languageId: 'javascriptreact', version: 1, text: code } } })
const at = (word) => { const before = code.slice(0, code.indexOf(word)).split('\\n'); return { line: before.length - 1, character: before.at(-1).length + 2 } }
const where = (word) => ({ textDocument: { uri: file }, position: at(word) })
said.hover = []
for (const word of ['p-4', 'hover:underline', 'text-brand', 'tab-4', 'mt-[4px]', 'nope']) said.hover.push([word, await ask('textDocument/hover', where(word))])
const list = await ask('textDocument/completion', where('p-4'))
said.completions = (list.items ?? list).map(({ label, detail, documentation, sortText }) => [label, detail, documentation, sortText])
const some = (list.items ?? list).filter((_, i) => i % 500 === 0)
said.details = await Promise.all(some.map((item) => ask('completionItem/resolve', { ...item, data: { ...list.itemDefaults?.data, ...item.data } }).then(({ label, detail, documentation }) => [label, detail, documentation])))
said.colors = await ask('textDocument/documentColor', { textDocument: { uri: file } })
for (let i = 0; i < 50 && !said.diagnostics?.length; i++) await new Promise((done) => setTimeout(done, 100))
console.log(JSON.stringify(said, null, 1).replaceAll(uri, ''))
server.kill()
`

const TW4 = { tailwindcss: '4.3.5' }
const TW3 = { tailwindcss: '3.4.19' }
const email = `import { createElement as h } from 'react'
import { Body, Button, Head, Html, render, Tailwind, Text } from 'react-email'

const mail = h(Tailwind, { config: { theme: { extend: { colors: { brand: '#0ea5e9' } } } } }, h(Html, null, h(Head), h(Body, { className: 'bg-white p-4 sm:p-2 font-sans' }, h(Text, { className: 'text-brand mt-[4px] hover:underline md:flex text-lg/7 border border-gray-200' }, 'Hi'), h(Button, { className: 'bg-red-500/50 rounded-lg px-4 py-2 shadow-md', href: 'https://example.com' }, 'Go'))))
console.log(await render(mail, { pretty: true }))
`
// What Metro asks NativeWind for, on each system, also after a change
const native = `const fs = require('fs')
const { tailwindCli, tailwindConfig } = require('nativewind/dist/metro/tailwind')
const { cssToReactNativeRuntime } = require('react-native-css-interop/css-to-rn')

const cli = tailwindCli(() => {})
const get = (platform, onChange) => cli.getCSSForPlatform({ platform, input: './global.css', onChange })
async function main() {
  console.log(tailwindConfig(process.cwd() + '/tailwind.config.js').presets.map((preset) => Object.keys(preset)))
  for (const platform of ['ios', 'android', 'native', 'web']) {
    const css = await get(platform)
    console.log(platform, css)
    if (platform !== 'web') console.log(JSON.stringify(cssToReactNativeRuntime(css, { inlineRem: 14 }), null, 1))
  }
  await new Promise(async (resolve) => {
    await get('ios', (css) => {
      if (css.includes('.pt-7')) resolve(console.log('changed', css))
    })
    setTimeout(() => fs.writeFileSync('more.jsx', '<View className="pt-7" />'), 500)
  })
  process.exit()
}
fs.rmSync('more.jsx', { force: true })
main()
`
const programs = {
  'prettier, version 4': { needs: { ...TW4, prettier: '^3.0.0', 'prettier-plugin-tailwindcss': '*' }, files: { '.prettierrc': '{ "plugins": ["prettier-plugin-tailwindcss"], "tailwindStylesheet": "./app.css" }' }, run: ['prettier', 'app.jsx'] },
  'prettier, version 3': { needs: { ...TW3, prettier: '^3.0.0', 'prettier-plugin-tailwindcss': '*' }, files: { '.prettierrc': '{ "plugins": ["prettier-plugin-tailwindcss"] }', 'tailwind.config.js': config3 }, run: ['prettier', 'app.jsx'] },
  'better-tailwindcss, version 4': {
    needs: { ...TW4, eslint: '^10.0.0', 'eslint-plugin-better-tailwindcss': '*' }, run: lint, fails: true,
    files: { 'eslint.config.mjs': eslint('eslint-plugin-better-tailwindcss', Object.fromEntries(['enforce-canonical-classes', 'enforce-consistent-class-order', 'enforce-shorthand-classes', 'no-conflicting-classes', 'no-deprecated-classes', 'no-duplicate-classes', 'no-unknown-classes'].map((rule) => [`it/${rule}`, 'warn'])), { 'better-tailwindcss': { entryPoint: 'app.css' } }) },
  },
  'better-tailwindcss, version 3': {
    needs: { ...TW3, eslint: '^10.0.0', 'eslint-plugin-better-tailwindcss': '*' }, run: lint, fails: true,
    files: { 'tailwind.config.js': config3, 'eslint.config.mjs': eslint('eslint-plugin-better-tailwindcss', Object.fromEntries(['enforce-consistent-class-order', 'no-conflicting-classes', 'no-duplicate-classes', 'no-unknown-classes'].map((rule) => [`it/${rule}`, 'warn'])), { 'better-tailwindcss': { tailwindConfig: 'tailwind.config.js' } }) },
  },
  'eslint-plugin-tailwindcss': {
    needs: { ...TW4, eslint: '^10.0.0', 'eslint-plugin-tailwindcss': '^4.0.0' }, run: lint, fails: true,
    files: { 'eslint.config.mjs': eslint('eslint-plugin-tailwindcss', Object.fromEntries(['classnames-order', 'enforces-shorthand', 'no-contradicting-classname', 'no-custom-classname', 'no-unnecessary-arbitrary-value'].map((rule) => [`it/${rule}`, 'warn'])), { tailwindcss: { cssConfigPath: path.resolve('/DIR/app.css') } }) },
  },
  'canonical-classes': { needs: { ...TW4, eslint: '^10.0.0', 'eslint-plugin-tailwind-canonical-classes': '*' }, run: lint, fails: true, files: { 'eslint.config.mjs': eslint('eslint-plugin-tailwind-canonical-classes', { 'it/tailwind-canonical-classes': ['warn', { cssPath: '/DIR/app.css' }] }, {}) } },
  'oxlint-tailwindcss': {
    needs: { ...TW4, oxlint: '^1.0.0', 'oxlint-tailwindcss': '*' }, run: ['oxlint', '-f', 'json', 'app.jsx'], fails: true,
    files: { '.oxlintrc.json': JSON.stringify({ jsPlugins: ['oxlint-tailwindcss'], settings: { tailwindcss: { entryPoint: 'app.css' } }, rules: Object.fromEntries(['no-unknown-classes', 'enforce-canonical', 'enforce-sort-order', 'no-conflicting-classes', 'no-deprecated-classes', 'no-duplicate-classes', 'enforce-shorthand'].map((rule) => [`tailwindcss/${rule}`, 'warn'])) }) },
  },
  'language server, version 4': { needs: { ...TW4, '@tailwindcss/language-server': '*' }, files: { 'editor.mjs': editor }, run: ['node', 'editor.mjs'] },
  'language server, version 3': { needs: { ...TW3, '@tailwindcss/language-server': '*' }, files: { 'editor.mjs': editor, 'tailwind.config.js': config3, 'app.css': '@tailwind base;\n@tailwind components;\n@tailwind utilities;\n' }, run: ['node', 'editor.mjs'] },
  nativewind: {
    needs: { ...TW3, nativewind: '^4.2.7', react: '^19.0.0', 'react-native-css-interop': '*' }, run: ['node', 'metro.js'],
    files: {
      'metro.js': native, 'global.css': '@tailwind base;\n@tailwind components;\n@tailwind utilities;\n',
      'tailwind.config.js': `module.exports = { content: ['./*.jsx'], presets: [require('nativewind/preset')], theme: { extend: { colors: { brand: '#0ea5e9' } } } }\n`,
      'screen.jsx': `<View className="flex-1 bg-brand/50 p-4 pt-safe ios:mt-2 native:mb-2 web:hover:underline dark:bg-black shadow-lg elevation-4 translate-x-2 rounded-full border-hairline divide-y divide-gray-200 text-lg active:opacity-50 md:w-1/2 gap-x-3 placeholder:text-red-500 fill-red-500 rotate-45 transition-colors animate-spin color-red-500 ripple-red-500/20" />\n`,
    },
  },
  'react-email': { needs: { react: '^19.0.0', 'react-dom': '^19.0.0', 'react-email': '*' }, files: { 'mail.mjs': email }, run: ['node', 'mail.mjs'] },
}

const { address, close } = await startRegistry(packages)
const hosts = '127.0.0.1,localhost'
const env = { ...process.env, ...settingsFor(address), NO_PROXY: hosts, no_proxy: hosts, npm_config_noproxy: hosts, CI: '1', NO_COLOR: '1' }

function run([command, ...args], cwd) {
  return new Promise((resolve) => {
    const child = spawn(command, args, { cwd, env, stdio: ['ignore', 'pipe', 'pipe'] })
    const output = ['', '']
    for (const [i, stream] of [child.stdout, child.stderr].entries()) stream.on('data', (text) => (output[i] += text))
    child.on('error', (error) => resolve({ code: 1, out: '', err: error.message }))
    child.on('close', (code) => resolve({ code, out: output[0], err: output[1] }))
  })
}

async function answer(name, kind) {
  const { needs, files, run: command, fails } = programs[name]
  const dir = path.resolve(folder, name.replaceAll(/\W+/g, '-'), kind)
  fs.mkdirSync(dir, { recursive: true })
  const about = { name: 'app', private: true, dependencies: needs }
  const text = JSON.stringify(kind === 'go4wind' ? swap(about, { 3: '3.4.19', 4: '4.3.5' }) : about, null, 2)
  const installed = path.join(dir, 'installed')
  if (!fs.existsSync(installed) || fs.readFileSync(installed, 'utf8') !== text) {
    fs.writeFileSync(path.join(dir, 'package.json'), text)
    const { code, err } = await run(['npm', 'install', '--ignore-scripts', '--no-audit', '--no-fund', '--loglevel=error'], dir)
    if (code) return { error: `install: ${err.slice(-1500)}` }
    fs.writeFileSync(installed, text)
  } else if (kind === 'go4wind') {
    update(dir, packages)
  }
  for (const [file, content] of Object.entries({ 'app.css': css, 'app.jsx': jsx, ...files })) fs.writeFileSync(path.join(dir, file), content.replaceAll('/DIR', dir))
  const start = performance.now()
  const { code, out, err } = await run([command[0] === 'node' ? 'node' : path.join(dir, 'node_modules/.bin', command[0]), ...command.slice(1)], dir)
  const time = Math.round(performance.now() - start)
  const said = out.replaceAll(dir, '')
  fs.writeFileSync(path.join(dir, 'answer.txt'), said)
  return (code && !fails) || !said.trim() ? { error: `ends with ${code}: ${(err + out).slice(-2500)}` } : { said, time }
}

/** Without what is another number each time. */
const plain = (text) => text.replaceAll(/"(start_time|threads_count)": [\d.]+,?/g, '')

let bad = 0
const work = names.length ? names : Object.keys(programs)
await Promise.all(
  Array.from({ length: Math.max(1, os.availableParallelism() >> 1) }, async () => {
    while (work.length) {
      const name = work.shift()
      const [theirs, ours] = [await answer(name, 'tailwind'), await answer(name, 'go4wind')]
      const same = !theirs.error && !ours.error && plain(theirs.said) === plain(ours.said)
      if (!same) bad++
      console.log(`${same ? 'same ' : 'OTHER'} ${name.padEnd(30)}`, theirs.error || ours.error ? '' : `${theirs.said.length} characters, ${theirs.time} ms and ${ours.time} ms`)
      if (theirs.error) console.log(`   with Tailwind: ${theirs.error}`)
      if (ours.error) console.log(`   with go4wind: ${ours.error}`)
      if (!same && theirs.said && ours.said) {
        const [a, b] = [theirs.said.split('\n'), ours.said.split('\n')]
        const at = a.findIndex((line, i) => line !== b[i])
        console.log(`   line ${at + 1} with Tailwind: ${a[at]?.slice(0, 500)}\n   line ${at + 1} with go4wind:  ${b[at]?.slice(0, 500)}`)
      }
    }
  }),
)
close()
process.exitCode = bad ? 1 : 0
