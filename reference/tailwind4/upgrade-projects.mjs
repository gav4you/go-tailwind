// Runs Tailwind's upgrade tool on the projects of its own integration tests, and records the
// files before and after: the oracle for TestUpgradeProjects.
//
// Run: cd reference/tailwind4 && npm ci && node upgrade-projects.mjs <checkout>
//   <checkout>: a git checkout of tailwindlabs/tailwindcss, see upgrade-tool.mjs, which also
//   says what else has to be installed
// Writes ../../testdata/tailwind4/upgrade-projects.json.gz.
import { spawnSync } from 'node:child_process'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { pathToFileURL } from 'node:url'
import { writeFixture } from './lib.mjs'
import { build, clean, modules } from './upgrade-tool.mjs'

const checkout = process.argv[2]
if (!checkout) throw new Error('usage: node upgrade-projects.mjs <tailwindcss checkout>')
const tests = (globalThis.__tests = [])

// ---- the tests, without what runs them ----

const shims = {
  utils: `import dedent from 'dedent'
    const add = (name, config, run) => globalThis.__tests.push({ name: globalThis.__file + ' > ' + name, config, run })
    const each = (rows) => (name, config, run) => rows.forEach((row) => add(name + ' ' + JSON.stringify(row), config, (context) => run(context, row)))
    export const test = Object.assign(add, { skip() {}, only: add, debug: add, each })
    export const describe = Object.assign((name, run) => run(), { each: (rows) => (name, run) => rows.forEach((row) => run(...[row].flat())) })
    export const css = dedent, html = dedent, js = dedent, json = dedent, ts = dedent, txt = dedent, yaml = dedent, svg = dedent, jsx = dedent
    export const candidate = String.raw
    export const binary = (data) => data
    export const retryAssertion = async (run) => run()
    export const IS_WINDOWS = false`,
  vitest: `export const expect = () => {}
    export const describe = (name, run) => run()
    export const it = () => {}
    export const beforeEach = () => {}
    export const vi = {}`,
}
const plugin = {
  name: 'tests',
  setup(build) {
    build.onResolve({ filter: /^\.\.\/utils$/ }, () => ({ path: 'utils', namespace: 'shim' }))
    build.onResolve({ filter: /^vitest$/ }, () => ({ path: 'vitest', namespace: 'shim' }))
    build.onLoad({ filter: /.*/, namespace: 'shim' }, ({ path: name }) => ({ contents: shims[name], loader: 'js', resolveDir: modules }))
  },
}
for (const file of ['index', 'js-config', 'upgrade-errors']) {
  globalThis.__file = file
  await import(pathToFileURL(await build(checkout, `test-${file}`, { entryPoints: [path.resolve(checkout, `integrations/upgrade/${file}.test.ts`)] }, [plugin])))
}

// ---- running them ----

const tool = await build(checkout, 'tool', { entryPoints: [path.resolve(checkout, 'packages/@tailwindcss-upgrade/src/index.ts')] })
const work = fs.mkdtempSync(path.join(os.tmpdir(), 'tw4-upgrade-'))

const write = (root, name, text) => {
  fs.mkdirSync(path.dirname(path.join(root, name)), { recursive: true })
  fs.writeFileSync(path.join(root, name), text)
}

function read(root, folder = '') {
  const files = {}
  for (const entry of fs.readdirSync(path.join(root, folder), { withFileTypes: true })) {
    const name = path.join(folder, entry.name)
    if (entry.name === 'node_modules') continue
    if (entry.isDirectory()) Object.assign(files, read(root, name))
    else files[name] = fs.readFileSync(path.join(root, name), 'utf8')
  }
  return files
}

/** Something that has everything and does nothing, for what the tests check. */
const anything = () =>
  new Proxy(function () {}, {
    get: (_, key) => (key === 'then' ? undefined : key === Symbol.toPrimitive ? () => '' : anything()),
    apply: () => anything(),
  })

const projects = []
for (const [i, test] of tests.entries()) {
  const root = path.join(work, String(i))
  fs.mkdirSync(root)
  for (const [name, text] of Object.entries(test.config.fs ?? {})) write(root, name, text)
  // The tool may write to its own version of Tailwind
  fs.mkdirSync(path.join(root, 'node_modules'), { recursive: true })
  for (const name of fs.readdirSync(modules)) {
    const to = path.join(root, 'node_modules', name)
    if (name.startsWith('.') || fs.existsSync(to)) continue
    const from = fs.realpathSync(path.join(modules, name))
    if (name === 'tailwindcss') fs.cpSync(from, to, { recursive: true })
    else fs.symlinkSync(from, to)
  }
  if (!fs.existsSync(path.join(root, '.gitignore'))) write(root, '.gitignore', 'node_modules/\n')

  const project = { name: test.name, major: /"tailwindcss":\s*"\^?3/.test(test.config.fs?.['package.json'] ?? '') ? 3 : 4 }
  const context = {
    root,
    expect: anything(),
    fs: Object.assign(anything(), {
      write: async (name, text) => write(root, name, text),
      read: async (name) => fs.readFileSync(path.join(root, name), 'utf8'),
      delete: async (name) => fs.rmSync(path.join(root, name), { force: true }),
      glob: async () => [],
      dumpFiles: async () => '',
    }),
    // Only the first upgrade of a project counts
    exec: async (command, options) => {
      if (!command.includes('upgrade') || project.before) return ''
      const cwd = options?.cwd ?? root
      project.args = command.replace(/.*?upgrade\S*/, '').split(/\s+/).filter((arg) => arg && arg !== '--force')
      project.folder = path.relative(root, cwd)
      // With the packages that are part of the test
      const packages = Object.entries(test.config.fs ?? {}).filter(([name]) => name.startsWith('node_modules/'))
      project.before = { ...read(root), ...Object.fromEntries(packages) }
      const run = spawnSync('node', [tool, '--force', ...project.args], { cwd, env: { ...process.env, TAILWIND_MAJOR: String(project.major), NO_COLOR: '1' }, encoding: 'utf8', timeout: 90000 })
      project.after = read(root)
      if (run.status !== 0) project.failed = true
      return run.stdout + run.stderr
    },
    spawn: async () => anything(),
    gitRepo: async () => anything(),
  }
  let problem = ''
  try {
    await test.run(context)
  } catch (error) {
    problem = String(error).split('\n')[0]
  }
  if (project.before) projects.push(project)
  console.log(`${test.name}: Tailwind ${project.major}${project.before ? '' : ', not run'}${project.failed ? ', failed' : ''} ${problem}`)
}
fs.rmSync(work, { recursive: true })
clean()
console.log(`${projects.length} projects`)
writeFixture('upgrade-projects', { projects })
