// The link between JavaScript and go4wind. A config or a plugin can be a program of the
// project, and runs in its own Node. go4wind, which is written in Go, gets the values in it
// and calls its functions. This file only carries values and calls from one side to the
// other: what Tailwind does with them is all in Go (link.go).
'use strict'

const { fileURLToPath } = require('url')

// In the first argument of these functions of the plugin API, a function counts as its text
const STYLES = new Set(['addBase', 'addComponents', 'addUtilities'])
// Their values can be objects, which only the plugin's own function looks into. A plugin for
// icons has thousands of them, each with a picture. So they stay here
const MATCHES = new Set(['matchUtilities', 'matchComponents'])
// What of a function Go has to know
const PROPERTIES = ['__isOptionsFunction', 'handler', 'config', 'bareValueOf']

const PROBLEM = Symbol('what go4wind said about an error')

exports.Link = class Link {
  #exchange
  #require
  #functions = [] // of JavaScript, by number
  #numbers = new Map()
  #held = new Map() // objects that Go only has a number of, until it drops them
  #lastHeld = 0
  #goNumbers = new WeakMap() // of functions that are in Go
  #postcss
  #containers = [] // rules in Go that the function gets which runs now

  // exchange sends a message to Go and returns the next one from there. require finds the
  // packages of the project.
  constructor(exchange, require) {
    this.#exchange = exchange
    this.#require = require
  }

  // run does what a message from Go asks for, and returns the message with the result.
  run({ call, args = [], spread, drop }) {
    for (const number of drop ?? []) this.#held.delete(number)
    const around = this.#containers
    this.#containers = []
    try {
      let value = this.#functions[call](...args.map((arg) => this.decode(arg)))
      if (spread) value = [...(value ?? [])]
      // A variant may change the rules that it gets, and may return them
      const containers = this.#containers.map(({ node, root }) => ({ node, css: toPlain(root) }))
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
    if (next.error) throw this.error(next.error)
    return next
  }

  // error makes an error of a problem that Go has found.
  error(problem) {
    return Object.assign(new Error(problem.reason), { [PROBLEM]: problem })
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
        return isStyles && !around.every(Array.isArray) ? String(value) : this.#function(value, around)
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
    if (isNode(value)) return { css: toPlain(value) }
    around = [...around, value]
    const inside = (item) => this.encode(item, isStyles, around)
    if (Array.isArray(value)) return Array.from(value, inside)
    return { o: Object.keys(value).flatMap((key) => [key, inside(value[key])]) }
  }

  // options is encode for those of MATCHES.
  #options(options) {
    if (!isPlain(options) || !isPlain(options.values)) return this.encode(options)
    const hold = (value) => {
      if (!isPlain(value)) return this.encode(value)
      this.#held.set(++this.#lastHeld, value)
      return { held: this.#lastHeld }
    }
    const { values } = options
    const held = { o: Object.keys(values).flatMap((key) => [key, hold(values[key])]) }
    return { o: Object.keys(options).flatMap((key) => [key, key === 'values' ? held : this.encode(options[key])]) }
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
    if (value.held !== undefined) return this.#held.get(value.held)
    if (value.g !== undefined) return this.#properties(this.#fromGo(value), value.o)
    if (value.o) return this.#properties({}, value.o)
    if (value.r) return new RegExp(...value.r)
    if (value.n) return Number(value.n)
    if (value.variant) return this.#variant(value.variant)
    if (value.css !== undefined) {
      const root = this.#node(value.css)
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
      const encode = (arg, i) => (i === 1 && MATCHES.has(name) ? this.#options(arg) : this.encode(arg, i === 0 && STYLES.has(name)))
      const next = this.#callGo(g, args.map(encode), like)
      return next.own ? last : this.decode(next.value)
    }
    this.#goNumbers.set(f, g)
    if (text) Object.defineProperty(f, 'toString', { value: () => text, configurable: true })
    return f
  }

  // #node makes a node of PostCSS. A project without that package gets one that can only do what
  // most variants need.
  #node(plain) {
    this.#postcss ??= this.#findPostCSS()
    return makeNode(this.#postcss, plain)
  }

  #findPostCSS() {
    try {
      return this.#require('postcss')
    } catch {
      const make = (type) => (properties) => new PlainNode(type, properties)
      return { root: make('root'), rule: make('rule'), atRule: make('atrule'), decl: make('decl'), comment: make('comment') }
    }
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

// makeNode makes a node of one from JSON. sourceOf says where it comes from.
function makeNode(postcss, plain, sourceOf) {
  const { type, nodes, hasNodes, source, ...properties } = plain
  const node = postcss[type === 'atrule' ? 'atRule' : type](properties)
  if (source) node.source = sourceOf(source)
  if (hasNodes) {
    // As they are, while append() would give them the space of others
    node.nodes = (nodes ?? []).map((child) => makeNode(postcss, child, sourceOf))
    for (const child of node.nodes) child.parent = node
  }
  return node
}
exports.makeNode = makeNode

const isPlain = (value) => typeof value === 'object' && value !== null && [Object.prototype, null].includes(Object.getPrototypeOf(value))

// Whether it is a node that PostCSS made. One that isn't in a tree yet has no parent
const isNode = (value) => typeof value.type === 'string' && typeof value.raws === 'object' && Object.getPrototypeOf(value) !== Object.prototype

// toPlain makes something of a node that JSON can carry.
const TEXTS = ['selector', 'name', 'params', 'prop', 'value', 'text']
const RAWS = ['before', 'between', 'afterName', 'semicolon', 'after', 'important', 'left', 'right', 'ownSemicolon', 'selector', 'params', 'value', 'tailwind']
function toPlain(node, sourceOf) {
  const plain = { type: node.type, raws: {} }
  if (sourceOf) plain.source = sourceOf(node.source)
  for (const name of TEXTS) if (node[name] !== undefined && node[name] !== null) plain[name] = String(node[name])
  if (node.important !== undefined) plain.important = Boolean(node.important)
  for (const name of RAWS) if (node.raws?.[name] !== undefined) plain.raws[name] = node.raws[name]
  if (node.nodes) Object.assign(plain, { hasNodes: true, nodes: node.nodes.map((child) => toPlain(child, sourceOf)) })
  return plain
}
exports.toPlain = toPlain

// PlainNode stands in for a node of PostCSS, which has far more functions.
class PlainNode {
  constructor(type, properties) {
    Object.assign(this, { type }, properties)
  }
  get selectors() {
    return splitSelectors(this.selector)
  }
  set selectors(list) {
    this.selector = list.join(/,\s*/.exec(this.selector)?.[0] ?? ',')
  }
  each(f) {
    for (const node of [...this.nodes]) if (f(node, this.nodes.indexOf(node)) === false) return false
  }
  walk(f) {
    return this.each((node, i) => f(node, i) === false || (node.nodes && node.walk(f) === false) ? false : undefined)
  }
  walkRules(f) {
    return this.walk((node, i) => (node.type === 'rule' ? f(node, i) : undefined))
  }
  walkDecls(f) {
    return this.walk((node, i) => (node.type === 'decl' ? f(node, i) : undefined))
  }
}
for (const name of ['append', 'prepend', 'clone', 'before', 'after', 'insertBefore', 'insertAfter', 'remove', 'removeAll', 'replaceWith', 'walkAtRules', 'walkComments']) {
  PlainNode.prototype[name] = () => {
    throw new Error(`${name}() of a container needs the package postcss: npm install -D postcss`)
  }
}

function splitSelectors(text) {
  const list = ['']
  let depth = 0
  for (const [part] of text.matchAll(/\\.|"(?:\\.|[^"])*"|'(?:\\.|[^'])*'|[^]/g)) {
    if (part === '(' || part === '[') depth++
    if (part === ')' || part === ']') depth--
    if (part === ',' && depth === 0) list.push('')
    else list[list.length - 1] += part
  }
  return list.map((selector) => selector.trim())
}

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
  for (const [, file, line, column] of stack.matchAll(/^\s+at (?:.*\()?((?:file:\/\/|\/|[A-Za-z]:[\\/])[^()]*?):(\d+):(\d+)\)?$/gm)) places.push([file, line, column])
  return places
    .map(([file, line, column]) => ({ file: file.startsWith('file:') ? fileURLToPath(file.replace(/[?#].*/, '')) : file, line: Number(line), column: Number(column) }))
    .filter(({ file }) => file !== __filename)
}
