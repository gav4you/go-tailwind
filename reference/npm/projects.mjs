// Builds real projects with Tailwind and with go4wind's packages in its place, with their own
// builds, and compares all CSS that comes out, and what their linters and other checks say
// that ask Tailwind for something. Only the versions of Tailwind's packages
// change: for the first build to the newest that go4wind matches, for the second to go4wind.
//
//   go run ./tools/npm -version 1.2.0 -systems host -o /tmp/npm
//   git clone --depth 1 https://github.com/open-webui/open-webui /tmp/projects/open-webui
//   node reference/npm/projects.mjs /tmp/npm /tmp/projects /tmp/results [names, or none for all]
//
// These builds run code of the projects and of the packages that they list. So run this only
// where that does no harm, and only if whoever you work for wants it. No package runs a script
// of its own while it is installed. The big ones need 10 GB of memory and of disk each. With
// RUNS=3 each build runs that often, and the middle time counts. STEPS=build leaves the
// installing out, for what is installed with KIND=tailwind or KIND=go4wind, and STEPS=compare
// only compares what the last builds wrote. APPS=www builds only this one of a project's apps.
import { spawn } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import { projects } from './project-list.mjs'
import { settingsFor, startRegistry } from './registry.mjs'

const [packages, folder, results, ...names] = process.argv.slice(2)
const VERSIONS = { 3: '3.4.19', 4: '4.3.5' }
const isTailwinds = (name) => name === 'tailwindcss' || PARTS.includes(name.replace(/^@tailwindcss\//, ''))
const PARTS = ['vite', 'postcss', 'webpack', 'turbopack', 'cli', 'node', 'oxide']
const runs = Number(process.env.RUNS ?? 1)
const kinds = (process.env.KIND ?? 'tailwind,go4wind').split(',')
const { address, close } = await startRegistry(packages)
const hosts = '127.0.0.1,localhost'
const base = {
  ...process.env, ...settingsFor(address), NO_PROXY: hosts, no_proxy: hosts, npm_config_noproxy: hosts, CI: '1',
  NEXT_TELEMETRY_DISABLED: '1', TURBO_TELEMETRY_DISABLED: '1', DO_NOT_TRACK: '1', CHECKPOINT_DISABLE: '1', HUSKY: '0',
  YARN_ENABLE_SCRIPTS: '0', YARN_ENABLE_IMMUTABLE_INSTALLS: '0', YARN_NPM_MINIMAL_AGE_GATE: '0', YARN_ENABLE_TELEMETRY: '0',
  YARN_HTTPS_PROXY: process.env.HTTPS_PROXY ?? '', YARN_HTTPS_CA_FILE_PATH: process.env.NODE_EXTRA_CA_CERTS ?? '',
  npm_config_ignore_scripts: 'true', pnpm_config_ignore_scripts: 'true', PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD: '1', CYPRESS_INSTALL_BINARY: '0',
}
const INSTALL = {
  npm: 'npm install --ignore-scripts --no-audit --no-fund --loglevel=error',
  pnpm: 'pnpm install --ignore-scripts --no-frozen-lockfile --config.minimum-release-age=0',
  yarn: 'yarn install',
}

function run(command, cwd, env, log) {
  return new Promise((resolve) => {
    const start = performance.now()
    const out = fs.createWriteStream(log)
    const child = spawn('bash', ['-c', command], { cwd, env, stdio: ['ignore', 'pipe', 'pipe'] })
    for (const stream of [child.stdout, child.stderr]) stream.on('data', (text) => out.write(text))
    child.on('close', (code) => {
      out.end()
      resolve({ code, time: performance.now() - start })
    })
  })
}

/** What each package of Tailwind is for a kind of build. */
function versionsFor(kind, major) {
  const all = { tailwindcss: VERSIONS[major] }
  if (major === 4) for (const part of PARTS) all[`@tailwindcss/${part}`] = VERSIONS[4]
  if (kind === 'go4wind') for (const name of Object.keys(all)) all[name] = `npm:@go4wind/${name.replace('@tailwindcss/', '')}@${all[name]}`
  return all
}

/** Changes the versions in the files of a project, which git has as they were. */
function change(dir, project, kind) {
  const files = (project.packages ?? ['package.json']).map((entry) => (typeof entry === 'string' ? { file: entry, major: project.major ?? 4 } : entry))
  for (const { file, major } of files) {
    const name = path.join(dir, file)
    const about = JSON.parse(fs.readFileSync(name, 'utf8'))
    const all = versionsFor(kind, major)
    for (const group of ['dependencies', 'devDependencies']) {
      for (const [name, version] of Object.entries(all)) if (about[group]?.[name]) about[group][name] = version
    }
    fs.writeFileSync(name, JSON.stringify(about, null, 2) + '\n')
  }
  const all = project.everywhere === false ? {} : versionsFor(kind, project.major ?? 4)
  if (project.manager === 'pnpm') {
    const name = path.join(dir, 'pnpm-workspace.yaml')
    let text = fs.existsSync(name) ? fs.readFileSync(name, 'utf8') : ''
    const lines = Object.entries({ ...all, ...project.pins }).map(([name, version]) => `  '${name}': '${version}'\n`).join('')
    for (const name of Object.keys(all)) text = text.replace(new RegExp(`^  ['"]?${name}['"]?: .*\\n`, 'm'), (line, at) => (text.lastIndexOf('\noverrides:', at) > text.lastIndexOf('\ncatalog:', at) ? '' : line))
    text = /^overrides:/m.test(text) ? text.replace(/^overrides:.*\n/m, (line) => line + lines) : `${text}\noverrides:\n${lines}`
    fs.writeFileSync(name, text)
  } else {
    const name = path.join(dir, 'package.json')
    const about = JSON.parse(fs.readFileSync(name, 'utf8'))
    const field = project.manager === 'yarn' ? 'resolutions' : 'overrides'
    about[field] = { ...about[field], ...all, ...project.pins }
    fs.writeFileSync(name, JSON.stringify(about, null, 2) + '\n')
  }
}

/**
 * For npm, the commands that take the packages out and put them in again. After a change in
 * package.json alone, npm keeps a package of Tailwind that has the right version, because it
 * doesn't look at the name behind npm:. In a project of several packages they have to go from
 * all of them first, or npm shares the one that is left.
 */
function again(dir, project) {
  const out = { names: new Set(), folders: new Set() }
  const back = new Map() // the folders for each kind of install
  for (const entry of project.packages ?? ['package.json']) {
    const file = entry.file ?? entry
    const about = JSON.parse(fs.readFileSync(path.join(dir, file), 'utf8'))
    const folder = path.dirname(file) === '.' ? '' : ` -w ${path.dirname(file)}`
    for (const [group, flag] of [['dependencies', '--save-prod'], ['devDependencies', '--save-dev']]) {
      const names = Object.keys(about[group] ?? {}).filter(isTailwinds)
      if (!names.length) continue
      names.forEach((name) => out.names.add(name))
      out.folders.add(folder)
      const what = `${flag} ${names.map((name) => `'${name}@${about[group][name]}'`).join(' ')}`
      back.set(what, [...(back.get(what) ?? []), folder])
    }
  }
  const options = INSTALL.npm.replace('npm install', '')
  return [
    INSTALL.npm,
    `npm uninstall${options}${[...out.folders].join('')} ${[...out.names].join(' ')}`,
    ...[...back].map(([what, folders]) => `npm install${options}${folders.join('')} ${what}`),
  ].join(' && ')
}

/** Makes sure that the packages of a kind are what is installed for an app. */
function check(dir, app, kind) {
  const found = new Set()
  for (let at = path.join(dir, app.dir); at.startsWith(dir); at = path.dirname(at)) {
    for (const name of ['tailwindcss', ...PARTS.map((part) => `@tailwindcss/${part}`)]) {
      const file = path.join(at, 'node_modules', name, 'package.json')
      if (found.has(name) || !fs.existsSync(file)) continue
      const about = JSON.parse(fs.readFileSync(file, 'utf8'))
      found.add(name)
      if (about.name.startsWith('@go4wind/') !== (kind === 'go4wind') || !Object.values(VERSIONS).includes(about.version)) return `${file} is ${about.name} ${about.version}`
    }
  }
  return found.size ? '' : `no package of Tailwind for ${app.name}`
}

/** All CSS in a folder, by its file, without the names of source maps. */
function stylesheets(dir) {
  const found = {}
  for (const entry of fs.readdirSync(dir, { recursive: true, withFileTypes: true })) {
    const file = path.join(entry.parentPath, entry.name)
    if (entry.isFile() && entry.name.endsWith('.css') && !file.includes('node_modules')) {
      found[path.relative(dir, file)] = fs.readFileSync(file, 'utf8').replace(/\/\*# sourceMappingURL=\S+ \*\/\s*$/, '')
    }
  }
  return found
}

/**
 * The CSS to compare. Svelte names a component by the path of its file, and pnpm has the
 * versions of all that a package needs in this path, so these names differ with go4wind.
 */
const toCompare = (all) => JSON.stringify(Object.values(all).map((text) => text.replace(/\bsvelte-[a-z0-9]{5,7}\b/g, 'svelte-')).sort())

/** What a check says, without how long it took. Some look at many files at once, in another order each time. */
const saysOf = (file) => fs.readFileSync(file, 'utf8').replace(/\x1b\[[\d;]*m|\(node:\d+\) /g, '').replace(/\b\d+(\.\d+)?\s?(ms|s|seconds)\b/g, 'TIME').split('\n').sort().join('\n')

/**
 * Whether a build ended with an error only to recommend an upgrade. Next.js does that after
 * everything is built, if it has a newer version for security and sees that an agent runs it.
 */
const isOnlyAdvice = (log) => fs.readFileSync(log, 'utf8').includes('Error [SecurityFatalError]')

const middle = (times) => Math.round(times.toSorted((a, b) => a - b)[times.length >> 1])
let isSame = true
for (const [name, project] of Object.entries(projects)) {
  if (names.length && !names.includes(name)) continue
  const dir = path.join(folder, project.folder ?? name)
  const env = { ...base, PATH: `${path.join(dir, 'node_modules/.bin')}:${project.node ? `${project.node}:` : ''}${base.PATH}`, ...project.env }
  if (project.env?.NODE_OPTIONS && process.env.NODE_OPTIONS) env.NODE_OPTIONS = `${process.env.NODE_OPTIONS} ${project.env.NODE_OPTIONS}`
  const times = {}
  let failed = ''
  for (const kind of process.env.STEPS === 'compare' ? [] : kinds) {
    const to = path.join(results, name, kind)
    fs.mkdirSync(to, { recursive: true })
    const step = async (what, command, cwd = '.') => {
      const log = path.join(to, `${what}.log`)
      const { code, time } = await run(command, path.join(dir, cwd), env, log)
      if (code && !isOnlyAdvice(log)) failed ||= `${kind}: ${what} ends with ${code}, see ${path.join(to, `${what}.log`)}`
      return time
    }
    if (process.env.STEPS !== 'build') {
      await run('git checkout -q -- .', dir, env, path.join(to, 'git.log'))
      change(dir, project, kind)
      const time = await step('install', project.manager === 'npm' ? again(dir, project) : INSTALL[project.manager])
      console.log(`${name}: ${kind} installed in ${Math.round(time / 1000)} s`)
      for (const [i, [command, cwd]] of (project.prepare ?? []).entries()) if (!failed) await step(`prepare-${i + 1}`, command, cwd)
    }
    for (const app of project.apps.filter(({ name }) => (process.env.APPS ?? name).split(',').includes(name))) {
      failed ||= check(dir, app, kind)
      if (failed) break
      const out = path.join(dir, app.dir, app.out)
      const all = []
      for (let i = 0; i < runs && !failed; i++) {
        for (const old of [out, ...(app.caches ?? []).map((cache) => path.join(dir, app.dir, cache))]) fs.rmSync(old, { recursive: true, force: true })
        all.push(await step(`build-${app.name}`, app.build, app.dir))
      }
      if (failed) break
      ;(times[app.name] ??= {})[kind] = middle(all)
      const css = path.join(to, 'css', app.name)
      fs.rmSync(css, { recursive: true, force: true })
      for (const [file, text] of Object.entries(stylesheets(out))) {
        fs.mkdirSync(path.dirname(path.join(css, file)), { recursive: true })
        fs.writeFileSync(path.join(css, file), text)
      }
      console.log(`${name}: ${kind} built ${app.name} in ${Math.round(middle(all) / 100) / 10} s`)
    }
    for (const { name: what, dir: cwd, command } of failed ? [] : (project.checks ?? [])) {
      const log = path.join(to, `check-${what}.log`)
      const { code, time } = await run(command, path.join(dir, cwd), env, log)
      fs.appendFileSync(log, `\nends with ${code}\n`)
      ;(times[what] ??= {})[kind] = Math.round(time)
      console.log(`${name}: ${kind} did the check ${what} in ${Math.round(time / 100) / 10} s`)
    }
    if (failed) break
  }
  if (failed) {
    console.log(`FAILED ${name}: ${failed}`)
    isSame = false
    continue
  }
  if (['tailwind', 'go4wind'].some((kind) => !fs.existsSync(path.join(results, name, kind, 'css')))) continue // there is only one so far
  for (const app of project.apps) {
    const [theirs, ours] = ['tailwind', 'go4wind'].map((kind) => {
      const css = path.join(results, name, kind, 'css', app.name)
      return fs.existsSync(css) ? stylesheets(css) : {}
    })
    const [a, b] = [theirs, ours].map(toCompare)
    const size = Object.values(theirs).reduce((sum, text) => sum + text.length, 0)
    const same = a === b && size > 0
    isSame &&= same
    const { tailwind, go4wind } = times[app.name] ?? {}
    console.log(`${same ? 'same  ' : 'OTHER '} ${name}, ${app.name}: ${Object.keys(theirs).length} files, ${size} bytes; ${tailwind && go4wind ? `${tailwind} ms with Tailwind, ${go4wind} ms with go4wind` : ''}`)
  }
  for (const { name: what } of project.checks ?? []) {
    const [theirs, ours] = ['tailwind', 'go4wind'].map((kind) => saysOf(path.join(results, name, kind, `check-${what}.log`)))
    isSame &&= theirs === ours
    const { tailwind, go4wind } = times[what] ?? {}
    console.log(`${theirs === ours ? 'same  ' : 'OTHER '} ${name}, the check ${what}: ${theirs.split('\n').length} lines${tailwind ? `; ${tailwind} ms with Tailwind, ${go4wind} ms with go4wind` : ''}`)
  }
}
close()
process.exitCode = isSame ? 0 : 1
