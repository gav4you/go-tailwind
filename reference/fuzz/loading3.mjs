// Random projects whose config for Tailwind 3 imports other files, and the spacing that
// Tailwind finds in it, to compare how the files are loaded: which file an import finds,
// and what it gives. They are the projects for Tailwind 4 (../tailwind4/loading.mjs) with
// their config, or with one that has their plugin, and half as many from ordered.mjs.
//
//   node loading3.mjs <count> <seed> /tmp/loading.json.gz [examples]
//   TAILWIND3_LOADING=/tmp/loading.json.gz go test -run TestLoadingRandom ./tailwind
//
// With the last word it also records the written examples for Tailwind 4.
//
// Tailwind lets Node load a config. If that fails, it uses the package jiti, which has rules
// of its own. go4wind does what Tailwind does with versions of Node before 20.19 and 22.12, so
// this records in a process that has turned off what is new in later ones. They load more
// files without jiti. A project that only they load has `newer` in place of a spacing: it must
// work with go4wind too.
import { spawnSync } from 'node:child_process'
import fs from 'node:fs'
import { createRequire } from 'node:module'
import os from 'node:os'
import path from 'node:path'
import { gunzipSync, gzipSync } from 'node:zlib'

const { EXAMPLES, isMistyped, randomProjects } = await import('../tailwind4/loading.mjs')
const { orderedProjects } = await import('./ordered.mjs')
const require = createRequire(import.meta.url)
const { loadConfig } = require('tailwindcss/lib/lib/load-config')
const resolveConfig = require('tailwindcss/resolveConfig')
const { version } = require('tailwindcss/package.json')

/** A project for Tailwind 3: { config, files }, with the name of the config. */
function forTailwind3({ css, files }, i) {
  const [, kind, id] = /@(config|plugin) "(.*?)"/.exec(css)
  const main = Object.keys(files).find((file) => file.startsWith(id.slice(2)))
  if (kind === 'config') return { config: main, files }
  const [config, text] = [
    ['tailwind.config.cjs', `module.exports = { plugins: [require('${id}')] }\n`],
    ['tailwind.config.ts', `import main from '${id}'\nexport default { plugins: [main] }\n`],
    ['tailwind.config.mjs', `import main from './${main}'\nexport default { plugins: [main] }\n`],
  ][i % 3]
  return { config, files: { ...files, [config]: text } }
}

/** Adds the spacing that Tailwind finds in a project, as JSON, or an error. */
function load(project, folder) {
  for (const [file, text] of Object.entries(project.files)) {
    fs.mkdirSync(path.dirname(path.join(folder, file)), { recursive: true })
    fs.writeFileSync(path.join(folder, file), text)
  }
  fs.mkdirSync(path.join(folder, 'node_modules'), { recursive: true })
  fs.symlinkSync(path.dirname(require.resolve('tailwindcss/package.json')), path.join(folder, 'node_modules/tailwindcss'))
  try {
    return { ...project, want: JSON.stringify(resolveConfig(loadConfig(path.join(folder, project.config))).theme.spacing) }
  } catch (error) {
    return { ...project, error: String(error.message).split('\n')[0].replaceAll(folder, '') || 'error' }
  }
}

// Where Tailwind stops, but go4wind goes on: a package that is only for import statements, a
// file in TypeScript that one in JavaScript requires as ./x.js, import.meta.dirname, an object
// that a file exports by name and also as its default, which its loader puts in itself, the
// default export of a compiled file that has none, which only later versions of Node give, and
// what its compiler makes no valid code of: a name that a file exports itself and also passes
// on from another one, `export const a = 1, b = 2`, and `export { a as 'b' }`.
const isLenient = ({ error }) =>
  /^No "exports" main defined|^Cannot find module '\..*\.js'|^Cannot use 'import\.meta'|which has only a getter$/.test(error) ||
  /^(important|darkMode|extend|color) is not defined$|^Unexpected string$|^missing \) after argument list$/.test(error) ||
  /^Converting circular structure to JSON$|^Maximum call stack size exceeded$|^Cannot .*\bundefined\b/.test(error)
// Settings that make no sense, a package with another Tailwind of this version, and a try
// statement around a file that only jiti can run: Node goes on without it, and go4wind has it
const isStrange = ({ files }) =>
  'node_modules/es/node_modules/tailwindcss/package.json' in files ||
  Object.values(files).some((text) => /plugins: (''|0)|presets: .*Object\.assign\(\[\]|^try \{ (x = )?require\('\.\/(json|short|name|types)\.m/m.test(text))

// A file that imports itself as a whole, for example because it asks for its name without the
// extension. Tailwind has the exports in it that the file has made so far. For go4wind they
// are all there, and undefined.
const importsItself = ({ files }) =>
  Object.entries(files).some(([file, text]) => [path.parse(file).name, file].some((name) => [' as i0', 'export *'].some((what) => text.includes(`${what} from './${name}'`))))

process.removeAllListeners('warning') // Node has some about files like these
const [, , count, seed, out, examples] = process.argv
const root = fs.mkdtempSync(path.join(fs.realpathSync.native(os.tmpdir()), 'tw3-loading-'))
const folder = (i) => path.join(root, String(i))
const ordered = orderedProjects(Math.ceil(count / 2), +seed, true)
const write = (projects) => fs.writeFileSync(out, gzipSync(JSON.stringify({ version, projects }), { level: 9 }))

if (process.env.OLDER_NODE) {
  const projects = [...(examples ? EXAMPLES : []), ...randomProjects(+count, +seed), ...ordered].map(forTailwind3)
  write(projects.map((project, i) => load(project, folder(i))))
} else {
  const flags = ['require-module', 'strip-types', 'detect-module'].filter((name) => process.allowedNodeEnvironmentFlags.has(`--experimental-${name}`))
  const options = [...process.execArgv, ...flags.map((name) => `--no-experimental-${name}`), ...process.argv.slice(1)]
  const { status } = spawnSync(process.execPath, options, { stdio: 'inherit', env: { ...process.env, OLDER_NODE: '1' } })
  if (status !== 0) process.exit(1)
  let { projects } = JSON.parse(gunzipSync(fs.readFileSync(out)))
  const last = projects.splice(-ordered.length).filter(({ want }) => want) // Node 24 crashes at some of the others
  projects = projects.map((project, i) => {
    const { config, files, error } = project
    return error && load({ config, files }, folder(i)).want ? { config, files, newer: true } : project
  })
  projects.push(...last)
  write(projects.filter((project) => !isMistyped(project) && !isLenient(project) && !isStrange(project) && !importsItself(project)))
}
fs.rmSync(root, { recursive: true })
