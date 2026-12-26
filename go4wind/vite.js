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
//   command   the program, or a list of the program and its arguments (default: the one
//             that wrote this file)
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
  const { command = go4wind, optimize = true } = options
  let config
  const finders = new Map() // by environment
  const said = new Map() // the warnings of the last answer, by stylesheet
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
        for (const warning of answer.warnings) if (!said.get(id)?.includes(warning)) this.warn(warning)
        if (answer.error) throw mistake(answer.error, id, config)
        said.set(id, answer.warnings)
        if (!answer.unchanged) return { code: answer.css, map: answer.map ?? null }
      },
    },
    hotUpdate: addStylesheets,
    handleHotUpdate: addStylesheets, // its name in Vite 5
  })
}

// addStylesheets adds the stylesheets that a changed file has classes for. Up to version 6,
// Vite forgets them when the page could load the file, but has not yet, as with import().
function addStylesheets({ modules }) {
  const waiting = modules.filter((file) => file.isSelfAccepting === undefined)
  const stylesheets = waiting.flatMap((file) => [...file.importers].filter(({ id }) => id && isStylesheet(id)))
  if (stylesheets.length) return [...modules, ...stylesheets]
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

