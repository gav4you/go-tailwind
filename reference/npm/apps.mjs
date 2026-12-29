// Builds small apps with Tailwind's packages and with those of go4wind in their place, and
// compares all CSS that comes out. Only the package.json is another one, see swap.mjs.
//
//   go run ./tools/npm -version 1.2.0 -systems host -o /tmp/npm
//   node reference/npm/apps.mjs /tmp/npm /tmp/apps [names of apps, or none for all]
//
// MANAGER is npm (default), pnpm, yarn (version 1), yarn-pnp (version 4 without a node_modules
// folder, with YARN as the path of its command) or bun. Yarn wants the packages of all systems. The folder /tmp/apps keeps what is installed,
// so a second run only builds. No package runs a script when it is installed. With RUNS=5 it
// also measures the times.
import { spawn } from 'node:child_process'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { apps } from './app-files.mjs'
import { settingsFor, startRegistry } from './registry.mjs'
import { pin, swap } from './swap.mjs'

const [packages, folder, ...names] = process.argv.slice(2)
const manager = process.env.MANAGER ?? 'npm'
const INSTALL = {
  npm: ['npm', 'install', '--ignore-scripts', '--no-audit', '--no-fund', '--loglevel=error'],
  pnpm: ['pnpm', 'install', '--ignore-scripts', '--no-frozen-lockfile'],
  yarn: ['yarn', 'install', '--ignore-scripts', '--no-lockfile', '--silent', '--mutex', 'file:' + path.join(os.tmpdir(), 'yarn.lock')],
  bun: ['bun', 'install', '--ignore-scripts'],
  'yarn-pnp': [process.env.YARN ?? 'yarn', 'install'],
}[manager]
const { address, close } = await startRegistry(packages)
const YARN4 = { YARN_ENABLE_SCRIPTS: '0', YARN_ENABLE_IMMUTABLE_INSTALLS: '0', YARN_NPM_MINIMAL_AGE_GATE: '0', YARN_NODE_LINKER: 'pnp', YARN_PNP_FALLBACK_MODE: 'all', YARN_ENABLE_TELEMETRY: '0', YARN_HTTPS_PROXY: process.env.HTTPS_PROXY ?? '', YARN_HTTPS_CA_FILE_PATH: process.env.NODE_EXTRA_CA_CERTS ?? '' }
const pnp = manager === 'yarn-pnp'
const env = { ...process.env, ...(pnp && YARN4), ...settingsFor(address), CI: '1', NODE_ENV: 'production', NEXT_TELEMETRY_DISABLED: '1', NUXT_TELEMETRY_DISABLED: '1', ASTRO_TELEMETRY_DISABLED: '1', ...NO_PROXY() }

function NO_PROXY() {
  const hosts = '127.0.0.1,localhost'
  return { NO_PROXY: hosts, no_proxy: hosts, npm_config_noproxy: hosts }
}

function run([command, ...args], cwd, more = {}) {
  return new Promise((resolve) => {
    const child = spawn(command, args, { cwd, env: { ...env, ...more }, stdio: ['ignore', 'pipe', 'pipe'] })
    let output = ''
    for (const stream of [child.stdout, child.stderr]) stream.on('data', (text) => (output += text))
    child.on('error', (error) => resolve({ code: 1, output: error.message }))
    child.on('close', (code) => resolve({ code, output }))
  })
}

/** Returns all CSS in a folder, also what is in <style> of a page. */
function stylesheets(dir) {
  const found = []
  for (const entry of fs.readdirSync(dir, { recursive: true, withFileTypes: true })) {
    const file = path.join(entry.parentPath, entry.name)
    if (entry.isFile() && entry.name.endsWith('.css')) found.push(fs.readFileSync(file, 'utf8'))
    if (entry.isFile() && entry.name.endsWith('.html')) found.push(...[...fs.readFileSync(file, 'utf8').matchAll(/<style[^>]*>([^]*?)<\/style>/g)].map(([, css]) => css))
  }
  return found.map((css) => css.replace(/\/\*# sourceMappingURL=\S+ \*\/\s*$/, '')).sort()
}

/** Returns the packages in a node_modules folder, by the folder that each is in. */
function installed(dir) {
  const found = new Map()
  if (pnp) {
    const text = fs.readFileSync(path.join(dir, '.pnp.cjs'), 'utf8')
    for (const [, name, version] of text.matchAll(/"packageLocation": ".*?node_modules\/(\S+?)\/",?\s*"packageDependencies": \[\s*\["[^"]+", "npm:([^"]+)"/g)) found.set(`${name}@${version}`, `${name}@${version}`)
  }
  const look = (modules) => {
    for (const entry of fs.existsSync(modules) ? fs.readdirSync(modules, { withFileTypes: true }) : []) {
      const inside = path.join(modules, entry.name)
      if (entry.name === '.pnpm') fs.readdirSync(inside).forEach((name) => look(path.join(inside, name, 'node_modules')))
      if (!entry.isDirectory() || entry.name.startsWith('.')) continue
      if (entry.name.startsWith('@')) {
        look(inside)
      } else if (fs.existsSync(path.join(inside, 'package.json'))) {
        const { name, version } = JSON.parse(fs.readFileSync(path.join(inside, 'package.json'), 'utf8'))
        found.set(inside, `${name}@${version}`)
        look(path.join(inside, 'node_modules'))
      }
    }
  }
  look(path.join(dir, 'node_modules'))
  return found
}

/** Returns the bytes of all files in a folder. */
function sizeOf(dir) {
  let size = 0
  for (const entry of fs.readdirSync(dir, { recursive: true, withFileTypes: true })) {
    if (entry.isFile()) size += fs.statSync(path.join(entry.parentPath, entry.name)).size
  }
  return size
}

async function build(name, kind) {
  const app = apps[name]
  const dir = path.join(folder, manager, name, kind)
  const about = { name: `${name}`, private: true, ...(app.module && { type: 'module' }), dependencies: app.needs }
  if (app.pins) pin(about, app.pins, manager.replace('-pnp', ''))
  const text = JSON.stringify(kind === 'go4wind' ? swap(about, { 3: '3.4.19', 4: '4.3.5' }, manager.replace('-pnp', '')) : about, null, 2)
  const file = path.join(dir, 'package.json')
  fs.mkdirSync(dir, { recursive: true })
  if (!fs.existsSync(path.join(dir, 'installed')) || fs.readFileSync(path.join(dir, 'installed'), 'utf8') !== text) {
    fs.writeFileSync(file, text)
    const { code, output } = await run(INSTALL, dir, { NODE_ENV: 'development' })
    if (code) return { error: `install: ${output.slice(-1500)}` }
    fs.writeFileSync(path.join(dir, 'installed'), text)
  }
  for (const [name, text] of Object.entries(app.files)) {
    fs.mkdirSync(path.dirname(path.join(dir, name)), { recursive: true })
    fs.writeFileSync(path.join(dir, name), text)
  }
  const { error, time } = await once(name, dir)
  return error ? { error } : { css: stylesheets(path.join(dir, app.out)), time, packages: installed(dir), dir }
}

/** Runs the build of an app. */
async function once(name, dir) {
  const app = apps[name]
  fs.rmSync(path.join(dir, app.out), { recursive: true, force: true })
  const [command, ...args] = app.build.split(' ')
  const start = performance.now()
  const before = pnp ? [INSTALL[0], 'run', command] : [path.join(dir, 'node_modules/.bin', command)]
  const { code, output } = await run([...before, ...args], dir)
  return code ? { error: `build: ${output.slice(-2500)}` } : { time: performance.now() - start }
}

const bytes = (css) => css.reduce((sum, text) => sum + text.length, 0)
const middle = (times) => Math.round(times.toSorted((a, b) => a - b)[times.length >> 1])
const results = []
const work = names.length ? names : Object.keys(apps)
await Promise.all(
  Array.from({ length: Math.max(1, os.availableParallelism() >> 1) }, async () => {
    while (work.length) {
      const name = work.shift()
      const [theirs, ours] = [await build(name, 'tailwind'), await build(name, 'go4wind')]
      const result = { name, same: false, errors: [] }
      results.push(result)
      if (theirs.error) result.errors.push(`with Tailwind's: ${theirs.error}`)
      if (ours.error) result.errors.push(`with go4wind: ${ours.error}`)
      if (!result.errors.length) {
        const left = [...ours.packages.values()].filter((about) => /^(tailwindcss|@tailwindcss\/(vite|postcss|webpack|turbopack|cli|node|oxide.*))@/.test(about))
        if (left.length) result.errors.push(`Tailwind's packages are still there: ${left}`)
        if (JSON.stringify(theirs.css) !== JSON.stringify(ours.css)) result.errors.push(`other CSS: ${theirs.css.length} files, ${bytes(theirs.css)} bytes with Tailwind's`)
        if (!bytes(ours.css)) result.errors.push('no CSS')
        Object.assign(result, { files: ours.css.length, bytes: bytes(ours.css), theirs, ours })
      }
      result.same = !result.errors.length
      console.log(`${result.same ? 'same  ' : 'OTHER '} ${name.padEnd(16)} ${result.files ?? 0} files, ${result.bytes ?? 0} bytes`)
      for (const error of result.errors) console.log(`  ${error}`)
    }
  }),
)

// The times are taken one build at a time, first one and then the other.
const runs = Number(process.env.RUNS ?? 0)
if (runs) {
  console.log(`\nMiddle of ${runs} builds, and what the packages take, first with Tailwind's and then with go4wind`)
  for (const { name, theirs, ours, same } of results) {
    if (!same) continue
    const times = [[], []]
    for (let i = 0; i < runs; i++) for (const [k, { dir }] of [theirs, ours].entries()) times[k].push((await once(name, dir)).time)
    const size = ({ dir }) => `${(sizeOf(path.join(dir, 'node_modules')) / 1e6).toFixed(1)} MB`
    console.log(`${name.padEnd(16)} ${middle(times[0])} ms, ${middle(times[1])} ms; ${theirs.packages.size}, ${ours.packages.size} packages; ${size(theirs)}, ${size(ours)}`)
  }
}
close()
process.exitCode = results.every(({ same }) => same) ? 0 : 1
