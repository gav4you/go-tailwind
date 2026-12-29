// The Vite plugin of go4wind, which takes the place of @tailwindcss/vite.
// https://github.com/gav4you/go4wind#in-a-node-build
//
//   // vite.config.js, next to this file
//   import tailwindcss from './go4wind.js'
//
//   export default {
//     plugins: [tailwindcss()],
//   }
//
// The CSS is built by go4wind, a program written in Go. This file only takes the
// stylesheets there and back. `go4wind -vite-plugin` prints it. In a project with
// TypeScript, call it go4wind.ts.
//
// Options:
//   command   the program, or a list of the program and its arguments (default: 'go4wind')
//   optimize  whether to optimize and minify the CSS of a production build, or
//             { minify: false } to only optimize it, as for @tailwindcss/vite (default: true,
//             but it is not minified if the option build.cssMinify of Vite is false)

/* eslint-disable */
// @ts-nocheck
import { spawn } from 'node:child_process'
import path from 'node:path'

// The ids that Vite has for stylesheets, some of which are in other files. The
// last ones are style blocks in HTML.
const include = [/^[^?]*[^/?]\.css(\?|$)/, /&lang\.css/, /[?&]index=\d+\.css$/]
const exclude = [/\/\.vite\//, /[?&](worker|sharedworker|raw|url)\b/, /\?commonjs-proxy/]
const isStylesheet = (id) => include.some((ids) => ids.test(id)) && !exclude.some((ids) => ids.test(id))

export default (options = {}) => {
  // In the line above, TypeScript would allow only values of the same types as these
  const { command = 'go4wind', optimize = true } = options
  let config
  const finders = new Map() // by environment
  return plugin({
    name: 'go4wind',
    enforce: 'pre',
    configResolved(resolved) {
      config = resolved
    },
    // These two names are in pieces because they are class names too. Tailwind would
    // find them here, and make CSS for them in every project with this file.
    ['trans' + 'form']: {
      ['fil' + 'ter']: { id: { include, exclude } },
      async handler(css, id) {
        if (!isStylesheet(id)) return // Vite 6.2 and older ask for all files
        const isOptimized = config.command === 'build' && optimize !== false
        const environment = this.environment?.name ?? (config.build.ssr ? 'ssr' : 'client') // Vite 5 has none
        if (!finders.has(environment)) {
          finders.set(environment, createFinder(this.environment?.config ?? config, environment === 'ssr'))
        }
        const answer = await ask(
          command,
          {
            css,
            from: id,
            dir: config.root,
            optimize: isOptimized,
            minify: isOptimized && (typeof optimize === 'object' ? optimize.minify !== false : config.build.cssMinify !== false),
            vite: { file: path.resolve(id.replace(/\?.*$/, '')), environment, sourceMap: Boolean(config.css.devSourcemap) },
          },
          finders.get(environment),
        )

        for (const file of answer.files) this.addWatchFile(file)
        for (const { dir, glob } of answer.globs) {
          this.addWatchFile(path.posix.join(relativeTo(config.root, dir), glob))
        }
        for (const warning of answer.warnings) this.warn(warning)
        if (answer.error) throw mistake(answer.error, id, config)
        if (!answer.unchanged) return { code: answer.css, map: answer.map ?? null }
      },
    },
  })
}

// TypeScript would compare the plugin with the types of the project's version of
// Vite.
const plugin = (hooks) => hooks

const relativeTo = (folder, file) => path.relative(folder, file).replaceAll(path.sep, '/')

// mistake returns the error for a mistake in a stylesheet, or in one that it
// imports. Vite counts columns from 0.
function mistake({ reason, file, line, column }, id, { root, command }) {
  if (!line) return new Error(reason)
  if (file === id) return Object.assign(new Error(reason), { loc: { line, column: column - 1 } })
  const error = new Error(`${relativeTo(root, file)}:${line}:${column}: ${reason}`)
  // A build would show the line as one of the first stylesheet
  if (command === 'serve') error.loc = { file, line, column: column - 1 }
  return error
}

// createFinder returns a function that looks for a file that a stylesheet names,
// the way Vite does and with its aliases. That returns nothing when there is none.
function createFinder(config, isSSR) {
  const js = config.createResolver(config.resolve)
  const css = config.createResolver({
    ...config.resolve,
    extensions: ['.css'],
    mainFields: ['style'],
    conditions: ['style', 'development|production'],
    tryIndex: false,
    preferRelative: true,
  })
  return async ({ kind, name, base }) => {
    for (const aliasOnly of [true, false]) {
      let file = await (kind === 'css' ? css : js)(name, path.join(base, 'any.ts'), aliasOnly, isSSR)
      if (!file || file === name) continue
      if (file[0] === '.') file = path.resolve(base, file)
      if (path.isAbsolute(file) && file.endsWith('.css') === (kind === 'css')) return file
    }
  }
}

// The part of the plugins for PostCSS and Vite that starts go4wind and asks it for
// stylesheets.

// The programs that were started, by command. Each ends with this process. Vite
// loads its config anew when that is edited, and this file too, but goes on with
// the same programs.
const programs = (globalThis[Symbol.for('go4wind')] ??= new Map())

// ask returns the answer to a request. The program can ask back for a file, which
// find has to look for.
function ask(command, request, find) {
  command = [].concat(command)
  const key = JSON.stringify(command)
  if (!programs.has(key)) {
    programs.set(key, start(command, () => programs.delete(key)))
  }
  return programs.get(key)(request, find)
}

// start runs a program and returns the function that asks it for a stylesheet.
function start([file, ...args], onEnd) {
  const child = spawn(file, [...args, '-stdio'], { stdio: ['pipe', 'pipe', 'inherit'], windowsHide: true })
  const waiting = new Map()
  let lastId = 0

  // Node waits for the program only while there is an answer to come.
  for (const part of [child, child.stdin, child.stdout]) part.unref()

  let ended = false
  const end = (error) => {
    if (ended) return
    ended = true
    onEnd()
    for (const { reject } of waiting.values()) reject(error)
  }
  child.on('error', (error) => {
    end(error.code === 'ENOENT' ? new Error(notFound(file)) : error)
  })
  child.on('close', (code, signal) => {
    end(new Error(`go4wind: ${[file, ...args].join(' ')} -stdio ended (${signal || `exit code ${code}`})`))
  })
  child.stdin.on('error', () => {}) // it ended, which 'close' tells

  const send = (message) => child.stdin.write(JSON.stringify(message) + '\n')
  let rest = ''
  child.stdout.setEncoding('utf8')
  child.stdout.on('data', (text) => {
    const lines = text.split('\n')
    lines[0] = rest + lines[0]
    rest = lines.pop()
    for (const line of lines) {
      const answer = JSON.parse(line)
      const { id } = answer
      const { resolve, find } = waiting.get(id)
      if (answer.find) {
        find(answer.find).then(
          (found) => send({ id, found }),
          (error) => send({ id, error: error.message }),
        )
        continue
      }
      resolve(answer)
      waiting.delete(id)
    }
    if (waiting.size === 0) child.unref()
  })

  return (request, find) =>
    new Promise((resolve, reject) => {
      const id = ++lastId
      waiting.set(id, { resolve, reject, find })
      child.ref()
      send({ id, cwd: process.cwd(), ...request })
    })
}

const notFound = (file) => `go4wind: the program ${file} was not found. Install it with
  go install github.com/gav4you/go4wind/cmd/go4wind@latest
or say how to run it with the option \`command\`, such as ['go', 'tool', 'go4wind'].`
