// Compares go4wind's plugin for Bun's bundler and esbuild with what npm
// bun-plugin-tailwind does, and records that, so that the Go tests need no Node:
//   bun.json.gz   for the cases below: what go4wind's plugin asks for, and what the CSS is
//
// bun-plugin-tailwind 0.1.2 has Tailwind 4.1.14 compiled into it, and runs only in Bun. So
// the plugin `tailwindcss` below does the same with the packages that are installed here,
// and in esbuild too, for which Tailwind has none. NOTES.md says how it was compared with the
// real one.
//
// It builds these cases, the projects in ../../testdata/tailwind4/projects and the
// stylesheets that harvest-tests.mjs and make-fixtures.mjs recorded with both plugins, and
// prints where the CSS, a source map, a file to watch or an error is not the same. That is a
// failure. The plugins get from this script what they use of a bundler. Then esbuild builds
// a whole site with both, or Bun if that runs this script, and with Bun it also tries its
// development server. Needs Go.
//
// Run: cd reference/tailwind4 && npm ci && node make-bun-fixtures.mjs
//
// To build other random stylesheets with both plugins, and only these:
//   node stylesheets.mjs 6000 7 /tmp/stylesheets.json.gz
//   TAILWIND4_STYLESHEETS=/tmp/stylesheets.json.gz node make-bun-fixtures.mjs
import { spawn } from 'node:child_process'
import { once } from 'node:events'
import fs from 'node:fs'
import path from 'node:path'
import { setTimeout as sleep } from 'node:timers/promises'
import { pathToFileURL } from 'node:url'
import { compile, Features, normalizePath, optimize, toSourceMap } from '@tailwindcss/node'
import { clearRequireCache } from '@tailwindcss/node/require-cache'
import { Scanner } from '@tailwindcss/oxide'
import * as esbuild from 'esbuild'
import { writeFixture } from './lib.mjs'
import { buildProgram, check, CRASH, finish, isForRecords, others, projects, recorded, runParts, saveEdit, shortener, shortMessage, talk, top, undoEdits, UNKNOWN, withoutFolders, write, writeFiles } from './node-builds.mjs'
import { CASES } from './postcss-cases.mjs'
import { VITE_CASES } from './vite-cases.mjs'

const isBun = Boolean(process.versions.bun)

/** What bun-plugin-tailwind does, and in esbuild what Tailwind's other plugins do besides. */
const tailwindcss = {
  name: 'tailwindcss',
  setup(build) {
    const { config, initialOptions } = build
    const isEsbuild = !build.onBeforeParse
    const root = initialOptions.absWorkingDir ?? config?.root ?? process.cwd()
    const loaded = new Map(), files = new Set()
    build.onLoad({ filter: isEsbuild ? /\.css$/ : /.*/ }, async ({ path: file, loader = 'default', defer }) => {
      const text = fs.readFileSync(file, 'utf8')
      if (!file.endsWith('.css')) return void loaded.set(file, text)
      await defer?.()
      clearRequireCache([...files]) // those of the last build
      files.clear()
      const compiler = await compile(text, { base: path.dirname(file), from: file, shouldRewriteUrls: true, onDependency: (name) => files.add(name) })
      if (!(compiler.features & (Features.AtApply | Features.JsPluginCompat | Features.ThemeFunction | Features.Utilities))) return
      const names = new Set()
      if (compiler.features & Features.Utilities) {
        const sources = compiler.root === 'none' ? [] : [{ base: root, pattern: '**/*', ...compiler.root, negated: false }]
        const scanner = new Scanner({ sources: [...sources, ...compiler.sources] })
        for (const name of scanner.scan()) names.add(name)
        for (const name of scanner.files) files.add(name)
        if (compiler.root !== 'none') {
          const folder = compiler.root ? path.resolve(compiler.root.base, compiler.root.pattern) : ''
          if (folder && !fs.statSync(folder, { throwIfNoEntry: false })?.isDirectory()) {
            throw new Error(`The path given to \`source(…)\` must be a directory but got \`source(${normalizePath(folder)})\` instead.`)
          }
          for (const [name, content] of loaded) {
            if (!name.startsWith(folder) || content.includes('\0')) continue
            for (const { candidate } of new Scanner({}).getCandidatesWithPositions({ content, extension: path.extname(name).slice(1) })) names.add(candidate)
          }
        }
      }
      let css = compiler.build([...names])
      let map = isEsbuild && initialOptions.sourcemap ? toSourceMap(compiler.buildSourceMap()).raw : undefined
      if (isEsbuild && initialOptions.minify) ({ code: css, map } = optimize(css, { minify: false, map }))
      return { contents: css + (map ? `\n${toSourceMap(map).inline}` : ''), loader, ...(isEsbuild && { watchFiles: [...files] }) }
    })
  },
}

/** Has a plugin build a stylesheet as Bun or esbuild would, again after each edit, and returns all that it did. */
async function run(plugin, folder, { from = 'src/app.css', loads = [], bundler = 'Bun', options = {}, edits = [] }) {
  const short = shortener(folder)
  const file = path.join(folder, from)
  let load
  const { log, warn, error } = console
  console.log = console.error = () => {}
  plugin.setup({
    initialOptions: { entryPoints: [file], ...options },
    onLoad: ({ filter }, callback) => (load = (args) => (filter.test(args.path) ? callback(args) : undefined)),
    ...(bundler === 'Bun' && { config: {}, onBeforeParse() {} }),
  })
  const steps = []
  for (const [i, edit] of [{}, ...edits].entries()) {
    saveEdit(folder, edit, i)
    const step = { warnings: [] }
    console.warn = (text) => text.startsWith('go4wind: ') && step.warnings.push(text.replace('go4wind: warning: ', ''))
    try {
      const more = bundler === 'Bun' ? { loader: 'css', defer: async () => {} } : { suffix: '', with: {} }
      for (const name of loads) await load({ ...more, path: path.join(folder, name), loader: 'js' })
      const { contents, loader, errors: [mistake] = [], warnings = [], watchFiles = [] } = (await load({ ...more, path: file, namespace: 'file' })) ?? {}
      const [css, map] = contents?.split(/\n\/\*# sourceMappingURL=data:application\/json;base64,(.*) \*\/\n?$/) ?? []
      if (contents === undefined) step.unchanged = true
      else Object.assign(step, { css, map: map && shortMap(map, short), loader })
      // Only go4wind names a .gitignore
      step.files = [...new Set(watchFiles.map(short))].filter((name) => name !== from && !name.startsWith('tailwindcss/') && !name.endsWith('.gitignore')).sort()
      step.warnings.push(...warnings.map(({ text }) => text))
      if (mistake) {
        step.error = shortMessage(mistake.text, folder)
        const { location } = mistake
        step.at = location ? `${short(path.resolve(location.file))}:${location.line}:${Buffer.from(location.lineText).subarray(0, location.column).toString().length + 1}` : undefined
        step.css = step.loader = undefined
      }
    } catch (e) {
      const [, name, place, message] = shortMessage(e.message, folder).match(/^(?:([^\n]+?)(:\d+:\d+): )?(.*)$/s)
      step.error = message
      step.at = name && short(path.resolve(name.replace(/^DIR/, folder))) + place
    }
    steps.push(step)
  }
  Object.assign(console, { log, warn, error })
  return steps
}

const CHANGED = 'a map for another text'

/** The source map as it is recorded, without the folder of the files. */
function shortMap(map, short) {
  const { sources, sourcesContent, ...rest } = JSON.parse(Buffer.from(map, 'base64'))
  // npm's map is for the text in which it has already changed the addresses
  if (sources.some((name, i) => fs.existsSync(name) && fs.readFileSync(name, 'utf8') !== sourcesContent[i])) return CHANGED
  return JSON.stringify({ sources: sources.map((name) => (name.startsWith('tailwindcss/') ? name : short(name))), sourcesContent, ...rest })
}

/** Builds a case with both plugins, and returns what the Go tests need of it. */
async function compare(go4wind, { name, files, dir = '.', at = UNKNOWN, ...c }) {
  const folder = write(files)
  process.chdir(path.join(folder, dir))
  let want = await run(tailwindcss, folder, c)
  undoEdits(folder, files, c.edits)
  talk.length = 0
  const got = await run(go4wind, folder, c)
  const file = c.from ?? 'src/app.css'
  if (files[file].includes('@variant') && want[0].unchanged && !got[0].unchanged) {
    // npm's plugin does nothing if only this is of Tailwind, as its plugins for PostCSS and Vite once did
    const only = '\n@utility only-here { top: --theme(--only-here, 0); }'
    fs.appendFileSync(path.join(folder, file), only)
    want = await run(tailwindcss, folder, c)
    want[0].map = want[0].map?.replace(JSON.stringify(only).slice(1, -1), '')
  }
  if (want[0].error && got[0].unchanged) want[0] = got[0] // it is not for Tailwind, but npm's plugin reads it
  for (const [i, step] of want.entries()) {
    if (step.error) step.at ??= at === UNKNOWN ? got[i].at : at
    if (CRASH.test(step.error)) step.error = got[i].error // a mistake that npm does not expect
    if (step.error) step.files = got[i].files // npm says nothing
    if (c.bundler !== 'esbuild') delete step.files, delete got[i].files // Bun wants to know nothing
    if (step.map === CHANGED) got[i].map = CHANGED
    check(i ? `${name}, edit ${i}` : name, step, got[i])
  }
  process.chdir(top)
  fs.rmSync(folder, { recursive: true })
  const lines = withoutFolders(talk, folder).map(({ id, ...line }) => line)
  return { name, files, ...(c.edits && { edits: c.edits }), talk: lines, want }
}

const BUILDS = [{}, { bundler: 'esbuild' }, { bundler: 'esbuild', options: { sourcemap: true } }, { bundler: 'esbuild', options: { minify: true } }]
const nameOf = ({ bundler = 'Bun', options }) => (options ? `${bundler} with ${Object.keys(options).join(' and ')}` : bundler)

const app = { 'src/app.css': '@import "tailwindcss";\n@import "./theme.css";\n.card { @apply rounded-xl p-6; }', 'src/theme.css': '@theme { --spacing: 1px; }' }
const button = { 'node_modules/ui/button.js': 'export const button = "px-7 hover:underline"', 'src/app.js': 'import { button } from "ui/button.js"\nexport default "mt-9 " + button' }
const loads = Object.keys(button)
const BUN_CASES = [
  // Those for PostCSS that have a file and no other plugin
  ...CASES.filter(({ options = {}, imports, ...c }) => !imports && !('from' in c && !c.from?.match(/^\w/)) && !c.css && !options.base && options.transformAssetUrls === undefined).map(({ options, ...c }) => c),
  ...VITE_CASES.filter(({ edits }) => edits),
  ...BUILDS.map((build) => ({ ...build, name: `the whole of Tailwind, in ${nameOf(build)}`, files: { ...app, ...button } })),
  { name: 'a component of a package', files: { ...app, ...button }, loads },
  { name: 'a component of a package that only its import names', files: { ...app, ...button, 'src/app.css': '@import "tailwindcss" source("../src");' }, loads },
  { name: 'a component of a package without a source', files: { ...app, ...button, 'src/app.css': '@import "tailwindcss" source(none);\n@source "../src/app.js";' }, loads },
  { name: 'a picture', files: { ...app, 'node_modules/ui/a.png': 'mt-3\0mt-4 ' }, loads: ['node_modules/ui/a.png'] },
  { name: 'a file that is no text', files: { ...app, 'node_modules/ui/a.txt': 'mt-3\0mt-4 ' }, loads: ['node_modules/ui/a.txt'] },
  { name: 'a folder that is not there', files: { 'src/app.css': '@import "tailwindcss" source("./gone");' } },
  { name: 'a CSS module', files: { ...app, 'src/part.module.css': '@reference "./app.css";\n.part { @apply p-3; }' }, from: 'src/part.module.css' },
  ...BUILDS.slice(0, 2).flatMap((build) => [
    { ...build, name: `nothing of Tailwind, in ${nameOf(build)}`, files: { 'src/app.css': '.a { color: red; .b & { top: 0 } }' } },
    { ...build, name: `a mistake in an imported stylesheet, in ${nameOf(build)}`, files: { ...app, 'src/theme.css': '.é { content: "é"; @apply nope; }' }, at: 'src/theme.css:1:27' },
    { ...build, name: `edits, in ${nameOf(build)}`, files: app, edits: [{ 'src/theme.css': '@theme { --spacing: 2px; }' }, { 'src/theme.css': '.a { @apply nope; }' }, { 'src/theme.css': '@theme { --spacing: 3px; }', 'src/new.js': '"p-1"' }, { 'src/app.css': '.a { top: 0 }' }] },
  ]),
]

const site = {
  'index.html': '<!doctype html><html><head><link rel="stylesheet" href="./src/app.css"></head><body class="underline mt-8"><script type="module" src="./src/index.js"></script></body></html>',
  'src/index.js': `import './app.css'
import part from './part.module.css'
import { button } from 'ui/button.js'

document.body.append(part.part, button)`,
  'src/app.css': '@import "tailwindcss";\n@import "./parts/theme.css";\n.app { @apply hover:text-brand; }',
  'src/parts/theme.css': '@theme { --color-brand: #123456; }\n.logo { background: url(./logo.svg) }',
  'src/parts/logo.svg': '<svg xmlns="http://www.w3.org/2000/svg"/>',
  'src/part.module.css': '@reference "./app.css";\n.part { composes: base from "./base.module.css"; @apply rounded-xl p-6; }',
  'src/base.module.css': '.base { font-weight: 700 }',
  'node_modules/ui/package.json': '{}',
  'node_modules/ui/button.js': 'export const button = "px-7 bg-[url(https://a.dev/a.png)]"',
  'views/page.templ': '<p class="mt-8 bg-brand/50 dark:flex">',
}
const SITES = [
  { name: 'as it is' },
  { name: 'minified', options: { minify: true } },
  { name: 'with source maps', options: { sourcemap: 'linked' }, files: { 'src/parts/theme.css': '@theme { --color-brand: #123456; }' } }, // see CHANGED
  // npm's maps also have what no file has. esbuild counts the letters in them too when it picks names for a script
  { name: 'minified, with source maps', options: { minify: true, sourcemap: 'linked' }, isOnlyCSS: true },
  { name: 'a mistake', files: { 'src/part.module.css': '@reference "./app.css";\n.part { @apply nope; }' } },
]

/** Builds a site with esbuild, or with Bun if that runs this script, and returns its files. */
async function buildSite(plugin, folder, options = {}) {
  const out = {}
  const short = (text) => shortMessage(text, folder).replace(/^\S+:\d+:\d+: /, '')
  const { outputFiles, outputs = [], logs, errors } = isBun
    ? await Bun.build({ entrypoints: [path.join(folder, 'index.html')], plugins: [plugin], throw: false, ...options })
    : await esbuild.build({ absWorkingDir: folder, entryPoints: ['src/index.js'], bundle: true, outdir: 'dist', write: false, logLevel: 'silent', loader: { '.svg': 'file' }, plugins: [plugin], ...options }).catch((e) => e)
  for (const { path: name, text } of outputFiles ?? []) out[path.relative(folder, name)] = withoutPackages(text)
  for (const file of outputs) out[file.path] = await file.text()
  const messages = [...(logs ?? errors)].map((e) => short(e.message ?? e.text))
  return { ...out, messages: [...new Set(messages)].sort() }
}

/** go4wind has Tailwind's own stylesheets inside, so in a source map they are in another place. */
function withoutPackages(text) {
  text = text.replace(/(sourceMappingURL=data:application\/json;base64,)([\w+/=]+)/, (_, start, map) => start + withoutPackages(Buffer.from(map, 'base64').toString()))
  return text.replace(/"[^"\n]*\/tailwindcss\/(\w+\.css)"/g, '"tailwindcss/$1"')
}

// In Bun only the page links to the main stylesheet here, which Bun 1.4.4 and 1.4.5 forget at times
const script = isBun ? site['src/index.js'].replace("import './app.css'\n", '') : site['src/index.js']

/** Files that are saved while a site is watched, each time with what is in the CSS then. */
const EDITS = [
  { name: 'nothing yet', css: '.mt-8' },
  { name: 'a class in a module', files: { 'src/index.js': `${script} // mt-11` }, css: '.mt-11' },
  { name: 'an imported stylesheet', files: { 'src/parts/theme.css': '@theme { --color-brand: #234567; }' }, css: '#234567' },
  { name: 'a mistake in it', files: { 'src/parts/theme.css': '.a { @apply nope; }' }, css: '' },
  { name: 'the same without it', files: { 'src/parts/theme.css': '@theme { --color-brand: #345678; }' }, css: '#345678' },
  { name: 'a template of a Go program', files: { 'views/page.templ': '<p class="mt-12">' }, css: '.mt-12' },
  { name: 'a new one', files: { 'views/new/page.templ': '<p class="mt-13">' }, css: '.mt-13' },
  { name: 'which git leaves out now', files: { '.gitignore': 'new' }, gone: '.mt-13' },
  { name: 'and no longer', files: { '.gitignore': '' }, css: '.mt-13' },
  { name: 'an import of a file that is not there', files: { 'src/parts/theme.css': '@import "./late/last.css";\n@theme { --color-brand: #456789; }' }, css: '' },
  { name: 'when it comes', files: { 'src/parts/late/last.css': '.last { @apply mt-14; }' }, css: '.last' },
  { name: 'a mistake in the stylesheet that the page links to', files: { 'src/app.css': `${site['src/app.css']}\n.x { @apply nope; }` }, css: '' },
  { name: 'its repair, before someone loads the page again', files: { 'src/app.css': `${site['src/app.css']}\n.x { @apply mt-15; }` }, css: '.x', wait: 500 },
]
/** The same for a site that has a mistake at first. */
const LATE = [
  { name: 'the first build stops', css: '', wait: 500 },
  { name: 'the repair, while nobody loads the page', files: { 'src/parts/theme.css': site['src/parts/theme.css'] }, css: '.mt-8', isTold: true },
]

/** Saves these files while esbuild or Bun's development server runs, and returns which edits have come to the CSS. */
async function watch(go4wind, folder, edits) {
  const { css, news, stop } = await (isBun ? startServer : startWatching)(go4wind, folder)
  const found = []
  for (const edit of edits) {
    const before = news()
    saveEdit(folder, edit.files ?? {}, 0)
    await sleep(edit.wait ?? 0)
    for (const end = Date.now() + 15000; Date.now() < end; await sleep(20)) {
      if (edit.isTold && news() === before) continue
      const text = await css()
      if (edit.gone ? !text || text.includes(edit.gone) : edit.css ? !text.includes(edit.css) : text) continue
      found.push(edit.name)
      break
    }
  }
  await stop()
  return found
}

async function startWatching({ plugin }, folder) {
  let css = '', builds = 0
  const last = { name: 'last', setup: ({ onEnd }) => onEnd(({ errors, outputFiles }) => {
    builds++
    css = errors.length ? '' : outputFiles.find((file) => file.path.endsWith('.css')).text
  }) }
  const context = await esbuild.context({ absWorkingDir: folder, entryPoints: ['src/index.js'], bundle: true, outdir: 'dist', write: false, logLevel: 'silent', loader: { '.svg': 'file' }, plugins: [plugin, last] })
  await context.watch()
  return { css: () => css, news: () => builds, stop: () => context.dispose() }
}

async function startServer({ command, file }, folder) {
  // A program of its own, because Bun reads bunfig.toml when it starts
  writeFiles(folder, {
    'bunfig.toml': '[serve.static]\nplugins = ["./go4wind-tailwind.js"]',
    'go4wind-tailwind.js': `import { withOptions } from ${JSON.stringify(pathToFileURL(file))}\nexport default withOptions({ command: ${JSON.stringify(command)} })`,
    'server.js': `import page from './index.html'\nconsole.log(String(Bun.serve({ port: 0, development: true, routes: { '/': page } }).url))`,
  })
  const server = spawn(process.execPath, ['server.js'], { cwd: folder, stdio: ['ignore', 'pipe', 'ignore'] })
  const [url] = await once(server.stdout, 'data')
  let messages = 0
  const page = new WebSocket(new URL('/_bun/hmr', String(url).trim().replace('http', 'ws')))
  page.addEventListener('message', () => messages++)
  await once(page, 'open')
  for (const text of ['she', 'n/']) page.send(text) // as from a page that is open, for which Bun builds with each save
  const load = async (path) => (await fetch(new URL(path, String(url).trim()))).text()
  const css = async () => {
    const links = (await load('/')).matchAll(/<link rel="stylesheet"[^>]* href="([^"]+)"/g)
    return (await Promise.all([...links].map(([, path]) => load(path)))).join('')
  }
  return { css, news: () => messages, stop: () => server.kill() }
}

/**
 * Whether the plugin finds out about a save that Bun's development server says nothing about, as when it misses one on
 * Windows or on a Mac. It then changes the file that the CSS imports. On Windows there is none, and it sets a time. Bun can
 * miss that as well, so it has to do it more than once, but not for ever.
 */
async function seesMissedSave(folder) {
  const file = path.join(folder, 'src/app.css')
  let load
  withOptions({ command: program }).setup({ initialOptions: { entryPoints: [] }, config: { root: folder }, onBeforeParse() {}, onResolve() {}, onLoad: (_, callback) => (load = callback) })
  const { contents } = await load({ path: file, loader: 'css', defer: async () => {} })
  const [, signal] = contents.match(/^@import "([^"]+)";/) ?? []
  saveEdit(folder, { 'src/app.css': `${site['src/app.css']}\n.more { @apply p-9; }` }, 0)
  const state = () => (signal ? fs.readFileSync(signal, 'utf8') : fs.statSync(file).atimeMs)
  const states = new Set([state()])
  for (let end = Date.now() + 15000; Date.now() < end; await sleep(20)) {
    if (states.size === states.add(state()).size) continue
    if (states.size === 4) end = Date.now() + 2000
  }
  return states.size - 1
}

const [program = buildProgram('-bun-plugin', 'go4wind-tailwind.mjs'), part, parts] = process.argv.slice(2)
const file = path.join(path.dirname(program), 'go4wind-tailwind.mjs')
const { withOptions } = await import(pathToFileURL(file))
const go4wind = { command: program, file, plugin: withOptions({ command: program }) }
let ok = true
if (isBun) await run(go4wind.plugin, top, { from: 'tailwind4/css/preflight.css' }) // starts go4wind here: Windows removes no folder that a program runs in
if (parts) {
  for (const [i, c] of recorded().entries()) if (i % parts === Number(part)) await compare(go4wind.plugin, { ...c, ...BUILDS[i % BUILDS.length] })
} else if (others) {
  ok = await runParts(import.meta.url, [program])
} else {
  for (const c of projects()) for (const build of BUILDS) await compare(go4wind.plugin, { ...c, ...build, name: `${c.name}, in ${nameOf(build)}` })
  const cases = []
  for (const c of BUN_CASES) cases.push(await compare(go4wind.plugin, c))
  if (isForRecords) writeFixture('bun', { cases })
  for (const { name, options, files, isOnlyCSS } of SITES) {
    const folder = write({ ...site, ...files })
    const [want, got] = [await buildSite(tailwindcss, folder, options), await buildSite(go4wind.plugin, folder, options)]
    if (isOnlyCSS) for (const file of Object.keys(want)) if (/\.(js|map)$/.test(file)) want[file] = got[file] &&= 'a file'
    check(`a site, ${name}`, want, got)
    fs.rmSync(folder, { recursive: true })
  }
  for (const [name, edits, files] of [['edits of a site', EDITS, {}], ['a site with a mistake', LATE, { 'src/parts/theme.css': '.a { @apply nope; }' }]]) {
    const folder = write({ ...site, 'src/index.js': script, ...files })
    check(name, edits.map(({ name }) => name), { ...(await watch(go4wind, folder, edits)) })
    fs.rmSync(folder, { recursive: true, maxRetries: 10, retryDelay: 100 }) // on Windows, go4wind may still run in it
  }
  if (isBun) {
    const folder = write(site)
    check('a save that Bun misses', { told: 3 }, { told: await seesMissedSave(folder) })
    fs.rmSync(folder, { recursive: true, maxRetries: 10, retryDelay: 100 })
  }
  ok = await runParts(import.meta.url, [program])
}
finish(ok)
