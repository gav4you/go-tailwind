// Runs the other plugins of a PostCSS config before and after Tailwind, for the option
// --postcss of Tailwind 3. The config is read as the package postcss-load-config does it.
'use strict'

const fs = require('fs')
const path = require('path')
const { createRequire } = require('module')
const { pathToFileURL } = require('url')

const { makeNode, toPlain } = exports

const isTailwind = (plugin) => ['tailwindcss', 'go4wind'].includes(typeof plugin === 'function' ? plugin.name : plugin?.postcssPlugin)

exports.Around = class Around {
  // importFile runs a file that is a module and returns its exports, and require is that of the
  // config
  constructor(importFile, require) {
    Object.assign(this, { importFile, require })
  }

  async run({ config, after, css, from, also = [] }, sheet) {
    this.halves ??= config ? await this.load(config) : { postcss: this.postcss(), before: [], after: [], options: {} }
    const { postcss, before, options } = this.halves
    const plugins = after ? [...this.halves.after, ...also.map((file) => this.require(file))] : before
    if (after && !plugins.length) return sheet
    const { parser, syntax, stringifier, ...others } = options
    const reads = after ? {} : { parser: parser ?? syntax?.parse ?? postcss.parse }
    const result = await postcss(plugins).process(after ? this.sheet(postcss, sheet) : css, { ...others, ...reads, from: from || undefined, map: false })

    const inputs = new Map()
    const sourceOf = (source) => {
      if (!source?.input) return undefined
      if (!inputs.has(source.input)) inputs.set(source.input, inputs.size)
      return [inputs.get(source.input), source.start?.offset ?? 0]
    }
    const tree = toPlain(result.root, sourceOf)
    const needs = result.messages.filter(({ type, file }) => type === 'dependency' && file).map(({ file }) => path.resolve(file))
    return { tree, inputs: [...inputs.keys()].map(({ file, css }) => ({ file, css })), needs }
  }

  // sheet makes nodes of PostCSS of a stylesheet from Go
  sheet(postcss, { tree, inputs = [] }) {
    const all = inputs.map(({ file, css }) => new postcss.Input(css, { from: file }))
    return makeNode(postcss, tree, ([number, offset]) => {
      const input = all[number]
      const { line, col: column } = input.fromOffset(offset) ?? { line: 1, col: 1 }
      const place = { offset, line, column }
      return { input, start: place, end: place }
    })
  }

  async load(file) {
    let config = await this.read(file)
    process.env.NODE_ENV ??= 'development'
    if (typeof config === 'function') config = await config({ cwd: process.cwd(), env: process.env.NODE_ENV })
    let { plugins: list = [], ...options } = config ?? {}
    for (const name of ['parser', 'syntax', 'stringifier']) {
      if (typeof options[name] === 'string') options[name] = await this.package(options[name])
    }

    let at = -1
    const plugins = []
    if (!Array.isArray(list)) list = Object.entries(list).filter(([, options]) => options !== false)
    for (let plugin of list) {
      if (!plugin) continue
      const [name, options] = Array.isArray(plugin) ? plugin : typeof plugin === 'string' ? [plugin] : []
      if (name === 'tailwindcss') {
        if (at < 0) at = plugins.length
        continue
      }
      if (name) {
        plugin = await this.package(name)
        if (options && Object.keys(options).length) plugin = plugin(options)
      }
      if (plugin.default) plugin = plugin.default
      if (plugin.postcss === true) plugin = plugin()
      if (isTailwind(plugin) && at < 0) at = plugins.length
      else plugins.push(plugin)
    }
    return { postcss: this.postcss(), before: plugins.slice(0, Math.max(at, 0)), after: plugins.slice(Math.max(at, 0)), options }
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

  // postcss is the one that the package tailwindcss brings along, or else the project's
  postcss() {
    try {
      return createRequire(this.require.resolve('tailwindcss/package.json'))('postcss')
    } catch {
      return this.require('postcss')
    }
  }
}
