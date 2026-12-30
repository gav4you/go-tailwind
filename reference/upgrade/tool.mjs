// What the scripts here share: Tailwind's upgrade tool, put together from a checkout of
// Tailwind, and projects in which it runs as it does for people, without the network.
//
// The checkout is v4.3.5 with the corrections that Tailwind has made since then to the tool
// and to the canonicalizer, which it uses. go4wind has them too:
//
//   git clone https://github.com/tailwindlabs/tailwindcss && cd tailwindcss
//   git checkout v4.3.5
//   git cherry-pick bb212718 50fa2e81 9db5a3f1 388a9da6 97cd43bc c562ea3b d87e3328 86523410 b6d984ac 77c54871
//
// From the next release of Tailwind on, that release is enough.
import esbuild from 'esbuild'
import { execFile, execFileSync } from 'node:child_process'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { createRequire } from 'node:module'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { stripVTControlCharacters } from 'node:util'

export const here = path.dirname(fileURLToPath(import.meta.url))
export const VERSION = '4.3.5'

export const work = fs.mkdtempSync(path.join(fs.realpathSync(os.tmpdir()), 'tw-upgrade-'))
process.on('exit', () => fs.rmSync(work, { recursive: true, force: true }))
const built = path.join(work, 'built') // not above the projects, or they find the packages for the tool
fs.mkdirSync(built)
fs.symlinkSync(path.join(here, 'node_modules'), path.join(built, 'node_modules')) // the tool looks for tailwindcss from its own file on

const ofTheTool = createRequire(path.join(here, 'node_modules/@tailwindcss/upgrade/package.json'))
function resolve(id) {
  try {
    return import.meta.resolve(id)
  } catch {
    return pathToFileURL(ofTheTool.resolve(id)).href // one that npm puts into the tool's own folder
  }
}

/** Takes packages from the folder of this script, and Tailwind's own code from the checkout. */
export const packages = (checkout, shims = {}) => ({
  name: 'packages',
  setup(build) {
    build.onResolve({ filter: /^(@tailwindcss\/node|tailwindcss)$/ }, ({ path: id }) => ({
      path: path.join(checkout, 'packages', id.replace('/', '-'), 'src/index.ts'),
    }))
    // The tool takes this from the folder in which Tailwind puts what it has built
    build.onResolve({ filter: /tailwindcss\/dist\/default-theme$/ }, () => ({
      path: path.join(checkout, 'packages/tailwindcss/src/compat/default-theme.ts'),
    }))
    build.onResolve({ filter: /^[^./]/ }, ({ path: id, kind }) => {
      if (kind === 'entry-point') return
      if (Object.hasOwn(shims, id)) return { path: id, namespace: 'shim' }
      return { path: resolve(id), external: true }
    })
    build.onLoad({ filter: /.*/, namespace: 'shim' }, ({ path: id }) => ({ contents: shims[id], loader: 'js', resolveDir: here }))
  },
})

export async function bundle({ checkout, entry, name, plugins = [], shims, define = {} }) {
  const outfile = path.join(built, `${name}.mjs`)
  await esbuild.build({
    entryPoints: [entry], outfile, bundle: true, format: 'esm', platform: 'node', target: 'node22', logLevel: 'warning',
    plugins: [...plugins, packages(checkout, shims)],
    define: { 'process.env.FEATURES_ENV': '"stable"', ...define },
    banner: { js: 'import { createRequire as __cr } from "node:module"; const require = __cr(import.meta.url);' },
  })
  return outfile
}

/** The tool as a program. */
export const buildTool = (checkout) => bundle({
  checkout,
  entry: path.join(checkout, 'packages/@tailwindcss-upgrade/src/index.ts'),
  name: 'upgrade',
})

// ---- Projects ----

const folders = [here, path.join(here, '..'), path.join(here, '../tailwind4')].map((dir) => path.join(dir, 'node_modules'))

/** Where a package is that a project asks for, in a version that fits. */
function installed(name, range) {
  const major = /\d+/.exec(range)?.[0]
  let first
  for (const folder of folders) {
    const dir = path.join(folder, name)
    if (!fs.existsSync(path.join(dir, 'package.json'))) continue
    first ??= dir
    if (!major || JSON.parse(fs.readFileSync(path.join(dir, 'package.json'), 'utf8')).version.split('.')[0] === major) return dir
  }
  return first
}

/**
 * Installs a package as pnpm does: a folder of its own, in which its dependencies are too.
 * The package is copied, because the tool changes stylesheets outside the repository as well.
 */
function put(from, name, root) {
  const { version } = JSON.parse(fs.readFileSync(path.join(from, 'package.json'), 'utf8'))
  const modules = path.join(root, 'node_modules')
  const own = path.join(modules, '.pnpm', `${name.replace('/', '+')}@${version}`, 'node_modules')
  if (!fs.existsSync(own)) {
    fs.mkdirSync(path.dirname(path.join(own, name)), { recursive: true })
    fs.cpSync(fs.realpathSync(from), path.join(own, name), { recursive: true })
    const folder = from.slice(0, -name.length)
    for (const other of fs.readdirSync(folder)) {
      if (other[0] !== '.' && !fs.existsSync(path.join(own, other))) fs.symlinkSync(path.join(folder, other), path.join(own, other))
    }
  }
  fs.rmSync(path.join(modules, name), { recursive: true, force: true })
  fs.mkdirSync(path.dirname(path.join(modules, name)), { recursive: true })
  fs.symlinkSync(path.join(own, name), path.join(modules, name))
}

// A stand-in for npm, pnpm, Yarn and Bun, which takes the packages that are here. It writes
// a package.json as npm does. `npm ls` is npm's own.
const manager = `
import fs from 'node:fs'
import path from 'node:path'
import { execFile, execFileSync } from 'node:child_process'
const [name, command, ...rest] = process.argv.slice(2)
const latest = JSON.parse(process.env.UPGRADE_LATEST), here = JSON.parse(process.env.UPGRADE_PACKAGES)
if (command === 'ls') {
  const r = spawnSync(process.env.UPGRADE_NPM, [command, ...rest], { encoding: 'utf8' })
  process.stdout.write(r.stdout)
  process.exit(r.status)
}
if (process.env.UPGRADE_LOG) fs.appendFileSync(process.env.UPGRADE_LOG, JSON.stringify({ cwd: process.cwd(), command: [name, command, ...rest] }) + '\\n')
const put = ${put}
const file = 'package.json'
const text = fs.existsSync(file) ? fs.readFileSync(file, 'utf8') : '{}'
const manifest = JSON.parse(text)
const words = rest.filter((word) => !word.startsWith('-'))
if (command === 'add') {
  for (const word of words) {
    const at = word.lastIndexOf('@'), pkg = at > 0 ? word.slice(0, at) : word
    let section = rest.some((word) => word === '-D' || word === '-d') ? 'devDependencies' : 'dependencies'
    if (manifest.devDependencies?.[pkg]) section = 'devDependencies'
    manifest[section] = { ...manifest[section], [pkg]: '^' + (latest[pkg] ?? '0.0.0') }
    manifest[section] = Object.fromEntries(Object.entries(manifest[section]).sort(([a], [b]) => a.localeCompare(b, 'en')))
    if (here[pkg]) put(here[pkg], pkg, process.cwd())
  }
}
if (command === 'remove') {
  for (const pkg of words) {
    for (const section of ['dependencies', 'devDependencies']) {
      if (!manifest[section]) continue
      delete manifest[section][pkg]
      if (!Object.keys(manifest[section]).length) delete manifest[section]
    }
    fs.rmSync(path.join('node_modules', pkg), { recursive: true, force: true })
  }
}
if (command === 'add' || command === 'remove') {
  const indent = /^[ \\t]+/m.exec(text)?.[0] ?? 2
  fs.writeFileSync(file, JSON.stringify(manifest, null, indent) + (/\\n$/.exec(text)?.[0] ?? ''))
}
if (command === 'install') {
  const lock = { npm: 'package-lock.json', pnpm: 'pnpm-lock.yaml', yarn: 'yarn.lock', bun: 'bun.lock' }[name]
  if (!fs.existsSync(lock)) fs.writeFileSync(lock, '')
}
`

const NPM = execFileSync('which', ['npm'], { encoding: 'utf8' }).trim()

/** The folder with the package managers, for PATH. */
function makeManagers() {
  const bin = path.join(work, 'bin'), script = path.join(built, 'manager.mjs')
  fs.mkdirSync(bin, { recursive: true })
  fs.writeFileSync(script, manager)
  for (const name of ['npm', 'pnpm', 'yarn', 'bun']) {
    fs.writeFileSync(path.join(bin, name), `#!/bin/sh\nexec "${process.execPath}" "${script}" ${name} "$@"\n`, { mode: 0o755 })
  }
  return bin
}
const bin = makeManagers()

const latest = {}, latestAt = {}
for (const name of ['tailwindcss', '@tailwindcss/postcss', '@tailwindcss/cli', '@tailwindcss/vite', '@tailwindcss/node', '@tailwindcss/oxide', '@tailwindcss/upgrade']) {
  latest[name] = VERSION
}
latest['prettier-plugin-tailwindcss'] = '0.8.1' // the newest when this was written
latestAt.tailwindcss = path.join(here, 'node_modules/tailwindcss')

export const environment = (root, log) => ({
  ...process.env,
  PATH: `${bin}${path.delimiter}${process.env.PATH}`,
  NODE_PATH: path.join(root, 'node_modules/.pnpm/node_modules'), // as pnpm sets it for the commands of packages
  UPGRADE_LATEST: JSON.stringify(latest),
  UPGRADE_PACKAGES: JSON.stringify(latestAt),
  UPGRADE_NPM: NPM,
  UPGRADE_LOG: log ?? '',
  GIT_CONFIG_GLOBAL: '/dev/null',
  GIT_AUTHOR_NAME: 'x', GIT_AUTHOR_EMAIL: 'x@example.com', GIT_COMMITTER_NAME: 'x', GIT_COMMITTER_EMAIL: 'x@example.com',
  NO_COLOR: '1',
})

const parse = (text) => { try { return JSON.parse(text) } catch { return {} } }

/** Installs the packages that the package.json files of a project ask for. */
export function install(root) {
  const missing = []
  const hoisted = path.join(root, 'node_modules/.pnpm/node_modules/tailwindcss')
  if (!fs.existsSync(hoisted)) fs.cpSync(fs.realpathSync(latestAt.tailwindcss), hoisted, { recursive: true })
  for (const file of listFiles(root).filter((f) => path.basename(f) === 'package.json' && !f.includes('node_modules/'))) {
    const dir = path.dirname(path.join(root, file))
    const { dependencies, devDependencies } = parse(fs.readFileSync(path.join(root, file), 'utf8'))
    for (const [name, range] of Object.entries({ ...dependencies, ...devDependencies })) {
      const from = installed(name, range), to = path.join(dir, 'node_modules', name)
      if (!from) {
        missing.push(name)
        continue
      }
      if (!fs.existsSync(to)) put(from, name, dir)
    }
  }
  return missing
}

/** The files of a project, without git's and without the packages that were installed. */
export function listFiles(root, dir = '') {
  const found = []
  for (const entry of fs.readdirSync(path.join(root, dir), { withFileTypes: true })) {
    const name = path.posix.join(dir, entry.name)
    if (entry.name === '.git' || entry.name === '.pnpm') continue
    if (entry.isDirectory()) found.push(...listFiles(root, name))
    else if (entry.isFile() || !name.includes('node_modules/')) found.push(name)
  }
  return found.sort()
}

/** The text of the files, and where links lead. */
export function snapshot(root) {
  const files = {}, links = {}
  for (const file of listFiles(root)) {
    const full = path.join(root, file)
    if (fs.lstatSync(full).isSymbolicLink()) links[file] = path.relative(path.dirname(full), fs.readlinkSync(full).startsWith('/') ? fs.readlinkSync(full) : path.resolve(path.dirname(full), fs.readlinkSync(full)))
    else files[file] = fs.readFileSync(full, 'utf8')
  }
  return Object.keys(links).length ? { files, links } : { files }
}

/** What became of the files: only those that are not as before, and null for those that are gone. */
export function changes(before, after) {
  const changed = {}
  for (const file of Object.keys(after.files)) if (after.files[file] !== before.files[file]) changed[file] = after.files[file]
  for (const file of Object.keys(before.files)) if (!(file in after.files)) changed[file] = null
  return changed
}

/** Runs the tool in a folder of a project, and says what it did. */
export async function runTool(tool, root, { args = [], cwd = root, env } = {}) {
  const log = `${root}.log`
  const before = snapshot(root)
  const { status, stdout, stderr } = await new Promise((resolve) => {
    const options = { cwd, env: { ...environment(root, log), ...env }, encoding: 'utf8', timeout: 120_000, maxBuffer: 1 << 28 }
    execFile(process.execPath, [tool, ...args], options, (error, stdout, stderr) =>
      resolve({ status: error ? error.code ?? error.signal : 0, stdout, stderr }))
  })
  const relative = (text) => stripVTControlCharacters(text).replaceAll(root, '<root>')
  let commands = []
  if (fs.existsSync(log)) {
    commands = fs.readFileSync(log, 'utf8').trim().split('\n').map((line) => JSON.parse(line))
    for (const c of commands) c.cwd = path.relative(root, c.cwd)
    fs.rmSync(log)
  }
  return {
    args, cwd: path.relative(root, cwd), ...before, changed: changes(before, snapshot(root)),
    output: relative(stderr), stdout: relative(stdout) || undefined, status, commands,
  }
}

/** Calls fn for each of the items, some at a time, and returns what it gives in their order. */
export async function parallel(items, fn, at = os.availableParallelism()) {
  const results = [], queue = [...items.entries()]
  await Promise.all(Array.from({ length: at }, async () => {
    for (let next; (next = queue.shift()); ) results[next[0]] = await fn(next[1])
  }))
  return results
}
