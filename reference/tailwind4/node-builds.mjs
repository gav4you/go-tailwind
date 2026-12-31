// What make-postcss-fixtures.mjs, make-vite-fixtures.mjs, make-webpack-fixtures.mjs and
// make-bun-fixtures.mjs share. They build projects with one of npm's plugins for Node and
// with the one that go4wind has for the same build.
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import childProcess from 'node:child_process'
import { syncBuiltinESMExports } from 'node:module'
import { fileURLToPath } from 'node:url'
import { gunzipSync } from 'node:zlib'
import { readFixture, root as installed } from './lib.mjs'

export const top = path.join(path.dirname(fileURLToPath(import.meta.url)), '../..')
const modules = path.dirname(installed)

/** Whether the Go tests can use what the plugins do here. */
export const isForRecords = path.sep === '/' && !process.versions.bun // on Windows the paths are others, and in Bun there is no talk

/** What go4wind's plugin and go4wind wrote to each other. */
export const talk = []

/** A recording of other random stylesheets, see stylesheets.mjs. Then only these are built. */
export const others = process.env.TAILWIND4_STYLESHEETS

// npm goes on to look for the files that a stylesheet imports after it has stopped at a
// mistake, and nothing waits for what comes of that
process.on('unhandledRejection', () => {})

const { spawn } = childProcess
childProcess.spawn = (file, args, options) => {
  if (!args.includes('-stdio')) return spawn(file, args, options)
  // Windows removes no folder that a program runs in
  const child = spawn(file, args, { ...options, cwd: top })
  const write = child.stdin.write.bind(child.stdin)
  child.stdin.write = (line) => {
    const { cwd, ...message } = JSON.parse(line) // the Go tests run several builds at a time in one process
    talk.push(message)
    return write(line)
  }
  let rest = ''
  child.stdout.on('data', (text) => {
    const lines = (rest + text).split('\n')
    rest = lines.pop()
    talk.push(...lines.map((line) => JSON.parse(line)).filter((answer) => answer.find))
  })
  return child
}
syncBuiltinESMExports()

/** Builds go4wind, and has it write one of its plugins. */
export function buildProgram(option, name) {
  const folder = fs.mkdtempSync(path.join(os.tmpdir(), 'go4wind-'))
  process.on('exit', () => remove(folder))
  const program = path.join(folder, 'go4wind.exe')
  childProcess.execFileSync('go', ['build', '-o', program, './cmd/go4wind'], { cwd: top, stdio: 'inherit' })
  childProcess.execFileSync(program, [option, '-o', path.join(folder, name)], { stdio: 'inherit' })
  return program
}

/** Removes a folder for temporary files. A search makes one for each round, which would fill the disk. */
export function remove(folder) {
  try {
    fs.rmSync(folder, { recursive: true, force: true, maxRetries: 5 })
  } catch {
    // On Windows this can't remove the file of a program that still runs
  }
}

/** Returns the file that version 1.1.0 writes. Projects keep it, so it has to work with every newer go4wind. */
export function olderPlugin(name) {
  return path.join(top, 'testdata', 'plugins', '1.1.0', name)
}

/** Runs a script once for each processor, with the number of its part. */
export async function runParts(script, args) {
  const parts = os.availableParallelism()
  const others = Array.from({ length: parts }, (_, part) => spawn(process.execPath, [fileURLToPath(script), ...args, part, parts], { stdio: 'inherit' }))
  const codes = await Promise.all(others.map((other) => new Promise((resolve) => other.on('exit', resolve))))
  return codes.every((code) => code === 0)
}

/** Writes the files of a project to a new folder, with the npm packages. */
export function write(files) {
  const folder = fs.realpathSync.native(fs.mkdtempSync(path.join(os.tmpdir(), 'tw4-node-'))) // native: without RUNNER~1
  writeFiles(folder, files)
  const inside = path.join(folder, 'node_modules')
  if (!fs.existsSync(inside)) fs.symlinkSync(modules, inside, 'junction')
  else for (const name of ['tailwindcss', '@tailwindcss']) fs.symlinkSync(path.join(modules, name), path.join(inside, name), 'junction')
  return folder
}

export function writeFiles(folder, files) {
  for (const [name, text] of Object.entries(files)) {
    fs.mkdirSync(path.dirname(path.join(folder, name)), { recursive: true })
    fs.writeFileSync(path.join(folder, name), text)
  }
}

/** Saves some files of a project. Their time says that they are others than before. */
export function saveEdit(folder, files, number) {
  writeFiles(folder, files)
  for (const name of Object.keys(files)) fs.utimesSync(path.join(folder, name), new Date(), new Date(Date.now() + number * 1000))
}

/** Takes back all edits. */
export function undoEdits(folder, files, edits = []) {
  for (const name of Object.keys(Object.assign({}, ...edits))) {
    if (files[name] === undefined) fs.rmSync(path.join(folder, name))
  }
  writeFiles(folder, files)
}

/** Returns a function that shortens the name of a file in a project. */
export function shortener(folder) {
  // Tailwind's own stylesheets are in go4wind, and have no folder there
  const own = [fs.realpathSync(modules), process.cwd()].map((folder) => path.join(folder, 'tailwindcss') + path.sep)
  return (file) => {
    if (!file) return '<no file>'
    file = path.normalize(file) // Vite has slashes in it on Windows too
    const start = own.find((start) => file.startsWith(start))
    return (start ? `tailwindcss/${file.slice(start.length)}` : path.relative(folder, file) || '.').replaceAll(path.sep, '/')
  }
}

/** Returns a message with a short name for the folder of a project, and slashes after that. */
export function shortMessage(text, folder) {
  for (const name of [folder, folder.replaceAll(path.sep, '/')]) text = text.replaceAll(name, 'DIR')
  return text.replace(/DIR[\w\\/.-]+/g, (name) => name.replaceAll(path.sep, '/'))
}

/** The same as JSON, with names for the folders of a project. */
export function withoutFolders(data, folder) {
  let text = JSON.stringify(data)
  for (const [real, name] of [[folder, 'DIR'], [fs.realpathSync(modules), 'DIR/node_modules']]) {
    for (const path of [real, real.replaceAll('\\', '/')]) text = text.replaceAll(JSON.stringify(path).slice(1, -1), name)
  }
  return JSON.parse(text)
}

/**
 * Compares two outputs. npm's minifier computes colors with functions of the
 * system, so on others than Linux the last digit can be another one, or there is
 * one more, which moves what comes after it.
 */
function isSame(a, b) {
  if (a === b || process.platform === 'linux') return a === b
  const number = /\d*\.\d+/g
  const column = /:\d+\(\d+\)/g
  const [x, y] = [a, b].map((text) => text.match(number) ?? [])
  const [p, q] = [a, b].map((text) => text.replace(number, '#').replace(column, ''))
  return p === q && x.every((n, i) => Math.abs(n - y[i]) <= 1e-5 * n)
}

let count = 0
const differing = []

/** Compares what two plugins did for a case, and prints the differences. */
export function check(name, want, got) {
  // npm looks for all files that a stylesheet names at the same time, and stops at the
  // first mistake. Which of the others it has reported by then varies, and with two
  // mistakes also which one it is. go4wind reads one stylesheet after the other, up to
  // the one with the mistake
  if (want.error && got.error && want.error !== got.error && /@(import|reference)\b.*@(import|reference)\b/s.test(name)) Object.assign(want, got)
  const wrong = String(got.at).replace(/:\d+:\d+$/, '')
  if (want.error && want.files?.every((file) => got.files.includes(file) || (file.endsWith('.css') && file !== wrong))) want.files = got.files
  // go4wind says at which rule the minifier stops. npm's place is one in the CSS that
  // Tailwind made
  if (want.error && got.error?.startsWith(`go4wind: ${want.error}, in "`)) [want.error, want.at] = [got.error, got.at]
  // npm prints most of what its minifier leaves out to the console, in other words, and
  // says nothing about a ( that nothing closes, an @import that nothing ends and the name of
  // a variant behind @theme
  got.warnings = got.warnings?.filter((text) => !/: (left out `|Missing closing \), so |a semicolon is missing at the end of this rule)|^Tailwind passes over the word `/.test(text))
  const problems = []
  for (const key of new Set([...Object.keys(want), ...Object.keys(got)])) {
    // Half of a character, as in a name that npm cuts, is none in Go
    const [w, g] = [want[key], got[key]].map((v) => (Array.isArray(v) ? v.join('\n') : String(v)).toWellFormed())
    if (isSame(w, g)) continue
    let i = 0
    while (i < w.length && w[i] === g[i]) i++
    problems.push(`${key}, character ${i}\n    want ${JSON.stringify(w.slice(Math.max(0, i - 60), i + 120))}\n    got  ${JSON.stringify(g.slice(Math.max(0, i - 60), i + 120))}`)
  }
  count++
  if (problems.length) {
    differing.push(name)
    console.log(`${name}\n  ${problems.join('\n  ')}`)
  }
}

/** Prints how many cases were the same, and ends. */
export function finish(ok = true) {
  console.log(`${count} stylesheets, ${differing.length} not the same`)
  process.exit(ok && !differing.length ? 0 : 1) // go4wind is still running
}

/** The messages of V8, and of Bun's engine, for a mistake that npm's plugins do not expect. */
export const CRASH = /^(Cannot read properties of undefined|undefined is not an object)/

/** For a mistake of which the case doesn't say where it is. */
export const UNKNOWN = 'nobody knows where'

/** The projects that make-cli-fixtures.mjs builds with Tailwind's command. */
export function projects() {
  const folder = path.join(top, 'testdata/tailwind4/projects')
  return fs.readdirSync(folder).flatMap((name) => {
    const [head, ...parts] = fs.readFileSync(path.join(folder, name), 'utf8').replaceAll('\r\n', '\n').split(/^-- (.+) --\n/m)
    const files = {}
    for (let i = 0; i < parts.length; i += 2) if (!['want.css', 'error'].includes(parts[i])) files[parts[i]] = parts[i + 1]
    const { input: from, dir } = Object.fromEntries([...head.matchAll(/^(\w+): (.+)$/gm)].map(([, key, value]) => [key, value]))
    return from ? [{ name, files, from, dir, at: UNKNOWN }] : []
  })
}

/** The stylesheets that other scripts recorded, those that need no files from elsewhere. */
export function recorded() {
  return (others ? JSON.parse(gunzipSync(fs.readFileSync(others))).cases : [...upstream(), ...readFixture('stylesheets').cases])
    .filter(({ sheets, builds }) => builds && (sheets ?? []).every(({ from, base }) => from === '/base' && base === from))
    .map(({ test, css, sheets = [], builds }) => ({
      name: `${test ?? 'random'}: ${css}`,
      files: {
        'src/app.css': css,
        'index.html': builds.flatMap(({ candidates }) => candidates).join('\n'),
        // PostCSS doesn't count a byte order mark, and npm does in a file that is imported
        ...Object.fromEntries(sheets.map(({ id, content }) => [`src/${id}`, content.replace(/^\ufeff/, '')])),
      },
      at: UNKNOWN,
    }))
}

/** The stylesheets of Tailwind's own tests. */
function upstream() {
  const { files } = readFixture('upstream')
  return Object.entries(files).flatMap(([file, tests]) => tests.map((c) => ({ ...c, test: `${file}: ${c.test}` })))
}
