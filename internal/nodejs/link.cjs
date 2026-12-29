// The link between JavaScript and go4wind. A config or a plugin can be a program of the
// project, and runs in its own Node. go4wind, which is written in Go, gets the values in it
// and calls its functions. This file only carries values and calls from one side to the
// other: what Tailwind does with them is all in Go (link.go).
'use strict'

const { fileURLToPath } = require('url')

// In the first argument of these functions of the plugin API, a function counts as its text
const STYLES = new Set(['addBase', 'addComponents', 'addUtilities'])
// What of a function Go has to know
const PROPERTIES = ['__isOptionsFunction', 'handler', 'config']

const PROBLEM = Symbol('what go4wind said about an error')

exports.Link = class Link {
  #exchange
  #require
  #functions = [] // of JavaScript, by number
  #numbers = new Map()
  #goNumbers = new WeakMap() // of functions that are in Go
  #containers = [] // rules in Go that the function gets which runs now

  // exchange sends a message to Go and returns the next one from there. require finds the
  // packages of the project.
  constructor(exchange, require) {
    this.#exchange = exchange
    this.#require = require
  }

  // run does what a message from Go asks for, and returns the message with the result.
  run({ call, args }) {
    const around = this.#containers
    this.#containers = []
    try {
      const value = this.#functions[call](...args.map((arg) => this.decode(arg)))
      // A variant may change the rules that it gets, and may return them
      const containers = this.#containers.map(({ node, root }) => ({ node, css: root.toString() }))
      const isContainer = this.#containers.some(({ root }) => root === value)
      return { value: this.encode(isContainer ? undefined : value), containers }
    } catch (error) {
      return { error: problem(error) }
    } finally {
      this.#containers = around
    }
  }

  #callGo(call, args, like) {
    let next = this.#exchange({ call, args, like })
    while (next.call !== undefined) next = this.#exchange(this.run(next))
    if (next.error) throw Object.assign(new Error(next.error.reason), { [PROBLEM]: next.error })
    return next
  }

  // encode makes something of a value that JSON can carry. Objects are lists, because the
  // order of their keys counts.
  encode(value, isStyles = false, around = []) {
    switch (typeof value) {
      case 'undefined':
        return { u: 1 }
      case 'string':
      case 'boolean':
        return value
      case 'number':
        return Number.isFinite(value) ? value : { n: String(value) }
      case 'function':
        return isStyles && around.length > 0 ? String(value) : this.#function(value, around)
      case 'object':
        break
      default:
        throw new Error(`a config can't have a value of the type ${typeof value}`)
    }
    if (value === null) return null
    if (around.includes(value)) throw new Error('a value contains itself')
    const kind = Object.prototype.toString.call(value).slice(8, -1)
    if (kind === 'RegExp') return { r: [value.source, value.flags] }
    if (kind === 'String' || kind === 'Number' || kind === 'Boolean') return this.encode(value.valueOf())
    if (kind === 'Promise') return { promise: 1 }
    if (isNode(value)) return { css: value.toString() }
    around = [...around, value]
    const inside = (item) => this.encode(item, isStyles, around)
    if (Array.isArray(value)) return Array.from(value, inside)
    return { o: Object.keys(value).flatMap((key) => [key, inside(value[key])]) }
  }

  #function(f, around) {
    if (!this.#numbers.has(f)) {
      this.#numbers.set(f, this.#functions.length)
      this.#functions.push(f)
    }
    if (around.includes(f)) throw new Error('a value contains itself')
    const properties = PROPERTIES.filter((name) => f[name] !== undefined)
    return {
      f: this.#numbers.get(f),
      g: this.#goNumbers.get(f),
      o: properties.flatMap((name) => [name, this.encode(f[name], false, [...around, f])]),
    }
  }

  // decode is the reverse of what link.go makes of a value.
  decode(value) {
    if (value === null || typeof value !== 'object') return value
    if (Array.isArray(value)) return value.map((item) => this.decode(item))
    if (value.f !== undefined) return this.#functions[value.f]
    if (value.g !== undefined) return this.#properties(this.#fromGo(value), value.o)
    if (value.o) return this.#properties({}, value.o)
    if (value.r) return new RegExp(...value.r)
    if (value.n) return Number(value.n)
    if (value.variant) return this.#variant(value.variant)
    if (value.css !== undefined) {
      const root = this.#require('postcss').parse(value.css)
      if (value.node !== undefined) this.#containers.push({ node: value.node, root })
      return root
    }
    return undefined
  }

  #properties(object, list = []) {
    for (let i = 0; i < list.length; i += 2) {
      const [key, value] = [list[i], list[i + 1]]
      const settings = { enumerable: true, configurable: true }
      let get
      let known
      if (value?.lazy !== undefined) get = () => (known ??= [this.decode(this.#callGo(value.lazy, []).value)])[0]
      if (value?.package) get = () => this.#require(value.package)
      Object.defineProperty(object, key, get ? { get, ...settings } : { value: this.decode(value), writable: true, ...settings })
    }
    return object
  }

  #fromGo({ g, name, text }) {
    const f = (...args) => {
      // Without such a value in the theme, a plugin gets the default itself, to change or compare
      const last = args[1]
      const isObject = last !== undefined && (last === null || typeof last === 'object' || typeof last === 'function')
      const like = (name === 'theme' || name === 'config') && isObject ? kindOf(last) : undefined
      const next = this.#callGo(g, args.map((arg, i) => this.encode(arg, i === 0 && STYLES.has(name))), like)
      return next.own ? last : this.decode(next.value)
    }
    this.#goNumbers.set(f, g)
    if (text) Object.defineProperty(f, 'toString', { value: () => text, configurable: true })
    return f
  }

  // What the function of a variant is called with: rules that it can change.
  #variant({ rules, separator, classOf }) {
    let root
    const container = () => (root ??= this.decode(this.#callGo(rules, []).value))
    return {
      get container() {
        return container()
      },
      separator,
      modifySelectors: (f) => {
        container().each((rule) => {
          if (rule.type !== 'rule') return
          rule.selectors = rule.selectors.map((selector) => {
            const className = () => this.decode(this.#callGo(classOf, [selector]).value)
            return f({ selector, get className() { return className() } })
          })
        })
        return container()
      },
    }
  }
}

const isNode = (value) => typeof value.type === 'string' && typeof value.toString === 'function' && 'raws' in value && 'parent' in value

const kindOf = (value) => (Array.isArray(value) ? 'list' : typeof value === 'function' ? 'function' : 'object')

// problem says what went wrong and where: in which file, and if that is one of a package, also
// where the project's own files got there.
function problem(error) {
  const known = error?.[PROBLEM]
  if (known?.file) return known
  const reason = known?.reason ?? String(error).replace(/^Error: /, '')
  const places = placesOf(error)
  if (!places.length) return { reason }
  const own = places.find(({ file }) => !file.includes('node_modules'))
  const from = own && own !== places[0] ? ` (called from ${own.file}:${own.line}:${own.column})` : ''
  return { ...places[0], reason: reason + from }
}
exports.problem = problem

function placesOf(error) {
  const stack = String(error?.stack ?? '')
  const places = []
  const start = /^(\S.*):(\d+)\n/.exec(stack) // of a mistake in the syntax
  if (start) places.push([start[1], start[2], 1])
  for (const [, file, line, column] of stack.matchAll(/^\s+at .*?\(?((?:file:\/\/|\/|[A-Za-z]:[\\/])[^()]*?):(\d+):(\d+)\)?$/gm)) places.push([file, line, column])
  return places
    .map(([file, line, column]) => ({ file: file.startsWith('file:') ? fileURLToPath(file.replace(/[?#].*/, '')) : file, line: Number(line), column: Number(column) }))
    .filter(({ file }) => file !== __filename)
}
