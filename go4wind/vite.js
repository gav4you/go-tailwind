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
import { randomUUID } from 'node:crypto'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { setTimeout as sleep } from 'node:timers/promises'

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
  const sheets = new Map() // the last answer for each stylesheet in each environment
  const servers = new Set() // Nuxt has two with the same plugin
  const runs = new Map() // the last build of each stylesheet in each environment
  let timer
  let buildId, built // the environments that were built since there is this id
  // For `vite build --watch`
  const isBuilding = new Map() // for each environment with an open watcher, whether it builds right now
  const contexts = new WeakMap() // the one of buildStart, by what is in both, for Vite 5 to 7
  let builtAt, nextLook, signal, outputs
  let lookTime = 10 // about how long one look for other classes takes
  const missed = new Map() // the date of each file that was saved while it was not watched
  const noticed = new Map() // the date of each file that Vite has seen change, by environment
  const isWatched = ({ meta }) => config.command === 'build' && meta?.watchMode
  const stylesheets = plugin({
    name: 'go4wind',
    enforce: 'pre',
    configResolved(resolved) {
      config = resolved
      startBuild()
    },
    // Vitest 5 keeps what plugins return for a file until that file changes, and version 4
    // does if it is told to. But a stylesheet comes from other files too
    configureVitest({ defineCacheKeyGenerator, experimental_defineCacheKeyGenerator }) {
      const define = defineCacheKeyGenerator ?? experimental_defineCacheKeyGenerator
      define?.(({ id }) => (isStylesheet(id) ? false : undefined))
    },
    // These two names are in pieces because they are class names too. Tailwind would
    // find them here, and make CSS for them in every project with this file.
    ['trans' + 'form']: {
      ['fil' + 'ter']: { id: { include, exclude } },
      async handler(css, id, { ssr } = {}) {
        if (!isStylesheet(id)) return // Vite 6.2 and older ask for all files
        const isOptimized = config.command === 'build' && optimize !== false
        const { name } = this.environment ?? {} // Vite 5 has no environments
        const environment = name ?? (config.build.ssr ? 'ssr' : 'client')
        if (!finders.has(environment)) {
          finders.set(environment, createFinder(this.environment?.config ?? config, environment === 'ssr'))
        }
        const request = {
          css,
          from: id,
          dir: config.root,
          optimize: isOptimized,
          minify: isOptimized && (typeof optimize === 'object' ? optimize.minify !== false : config.build.cssMinify !== false),
          vite: { file: fileOf(id), environment, sourceMap: Boolean(config.css.devSourcemap) },
        }
        if (config.command === 'build' && !config.build.watch && !this.meta?.watchMode) request.vite.build = buildId
        const build = () => ask(command, request, finders.get(environment))
        // The date of a file can be behind this clock by so many milliseconds
        const start = Date.now() - (process.platform === 'win32' ? 20 : 4)
        const key = `${name ?? ssr} ${id}`
        runs.set(key, { text: css, build, start, going: build() })
        const { answer, ...run } = await lastRun(key)

        const watched = isWatched(this)
        const context = contexts.get(this.meta) ?? this
        for (const file of answer.files) if (!watched || !isOutput(file)) context.addWatchFile(file)
        // In such a build, the watcher of Vite 5 to 7 ignores what matches a pattern that is gone
        for (const { dir, glob } of watched ? [] : answer.globs) {
          context.addWatchFile(path.posix.join(relativeTo(config.root, dir), glob))
        }
        for (const warning of answer.warnings) if (!said.get(id)?.includes(warning)) this.warn(warning)
        // Other files can matter if some have classes, or if one is missing. A source that is not there yet has no glob
        const scans = answer.globs.length > 0 || run.text.includes('@source') || Boolean(answer.error)
        sheets.set(key, { ...answer, id, environment: name, scans, build: run.build, start: run.start })
        if (watched && (signal ??= createSignal(config.root))) context.addWatchFile(signal)
        if (answer.error) throw mistake(answer.error, id, config)
        said.set(id, answer.warnings)
        const code = answer.unchanged ? run.text : answer.css
        if (code !== css) return { code, map: answer.map ?? null }
      },
    },
    // After the other plugins, because some would take a stylesheet for a module of the file
    hotUpdate: { order: 'post', handler: addStylesheets },
    handleHotUpdate: { order: 'post', handler: addStylesheets }, // its name in Vite 5
    // Vite only updates a stylesheet when a file changes that it was made from, and a new
    // file is none. So this builds it again when there is one in Vite's folder, and before a
    // page loads it, because the file can also be where Vite does not look, such as in a
    // folder with the templates of a Go program
    configureServer(server) {
      servers.add(server)
      server.watcher.on('add', () => {
        clearTimeout(timer) // often many come at once
        timer = setTimeout(lookAgain, 50, isUsed)
      })
      server.middlewares.use(({ url }, _, next) => {
        const isWanted = (module) => isBuilt(module) && url.includes(encodeURI(path.basename(module.file))) // Vite builds the others
        lookAgain(isWanted).then(() => next(), next)
      })
    },
    // `vite build --watch` builds again only when a file changes that it knows. So between
    // two builds this looks for other classes itself
    buildStart() {
      const { name } = this.environment ?? {}
      if (built.has(name)) startBuild()
      built.add(name)
      if (isWatched(this)) {
        isBuilding.set(name, true)
        if (!this.meta.rolldownVersion) contexts.set(this.meta, this)
      }
      stopLooking()
    },
    // The next build has this change. It can begin within the milliseconds that a date is off
    watchChange(file) {
      if (isWatched(this)) noticed.set(`${this.environment?.name} ${file.replaceAll(path.sep, '/')}`, dateOf(file))
    },
    // Vite 5 to 7 keep the result for a stylesheet until a file changes that was named with it. But
    // of such a file they hear nothing any more once an editor has put another one in its place. So
    // the files are named for the whole build, and each build makes the stylesheets again. The first
    // plugin with an answer decides, so there is none for other modules
    shouldTransformCachedModule: { order: 'pre', handler: ({ id }) => isStylesheet(id) || undefined },
    buildEnd() {
      const { name } = this.environment ?? {}
      if (isBuilding.has(name)) isBuilding.set(name, false)
    },
    closeBundle: {
      order: 'post', // others can write files here
      sequential: true,
      handler() {
        builtAt = Date.now() + 100 // on Windows, the date of a file can be ahead of this clock
        lookLater(1000)
      },
    },
    closeWatcher() {
      isBuilding.delete(this.environment?.name)
      lookLater(1000) // in SvelteKit it is the one for the browser, and that for the server stays open
    },
  })
  // Svelte's plugin has the styles of a component from the last time that it read that. If several files are
  // saved at once, a page can ask for them before it does that again, and Vite would keep the old ones
  const components = plugin({
    name: 'go4wind:components',
    enforce: 'post',
    apply: 'serve',
    ['trans' + 'form']: {
      ['fil' + 'ter']: { id: /\.svelte$/ },
      async handler(_, id) {
        const { name, moduleGraph, pluginContainer } = this.environment ?? {}
        for (const module of (id.endsWith('.svelte') && moduleGraph?.getModulesByFile(id)) || []) {
          const styles = isStylesheet(module.id) && (await pluginContainer.load(module.id))
          if (styles && styles.code !== runs.get(`${name} ${module.id}`)?.text) moduleGraph.invalidateModule(module)
        }
      },
    },
  })
  return [stylesheets, components]

  // lastRun returns the last build of a stylesheet with its answer. When several files are saved at the
  // same moment, a page asks for one more than once. The older answer can come last, and would stay
  async function lastRun(key) {
    for (;;) {
      const run = runs.get(key)
      const answer = await run.going
      if (run === runs.get(key)) return { ...run, answer }
    }
  }

  // startBuild has the program look for classes again. All environments of a build get the
  // ones that it finds for the first, as in @tailwindcss/vite. Or the server's CSS would
  // also have those in what was written for the browser, if git does not ignore that
  function startBuild() {
    buildId = randomUUID()
    built = new Set()
  }

  function lookLater(ms) {
    stopLooking()
    if (!isBuilding.size || [...isBuilding.values()].includes(true)) return
    const look = setTimeout(async () => {
      const start = Date.now()
      const open = [...sheets.values()].filter(({ isTold, environment }) => !isTold && isBuilding.has(environment))
      const answers = await buildAgain(open.filter(({ scans }) => scans))
      const isNew = open.filter(isOld).length > 0 || answers.some(hasNews)
      lookTime = Math.min(Math.max(10, Date.now() - start), 1.5 * lookTime) // one can take long because the computer is busy
      if (isNew) await sleep(200) // Vite can have noticed it as well
      if (nextLook !== look) return
      if (isNew) {
        change(signal)
        for (const sheet of open) sheet.isTold = true // the build replaces it, if it is still in use
      }
      lookLater(Math.min(100 * lookTime, 10000))
    }, ms)
    look.unref?.() // Deno has none
    nextLook = look
  }

  function stopLooking() {
    clearTimeout(nextLook)
    nextLook = undefined
  }

  // isOld tells whether a file of a stylesheet was saved after the build had read it. Vite would build
  // again by now. But versions 5 to 7 begin to watch a file only at the end of the first build that has it
  function isOld(sheet) {
    if (sheet.isChecked) return false
    sheet.isChecked = true
    const dates = [fileOf(sheet.id), ...sheet.files].map((file) => [file, isOutput(file) ? 0 : dateOf(file)])
    const isKnown = ([file, date]) => date === missed.get(file) || date === noticed.get(`${sheet.environment} ${file}`) // it can be in the future
    const saved = dates.filter((file) => file[1] > sheet.start && !isKnown(file))
    for (const [file, date] of saved) missed.set(file, date)
    return saved.length > 0
  }

  // hasNews tells whether a stylesheet has other CSS than in the last build because of a save, or
  // another mistake. The CSS can also come from what the build has written, and then Vite would
  // build for ever
  function hasNews([sheet, { css, files, error }]) {
    if (error) return error.reason !== sheet.error?.reason
    if (css === sheet.css) return false
    if (!files.some(isOutput)) return true
    const known = new Set(sheet.files)
    return files.some((file) => {
      const isOwn = isOutput(file)
      return (!isOwn && !known.has(file)) || dateOf(file) > (isOwn ? builtAt : sheet.start)
    })
  }

  // isOutput tells whether a file is where the build writes. Tailwind finds classes there if
  // git does not ignore the folder, as when a Go program embeds it
  function isOutput(file) {
    outputs ??= [config, ...Object.values(config.environments ?? {})]
      .map(({ build }) => path.resolve(config.root, build.outDir).replaceAll(path.sep, '/') + '/')
      .filter((folder) => !`${config.root}/`.startsWith(folder))
    return outputs.some((folder) => file.startsWith(folder))
  }

  // lookAgain builds the wanted stylesheets again, and has the open pages load those with other CSS
  async function lookAgain(isWanted) {
    const wanted = [...sheets.values()].filter((sheet) => sheet.scans && [...modulesOf(sheet).keys()].some(isWanted))
    const others = new Map() // by environment
    for (const [sheet, { css, files, error }] of await buildAgain(wanted)) {
      const isOther = css !== sheet.css || error?.reason !== sheet.error?.reason
      watchOthers(files, new Set(sheet.files))
      Object.assign(sheet, { css, files, error })
      if (isOther) for (const [module, environment] of modulesOf(sheet)) others.set(environment, [...(others.get(environment) ?? []), module])
    }
    for (const [environment, modules] of others) {
      for (const module of modules) environment.moduleGraph.invalidateModule(module)
      reload(environment, modules)
    }
  }

  // reload has the open pages load stylesheets again
  function reload(environment, modules) {
    for (const module of new Set([...modules, ...mistaken(environment)].flatMap(knownTo))) environment.reloadModule(module)
  }

  // reloadLater has the open pages load stylesheets again after Vite has told them of the other modules.
  // That can take a while, because some plugins build the modules before
  async function reloadLater(environment, modules, others, timestamp) {
    const isTold = ({ lastHMRTimestamp }) => lastHMRTimestamp >= timestamp
    for (let ms = 0; ms < 1000 && others.length && !others.some(isTold); ms += 5) await sleep(5)
    reload(environment, modules)
  }

  // watchOthers has Vite watch the new files that are not in its folder. It does so itself only
  // when it builds a stylesheet
  function watchOthers(files, before) {
    const others = files.filter((file) => !before.has(file) && !file.startsWith(`${config.root}/`))
    for (const { watcher } of others.length ? servers : []) if (!watcher.closed) watcher.add(others)
  }

  // buildAgain builds stylesheets again, and returns each one with the new answer
  function buildAgain(wanted) {
    return Promise.all(
      wanted.map(async (sheet) => {
        const answer = await sheet.build().catch(() => sheet)
        for (const warning of answer.warnings) {
          if (!said.get(sheet.id)?.includes(warning)) config.logger.warn(`warning: ${warning}\n  Plugin: go4wind\n  File: ${sheet.id}`, { timestamp: true })
        }
        said.set(sheet.id, answer.warnings)
        return [sheet, answer]
      }),
    )
  }

  // modulesOf returns the modules that Vite has for a stylesheet, with their environments
  function modulesOf({ id, environment: name }) {
    const modules = new Map()
    for (const server of servers) {
      const environment = server.environments ? server.environments[name] : server
      const module = environment?.moduleGraph.getModuleById(id)
      if (module) modules.set(module, environment)
    }
    return modules
  }

  // usedIn returns some of the stylesheets, as Vite knows them, if pages can have them
  function usedIn(environment, isWanted) {
    return [...sheets.values()].filter(isWanted).map(({ id }) => environment.moduleGraph.getModuleById(id)).filter(isUsed)
  }

  // mistaken returns the stylesheets with a mistake. They come along with every update, because
  // that takes the message off the page
  function mistaken(environment) {
    return usedIn(environment, ({ error }) => error)
  }

  // addStylesheets adds the stylesheets with classes of a changed file. Vite knows none for
  // a new file. And up to version 6 it forgets them when the page could load the file, but
  // has not yet, as with import(). And a component can have classes and a stylesheet in one
  // file. Then Vue only updates the part that is new.
  function addStylesheets({ file, modules, server, timestamp }) {
    const environment = this?.environment ?? server
    // If other files are saved at the same moment, a page can have asked for the styles of a component
    // before Vue had read that again. Vite would keep the answer. And up to version 6, two updates in
    // the same millisecond are one for the page
    for (const module of isStylesheet(file) ? [] : environment.moduleGraph.getModulesByFile(file) ?? []) {
      if (!isStylesheet(module.id) || !isThere(module.id)) continue
      environment.moduleGraph.invalidateModule(module)
      if (module.lastHMRTimestamp >= timestamp) setTimeout(reload, 5, environment, [module])
    }
    const found = usedIn(environment, ({ id, files, scans }) => files.includes(file) || (scans && id.startsWith(`${file}?`)))
    if (!found.length && !modules.length) return
    // For HTML, Vite loads the pages at that address again, but not if a stylesheet is named with it
    if (file.endsWith('.html')) return reload(environment, found)
    found.push(...mistaken(environment))
    // If there are styles of a component among them, Svelte's plugin takes the changed file for that component.
    // So these come later, if Vite does not find them itself
    const isOther = (module) => isSvelte(module) && !module.id.startsWith(`${file}?`)
    const isKnown = (module) => modules.some(({ importers, isSelfAccepting }) => importers.has(module) && isSelfAccepting !== undefined)
    const later = found.filter((module) => isOther(module) && !isKnown(module))
    const all = [...found.filter((module) => !isOther(module)).flatMap(knownTo), ...modules]
    if (later.length) reloadLater(environment, later, all, timestamp)
    if (all.length > modules.length) {
      // Up to version 6 it can miss that a page has to load again, if it doesn't start at the module where that is clear
      const end = all.map((module) => endOf(module)).find(Boolean)
      return [...new Set([end ?? all[0], ...all])]
    }
  }
}

// endOf returns the module at which it is clear that a page has to load again for the given one: nothing on
// the way there takes the updates, and nothing imports it
function endOf(module, seen = new Set()) {
  if (module.isSelfAccepting !== false || module.acceptedHmrExports || seen.has(module)) return
  seen.add(module)
  const importers = [...module.importers].filter(({ url }) => isStylesheet(module.url) || !isStylesheet(url)) // those only look for classes in it
  if (!importers.length) return module
  for (const importer of importers) {
    const end = importer.acceptedHmrDeps.has(module) ? undefined : endOf(importer, seen)
    if (end) return end
  }
}

// knownTo returns what Vite has to update for pages to load a stylesheet again. It tells them
// nothing of a module that never was without a mistake. But they can't have what imports it either
const knownTo = (module) => (module.isSelfAccepting === undefined ? [...module.importers] : [module])

// isUsed tells whether a page can have a stylesheet. Vite still knows the ones that are gone,
// and can have no result any more for one that the page will not ask for again. Nothing
// imports one that the page links to, but its type is css
const isUsed = (module) => Boolean(isBuilt(module) ?? (module?.importers.size || module?.type === 'css')) && isThere(module.id)
const isBuilt = (module) => module?.transformResult ?? module?.ssrTransformResult // in Vite 5, the latter is the server's

const isSvelte = ({ id }) => /[?&]svelte\b/.test(id)

const fileOf = (id) => path.resolve(id.replace(/\?.*$/, ''))

// isThere tells whether a component still has the styles with that id. If a page is told to ask for
// some that are gone, the plugin for Vue stops
function isThere(id) {
  if (!/[?&]type=style\b/.test(id) || isStylesheet(fileOf(id))) return true
  try {
    return fs.readFileSync(fileOf(id), 'utf8').split('<style').length - 1 > Number(id.match(/[?&]index=(\d+)/)?.[1] ?? 0)
  } catch {}
}

// dateOf returns when a file was saved. A stylesheet that another plugin makes has a name such as
// \0virtual.css, and Node refuses to look for that
function dateOf(file) {
  try {
    return fs.statSync(file).mtimeMs
  } catch {}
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

