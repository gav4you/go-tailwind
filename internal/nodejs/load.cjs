// Loads what Node can't load by itself: files in TypeScript, and ES modules that import others
// in a way that only bundlers know. go4wind finds the files and compiles them, in Go (find.go
// and package jscompile). This file runs them, and gives each what it imports, as Tailwind's
// own loader does. That is the package jiti, in version 1 for Tailwind 3 and in version 2 for
// Tailwind 4.
'use strict'

const module_ = require('module')
const path = require('path')
const vm = require('vm')
const { pathToFileURL, fileURLToPath } = require('url')
const { types } = require('util')

const PARAMETERS = ['exports', 'require', 'module', '__filename', '__dirname', '$go4wind']

const isObject = (value) => value !== null && (typeof value === 'object' || typeof value === 'function')

exports.Loader = class Loader {
  #ask
  #v4
  #modules = new Map() // by file
  #later = [] // functions that set names again when there is more to have
  files = new Set() // that it loaded

  // ask sends a message to Go and returns the answer.
  constructor(ask, v4) {
    this.#ask = ask
    this.#v4 = v4
  }

  // main loads the file of a config or a plugin. mainSync can't load one that waits for something.
  async main(file) {
    return this.#exported(await this.#load(file, true))
  }
  mainSync(file) {
    return this.#exported(this.#load(file, false))
  }
  #exported({ exports }) {
    return this.#v4 ? both(exports) : withDefault(exports)
  }

  // isImport says whether it is an import statement that wants the module, and not a require().
  // In a file that was required itself, all count as the latter.
  #require(from, name, isImport) {
    if (name.startsWith('node:') || module_.builtinModules.includes(name)) {
      const exports = process.getBuiltinModule?.(name) ?? require(name)
      return this.#v4 ? both(isImport ? namespace(exports) : exports) : withDefault(exports)
    }
    if (name.startsWith('file:')) name = fileURLToPath(name)
    const native = module_.createRequire(from)
    let { file, node, es, saysES } = this.#ask({ find: { name, from, import: isImport } })
    // Yarn can have packages in archives, and Node knows more folders for them
    if (!file) [file, node] = [native.resolve(name), true]
    this.files.add(file)
    let known = this.#modules.get(file)
    if (!known && file.endsWith('.json')) {
      const json = native(file)
      known = { exports: json }
      // A file that Node runs itself gets the default too, as with Tailwind. The one of Tailwind 4
      // keeps a default that the file has, and both stop at a number or a text
      if (!this.#v4 || (json && !('default' in json))) Object.defineProperty(json, 'default', { value: json })
      this.#modules.set(file, known)
    }
    if (file.endsWith('.json')) return known.exports
    if (!known && node) {
      try {
        const exports = native(file)
        // An ES module can have something else for require(), which is not for an import
        if (!es) known = { exports: this.#v4 && isImport ? namespace(exports, saysES) : exports }
        else if (types.isModuleNamespaceObject(exports)) known = { exports }
      } catch {
        // It needs something that only this loader finds, or stops with the same error again
      }
    }
    known ??= this.#load(file, false, !isImport)
    return this.#v4 ? both(known.exports) : withDefault(known.exports)
  }

  // load runs a file that go4wind compiles. Only the main one can wait for something.
  #load(file, isMain, isRequired = false) {
    this.files.add(file)
    const { code } = this.#ask({ compile: file })
    if (code.async && !isMain) throw new Error(`${file}: there can be no await outside of a function here`)
    const native = module_.createRequire(file)
    const module = Object.assign(new module_.Module(file), { filename: file, paths: native.resolve.paths('a') ?? [] })
    this.#modules.set(file, module)
    // Version 1 of jiti lets files that Node runs have it too
    if (!this.#v4) native.cache[file] = module
    const require = Object.assign((name) => this.#require(file, name, false), {
      cache: native.cache,
      main: native.main,
      extensions: native.extensions,
      resolve: (name, options) => {
        try {
          return native.resolve(name, options)
        } catch (error) {
          const { file: found } = this.#ask({ find: { name, from: file } })
          if (!found) throw error
          return found
        }
      },
    })
    const { helpers, finish } = this.#helpers(module, require, isRequired)
    const settings = { filename: file, columnOffset: -code.shift, importModuleDynamically: vm.constants?.USE_MAIN_CONTEXT_DEFAULT_LOADER }
    const text = code.async ? `return (async () => {${code.text}\n})()` : code.text
    if (code.async) settings.columnOffset -= 'return (async () => {'.length
    try {
      const result = vm.compileFunction(text, PARAMETERS, settings).call(code.es ? undefined : module.exports, module.exports, require, module, file, path.dirname(file), helpers)
      if (code.async) return result.then(finish).then(() => module)
    } catch (error) {
      this.#modules.delete(file)
      if (!this.#v4) delete native.cache[file]
      throw error
    }
    finish()
    return module
  }

  // helpers is what the code that go4wind has compiled calls, and finish is for its end.
  #helpers(module, require, isRequired) {
    const file = module.filename
    const v4 = this.#v4
    let list = []
    let stops = false // at an export that the file doesn't have
    const define = () => {
      for (const item of list) {
        if (Array.isArray(item)) pass(module.exports, ...item)
        else passAll(module.exports, item)
      }
    }
    const helpers = {
      meta: {
        url: pathToFileURL(file).href,
        filename: file,
        dirname: path.dirname(file),
        env: process.env,
        resolve: (name) => pathToFileURL(require.resolve(name)).href,
      },
      require: (name) => this.#require(file, name, !isRequired),
      import: async (name) => all(this.#require(file, String(name), true), v4),
      exports: (getters, isBabel) => {
        list = getters
        stops = isBabel
        Object.defineProperty(module.exports, '__esModule', { value: true })
        define()
      },
      names: (set) => {
        set()
        // Those of a file that is still running get their values later
        if ([...this.#modules.values()].some((other) => other.loaded === false && other !== module)) this.#later.push(set)
      },
      default: (from) => (from && from.__esModule ? from.default : from),
      all: (from) => all(from, v4),
    }
    const finish = () => {
      module.loaded = true
      for (const item of stops ? list : []) {
        try {
          if (Array.isArray(item)) item[1]()
        } catch (error) {
          if (error instanceof ReferenceError) throw error
        }
      }
      if (list.some((item) => !Array.isArray(item))) {
        for (const name of Object.keys(module.exports)) delete module.exports[name]
        define()
      }
      for (const set of this.#later) set()
      if ([...this.#modules.values()].every((other) => other.loaded !== false)) this.#later = []
    }
    return { helpers, finish }
  }
}

// passAll is for `export * from`. A later export of the file itself takes the place of one.
function passAll(exports, module) {
  let from
  try {
    from = module()
  } catch {
    return // it has not been loaded yet
  }
  for (const name in from) {
    if (name !== 'default' && !Object.hasOwn(exports, name)) pass(exports, name, () => module()[name])
  }
}

function pass(exports, name, get) {
  // Files that import each other can ask for a value before there is one
  const early = () => {
    try {
      return get()
    } catch {}
  }
  Object.defineProperty(exports, name, { get: early, enumerable: true, configurable: true })
}

// all is what `import * as` gives.
function all(module, v4) {
  if (module && module.__esModule) return module
  const names = {}
  if (module != null) for (const name of Object.keys(module)) names[name] = module[name]
  return Object.assign(names, { default: module })
}

// namespace is what an import statement gives in Node of the exports of a CommonJS file.
function namespace(exports, saysES = false) {
  const all = { default: exports, 'module.exports': exports }
  if (isObject(exports) && !Array.isArray(exports)) {
    for (const name of Object.keys(exports)) if (!(name in all)) all[name] = exports[name]
    if (saysES && exports.__esModule) all.__esModule = true
  }
  return Object.fromEntries(Object.keys(all).sort().map((name) => [name, all[name]]))
}

// withDefault is what version 1 of jiti makes of the exports of a module: its default export
// with the other exports in it, or all of them if it has none.
function withDefault(exports) {
  const value = exports !== null && typeof exports === 'object' ? exports.default : undefined
  if (value === undefined || value === null) return exports
  if (!isObject(value) || value === exports) return value
  for (const name of ['default', ...Object.keys(exports)]) {
    if (name in value) continue
    // An export that has the default export in it would make a circle. So it isn't listed
    const isListed = name !== 'default' && (typeof value === 'function' || !contains(exports[name], value))
    try {
      Object.defineProperty(value, name, { get: () => exports[name], enumerable: isListed, configurable: isListed })
    } catch {
      // It is frozen
    }
  }
  return value
}

function contains(value, object, seen = new Set()) {
  if (value === object) return true
  if (!isObject(value) || seen.has(value)) return false
  seen.add(value)
  return Object.values(Object.getOwnPropertyDescriptors(value)).some((property) => property.enumerable && contains(property.value, object, seen))
}

// both is what version 2 of jiti makes of them: an object with the exports, and with what is in
// the default export.
function both(exports) {
  if (!isObject(exports)) return exports
  const value = exports.default ?? exports
  return new Proxy(exports, {
    get(target, name, receiver) {
      if (name === '__esModule') return true
      if (name === 'default') {
        return isObject(value) && typeof value.default === 'function' && exports.__esModule ? value.default : value
      }
      if (name in target) return Reflect.get(target, name, receiver)
      if (!isObject(value)) return undefined
      const found = value[name]
      return typeof found === 'function' ? found.bind(value) : found
    },
  })
}
