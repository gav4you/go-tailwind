// Compares go4wind's loader for webpack with npm @tailwindcss/webpack, and records what
// that one does, so that the Go tests need no Node:
//   webpack.json.gz   for the cases below: what go4wind's loader asks for, and what
//                     npm's makes of the same stylesheet
//
// It builds these cases, the projects in ../../testdata/tailwind4/projects and the
// stylesheets that harvest-tests.mjs and make-fixtures.mjs recorded with both
// loaders, and prints where the CSS, a file or a folder to watch, or an error is not
// the same. That is a failure. The loaders get from this script what they use of
// webpack. npm @tailwindcss/turbopack is the same loader. Then it builds a whole site
// with Rsbuild, with npm @rsbuild/plugin-tailwindcss and with go4wind's plugin, and
// compares all files. Rsbuild runs the loaders in Rspack. Needs Go.
//
// Run: cd reference/tailwind4 && npm ci && node make-webpack-fixtures.mjs
//
// To build other random stylesheets with both plugins, and only these:
//   node stylesheets.mjs 6000 7 /tmp/stylesheets.json.gz
//   TAILWIND4_STYLESHEETS=/tmp/stylesheets.json.gz node make-webpack-fixtures.mjs
import fs from 'node:fs'
import path from 'node:path'
import { createRequire } from 'node:module'
import { createRsbuild } from '@rsbuild/core'
import { pluginTailwindcss } from '@rsbuild/plugin-tailwindcss'
import { writeFixture } from './lib.mjs'
import { buildProgram, check, CRASH, finish, isForRecords, others, projects, recorded, runParts, saveEdit, shortener, shortMessage, talk, top, undoEdits, UNKNOWN, withoutFolders, write } from './node-builds.mjs'
import { CASES } from './postcss-cases.mjs'
import { VITE_CASES } from './vite-cases.mjs'

const require = createRequire(import.meta.url)
const tailwindcss = require('@tailwindcss/webpack')

/** Has a loader build a stylesheet, again after each edit, and returns all that it did. */
async function run(loader, folder, { from = 'src/app.css', query = '', css, options = {}, mode, webpackMode, edits = [], missing = new Set(), forgotten = [] }) {
  const short = shortener(folder)
  const webpackFiles = { purge: (name) => forgotten.push(short(name)) }
  const file = path.join(folder, from)
  const { log, warn, error } = console
  console.log = console.warn = console.error = () => {}
  process.env.NODE_ENV = mode ?? 'development'
  const steps = []
  for (const [i, edit] of [{}, ...edits].entries()) {
    saveEdit(folder, edit, i)
    const files = new Set(), folders = new Set(), step = { warnings: [] }
    const text = css ?? fs.readFileSync(file, 'utf8')
    try {
      step.css = await new Promise((resolve, reject) => {
        loader.call({
          resource: file + query,
          resourcePath: file,
          mode: webpackMode ?? 'none',
          getOptions: () => options,
          async: () => (error, css) => (error ? reject(error) : resolve(css)),
          addDependency: (name) => files.add(name),
          addContextDependency: (name) => folders.add(name),
          addMissingDependency: (name) => missing.add(short(name)),
          fs: webpackFiles,
          emitWarning: (warning) => step.warnings.push(warning.message),
        }, text)
      })
      step.unchanged = step.css === text
      if (step.unchanged) delete step.css
    } catch (e) {
      const [, place, message] = shortMessage(e.message, folder).match(/^(?:DIR\/(\S+:\d+:\d+): )?(.*)$/s)
      step.error = message
      step.at = place
    }
    // npm's adds Tailwind's own stylesheets, which are in go4wind
    step.files = [...new Set([...files].map(short))].filter((name) => !name.startsWith('tailwindcss/')).sort()
    step.folders = [...folders].map(short).sort()
    steps.push(step)
  }
  Object.assign(console, { log, warn, error })
  return steps
}

/** Builds a case with both loaders, and returns what the Go tests need of it. */
async function compare(go4wind, { name, files, dir = '.', options = {}, at = UNKNOWN, ...c }) {
  const folder = write(files)
  process.chdir(path.join(folder, dir))
  if (options.base) options = { ...options, base: path.join(folder, options.base) }
  /** The folders of files, without the one of the project. */
  const placesOf = (names) => {
    const all = new Set(names.map((name) => path.dirname(path.join(folder, name))))
    all.delete(path.resolve(options.base ?? '.'))
    return [...all].map(shortener(folder)).sort()
  }
  let want = await run(tailwindcss, folder, { ...c, options })
  undoEdits(folder, files, c.edits)
  talk.length = 0
  const got = await run(go4wind.loader, folder, { ...c, options: { ...options, command: go4wind.command } })
  const css = c.css ?? files[c.from ?? 'src/app.css']
  if (css.includes('@variant') && want[0].unchanged && !got[0].unchanged) {
    // npm's loader does nothing if only this is of Tailwind, as its plugins for PostCSS and Vite once did
    want = await run(tailwindcss, folder, { ...c, options, css: `${css}\n@utility only-here { top: --theme(--only-here, 0); }` })
  }
  for (const [i, step] of want.entries()) {
    if (step.error) step.at ??= at === UNKNOWN ? got[i].at : at
    if (CRASH.test(step.error)) step.error = got[i].error // a mistake that npm does not expect
    if (step.error && i) step.files = got[i].files // npm's can be those of the build before
    // With a mistake, ours names the folders where a file could come that is missing, but not the one of the project
    if (step.error && placesOf([c.from ?? 'src/app.css', ...got[i].files]).join() === got[i].folders.join()) got[i].folders = step.folders
    check(i ? `${name}, edit ${i}` : name, step, got[i])
  }
  process.chdir(top)
  fs.rmSync(folder, { recursive: true })
  const lines = withoutFolders(talk, folder).map(({ id, ...line }) => line)
  return { name, files, ...(c.edits && { edits: c.edits }), talk: lines, want }
}

/** Builds a site with Rsbuild, and returns its files. */
async function buildSite(plugin, folder, { mode = 'production', ...config }) {
  process.env.NODE_ENV = mode
  const out = {}
  // Otherwise the names of modules come from the paths of their loaders
  const tools = { rspack: { optimization: { moduleIds: 'natural' } }, ...config.tools }
  const output = { filenameHash: false, ...config.output }
  const { build } = await createRsbuild({ cwd: folder, config: { mode, logLevel: 'silent', tools, output, plugins: [plugin] } })
  try {
    const { close } = await build()
    await close()
  } catch (e) {
    out.error = e.message
  }
  const dist = path.join(folder, 'dist')
  if (fs.existsSync(dist)) {
    for (const name of fs.readdirSync(dist, { recursive: true }).sort()) {
      const file = path.join(dist, name)
      if (fs.statSync(file).isFile()) out[name] = fs.readFileSync(file, 'utf8')
    }
    fs.rmSync(dist, { recursive: true })
  }
  return out
}

const component = '@reference "./app.css";\n.title { @apply underline p-2; }\n'
const app = { 'src/app.css': '@import "tailwindcss";\n@theme { --spacing: 1px; }', 'src/App.vue': `<p class="flex"><style>${component}</style>` }
const WEBPACK_CASES = [
  // Those for PostCSS that have a file and no other plugin
  ...CASES.filter(({ options = {}, imports, ...c }) => !imports && !('from' in c && !c.from?.match(/^\w/)) && options.transformAssetUrls === undefined),
  ...VITE_CASES.filter(({ edits }) => edits),
  { name: 'a style in a component', files: app, from: 'src/App.vue', query: '?vue&type=style&index=0&id=7a7a37b1&lang.css', css: component },
  { name: 'a query for a CSS module', files: app, from: 'src/App.vue', query: '?vue&type=style&index=1&lang.module.css', css: '@reference "./app.css";\n.a { @apply shadow-sm; }' },
  { name: 'a production build', files: app, mode: 'production' },
  { name: 'a production build that only webpack knows of', files: app, webpackMode: 'production' },
  { name: 'a production build that only webpack knows of, without optimizing', files: app, webpackMode: 'production', options: { optimize: false } },
  { name: 'a development build', files: app, webpackMode: 'development' },
  { name: 'a production build without optimizing', files: app, mode: 'production', options: { optimize: false } },
  { name: 'a production build that only optimizes', files: app, mode: 'production', options: { optimize: {} } },
]

const site = {
  'src/index.js': `import './app.css'
import part from './part.module.css'
import text from './text.css?inline'
import address from './far.css?url'

document.body.append(part.part, text, address)`,
  'src/app.css': '@import "tailwindcss";\n@theme { --color-brand: #123456; }\n.app { @apply hover:text-brand; }',
  'src/part.module.css': '@reference "./app.css";\n.part { composes: base from "./base.module.css"; @apply rounded-xl p-6; }',
  'src/base.module.css': '@reference "./app.css";\n.base { @apply font-bold text-brand; }',
  'src/text.css': '@reference "./app.css";\n.text { @apply underline p-[7px]; }',
  'src/far.css': '@reference "./app.css";\n.far { @apply italic p-[9px]; }',
  'views/page.templ': '<p class="mt-8 bg-brand/50 dark:flex">',
}
const RSBUILD_CASES = [
  { name: 'for production' },
  { name: 'for development', config: { mode: 'development', output: { sourceMap: false } } }, // npm's loader has no source maps
  { name: 'without minification', config: { output: { minify: false } } },
  { name: 'without minification of CSS', config: { output: { minify: { css: false } } } },
  { name: 'with minification of JavaScript', config: { output: { minify: { js: true } } } },
  { name: 'for a server', config: { output: { target: 'node' } } },
  { name: 'for a server, with CSS', config: { output: { target: 'node', emitCss: true } } },
  { name: 'styles in JavaScript', config: { output: { injectStyles: true } } },
  { name: 'without the loader of Lightning CSS', config: { tools: { lightningcssLoader: false } } },
  { name: 'without optimizing', options: { optimize: false }, config: { output: { minify: false } } },
  { name: 'only optimized', options: { optimize: { minify: false } }, config: { output: { minify: false } } },
  { name: 'a mistake', files: { 'src/base.module.css': '@reference "./app.css";\n.base { @apply nope; }' } },
]

/**
 * What a stylesheet names and is not there yet. Only ours says so, because then webpack builds again when it comes.
 * Turbopack stops with an error if such a path is not in its root.
 */
const MISSING = {
  files: { 'src/app.css': '@import "tailwindcss";\n@source "../views";\n@source "../a/*.html";\n@source "./one.html";\n@source "./there";', 'src/there/a.html': 'flex' },
  names: { webpack: ['a', 'src/one.html', 'views'], Turbopack: [] },
}

/**
 * webpack remembers for a minute which files are in a folder. If the folder is not watched meanwhile, as after a mistake,
 * and one of the files is gone, it follows no file and no folder of the stylesheet any more. So ours has it forget a
 * folder that the build before didn't name. npm's doesn't.
 */
const FORGET = {
  files: { 'web/app.css': '@import "tailwindcss" source("../views");', 'views/a.html': 'flex' },
  edits: [
    { 'web/app.css': '.a { @apply nope; }' }, // then only the folder of the stylesheet is watched
    { 'web/app.css': '@import "tailwindcss" source("../views");' },
    { 'views/a.html': 'grid' },
  ],
  folders: ['views', 'web', 'views'],
}

const [program = buildProgram('-webpack-loader', 'go4wind-loader.cjs'), part, parts] = process.argv.slice(2)
const go4wind = { command: program, loader: require(path.join(path.dirname(program), 'go4wind-loader.cjs')) }
const OPTIONS = [{}, { optimize: true }, { optimize: { minify: false } }]
let ok = true
if (parts) {
  for (const [i, c] of recorded().entries()) if (i % parts === Number(part)) await compare(go4wind, { ...c, options: OPTIONS[i % 3] })
} else if (others) {
  ok = await runParts(import.meta.url, [program])
} else {
  for (const c of projects()) for (const options of OPTIONS) await compare(go4wind, { ...c, options, name: `${c.name} ${JSON.stringify(options)}` })
  const cases = []
  for (const c of WEBPACK_CASES) cases.push(await compare(go4wind, c))
  if (isForRecords) writeFixture('webpack', { cases })
  for (const [bundler, names] of Object.entries(MISSING.names)) {
    const folder = write(MISSING.files), missing = new Set()
    if (bundler === 'Turbopack') process.env.TURBOPACK = '1'
    await run(go4wind.loader, folder, { missing, options: { command: go4wind.command } })
    check(`what is not there yet, with ${bundler}`, names, [...missing].sort())
    fs.rmSync(folder, { recursive: true })
  }
  delete process.env.TURBOPACK
  const edited = write(FORGET.files), forgotten = []
  await run(go4wind.loader, edited, { from: 'web/app.css', edits: FORGET.edits, forgotten, options: { command: go4wind.command } })
  check('the folders that webpack has to forget', FORGET.folders, forgotten)
  fs.rmSync(edited, { recursive: true })
  for (const { name, options, config = {}, files } of RSBUILD_CASES) {
    const folder = write({ ...site, ...files })
    const want = await buildSite(pluginTailwindcss(options), folder, config)
    check(`Rsbuild, ${name}`, want, await buildSite(go4wind.loader.pluginTailwindcss({ ...options, command: go4wind.command }), folder, config))
    fs.rmSync(folder, { recursive: true })
  }
  ok = await runParts(import.meta.url, [program])
}
finish(ok)
