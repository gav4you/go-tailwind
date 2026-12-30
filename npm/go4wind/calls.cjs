// go4wind for programs that run in Node. All of it is done by the program go4wind, which is
// written in Go: the functions here hand their arguments to it, and hand back the answer.
'use strict'

const { pathToFileURL } = require('url')
const { ask, fail, go4wind } = require('./service.cjs')
const { GivenLink, call, callSync, loaderAsk, release } = require('./sync.cjs')

exports.build = async (options = {}) => {
  const { result, error } = await ask(go4wind, { call: 'build', args: options })
  if (error) throw fail(error)
  return result
}

// Loads the config or the plugin in a file for Tailwind 4, also in TypeScript
exports.loadModule = async (file) => {
  const { Loader } = require('./loader.cjs')
  let module
  try {
    module = await import(pathToFileURL(file).href)
  } catch {
    module = await new Loader(loaderAsk(4), true).main(file)
  }
  return module.default ?? module
}

// Changes the addresses in the value of a declaration to start from another folder
exports.rebaseUrls = (value, from, to) => callSync('rebaseURLs', { value, from, to })

exports.optimize = (css, { minify = false, browsers = [] } = {}) => callSync('optimize', { css, minify, browsers })

exports.compile = async (css, options = {}) => {
  const { loadStylesheet, loadModule, resolve, base = '', from, polyfills, rebaseUrls } = options
  // go4wind reads the file of a plugin or a config itself, or else asks for what it exports
  const link = loadModule && new GivenLink()
  let given
  const find = async ({ kind, name, base }) => {
    if (kind === 'stylesheet') return { sheet: await loadStylesheet(name, base) }
    if (kind === 'module') return { module: link.encode(given.module) }
    if (kind === 'css' || kind === 'js') return resolve({ kind, name, base })
    given = await loadModule(name, base, kind)
    return { found: given.path, base: given.base ?? '' }
  }
  const loads = { loadsStylesheets: Boolean(loadStylesheet), loadsModules: Boolean(loadModule), findsFiles: Boolean(resolve) }
  const isTree = typeof css !== 'string'
  const args = { ...(isTree ? { nodes: css } : { css }), base, from, polyfills, rebaseUrls, link: link?.number, ...loads }
  const { id, link: number, ...made } = await call('compile', args, find)
  if (link) link.go = number
  const compiler = {
    ...made,
    build: (classes) => (isTree && !made.features ? css : callSync(isTree ? 'nodes' : 'css', { id, classes: [...classes] })),
    buildSourceMap: () => decoded(callSync('sourceMap', { id })),
  }
  Object.defineProperty(compiler, 'id', { value: id })
  Object.defineProperty(compiler, 'link', { value: link }) // which stays as long as this
  release(compiler, [id, number], link?.number)
  return compiler
}

// The source map as an object, as npm tailwindcss has it. There lines start at 1
function decoded({ files, places }) {
  const sources = files.map((file) => ({ ...file, ignore: false }))
  const mappings = places.map(([line, column, file, fromLine, fromColumn]) => ({
    name: null,
    originalPosition: file < 0 ? null : { source: sources[file], line: fromLine + 1, column: fromColumn },
    generatedPosition: { line: line + 1, column },
  }))
  return { file: null, sources, mappings }
}

exports.writeSourceMap = ({ mappings }) => {
  const files = [...new Set(mappings.map(({ originalPosition }) => originalPosition?.source).filter(Boolean))]
  const places = mappings.map(({ originalPosition: from, generatedPosition: to }) =>
    from?.source ? [to.line - 1, to.column, files.indexOf(from.source), from.line - 1, from.column] : [to.line - 1, to.column, -1, 0, 0],
  )
  return callSync('writeSourceMap', { files: files.map(({ url, content }) => ({ url: url ?? '', content: content ?? '' })), places })
}

exports.loadDesignSystem = async (css, options) => designSystem(await exports.compile(css, options))

// The theme of a stylesheet. Linters send it to other threads, so it has data in its fields
// and functions only in its class
class Theme {
  #ask
  constructor(ask) {
    const { prefix, entries, keyframes } = ask('theme')
    this.#ask = ask
    this.prefix = prefix || null
    this.values = new Map(entries.map(({ name, value, options }) => [name, { value, options }]))
    this.keyframes = new Set(keyframes)
  }
  get size() {
    return this.values.size
  }
  entries() {
    return this.values.entries()
  }
  get(names) {
    return names.map((name) => this.values.get(name)?.value).find((value) => value !== undefined) ?? null
  }
  getKeyframes() {
    return [...this.keyframes]
  }
  keysInNamespaces(namespaces) {
    return this.#ask('themeNames', { namespaces: [...namespaces] })
  }
  namespace(namespace) {
    return new Map(this.#ask('themeNamespace', { namespace }))
  }
  resolve(name, namespaces, options = 0) {
    return this.#ask('resolveTheme', { name, namespaces, inline: Boolean(options & 1) })?.css ?? null
  }
  resolveValue(name, namespaces) {
    return this.#ask('resolveTheme', { name, namespaces })?.value ?? null
  }
  resolveWith(name, namespaces, nested = []) {
    const found = this.#ask('resolveTheme', { name, namespaces, nested })
    return found && [found.css, found.nested]
  }
}

function designSystem(compiler) {
  const ask = (call, args) => callSync(call, { id: compiler.id, ...args })
  // Some programs compare variants by identity, or have them as keys
  const known = new Map()
  const same = (variant) => {
    if (variant?.variant) variant.variant = same(variant.variant)
    const key = JSON.stringify(variant)
    if (!known.has(key)) known.set(key, variant)
    return known.get(key)
  }
  const candidates = new Map()
  const values = new Map()
  // Editors and linters ask for one class after the other, in the order of the list of all, or of a
  // long list that they asked for at once before. Then the answers for the next ones come along
  let lists = []
  const inOrder = (names) => {
    lists = [{ names, places: new Map(names.map((name, i) => [name, i])) }, ...lists].slice(0, 6)
  }
  let isListed = false
  const list = () => {
    const all = ask('classList')
    if (!isListed) inOrder(all.map(([name]) => name))
    isListed = true
    return all
  }
  const ahead = (call, args) => {
    const ready = new Map()
    let names, last, count
    return (classes) => {
      if (classes.length > 1000) inOrder([...classes])
      const [name] = classes
      const isNext = names !== undefined && names[last + 1] === name
      const list = isNext ? undefined : lists.find(({ places }) => places.has(name))
      if (classes.length !== 1 || !(isNext || list)) return ask(call, { classes: [...classes], ...args })
      count = isNext ? Math.min(count * 4, 256) : 1
      last = isNext ? last + 1 : list.places.get(name)
      if (list) names = list.names
      if (!ready.has(name)) {
        const next = names.slice(last, last + count)
        ready.clear()
        ask(call, { classes: next, ...args }).forEach((found, i) => ready.set(next[i], found))
      }
      const found = ready.get(name)
      ready.delete(name)
      return [found]
    }
  }
  const classCSS = ahead('classCSS')
  // Linters ask for the same class in each file, so what one class becomes is kept, for each way to ask
  const canonical = new Map()
  const canonicalOf = (name, options) => {
    const key = JSON.stringify(options)
    if (!canonical.has(key)) canonical.set(key, { found: new Map(), ask: ahead('canonicalize', { ...options, each: true }) })
    const { found, ask } = canonical.get(key)
    if (!found.has(name)) found.set(name, ask([name])[0])
    return [...found.get(name)]
  }
  return {
    theme: new Theme(ask),
    getClassOrder: (classes) => ask('classOrder', { classes: [...classes] }).map((at, i) => [classes[i], at < 0 ? null : BigInt(at)]),
    getClassList: list,
    getVariants: () =>
      ask('variants').map((variant) => ({
        ...variant,
        selectors: ({ value, modifier } = {}) => ask('variantSelectors', { name: variant.name, value, modifier }),
      })),
    getVariantOrder: () => new Map(ask('variantOrder').map(({ variant, order }) => [same(variant), order])),
    parseCandidate: (name) => {
      if (!candidates.has(name)) {
        const parsed = ask('parseClass', { class: name })
        for (const candidate of parsed) candidate.variants = candidate.variants.map(same)
        candidates.set(name, parsed)
      }
      return candidates.get(name)
    },
    parseVariant: (variant) => same(ask('parseVariant', { variant })),
    printCandidate: (candidate) => ask('printClass', { candidate }),
    printVariant: (variant) => ask('printVariant', { variant }),
    compileAstNodes: (candidate, flags = 1) => ask('compileCandidate', { candidate, respectImportant: Boolean(flags & 1) }),
    resolveThemeValue: (path, inline = true) => {
      const key = (inline ? 'inline ' : '') + path
      if (!values.has(key)) values.set(key, ask('themeValue', { path, inline }) ?? undefined)
      return values.get(key)
    },
    canonicalizeCandidates: (classes, { rem = 0, collapse = false, logicalToPhysical = false } = {}) => {
      const options = { rem, collapse, logicalToPhysical }
      return classes.length === 1 ? canonicalOf(classes[0], options) : ask('canonicalize', { classes: [...classes], ...options })
    },
    candidatesToCss: (classes) => classCSS(classes).map((css) => css || null),
    candidatesToAst: ahead('classTree'),
    storage: {},
  }
}

exports.Scanner = class Scanner {
  #id
  constructor({ sources = [] } = {}) {
    this.#id = callSync('scanner', { sources: sources.map(({ base, pattern, negated = false }) => ({ base, pattern, negated })) })
    release(this, [this.#id])
  }
  scan() {
    return callSync('scan', { id: this.#id })
  }
  scanFiles(input) {
    return callSync('scanTexts', { id: this.#id, input })
  }
  getCandidatesWithPositions({ file, content, extension }) {
    return callSync('positions', { file, content, extension })
  }
  get files() {
    return callSync('scanned', { id: this.#id }).files
  }
  get scannedFiles() {
    return callSync('scanned', { id: this.#id }).scannedFiles
  }
  get globs() {
    return callSync('scanned', { id: this.#id }).globs
  }
  get normalizedSources() {
    return callSync('scanned', { id: this.#id }).normalizedSources
  }
}
