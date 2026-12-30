// Runs the plugins of a PostCSS config with Tailwind, which is in Go, between them. That is the
// option --postcss of the command of Tailwind 3. The config is read as the package postcss-load-config does it.
'use strict'

const fs = require('fs')
const path = require('path')
const { createRequire } = require('module')
const { pathToFileURL } = require('url')

const { makeNode, toPlain } = exports

const isTailwind = (plugin) => ['tailwindcss', 'go4wind'].includes(typeof plugin === 'function' ? plugin.name : plugin?.postcssPlugin)

exports.Around = class Around {
  // importFile runs a file that is a module and returns its exports, require is that of the
  // config, and exchange asks Go
  constructor(importFile, require, exchange) {
    Object.assign(this, { importFile, require, exchange })
  }

  async run({ config, css, from, also = [] }, sheet) {
    this.loaded ??= config ? await this.load(config) : { plugins: [], options: {} }
    const { plugins, options } = this.loaded
    const { parser, syntax, stringifier, ...others } = options
    const postcss = (this.postcss ??= this.findPostCSS())
    const all = [...plugins, ...also.map((file) => this.require(file))]
    const given = sheet.tree ? this.toRoot(sheet) : css
    const result = await postcss(all).process(given, { ...others, parser: parser ?? syntax?.parse, from: from || undefined, map: false })
    const needs = result.messages.filter(({ type, file }) => type === 'dependency' && file).map(({ file }) => path.resolve(file))
    return { ...this.toSheet(result.root), needs }
  }

  // toSheet makes a tree for Go
  toSheet(root) {
    const inputs = new Map()
    const tree = toPlain(root, (source) => {
      if (!source?.input) return undefined
      if (!inputs.has(source.input)) inputs.set(source.input, inputs.size)
      return [inputs.get(source.input), source.start?.offset ?? 0]
    })
    return { tree, inputs: [...inputs.keys()].map(({ file, css }) => ({ file, css })) }
  }

  // toRoot makes nodes of PostCSS of such a tree
  toRoot({ tree, inputs = [] }) {
    const all = inputs.map(({ file, css }) => new this.postcss.Input(css, { from: file }))
    return makeNode(this.postcss, tree, ([number, offset]) => {
      const input = all[number]
      const { line, col: column } = input.fromOffset(offset) ?? { line: 1, col: 1 }
      const place = { offset, line, column }
      return { input, start: place, end: place }
    })
  }

  // tailwind is the plugin that stands where tailwindcss does in the config
  tailwind() {
    return {
      postcssPlugin: 'tailwindcss',
      Once: (root) => {
        const made = this.toRoot(this.exchange({ tailwind: true, ...this.toSheet(root) }))
        root.removeAll()
        root.raws = made.raws
        root.nodes = made.nodes // as they are, while append() would give them the space of others
        for (const node of root.nodes) node.parent = root
      },
    }
  }

  async load(file) {
    let config = await this.read(file)
    process.env.NODE_ENV ??= 'development'
    if (typeof config === 'function') config = await config({ cwd: process.cwd(), env: process.env.NODE_ENV })
    let { plugins: list = [], ...options } = config ?? {}
    for (const name of ['parser', 'syntax', 'stringifier']) {
      if (typeof options[name] === 'string') options[name] = await this.package(options[name])
    }

    const plugins = []
    let hasTailwind = false
    const add = (plugin) => {
      if (plugin === 'tailwindcss' || isTailwind(plugin)) {
        if (!hasTailwind) plugins.push(this.tailwind())
        hasTailwind = true
      } else {
        plugins.push(plugin)
      }
    }
    if (!Array.isArray(list)) list = Object.entries(list).filter(([, options]) => options !== false)
    for (let plugin of list) {
      if (!plugin) continue
      const [name, options] = Array.isArray(plugin) ? plugin : typeof plugin === 'string' ? [plugin] : []
      if (name === 'tailwindcss') {
        add(name)
        continue
      }
      if (name) {
        plugin = await this.package(name)
        if (options && Object.keys(options).length) plugin = plugin(options)
      }
      if (plugin.default) plugin = plugin.default
      add(plugin.postcss === true ? plugin() : plugin)
    }
    if (!hasTailwind) plugins.unshift(this.tailwind())
    return { plugins, options }
  }

  async read(file) {
    const kind = path.extname(file)
    if (/^\.[cm]?[jt]s$/.test(kind)) {
      const exports = await this.importFile(file, this.require)
      return exports.default ?? exports
    }
    const text = fs.readFileSync(file, 'utf8')
    if (path.basename(file) === 'package.json') return JSON.parse(text).postcss
    if (/^\.ya?ml$/.test(kind)) return (await this.package('yaml')).parse(text)
    try {
      return JSON.parse(text)
    } catch (error) {
      if (kind === '.json') throw error
      return (await this.package('yaml')).parse(text) // .postcssrc can be either
    }
  }

  async package(name) {
    try {
      const value = this.require(name)
      return value?.__esModule && value.default ? value.default : value
    } catch (error) {
      if (error.code !== 'ERR_REQUIRE_ESM' && error.code !== 'ERR_REQUIRE_ASYNC_MODULE') throw error
      const value = await import(pathToFileURL(this.require.resolve(name)).href)
      return value.default ?? value
    }
  }

  // findPostCSS returns the one that the package tailwindcss brings along, or else the project's
  findPostCSS() {
    try {
      return createRequire(this.require.resolve('tailwindcss/package.json'))('postcss')
    } catch {
      return this.require('postcss')
    }
  }
}
