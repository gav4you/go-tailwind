// What programs use of Tailwind 3 besides the plugin for PostCSS. go4wind works it out, in Go.
'use strict'

const { GivenLink, callSync, release } = require('./sync.cjs')

// Which config each one was made of that resolveConfig has returned
const origins = new WeakMap()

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
