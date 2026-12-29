// Stands in for the package @tailwindcss/node. go4wind does the work, in Go.
'use strict'

const { createRequire } = require('module')
const path = require('path')
const { pathToFileURL } = require('url')
const go4wind = require('go4wind')
const { Features, Polyfills } = require('./constants.js')

exports.Features = Features
exports.Polyfills = Polyfills
exports.env = { DEBUG: Boolean(process.env.DEBUG) }

// css is a stylesheet or, for compileAst, a list of its parts
exports.compile = exports.compileAst = async (css, { base, from, polyfills, onDependency, shouldRewriteUrls, customCssResolver, customJsResolver }) => {
  const resolvers = { css: customCssResolver, js: customJsResolver }
  const resolve = (customCssResolver || customJsResolver) && (async ({ kind, name, base }) => (await resolvers[kind]?.(name, base)) || '')
  const compiler = await go4wind.compile(css, { base, from, polyfills, rebaseUrls: shouldRewriteUrls, resolve })
  for (const file of compiler.files) onDependency?.(file)
  return compiler
}

exports.__unstable__loadDesignSystem = go4wind.loadDesignSystem

// Changes the addresses in the declarations of a stylesheet, so that they start from root
exports.rewriteUrlsInAst = async ({ ast, base, root }) => {
  for (const node of ast) {
    if (node.nodes) await exports.rewriteUrlsInAst({ ast: node.nodes, base, root })
    if (node.kind !== 'declaration' || !/(url|image-set)\(/.test(node.value)) continue
    const from = base(node)
    if (from !== null) node.value = go4wind.rebaseUrls(node.value, from, root)
  }
}

exports.optimize = (css, { minify } = {}) => ({ code: go4wind.optimize(css, { minify }), map: undefined })

exports.loadModule = async (id, base, onDependency, resolver) => {
  const file = (await resolver?.(id, base)) || createRequire(path.join(base, 'any.js')).resolve(id)
  onDependency?.(file)
  const module = await import(pathToFileURL(file).href)
  return { path: file, base: path.dirname(file), module: module.default ?? module }
}

exports.normalizePath = (file) => file.replaceAll('\\', '/')

exports.toSourceMap = (map) => {
  const raw = typeof map === 'string' ? map : go4wind.writeSourceMap(map)
  const comment = (url) => `/*# sourceMapping${'URL'}=${url} */\n`
  return { raw, comment, inline: comment(`data:application/json;base64,${Buffer.from(raw).toString('base64')}`) }
}

// Times the steps of a build. There is nothing to time here
exports.Instrumentation = class {
  hit() {}
  start() {}
  end() {}
  track() {
    return { [Symbol.dispose]() {}, async [Symbol.asyncDispose]() {} }
  }
  span(_, run) {
    return run()
  }
  reset() {}
  report() {}
  [Symbol.dispose]() {}
}
