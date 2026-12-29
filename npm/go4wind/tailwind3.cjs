// What programs use of Tailwind 3 besides the plugin for PostCSS. go4wind works it out, in Go.
'use strict'

const path = require('path')
const { Loader } = require('./loader.cjs')
const { GivenLink, callSync, loaderAsk, release } = require('./sync.cjs')

// Which config each one was made of that resolveConfig has returned
const origins = new WeakMap()

/** Returns the config in a file, as an object. */
exports.loadConfig = (file) => {
  file = path.resolve(file)
  try {
    const config = require(file)
    return config.default ?? config
  } catch {
    const config = new Loader(loaderAsk(3), false).mainSync(file)
    return config.default ?? config
  }
}

/** Returns a config with all of its defaults. */
exports.resolveConfig = (config) => {
  const link = new GivenLink()
  const { id, config: resolved } = callSync('resolveConfig', { link: link.number, config: link.encode(config.default ?? config) })
  link.go = id
  release(link, [id], link.number)
  const made = link.decode(resolved)
  origins.set(made, { config, link })
  return made
}

/** Returns what Tailwind knows with a config, for linters and the like. */
exports.createContext = (tailwindConfig) => {
  const link = new GivenLink()
  const { config } = origins.get(tailwindConfig) ?? { config: tailwindConfig }
  const { id, link: number } = callSync('context', { link: link.number, config: link.encode(config.default ?? config) })
  link.go = number
  const context = {
    tailwindConfig,
    getClassOrder: (classes) => callSync('contextOrder', { id, classes: [...classes] }).map((at, i) => [classes[i], at < 0 ? null : BigInt(at)]),
    getClassList: () => callSync('contextList', { id }),
  }
  contexts.set(context, { id, link })
  release(context, [id, number], link.number)
  return context
}
const contexts = new WeakMap()

/** Returns the rules for class names, each with its place: as nodes of PostCSS if a project has that. */
exports.generateRules = (classes, context) => {
  const css = callSync('contextRules', { id: contexts.get(context).id, classes: [...classes] })
  let node = (text) => ({ toString: () => text })
  try {
    const { parse } = require('postcss')
    node = (text) => parse(text).first
  } catch {}
  return css.map((text, i) => [BigInt(i), node(text)])
}

// helper returns one of the functions that plugins load from inside of Tailwind 3, such as
// `tailwindcss/lib/util/toColorValue`.
let given // the link for what these functions get and return
exports.helper = (module, name) => (...args) => {
  if (!given) {
    given = new GivenLink()
    given.go = callSync('helpers', { link: given.number })
  }
  return given.decode(callSync('helper', { id: given.go, module, name, args: given.encode(args) }))
}
