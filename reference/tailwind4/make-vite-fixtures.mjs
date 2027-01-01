// Compares go4wind's Vite plugin with npm @tailwindcss/vite, and records what that
// one does, so that the Go tests need no Node:
//   vite.json.gz   for the cases in vite-cases.mjs: what go4wind's plugin and go4wind
//                  write to each other, and what npm's makes of the same stylesheet
//
// It builds these cases, the projects in ../../testdata/tailwind4/projects and the
// stylesheets that harvest-tests.mjs and make-fixtures.mjs recorded with both
// plugins, and prints where the CSS, its source map, a file to watch or an error is
// not the same. Then it builds whole sites, and asks the dev server for their
// files, also after new ones have come. A difference is a failure. Needs Go.
//
// Run: cd reference/tailwind4 && npm ci && node make-vite-fixtures.mjs
//
// To build other random stylesheets with both plugins, and only these:
//   node stylesheets.mjs 6000 7 /tmp/stylesheets.json.gz
//   TAILWIND4_STYLESHEETS=/tmp/stylesheets.json.gz node make-vite-fixtures.mjs
import { once } from 'node:events'
import fs from 'node:fs'
import http from 'node:http'
import path from 'node:path'
import { setTimeout as sleep } from 'node:timers/promises'
import { pathToFileURL } from 'node:url'
import tailwindcss from '@tailwindcss/vite'
import * as vite from 'vite'
import { writeFixture } from './lib.mjs'
import { buildProgram, check, CRASH, finish, isForRecords, olderPlugin, others, projects, recorded, runParts, saveEdit, shortener, shortMessage, talk, top, undoEdits, UNKNOWN, withoutFolders, write } from './node-builds.mjs'
import { SITES, VITE_CASES } from './vite-cases.mjs'

/** The config of a case for Vite, which must not look for other configs. */
function settings(folder, config, more) {
  const { css, ...rest } = (typeof config === 'function' ? config(folder) : config) ?? {}
  return { root: folder, configFile: false, envFile: false, logLevel: 'silent', css: { postcss: {}, ...css }, ...rest, ...more }
}

const OWN = /^(go4wind|@tailwindcss\/vite)/
const CHANGED = 'a map for another text'
const matches = (list, id) => [list].flat().some((ids) => ids.test(id))

/** Has a plugin build a stylesheet, again after each edit, and returns all that it did. */
async function run(plugin, folder, { from = 'src/app.css', id = from, text, root = '.', command, meta, config, edits = [] }) {
  const short = shortener(folder)
  const resolved = await vite.resolveConfig(settings(folder, config, { root: path.join(folder, root), plugins: [plugin] }), command)
  const { transform } = resolved.plugins.find(({ name, transform }) => transform && OWN.test(name))
  const file = path.join(folder, from)
  if (id[0] !== '\0') id = vite.normalizePath(path.join(folder, id))

  const { log, warn, error } = console
  console.log = console.warn = console.error = () => {}
  const steps = []
  for (const [i, files] of [{}, ...edits].entries()) {
    saveEdit(folder, files, i)
    const watched = new Set(), step = { warnings: [] }
    const context = {
      meta: { watchMode: false, ...meta },
      environment: resolved.environments && { name: 'client', config: resolved },
      addWatchFile: (name) => watched.add(name),
      warn: (warning) => step.warnings.push(warning.message ?? warning),
    }
    if (command === 'build') for (const { name, buildStart } of resolved.plugins) if (OWN.test(name)) buildStart?.call(context)
    try {
      const { include, exclude } = transform.filter.id
      const isAsked = matches(include, id) && !matches(exclude, id)
      const result = isAsked && (await transform.handler.call(context, text ?? fs.readFileSync(file, 'utf8'), id))
      step.unchanged = !result
      if (result) step.css = result.code
      if (typeof result?.map === 'string') { // npm's can be an empty one, which says that there is none
        const { sources, sourcesContent, ...map } = JSON.parse(result.map)
        // npm's map is for the text in which it has already changed the addresses
        const isChanged = sources.some((name, i) => name !== id && fs.existsSync(name) && fs.readFileSync(name, 'utf8') !== sourcesContent[i])
        const names = sources.map((name) => (name.startsWith('tailwindcss/') ? name : short(name)))
        step.map = isChanged ? CHANGED : JSON.stringify({ sources: names, sourcesContent, ...map })
      }
    } catch (e) {
      // npm says for some mistakes where they are, if there are to be source maps
      const [, place, message] = shortMessage(e.message, folder).match(/^(?:(?:DIR\/)?(\S+\.css:\d+:\d+): )?(.*)$/s)
      step.error = message
      step.at = e.loc?.line ? `${short(e.loc.file ?? file)}:${e.loc.line}:${e.loc.column + 1}` : place
    }
    // npm's adds files several times, and Tailwind's own stylesheets, which are in go4wind
    step.files = [...new Set([...watched].filter(path.isAbsolute).map(short))].filter((name) => !name.startsWith('tailwindcss/')).sort()
    step.globs = [...watched].filter((name) => !path.isAbsolute(name)).sort()
    steps.push(step)
  }
  Object.assign(console, { log, warn, error })
  return steps
}

/** Builds a case with both plugins, and returns what the Go tests need of it. */
async function compare(go4wind, { name, files, dir = '.', at = UNKNOWN, options, ...c }) {
  const folder = write(files)
  process.chdir(path.join(folder, dir))
  const inputs = { root: dir, ...c }
  const want = await run(tailwindcss(options), folder, inputs)
  undoEdits(folder, files, c.edits)
  talk.length = 0
  const got = await run(go4wind(options), folder, inputs)
  for (const [i, step] of want.entries()) {
    const css = c.text ?? files[c.from ?? 'src/app.css']
    const [first, second] = [step, got[i]].map(({ error }) => error?.match(/^Can't resolve '(.*?)'/)?.[1])
    if (step.error) step.at ??= at === UNKNOWN ? got[i].at : at
    if (step.error?.startsWith('ENOENT') || CRASH.test(step.error)) step.error = got[i].error // which npm does not expect
    if (first && second && css.includes(first) && css.includes(second)) step.error = got[i].error // npm looks for both at the same time
    if (step.map === CHANGED) got[i].map = CHANGED
    // Since the version after 4.3.5, npm's names only files to a build that watches
    if (c.command === 'build' && !c.meta?.watchMode && !step.files.length) Object.assign(step, { files: got[i].files, globs: got[i].globs })
    check(i ? `${name}, edit ${i}` : name, step, got[i])
  }
  process.chdir(top)
  fs.rmSync(folder, { recursive: true })
  for (const { vite } of talk) delete vite?.build // which is random
  const lines = withoutFolders(talk, folder).map(({ id, ...line }) => line)
  return { name, files, ...(c.edits && { edits: c.edits }), talk: lines, want }
}

/** Builds a site, or asks the dev server for its files, and returns these. */
async function visit(plugin, folder, { config, ask }, command) {
  const out = {}
  const own = /\S*node_modules\/(?=tailwindcss\/)/
  const names = (_, map) => `sources: ${JSON.parse(Buffer.from(map, 'base64')).sources.map((name) => name.replace(own, ''))}`
  const tidy = (text) => text.replaceAll(folder, 'DIR').replace(/(?<=[?&]t=)\d+/g, '').replace(/sourceMappingURL=data:application\/json;base64,([\w+/=]+)/g, names)
  const reason = (e) => tidy(e.message).match(/^(?:.*\nError: |\[[^ ]*\] )?(.*?)(\n(?: +at |file: ).*)?$/s)[1]
  if (command === 'build') {
    try {
      const { build, ...rest } = settings(folder, config, { plugins: [plugin] })
      const { output } = [await vite.build({ ...rest, build: { ...build, write: false } })].flat()[0]
      for (const file of output) out[file.fileName] = tidy(Buffer.from(file.code ?? file.source).toString('latin1'))
    } catch (e) {
      out.error = reason(e)
    }
    return out
  }
  const server = await vite.createServer(settings(folder, config, { plugins: [plugin], server: { middlewareMode: true, watch: null, ws: false }, optimizeDeps: { noDiscovery: true }, appType: 'custom' }))
  for (const url of ask) {
    try {
      out[url] = tidy(url.endsWith('.html') ? await server.transformIndexHtml(url, fs.readFileSync(path.join(folder, url), 'utf8')) : (await server.transformRequest(url)).code)
    } catch (e) {
      out[url] = reason(e)
    }
  }
  await server.close()
  return out
}

/** Adds files while a page is open, and returns what Vite tells that and which classes it then gets. */
async function addFiles(plugin) {
  const css = '@import "tailwindcss" source("..");'
  const folder = write({ 'web/main.js': 'import "./app.css"', 'web/app.css': css, 'web/unused.css': css, 'views/home.templ': '' })
  const save = (name, text) => fs.writeFileSync(path.join(folder, name), text)
  const out = [], customLogger = { ...vite.createLogger('silent'), warn: (text) => out.push(...(text.match(/packages that templates import/g) ?? [])) }
  const start = () => vite.createServer(settings(path.join(folder, 'web'), {}, { customLogger, plugins: [plugin], server: { middlewareMode: true, watch: null, ws: false }, optimizeDeps: { noDiscovery: true }, appType: 'custom' }))
  const [server, second] = [await start(), await start()] // as in Nuxt, which gives both the same plugin
  const { client, ssr } = server.environments
  const site = http.createServer(server.middlewares).listen(0)
  await once(site, 'listening')
  const load = async (name = 'app.css') => (await (await fetch(`http://localhost:${site.address().port}/${name}`)).text()).match(/\.m-\d/g)
  for (const name of ['main.js', 'app.css', 'unused.css']) await load(name)
  for (const url of ['/main.js', '/app.css']) await second.transformRequest(url)
  await ssr.transformRequest('/app.css')
  const told = []
  client.hot.send = ({ updates }) => told.push(...updates.map(({ path }) => path))
  second.environments.client.hot.send = ({ updates }) => told.push(...updates.map(({ path }) => `${path} in the second`))

  // Vite does not watch this folder yet. When a page loads and gets more classes, the open ones hear of it too
  save('views/new.templ', 'package views\nimport "example.com/icons"\n// m-1')
  out.push(`views/new.templ: ${await load()} ${told.splice(0)}`)
  save('views/newer.templ', '// m-2')
  ssr.moduleGraph.invalidateAll()
  await ssr.transformRequest('/app.css')
  out.push(`views/newer.templ after the server has seen it: ${await load()} ${told.splice(0)}`)

  const events = [
    ['add', 'web/first.vue', ''],
    ['add', 'web/new.vue', 'm-3'],
    ['add', 'web/plain.vue', ''],
    ['add', 'web/empty.vue', ''],
    ['change', 'web/empty.vue', 'm-4'],
    ['add', 'web/last.vue', 'm-5'],
  ]
  for (const [event, name, text] of events) {
    if (name === 'web/new.vue') client.moduleGraph.invalidateAll() // as after an update that the page did not need
    save(name, text)
    server.watcher.emit(event, path.join(folder, name))
    if (name === 'web/last.vue') out.push(`a page that loads right then: ${await load()}`)
    const isNews = text || name === 'web/first.vue' // which can take a while on a busy computer
    for (const end = Date.now() + (isNews ? LONGEST : 500); !told.length && Date.now() < end; ) await sleep(20)
    out.push(`${name} ${told.splice(0)}`)
    if (name !== 'web/new.vue') out.push(`then ${await load()}`)
  }
  const modules = plugin[0].handleHotUpdate.handler({ file: vite.normalizePath(path.join(folder, 'views/home.templ')), modules: [], server })
  out.push(`in Vite 5: ${modules.map(({ file }) => path.basename(file))}`)
  site.close()
  await Promise.all([server.close(), second.close()])
  fs.rmSync(folder, { recursive: true })
  return out
}

/**
 * Saves files while a page is open that has, or had, a mistake, and files that other stylesheets have classes from. The page
 * has the stylesheet from a script, as a text in one, or from a link. Returns what Vite tells the page after each save.
 */
async function mendFiles(plugin, kind, wanted) {
  const css = '@import "tailwindcss" source("..");'
  const script = { script: 'import "./app.css"', text: 'import "./other.css"; import css from "./app.css?inline"', link: '' }[kind]
  const folder = write({ 'web/main.js': script, 'web/app.css': `${css}\n.x { @apply nothing-here }`, 'web/other.css': '@import "tailwindcss" source("..");', 'views/home.templ': '' })
  const server = await vite.createServer(settings(path.join(folder, 'web'), {}, { plugins: [plugin], server: { host: '127.0.0.1', port: 0, watch: null, ws: false }, optimizeDeps: { noDiscovery: true }, appType: 'custom' }))
  await server.listen()
  const { client } = server.environments
  const get = (name) => fetch(server.resolvedUrls.local[0] + name, { headers: { accept: kind === 'link' ? 'text/css' : '*/*' } })
  const load = async () => {
    for (const name of kind === 'text' ? ['other.css', 'main.js'] : ['main.js']) await get(name)
    const answer = await get(kind === 'text' ? 'app.css?inline' : 'app.css')
    return answer.ok ? `has ${(await answer.text()).match(/\.(m-\d|x)/g) ?? 'nothing'}` : 'has a mistake'
  }
  const told = [], watched = [], out = [`at first the page ${await load()}`]
  client.hot.send = ({ type, path, updates }) => type !== 'error' && told.push(updates?.map(({ path }) => path) ?? `${type} ${path}`)
  server.watcher.add = (files) => watched.push(...[files].flat().map(shortener(folder)))
  const all = () => told.toSorted().join(', ') || 'nothing'
  const steps = [
    ['web/app.css', css], // until now it always had a mistake
    ['web/app.css', `${css}\n@import "./part.css"; @import "./new.css";`],
    ['web/part.css', '.x { @apply nothing-here }'],
    ['web/new.css', ''],
    ['web/part.css', '.x { @apply m-1 }'],
    ['views/new.templ', ''], // Vite does not look there, so only the next page has it built
    ['views/new.templ', 'm-2'],
    ['views/other.templ', 'm-3'],
    ['web/new.html', ''],
    ['web/new.html', 'm-4'],
  ]
  for (const [name, text] of steps) {
    const file = path.join(folder, name), event = fs.existsSync(file) ? 'change' : 'add'
    fs.writeFileSync(file, text)
    if (event === 'change' || name.startsWith('web')) server.watcher.emit(event, vite.normalizePath(file))
    const [, first, second = 'nothing'] = wanted[out.length].match(/: (.*?), has .*?(?:, then (.*?))?(?:, watched)?$/)
    const before = await until(first, all)
    told.length = watched.length = 0
    const has = await load(), then = await until(second, all)
    told.length = 0
    out.push(`${name}: ${before}, ${has}${then === 'nothing' ? '' : `, then ${then}`}${watched.includes('views/new.templ') ? ', watched' : ''}`)
  }
  client.moduleGraph.invalidateAll()
  const [file, main] = ['views/home.templ', 'web/main.js'].map((name) => vite.normalizePath(path.join(folder, name)))
  const modules = plugin[0].handleHotUpdate.handler({ file, modules: [server.moduleGraph.getModuleById(main)], server })
  out.push(`in Vite 5: ${modules?.map(({ file }) => path.basename(file))}`)
  await server.close()
  fs.rmSync(folder, { recursive: true })
  return out
}

/**
 * A plugin that makes modules of components as the one for Vue does: the styles are modules of their own, an update has only
 * the parts that are new, and it stops if a page asks for styles that are gone. Both can take a while.
 */
function vue(waits) {
  const texts = new Map(), last = new Map()
  const textOf = (file) => texts.get(file) ?? texts.set(file, fs.readFileSync(file, 'utf8')).get(file)
  const split = (id) => id?.match(/^(.*\.vue)\?vue&type=style&index=(\d)/)?.slice(1) ?? []
  return {
    name: 'components',
    resolveId: (id) => (split(id).length ? id : undefined),
    async load(id) {
      const [file, index] = split(id)
      if (!file) return
      const css = textOf(file).split('<style>')[Number(index) + 1]
      if (!css) throw new Error('these styles are gone')
      waits.isRead = true
      await sleep(waits.load)
      return css
    },
    transform(text, id) {
      if (!id.endsWith('.vue')) return
      for (const map of [texts, last]) map.set(id, text)
      const names = text.split('<style>').slice(1).map((_, i) => `${id}?vue&type=style&index=${i}&lang.css`)
      return names.map((name) => `import ${JSON.stringify(name)}\n`).join('') + 'import.meta.hot.accept()'
    },
    async handleHotUpdate({ file, modules, read }) {
      if (!file.endsWith('.vue')) return
      const text = await read()
      await sleep(waits.update)
      const [[template, ...before], [newTemplate, ...after]] = [last.get(file), text].map((text) => text.split('<style>'))
      last.set(file, text)
      texts.delete(file)
      const isNew = (index) => (index ? after[index] && after[index] !== before[index] : newTemplate !== template || after.length < before.length)
      return modules.filter(({ id }) => !id || isNew(split(id)[1])) // those without an id are for stylesheets with classes from the file
    },
  }
}

/**
 * The same for Svelte. Its plugin reads a component again after all others have answered a change, and takes any file for one
 * if the update has styles of a component. It has these from the last time that it read the component.
 */
function svelte(waits) {
  const styles = new Map(), results = new Map()
  const fileOf = (id) => id.match(/^(.*\.svelte)\?svelte&type=style/)?.[1]
  const components = {
    name: 'components',
    resolveId: (id) => (fileOf(id) ? id : undefined),
    load: (id) => (fileOf(id) ? { code: styles.get(fileOf(id)) } : undefined),
    async transform(text, id) {
      if (!id.endsWith('.svelte')) return
      await sleep(waits.update)
      const [template, css] = text.split('<style>')
      styles.set(id, css)
      return `import ${JSON.stringify(`${id}?svelte&type=style&lang.css`)}\nimport.meta.hot.accept()\nexport default ${JSON.stringify(template)}`
    },
  }
  const updates = {
    name: 'updates',
    enforce: 'post',
    transform: (code, id) => void (/\.svelte\b/.test(id) && results.set(id, code)),
    hotUpdate: {
      order: 'post',
      async handler({ file, modules }) {
        const before = new Map(modules.filter(({ id }) => results.has(id)).map(({ id }) => [id, results.get(id)]))
        if (!before.size) return
        for (const url of [file, ...modules.filter(({ id }) => before.has(id)).map(({ url }) => url)]) await this.environment.transformRequest(url)
        return modules.filter(({ id }) => results.get(id) !== before.get(id) || !before.has(id))
      },
    },
  }
  return [components, updates]
}

/**
 * Saves components while a page has them open. Returns what Vite tells the page after each save, and what it has then. The styles
 * of App are the main stylesheet. In the steps, load and update are how long the plugin for components takes for that.
 * After a step with isFollowed the next save comes as soon as the styles of this one are read.
 */
async function saveComponents(plugin, wanted, components, query, steps) {
  const ext = components.name
  const main = `<style>@import "tailwindcss" source(none); @source "./App.${ext}"; @source "./*.{js,txt}";`
  const styles = (css) => `<style>@reference "tailwindcss"; .x { ${css} }`
  const folder = write({ 'main.js': `import "./App.${ext}"\nimport "./Part.${ext}"`, [`App.${ext}`]: main, [`Part.${ext}`]: styles('top: 1px'), 'later.js': '' })
  const waits = {}, told = [], has = new Map(), out = []
  const server = await vite.createServer(settings(folder, {}, { plugins: [components(waits), plugin], server: { middlewareMode: true, watch: null, ws: false }, optimizeDeps: { noDiscovery: true }, appType: 'custom' }))
  const { client } = server.environments
  const [app, part] = ['App', 'Part'].map((name) => `/${name}.${ext}?${query}`)
  let loading = 0
  const load = async (url) => {
    loading++
    const code = await client.transformRequest(url).then(({ code }) => code, (e) => (e.message.includes('gone') ? e.message : 'a mistake'))
    loading--
    has.set(url, code.match(/^these.*|^a mistake$|(?<=\.)m-\d|(?<=top: )\dpx/g)) // a page has what comes last
  }
  for (const url of ['/main.js', `/App.${ext}`, `/Part.${ext}`, app, part]) await load(url)
  client.hot.send = ({ updates = [], err }) => {
    if (err || updates[0]) told.push(err?.message ?? updates.map(({ path }) => path.replace(/\?.*/, ' has styles')).join(', '))
    for (const { path } of updates) load(path)
  }
  for (const [name, text, { isFollowed, isSameTime, isUnread, ...wait } = {}] of steps(main, styles)) {
    const file = path.join(folder, name), event = fs.existsSync(file) ? 'change' : 'add'
    Object.assign(waits, { load: 0, update: 0, isRead: false }, wait)
    if (isSameTime) (await client.moduleGraph.getModuleByUrl(part)).lastHMRTimestamp = Date.now() + 1000
    if (isUnread) {
      const module = await client.moduleGraph.ensureEntryFromUrl(`/${name}`, false)
      module.importers.add(await client.moduleGraph.getModuleByUrl(app))
      client.moduleGraph.fileToModulesMap.set(module.file, new Set([module]))
    }
    fs.writeFileSync(file, text)
    server.watcher.emit(event, vite.normalizePath(file))
    if (wait.update) sleep(20).then(() => load(part))
    if (isFollowed) {
      for (const end = Date.now() + LONGEST; !waits.isRead && Date.now() < end; ) await sleep(5)
      continue
    }
    const line = () => `${name}: ${told.join('; ')}. The page has ${has.get(app)} and ${has.get(part)}`
    await until(wanted[out.length], line)
    while (loading) await sleep(20) // an older answer can come last
    out.push(line())
    told.length = 0
  }
  await server.close()
  fs.rmSync(folder, { recursive: true })
  return out
}

const saveVue = (plugin, wanted) =>
  saveComponents(plugin, wanted, vue, 'vue&type=style&index=0&lang.css', (main, styles) => [
    ['App.vue', `m-1${main}`],
    ['Part.vue', '<style>@import "tailwindcss/utilities" source(none); @source inline("m-[{1..30000}px]"); .x { top: 2px }', { isFollowed: true }],
    ['Part.vue', styles('top: 3px')], // the answer for this one comes first
    ['Part.vue', styles('top: 4px'), { load: 100, update: 50 }], // the page asks before the new ones are read, because of another file
    ['Part.vue', styles('top: 5px'), { isSameTime: true }], // up to version 6, that of another file can have the same address
    ['Part.vue', styles('@apply nothing-here')],
    ['new.txt', 'm-2'],
    ['App.vue', `m-3${main}`],
    ['Part.vue', `new ${styles('@apply nothing-here')}`],
    ['Part.vue', '', { isSameTime: true }],
  ])

const saveSvelte = (plugin, wanted) =>
  saveComponents(plugin, wanted, svelte, 'svelte&type=style&lang.css', (main, styles) => [
    ['App.svelte', `m-1${main}`],
    ['Part.svelte', styles('top: 2px'), { update: 50 }], // the page asks before the new ones are read, because of another file
    ['new.txt', 'm-2'],
    ['new.txt', 'm-3'],
    ['later.js', '"m-4"', { isUnread: true }], // up to version 6, Vite tells nothing of what a page could load and has not yet
    ['Part.svelte', styles('@apply nothing-here')],
    ['new.txt', 'm-5'],
    ['App.svelte', `m-6${main}`],
  ])

/** Saves a file in one step. A watcher can hear twice of a file that is emptied and then written. */
function save(file, text) {
  const { size } = fs.statSync(file, { throwIfNoEntry: false }) ?? {}
  fs.writeFileSync(file, text.padEnd(size), { flag: fs.constants.O_WRONLY | fs.constants.O_CREAT })
}

/** How long something can take that has to come. The plugin looks for a new file at least every ten seconds, and a computer can have much to do. */
const LONGEST = 30000

/** Waits until a function returns what it should, and then a little for what should not come. Returns what it has in the end. */
async function until(wanted, get) {
  for (const end = Date.now() + LONGEST; get() !== wanted && Date.now() < end; ) await sleep(20)
  await sleep(200)
  return get()
}

/** Runs `vite build --watch` in a folder where git ignores nothing, and returns the builds and classes after each save. */
async function buildAndWatch(plugin) {
  const files = {
    'web/index.html': '<script type="module" src="/main.js"></script>',
    'web/main.js': 'import "./app.css"\nimport "./old.css"',
    'web/app.css': '@import "tailwindcss" source("..");\n@import "./part.css";',
    'web/old.css': '@import "tailwindcss/utilities" source("..");',
    'web/part.css': '',
    'views/home.templ': '',
    'web/node_modules/old.templ': 'm-7',
  }
  const folder = write(files)
  let builds = 0, count = 0
  // At the end of the first six builds this writes a class, which leads to other CSS in the next one
  const counter = {
    name: 'counter',
    async closeBundle() {
      await sleep(50)
      const file = path.join(folder, 'web/dist/count.txt'), date = Date.now() / 1000 + 0.016
      save(file, `p-[${Math.min(++count, 6)}px]`)
      fs.utimesSync(file, date, date) // as can happen on Windows
    },
  }
  const watcher = await vite.build(settings(path.join(folder, 'web'), {}, { plugins: [plugin, counter], build: { watch: {}, emptyOutDir: false } }))
  watcher.on('event', ({ code }) => (builds += code === 'END'))
  const saves = [
    ['web/main.js', 'import "./app.css"'],
    ['views/new.templ', 'm-1'],
    ['views/home.templ', 'm-2'],
    ['views/new.templ', 'm-3'],
    ['web/dist/own.html', 'm-4'],
    ['nothing'],
    ['web/dist/own.html', 'm-5'],
    ['views/plain.templ', ''],
    ['web/part.css', '.x { @apply nothing-here }'],
    ['nothing'],
    ['web/part.css', '.x { @apply m-6 }'],
    ['views/old.templ'], // moved, so that its date is older than the last build
  ]
  const out = []
  const read = (name) => fs.readFileSync(path.join(folder, 'web/dist', name), 'utf8')
  for (const [name, text] of [['start'], ...saves]) {
    if (text !== undefined) save(path.join(folder, name), text)
    if (name === 'views/old.templ') fs.renameSync(path.join(folder, 'web/node_modules/old.templ'), path.join(folder, name))
    for (const end = Date.now() + (text === '' || name === 'nothing' ? 1500 : LONGEST); !builds && Date.now() < end; ) await sleep(20)
    await sleep(500)
    out.push(`${name}: ${builds} build, ${read(read('index.html').match(/assets\/.*\.css/)[0]).match(/\.(m-\d|x)/g)}`)
    builds = 0
  }
  await watcher.close()
  fs.rmSync(folder, { recursive: true })
  return out
}

/**
 * Runs `vite build --watch` for a server and for the browser, and returns the builds for the browser and their classes
 * after each save. SvelteKit starts such a build after each one for the server, and then closes its watcher.
 */
async function buildBothAndWatch(plugin, isSvelteKit) {
  const folder = write({ 'main.js': 'import "./app.css"', 'app.css': '@import "tailwindcss";', '.gitignore': 'dist' })
  const to = (outDir) => ({ build: { outDir, rollupOptions: { input: path.join(folder, 'main.js'), output: { assetFileNames: 'app.css' } } } })
  const slow = { name: 'slow', buildStart() { if (this.environment.name === 'client' && !isSvelteKit) return sleep(1500) } }
  const builder = await vite.createBuilder(settings(folder, {}, { plugins: [plugin, slow], build: { watch: {} }, environments: { ssr: to('dist/server'), client: to('dist/client') } }))
  let builds = 0
  const { ssr, client } = builder.environments, watchers = [await builder.build(ssr)]
  const buildForBrowser = async () => {
    const watcher = await builder.build(client)
    watcher.on('event', async ({ code }) => {
      if (code !== 'BUNDLE_END') return
      builds++
      if (isSvelteKit) await watcher.close()
    })
    if (!isSvelteKit) watchers.push(watcher)
  }
  if (!isSvelteKit) await buildForBrowser()
  else watchers[0].on('event', ({ code }) => code === 'BUNDLE_END' && sleep(1500).then(buildForBrowser)) // it runs the app first
  const out = []
  for (const [name, text] of [['start'], ['new.html', 'm-1'], ['nothing'], ['main.js', 'import "./app.css" // m-2'], ['nothing'], ['newer.html', 'm-3']]) {
    if (text) save(path.join(folder, name), text)
    // Vite can build so soon after a save that the date of the file looks later than the build
    if (name === 'main.js') fs.utimesSync(path.join(folder, name), new Date(), new Date(Date.now() + 1000))
    for (const end = Date.now() + (name === 'nothing' ? 1500 : LONGEST); !builds && Date.now() < end; ) await sleep(20)
    await sleep(500)
    out.push(`${name}: ${builds} build, ${fs.readFileSync(path.join(folder, 'dist/client/app.css'), 'utf8').match(/\.m-\d/g)}`)
    builds = 0
  }
  await Promise.all(watchers.map((watcher) => watcher.close()))
  fs.rmSync(folder, { recursive: true })
  return out
}

/** Builds a site for the browser and then for the server, in a folder that git does not ignore, and does it again. */
async function buildBoth(plugin) {
  const folder = write({ 'src/app.css': '@import "tailwindcss/utilities";', 'src/client.js': 'import "./app.css"\ndocument.title = "fl" + "ex block"', 'src/server.js': 'import "./app.css"\nexport default "grid"' })
  const to = (name, more) => ({ build: { outDir: `build/${name}`, emitAssets: true, rollupOptions: { input: `src/${name}.js` }, ...more } })
  const environments = { client: to('client'), ssr: to('server', { ssr: true }) }
  const builder = await vite.createBuilder(settings(folder, {}, { plugins: [plugin], environments, builder: { sharedConfigBuild: true, sharedPlugins: true } }))
  const out = []
  for (const name of ['client', 'ssr', 'client', 'ssr']) {
    const { output } = [await builder.build(builder.environments[name])].flat()[0]
    const css = output.filter(({ fileName }) => fileName.endsWith('.css')).map(({ source }) => source.match(/\.[\w-]+(?=\{)/g))
    out.push(`${name}: ${css}`)
    if (out.length === 2) fs.writeFileSync(path.join(folder, 'src/server.js'), 'import "./app.css"\nexport default "table"')
  }
  fs.rmSync(folder, { recursive: true })
  return out
}

/**
 * Runs `vite build --watch` while something happens of which no version of Vite hears: a stylesheet is saved while the first
 * build still reads files, a file comes that it imports, and a folder comes and goes that has nothing in it. Returns the builds
 * and classes after each. The stylesheet has a date in the future, as from another computer, which must not lead to more builds.
 */
async function buildAndMiss(plugin) {
  const folder = write({ 'main.js': 'import "./app.css"\nimport "virtual.css"', 'app.css': '.first { color: red }' }), sub = path.join(folder, 'sub')
  const css = '@import "./part.css"; @import "tailwindcss/utilities" source("./sub");\n.second { color: red }'
  let builds = 0, isWrong = false, isLate = false
  const late = {
    name: 'late',
    resolveId: (id) => (id === 'virtual.css' ? '\0virtual.css' : undefined), // no file has such a name
    load: (id) => (id === '\0virtual.css' ? '.virtual { color: red }' : undefined),
    async buildEnd() {
      if (isLate) return
      isLate = true
      await sleep(50)
      save(path.join(folder, 'app.css'), css)
      fs.utimesSync(path.join(folder, 'app.css'), new Date(), new Date(Date.now() + 3600000))
    },
  }
  const output = { assetFileNames: 'app.css' }
  const watcher = await vite.build(settings(folder, {}, { plugins: [plugin, late], build: { watch: {}, rollupOptions: { input: path.join(folder, 'main.js'), output } } }))
  watcher.on('event', ({ code }) => {
    if (code === 'START' || code === 'ERROR') isWrong = code === 'ERROR'
    builds += code === 'END'
  })
  const out = []
  const part = () => save(path.join(folder, 'part.css'), '.part { color: red }')
  const steps = [['start'], ['the save'], ['nothing'], ['a file', part], ['a folder', () => fs.mkdirSync(sub)], ['nothing'], ['no folder', () => fs.rmdirSync(sub)], ['nothing']]
  for (const [name, step] of steps) {
    step?.()
    for (const end = Date.now() + (name === 'nothing' ? 1500 : LONGEST); !builds && Date.now() < end; ) await sleep(20)
    await sleep(name === 'start' ? 0 : 500)
    out.push(`${name}: ${builds} build, ${isWrong ? 'a mistake' : fs.readFileSync(path.join(folder, 'dist/app.css'), 'utf8').match(/\.(first|second)/g)}`)
    builds = 0
  }
  await watcher.close()
  fs.rmSync(folder, { recursive: true })
  return out
}

/** Builds a stylesheet as in a build that watches, and returns which files the plugin names in which hook. */
async function nameFiles(plugin, meta) {
  const folder = write({ 'src/app.css': '@import "tailwindcss";', 'a.html': 'm-1' })
  const config = await vite.resolveConfig(settings(folder, {}, { plugins: [plugin] }), 'build')
  const named = []
  const addWatchFile = (hook) => (name) => named.push(`${path.basename(name).replace(/^go4wind-.+/, 'the signal')} in ${hook}`)
  const contextOf = (hook) => ({ meta, environment: { name: 'client', config }, warn() {}, addWatchFile: addWatchFile(hook) })
  const id = vite.normalizePath(path.join(folder, 'src/app.css'))
  plugin[0].buildStart.call(contextOf('buildStart'))
  await plugin[0].transform.handler.call(contextOf('transform'), fs.readFileSync(id, 'utf8'), id)
  fs.rmSync(folder, { recursive: true })
  return named.sort()
}

const [program = buildProgram('-vite-plugin', 'go4wind.mjs'), part, parts] = process.argv.slice(2)
const { default: plugin } = await import(pathToFileURL(path.join(path.dirname(program), 'go4wind.mjs')))
const go4wind = (options) => plugin({ ...options, command: program })
const WAYS = [{ command: 'serve', config: { css: { devSourcemap: true } } }, { command: 'build' }, { command: 'build', options: { optimize: { minify: false } } }]
let ok = true
if (parts) {
  const { default: older } = await import(pathToFileURL(olderPlugin('go4wind.mjs')))
  for (const [i, c] of recorded().entries()) {
    if (i % parts !== Number(part)) continue
    await compare(go4wind, { ...c, ...WAYS[i % 3] })
    if (i % 11 === 0) await compare((options) => older({ ...options, command: program }), { ...c, ...WAYS[i % 3], name: `with the plugin of 1.1.0: ${c.name}` })
  }
} else if (others) {
  ok = await runParts(import.meta.url, [program])
} else {
  for (const c of projects()) for (const way of WAYS) await compare(go4wind, { ...c, ...way, name: `${c.name} ${JSON.stringify(way)}` })
  const cases = []
  for (const c of VITE_CASES) {
    for (const way of WAYS.slice(0, 2)) {
      const config = (folder) => ({ ...way.config, ...(typeof c.config === 'function' ? c.config(folder) : c.config) })
      cases.push(await compare(go4wind, { ...c, ...way, config, name: `${c.name}, ${way.command}` }))
    }
  }
  if (isForRecords) writeFixture('vite', { cases })
  for (const { name, files, ...site } of SITES) {
    for (const command of site.ask ? ['build', 'serve'] : ['build']) {
      const folder = write(files)
      check(`${name}, ${command}`, await visit(tailwindcss(), folder, site, command), await visit(go4wind(), folder, site, command))
      fs.rmSync(folder, { recursive: true })
    }
  }
  const wanted = [
    'packages that templates import',
    'views/new.templ: .m-1 /app.css,/app.css in the second',
    'views/newer.templ after the server has seen it: .m-1,.m-2 /app.css,/app.css in the second',
    'web/first.vue /unused.css',
    'then .m-1,.m-2',
    'web/new.vue /app.css,/app.css in the second',
    'web/plain.vue ',
    'then .m-1,.m-2,.m-3',
    'web/empty.vue ',
    'then .m-1,.m-2,.m-3',
    'web/empty.vue /app.css',
    'then .m-1,.m-2,.m-3,.m-4',
    'a page that loads right then: .m-1,.m-2,.m-3,.m-4,.m-5',
    'web/last.vue /app.css,/app.css in the second',
    'then .m-1,.m-2,.m-3,.m-4,.m-5',
    'in Vite 5: app.css',
  ]
  const built = [
    'start: 1 build, null',
    'web/main.js: 1 build, null',
    'views/new.templ: 1 build, .m-1',
    'views/home.templ: 1 build, .m-1,.m-2',
    'views/new.templ: 1 build, .m-2,.m-3',
    'web/dist/own.html: 1 build, .m-2,.m-3,.m-4',
    'nothing: 0 build, .m-2,.m-3,.m-4',
    'web/dist/own.html: 1 build, .m-2,.m-3,.m-5',
    'views/plain.templ: 0 build, .m-2,.m-3,.m-5',
    'web/part.css: 1 build, .m-2,.m-3,.m-5',
    'nothing: 0 build, .m-2,.m-3,.m-5',
    'web/part.css: 1 build, .m-2,.m-3,.m-5,.x',
    'views/old.templ: 1 build, .m-2,.m-3,.m-5,.m-7,.x',
  ]
  const builtBoth = ['start: 1 build, null', 'new.html: 1 build, .m-1', 'nothing: 0 build, .m-1', 'main.js: 1 build, .m-1,.m-2', 'nothing: 0 build, .m-1,.m-2', 'newer.html: 1 build, .m-1,.m-2,.m-3']
  // What the page gets told in each way to have the stylesheet: to load that again, or itself. The page that
  // has it as a text has another one too, and hears of each if the plugin tells it and not Vite
  const mended = (styles, each = styles, modules = 'main.js,app.css') => [
    'at first the page has a mistake',
    'web/app.css: full-reload *, has nothing',
    `web/app.css: ${styles}, has a mistake`,
    `web/part.css: ${styles}, has a mistake`,
    `web/new.css: ${styles}, has a mistake`,
    `web/part.css: ${styles}, has .x`,
    'views/new.templ: nothing, has .x, watched',
    `views/new.templ: ${styles}, has .m-2,.x, watched`,
    `views/other.templ: nothing, has .m-2,.m-3,.x, then ${each}, watched`,
    'web/new.html: full-reload /new.html, has .m-2,.m-3,.x',
    `web/new.html: ${each}, full-reload /new.html, has .m-2,.m-3,.m-4,.x, watched`,
    `in Vite 5: ${modules}`,
  ]
  const kinds = { script: ['/app.css'], text: ['full-reload *', '/other.css, full-reload *', 'main.js,other.css,app.css'], link: ['/app.css?direct'] }
  const mending = Object.entries(kinds).map(async ([kind, told]) => [kind, mended(...told), await mendFiles(go4wind(), kind, mended(...told))])
  for (const [kind, wanted, got] of await Promise.all(mending)) check(`files in the dev server, for a page with the stylesheet from a ${kind}`, wanted, got)
  const missed = [
    'start: 1 build, .first',
    'the save: 1 build, a mistake',
    'nothing: 0 build, a mistake',
    'a file: 1 build, a mistake', // another one
    'a folder: 1 build, .second',
    'nothing: 0 build, .second',
    'no folder: 1 build, a mistake',
    'nothing: 0 build, a mistake',
  ]
  const savedVue = [
    'App.vue: /App.vue has styles, /App.vue. The page has m-1 and 1px',
    'Part.vue: /Part.vue has styles; /Part.vue has styles. The page has m-1 and 3px',
    'Part.vue: /Part.vue has styles. The page has m-1 and 4px',
    'Part.vue: /Part.vue has styles; /Part.vue has styles. The page has m-1 and 5px',
    'Part.vue: /Part.vue has styles. The page has m-1 and a mistake',
    'new.txt: /App.vue has styles; /Part.vue has styles. The page has m-1,m-2 and a mistake',
    'App.vue: /App.vue has styles, /Part.vue has styles, /App.vue. The page has m-2,m-3 and a mistake',
    'Part.vue: /Part.vue has styles, /Part.vue. The page has m-2,m-3 and a mistake',
    'Part.vue: /Part.vue. The page has m-2,m-3 and a mistake',
  ]
  const savedSvelte = [
    'App.svelte: /App.svelte has styles, /App.svelte. The page has m-1 and 1px',
    'Part.svelte: /Part.svelte has styles. The page has m-1 and 2px',
    'new.txt: /App.svelte has styles. The page has m-1,m-2 and 2px',
    'new.txt: /App.svelte has styles. The page has m-1,m-3 and 2px',
    'later.js: /App.svelte has styles. The page has m-1,m-3,m-4 and 2px',
    'Part.svelte: Cannot apply unknown utility class `nothing-here`. The page has m-1,m-3,m-4 and 2px',
    'new.txt: /App.svelte has styles; /Part.svelte has styles. The page has m-1,m-4,m-5 and a mistake',
    'App.svelte: /App.svelte has styles, /App.svelte; /Part.svelte has styles. The page has m-4,m-5,m-6 and a mistake',
  ]
  const [added, vueComponents, svelteComponents, watched, watchedMore, ...watchedBoth] = await Promise.all([
    addFiles(go4wind()),
    saveVue(go4wind(), savedVue),
    saveSvelte(go4wind(), savedSvelte),
    buildAndWatch(go4wind()),
    buildAndMiss(go4wind()),
    buildBothAndWatch(go4wind(), false),
    buildBothAndWatch(go4wind(), true),
  ])
  check('new files in the dev server', wanted, added)
  check('Vue components in the dev server', savedVue, vueComponents)
  check('Svelte components in the dev server', savedSvelte, svelteComponents)
  check('vite build --watch', built, watched)
  check('vite build --watch, and what Vite does not hear of', missed, watchedMore)
  check('vite build --watch with two builds', [builtBoth, builtBoth], watchedBoth)
  check('a build for the browser and the server', await buildBoth(tailwindcss()), await buildBoth(go4wind()))
  // The watcher of Vite 5 to 7 ignores what matches a pattern that it no longer gets. And a file that is named in
  // transform it loses when an editor puts a new one in its place. So each build has to make the stylesheets again
  const meta = { rollupVersion: '4.71.1', watchMode: true }, names = ['a.html', 'the signal']
  check('files in vite build --watch of Vite 5 to 7', names.map((name) => `${name} in buildStart`), await nameFiles(go4wind(), meta))
  check('files in vite build --watch', names.map((name) => `${name} in transform`), await nameFiles(go4wind(), { ...meta, rolldownVersion: '1.0.0' }))
  check('stylesheets in vite build --watch of Vite 5 to 7', ['true', 'undefined'], ['a.css', 'a.js'].map((id) => `${go4wind()[0].shouldTransformCachedModule.handler({ id })}`))
  const isKept = []
  go4wind()[0].configureVitest({ defineCacheKeyGenerator: (keyOf) => isKept.push(...['app.css?inline', 'app.vue?vue&type=style&index=0&lang.css', 'app.vue'].map((id) => keyOf({ id }) !== false)) })
  check('what Vitest keeps on the disk', [false, false, true], isKept)
  ok = await runParts(import.meta.url, [program])
}
finish(ok)
