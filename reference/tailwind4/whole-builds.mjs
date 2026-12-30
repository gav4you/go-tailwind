// Runs Tailwind's own tests of whole builds with go4wind in place of Tailwind's packages:
// the 207 in integrations/{cli,postcss,vite,webpack,turbopack} of its repository. Each of
// them installs an app with pnpm and builds it, and many edit it while a server or watch
// mode runs.
//
//   node whole-builds.mjs TAILWIND PROGRAM [for vitest, such as cli/ -t 'watch mode']
//
// TAILWIND is a checkout of https://github.com/tailwindlabs/tailwindcss at the tag of the
// version in package.json. PROGRAM is go4wind or go4windjs with its path, or npm for
// Tailwind's own packages and its program without Node, to see which tests fail by
// themselves here. The folder of tools/npm has go4wind's packages for npm, which then come
// from a registry on this computer (reference/npm/registry.mjs).
//
// go4wind fails in one more than go4windjs: "canonicalize writes plugin logs to stderr" has a
// plugin that calls console.log(), and go4wind shows nothing of that.
//
// With KEEP=FOLDER the stylesheets and source maps of each test are kept there, so that
// `diff -r` shows how those of two programs differ. The tests only look at a few classes.
//
// This is for Linux and macOS, and needs pnpm, npm's registry and GitHub. All of them take
// about 4 minutes on 4 cores. No package runs a script when it is installed. This writes
// into a temporary folder, KEEP and pnpm's store.
import { execFileSync, spawn } from 'node:child_process'
import { createHash } from 'node:crypto'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { settingsFor, startRegistry } from '../npm/registry.mjs'

const installed = JSON.parse(fs.readFileSync(new URL('package.json', import.meta.url), 'utf8')).dependencies
const VERSION = installed.tailwindcss
const FOLDERS = ['cli/', 'postcss/', 'vite/', 'webpack/', 'turbopack/']
const [checkout, program, ...args] = process.argv.slice(2)
if (!program) throw new Error('node whole-builds.mjs TAILWIND PROGRAM, see the start of this file')
const isNPM = program === 'npm'
const isFolder = !isNPM && fs.statSync(program).isDirectory() // with go4wind's packages for npm
const read = (file) => fs.readFileSync(path.join(checkout, file), 'utf8')
const { version } = JSON.parse(read('packages/tailwindcss/package.json'))
if (version !== VERSION) throw new Error(`the checkout has Tailwind ${version}, need ${VERSION}`)

// What go4wind does or says in another way on purpose, see "Tailwind's tests of whole
// builds" in NOTES.md. Each has the text in the test, and what is there for go4wind.
const CHANGES = {
  'cli/index.test.ts': [
    ["m.includes('Error')", '/cannot find/i.test(m)'],
    ['/CssSyntaxError: .*input.css', '/go4wind.*: input.css'],
    [String.raw`/\/utilities-\w+\.css$/`, String.raw`/\/utilities\.css$/`],
    [
      `await expect(exec('pnpm tailwindcss --input index.css --output dist/out.css')).rejects.toThrow(
      /Invalid declaration:/,
    )`,
      `await exec('pnpm tailwindcss --input index.css --output dist/out.css')
    await fs.expectFileToContain('dist/out.css', [candidate\`underline\`])`,
    ],
  ],
  'vite/index.test.ts': [
    [
      `        expect(styles).toContain(candidate\`flex\`)
        expect(styles).toContain(candidate\`m-2\`)
        expect(styles).toContain(candidate\`underline\`)
        expect(styles).toContain(candidate\`[.changed_&]:content-['project-b/src/index.js']\`)
        expect(styles).toContain(candidate\`font-bold\`)`,
      `        expect(styles).toContain(candidate\`flex\`)
        expect(styles).not.toContain(candidate\`m-2\`)
        expect(styles).not.toContain(candidate\`underline\`)
        expect(styles).toContain(candidate\`[.changed_&]:content-['project-b/src/index.js']\`)
        expect(styles).toContain(candidate\`font-bold\`)`,
    ],
  ],
  'vite/vue.test.ts': [['[@tailwindcss/vite:generate:build] ', '[go4wind] ']],
}

const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'whole-builds-'))
process.on('exit', () => fs.rmSync(dir, { recursive: true, force: true }))
const folder = (...names) => {
  const name = path.join(dir, ...names)
  fs.mkdirSync(name, { recursive: true })
  return name
}
const npm = (args, cwd = dir) => execFileSync('npm', args, { cwd, stdio: ['ignore', 'pipe', 'inherit'], encoding: 'utf8' })

// The tests, with what they import from the packages of the repository
fs.cpSync(path.join(checkout, 'integrations'), folder('integrations'), {
  recursive: true,
  filter: (name) => path.basename(name) !== 'node_modules',
})
for (const file of ['src/source-maps/line-table.ts', 'src/utils/escape.ts']) {
  const name = path.join('packages/tailwindcss', file)
  folder(path.dirname(name))
  fs.copyFileSync(path.join(checkout, name), path.join(dir, name))
}
fs.copyFileSync(path.join(checkout, 'pnpm-workspace.yaml'), path.join(dir, 'pnpm-workspace.yaml'))
fs.writeFileSync(path.join(dir, 'package.json'), '{ "private": true, "type": "module" }')
const needs = ['vitest@4.1.10', `vite@${installed.vite}`, `dedent@${installed.dedent}`, 'fast-glob@3.3.3', 'source-map-js@1.2.1', 'yaml@2.9.0']
npm(['install', '--ignore-scripts', '--legacy-peer-deps', '--no-audit', '--no-fund', ...needs])

function change(file, changes) {
  const name = path.join(dir, 'integrations', file)
  let text = fs.readFileSync(name, 'utf8')
  for (const [from, to] of changes) {
    if (!text.includes(from)) throw new Error(`${file} has no longer:\n${from}`)
    text = text.replaceAll(from, () => to)
  }
  fs.writeFileSync(name, text)
}
if (!isNPM) for (const [file, changes] of Object.entries(CHANGES)) change(file, changes)

// This test has the text of all base styles, in the format of the repository and not in
// that of the package that is on npm.
const css = (name) => read(`packages/tailwindcss/${name}.css`)
const all = css('index').replace(/@import '\.\/(\w+)\.css' layer\((\w+)\);/g, (_, name, layer) => `@layer ${layer} {\n${css(name)}}`)
change('cli/index.test.ts', [
  [
    `@import url('https://fonts.googleapis.com');
        @import 'tailwindcss';
      \`,`,
    `@import url('https://fonts.googleapis.com');
        @import './tailwind.css';
      \`,
      'tailwind.css': ${JSON.stringify(all)},`,
  ],
])

// The folder of an app has the same name each time then, because some of the CSS has it too
if (process.env.KEEP) {
  change('utils.ts', [
    [
      "let root = await fs.mkdtemp(path.join(rootDir, 'tailwind-integrations'))\n",
      "let root = path.join(rootDir, hash('sha1', nameOf(options.task)).slice(0, 12))\n      await fs.mkdir(root)\n",
    ],
    ['await gracefullyRemove(root)\n', 'await keep(root, options.task)\n          await gracefullyRemove(root)\n'],
    [
      'const REPO_ROOT = ',
      `import { hash } from 'node:crypto'

function nameOf(task: any) {
  let names: string[] = []
  for (let t = task; t; t = t.suite) names.unshift(t.name)
  return path.join(task.file.name, names.join(' - ').replaceAll('/', '_'))
}

async function keep(root: string, task: any) {
  let to = path.join(process.env.KEEP!, nameOf(task))
  let files = await fastGlob('**/*.{css,css.map}', { cwd: root, dot: true, ignore: ['**/node_modules/**'] })
  for (let file of files) {
    let text = await fs.readFile(path.join(root, file), 'utf8').catch(() => null) // a server can still remove it
    if (text === null) continue
    await fs.mkdir(path.dirname(path.join(to, file)), { recursive: true })
    await fs.writeFile(path.join(to, file), text.replaceAll(root, 'ROOT'))
  }
}

const REPO_ROOT = `,
    ],
  ])
}

// The packages. Tailwind's tests take them from dist/, with the version left out of the name.
const dist = folder('dist')
const packs = (what, cwd) => npm(['pack', what, '--silent', '--pack-destination', dist], cwd)
const names = ['cli', 'postcss', 'vite', 'webpack', 'turbopack']
if (!isFolder) packs(`tailwindcss@${VERSION}`)

const standalone = path.join(
  folder('packages/@tailwindcss-standalone/dist'),
  `tailwindcss-${{ linux: 'linux', darwin: 'macos' }[os.platform()]}-${os.arch()}`,
)
const bin = folder('bin')
if (isNPM) {
  for (const name of names) packs(`@tailwindcss/${name}@${VERSION}`)
  const release = `https://github.com/tailwindlabs/tailwindcss/releases/download/v${VERSION}`
  const [file, sums] = await Promise.all([path.basename(standalone), 'sha256sums.txt'].map(async (name) => {
    const response = await fetch(`${release}/${name}`)
    if (!response.ok) throw new Error(`${response.url}: ${response.status}`)
    return Buffer.from(await response.arrayBuffer())
  }))
  const sum = createHash('sha256').update(file).digest('hex')
  if (!sums.toString().includes(sum)) throw new Error(`the program of Tailwind's release has another checksum, ${sum}`)
  fs.writeFileSync(standalone, file, { mode: 0o755 })
} else if (isFolder) {
  for (const name of ['tailwindcss', 'node', 'oxide', ...names]) {
    const to = name === 'tailwindcss' ? name : `tailwindcss-${name}`
    fs.copyFileSync(path.join(program, `go4wind-${name}-${VERSION}.tgz`), path.join(dist, `${to}.tgz`))
  }
  const own = fs.readdirSync(program).find((name) => name.startsWith(`go4wind-${os.platform()}-${os.arch()}-`))
  execFileSync('tar', ['-xzf', path.join(path.resolve(program), own), '-C', folder('own')])
  fs.copyFileSync(path.join(dir, 'own/package/go4wind'), standalone)
} else {
  const full = path.resolve(program)
  fs.copyFileSync(full, standalone)
  fs.chmodSync(standalone, 0o755)
  for (const name of ['go4wind', 'go4windjs']) fs.symlinkSync(full, path.join(bin, name)) // the plugins start it
  const loader = { file: 'dist/index.js', option: '-webpack-loader' }
  const files = {
    cli: { file: 'dist/index.sh', bin: { tailwindcss: './dist/index.sh' } },
    postcss: { file: 'dist/index.js', option: '-postcss-plugin' },
    vite: { file: 'dist/index.mjs', option: '-vite-plugin', peerDependencies: { vite: '^5.2.0 || ^6 || ^7 || ^8' } },
    webpack: { ...loader, peerDependencies: { webpack: '^5.0.0' } },
    turbopack: loader,
  }
  for (const name of names) {
    const { file, option, ...more } = files[name]
    const from = folder('from', name)
    folder('from', name, 'dist')
    const about = { name: `@tailwindcss/${name}`, version: VERSION, exports: `./${file}`, ...more }
    fs.writeFileSync(path.join(from, 'package.json'), JSON.stringify(about))
    if (option) execFileSync(full, [option, '-o', path.join(from, file)])
    else fs.writeFileSync(path.join(from, file), `#!/bin/sh\nexec '${full}' "$@"\n`, { mode: 0o755 })
    packs('.', from)
  }
}

for (const name of fs.readdirSync(dist)) fs.renameSync(path.join(dist, name), path.join(dist, name.replace(`-${VERSION}`, '')))

const registry = isFolder ? await startRegistry(program) : null
const hosts = '127.0.0.1,localhost'
const env = {
  ...process.env,
  ...(registry && { ...settingsFor(registry.address), NO_PROXY: hosts, no_proxy: hosts, npm_config_noproxy: hosts }),
  PATH: `${bin}:${process.env.PATH}`,
  TMPDIR: folder('tmp'),
  KEEP: process.env.KEEP && path.resolve(process.env.KEEP),
  npm_config_ignore_scripts: 'true',
  pnpm_config_ignore_scripts: 'true', // which newer versions of pnpm read in its place
  NEXT_TELEMETRY_DISABLED: '1',
}
delete env.CI // each test would run up to three times
const vitest = path.join(dir, 'node_modules/vitest/vitest.mjs')
const tests = spawn(process.execPath, [vitest, 'run', '--root=.', ...(args.length ? args : FOLDERS)], {
  cwd: path.join(dir, 'integrations'),
  env,
  stdio: 'inherit',
})
tests.on('exit', (status) => {
  process.exitCode = status ?? 1
  registry?.close()
})
