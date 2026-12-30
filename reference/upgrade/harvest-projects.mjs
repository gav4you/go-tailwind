// Runs the tests that Tailwind has for its upgrade tool on whole projects, and records each
// run of the tool in them: the files before, the options, the files after, what it said.
// The oracle for TestUpgradeProjects.
//
// Run: (cd .. && npm ci) && cd reference/upgrade && npm ci && node harvest-projects.mjs <checkout> [part of a test's name]
//   <checkout>: a git checkout of tailwindlabs/tailwindcss, see tool.mjs
// Writes ../../testdata/tailwind4/upgrade-projects.json.gz. With part of a name it only prints.
import { AsyncLocalStorage } from 'node:async_hooks'
import { execSync } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import { pathToFileURL } from 'node:url'
import { writeFixture } from '../tailwind4/lib.mjs'
import { vitest } from '../tailwind4/vitest.mjs'
import { buildTool, bundle, environment, install, parallel, runTool, work } from './tool.mjs'

const [checkout, only] = process.argv.slice(2)
if (!checkout) throw new Error('usage: node harvest-projects.mjs <tailwindcss checkout> [part of a name]')
const tool = await buildTool(checkout)
const folder = path.resolve(checkout, 'integrations/upgrade')

// In place of Tailwind's own integrations/utils.ts
const utils = `
  import dedent from 'dedent'
  import { test as add } from 'vitest'
  export const [css, html, js, svg, ts, txt, json, yaml, jsx, tsx, vue, svelte] = Array(12).fill(
    (strings, ...values) => dedent(String.raw(strings, ...values)))
  export const candidate = (strings, ...values) => String.raw(strings, ...values)
  export const IS_WINDOWS = false
  export const fetchStyles = () => {}
  export const retryAssertion = async (fn) => fn()
  // One stops the tool while it writes, and looks for files that were cut off. That is a test of internal/edit here
  const skipped = /^interrupting /
  const flags = (test) => (name, config, fn, options) => options?.skip || skipped.test(name) || test(name, () => globalThis.__project(name, config, fn))
  export const test = flags(add)
  test.skip = () => {}
  test.only = test
`
const current = new AsyncLocalStorage() // the test that runs, because some run at a time

globalThis.__project = async (name, config, fn) => {
  const root = fs.realpathSync(fs.mkdtempSync(path.join(work, 'project-')))
  const write = (file, text) => {
    fs.mkdirSync(path.dirname(path.join(root, file)), { recursive: true })
    fs.writeFileSync(path.join(root, file), text)
  }
  const files = { '.gitignore': 'node_modules/', '.gitattributes': '* -text', 'pnpm-workspace.yaml': '', ...config.fs }
  for (const [file, text] of Object.entries(files)) {
    if (String(text).startsWith('symlink:')) {
      const full = path.join(root, file), target = path.join(root, file, String(text).slice('symlink:'.length))
      fs.mkdirSync(path.dirname(full), { recursive: true })
      fs.mkdirSync(path.dirname(target), { recursive: true })
      fs.symlinkSync(target, full)
    } else write(file, text)
  }
  write('pnpm-lock.yaml', '')
  const missing = install(root)
  if (missing.length) console.log(`${name}: without ${missing.join(', ')}`)

  const exec = async (command, { cwd = root, env } = {}) => {
    const words = command.split(/\s+/)
    const at = words.findIndex((word) => word === 'upgrade' || word === '@tailwindcss/upgrade')
    if (at < 0 || !/^(pnpm|npx)$/.test(words[0])) {
      // The packages are here already, and none is built
      if (/^npx bun install$/.test(command)) command = 'bun install'
      if (/^pnpm exec tailwindcss/.test(command)) return // the stylesheet that comes out of it isn't checked here
      const out = execSync(command, { cwd, env: { ...environment(root), ...env }, encoding: 'utf8', stdio: 'pipe' })
      if (/ install$/.test(command)) install(root)
      return out
    }
    const dirty = isDirty(cwd, environment(root))
    const record = await runTool(tool, root, { args: words.slice(at + 1), cwd, env })
    current.getStore().runs.push({ test: current.getStore().name, dirty, ...record })
    if (record.status !== 0) {
      throw Object.assign(new Error(`Command failed: ${command}\n${record.output}`), { stdout: record.stdout ?? '', stderr: record.output })
    }
    return (record.stdout ?? '') + '\n\n' + record.output
  }
  const read = (file) => fs.readFileSync(path.resolve(root, file), 'utf8')
  const glob = (pattern) => fs.globSync(pattern, { cwd: root }).map((file) => [file, read(file)])
  await fn({
    root,
    exec: async (...args) => exec(...args),
    expect,
    fs: {
      read: async (file) => read(file), glob: async (pattern) => glob(pattern), write: async (file, text) => write(file, text),
      delete: async (file) => fs.unlinkSync(path.join(root, file)),
      dumpFiles: async (pattern) => dump(glob(pattern)),
      expectFileToContain: async (file, texts) => file === 'dist/out.css' || [texts].flat().forEach((text) => expect(read(file)).toContain(text)),
      expectFileNotToContain: async (file, texts) => texts.forEach((text) => expect(read(file)).not.toContain(text)),
    },
  })
  await Promise.all(current.getStore().pending)
  fs.rmSync(root, { recursive: true, force: true })
}

// Of the files in the order of Tailwind's own dumpFiles
function dump(files) {
  const parts = ([file]) => file.split('/'), first = (a, z, is) => is(z) - is(a)
  return `\n${files.sort((a, z) => {
    const [as, zs] = [parts(a), parts(z)]
    if (as.length !== zs.length) return as.length - zs.length
    for (let i = 0; i < as.length - 1; i++) if (as[i] !== zs[i]) return as[i].localeCompare(zs[i])
    return first(as.at(-1), zs.at(-1), (name) => name.startsWith('index')) || a[0].localeCompare(z[0])
  }).map(([file, text]) => `--- ${file} ---\n${text.replace(/[\s\n]*\/\*![\s\S]*?\*\/[\s\n]*/g, '') || '<EMPTY>'}`).join('\n\n').trim()}\n`
}

// What Tailwind expects has to come out here as well, or a project isn't set up right
let checked = 0
const wrong = (what) => console.log(`${current.getStore().name}: not as expected\n${what}`)
function expect(value) {
  if (typeof value === 'function') {
    current.getStore().pending.push(Promise.resolve().then(value).catch(() => {}))
    return { rejects: { toThrowErrorMatchingInlineSnapshot() {} } }
  }
  const check = (ok, what) => { checked++; if (!ok) wrong(what) }
  const has = (text) => (text instanceof RegExp ? text.test(value) : value.includes(text))
  const matchers = (yes) => ({
    toMatchInlineSnapshot(text) {
      const indent = /^([ \t]*)\S/m.exec(text)?.[1] ?? ''
      let want = text.replaceAll(`\n${indent}`, '\n').trim()
      if (typeof value === 'string') want = want.replace(/^"|"$/g, '').replaceAll('--- ./', '--- ')
      else [value, want] = [JSON.stringify(value), JSON.stringify(Function(`return ${want}`)())]
      check(value === want, `--- got\n${value}\n--- want\n${want}`)
    },
    toContain: (text) => check(has(text) === yes, `${yes ? 'lacks' : 'has'} ${text}\n${value}`),
    toMatch: (text) => check(has(text) === yes, `${yes ? 'lacks' : 'has'} ${text}\n${value}`),
    toBe: (other) => check((value === other) === yes, `is ${value}, not ${other}`),
    toEqual: (other) => check((JSON.stringify(value) === JSON.stringify(other)) === yes, `is ${value}, not ${other}`),
    toHaveProperty: (name) => check((name in value) === yes, `${yes ? 'lacks' : 'has'} ${name}`),
    toMatchObject: (other) => check(Object.keys(other).every((key) => key in value), `lacks one of ${Object.keys(other)}`),
  })
  return { ...matchers(true), not: matchers(false) }
}
Object.assign(expect, { stringMatching: () => 0, stringContaining: () => 0, any: () => 0, objectContaining: () => 0 })

function isDirty(cwd, env) {
  try {
    return execSync('git status --porcelain', { cwd, env, encoding: 'utf8', stdio: 'pipe' }).trim() !== ''
  } catch {
    return undefined // not a git repository
  }
}

const all = []
for (const file of ['index', 'js-config', 'upgrade-errors']) {
  const entry = path.join(folder, `${file}.test.ts`)
  const outfile = await bundle({
    checkout, entry, name: file, shims: { vitest, utils },
    plugins: [{ name: 'utils', setup: (build) => build.onResolve({ filter: /^\.\.\/utils$/ }, () => ({ path: 'utils', namespace: 'shim' })) }],
    define: { __dirname: JSON.stringify(folder) },
  })
  await import(pathToFileURL(outfile))
  for (const { name, fn } of globalThis.__vitest.tests) all.push({ name: `${file} > ${name}`, fn, runs: [], pending: [] })
}
const tests = all.filter((test) => !only || test.name.includes(only))
let failed = 0
await parallel(tests, (test) => current.run(test, async () => {
  try {
    await test.fn()
  } catch (error) {
    failed++
    console.log('failed:', test.name, error.message)
  }
}))
const projects = tests.flatMap((test) => test.runs)
console.log(`${tests.length} of ${all.length} tests, ${failed} failed, ${projects.length} runs, ${checked} checks`)
if (only) for (const { output, changed, commands } of projects) console.log(output, changed, commands)
else writeFixture('upgrade-projects', { projects })
