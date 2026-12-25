// Compares go4wind's loader for webpack with npm @tailwindcss/webpack, and records what
// that one does, so that the Go tests need no Node:
//   webpack.json.gz   for the cases below: what go4wind's loader asks for, and what
//                     npm's makes of the same stylesheet
//
// It builds these cases, the projects in ../../testdata/tailwind4/projects and the
// stylesheets that harvest-tests.mjs and make-fixtures.mjs recorded with both
// loaders, and prints where the CSS, a file or a folder to watch, or an error is not
// the same. That is a failure. The loaders get from this script what they use of
// webpack. npm @tailwindcss/turbopack is the same loader. Needs Go.
//
// Run: cd reference/tailwind4 && npm ci && node make-webpack-fixtures.mjs
//
// To build other random stylesheets with both plugins, and only these:
//   node stylesheets.mjs 6000 7 /tmp/stylesheets.json.gz
//   TAILWIND4_STYLESHEETS=/tmp/stylesheets.json.gz node make-webpack-fixtures.mjs
import fs from 'node:fs'
import path from 'node:path'
import { createRequire } from 'node:module'
import { writeFixture } from './lib.mjs'
import { buildProgram, check, CRASH, finish, isForRecords, others, projects, recorded, runParts, saveEdit, shortener, shortMessage, talk, top, undoEdits, UNKNOWN, withoutFolders, write } from './node-builds.mjs'
import { CASES } from './postcss-cases.mjs'
import { VITE_CASES } from './vite-cases.mjs'

const require = createRequire(import.meta.url)
const tailwindcss = require('@tailwindcss/webpack')

/** Has a loader build a stylesheet, again after each edit, and returns all that it did. */
async function run(loader, folder, { from = 'src/app.css', query = '', css, options = {}, mode, edits = [] }) {
  const short = shortener(folder)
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
          getOptions: () => options,
          async: () => (error, css) => (error ? reject(error) : resolve(css)),
          addDependency: (name) => files.add(name),
          addContextDependency: (name) => folders.add(name),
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
    check(i ? `${name}, edit ${i}` : name, step, got[i])
  }
  process.chdir(top)
  fs.rmSync(folder, { recursive: true })
  const lines = withoutFolders(talk, folder).map(({ id, ...line }) => line)
  return { name, files, ...(c.edits && { edits: c.edits }), talk: lines, want }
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
  { name: 'a production build without optimizing', files: app, mode: 'production', options: { optimize: false } },
  { name: 'a production build that only optimizes', files: app, mode: 'production', options: { optimize: {} } },
]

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
  ok = await runParts(import.meta.url, [program])
}
finish(ok)
