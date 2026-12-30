// The PostCSS plugin of go4wind, which takes the place of tailwindcss and of
// @tailwindcss/postcss.
// https://github.com/gav4you/go4wind#in-a-node-build
//
//   // postcss.config.cjs, next to this file
//   module.exports = {
//     plugins: {
//       [process.cwd() + '/go4wind.cjs']: {},
//       autoprefixer: {},
//     },
//   }
//
// The CSS is built by go4wind, a program written in Go. This file only takes the
// stylesheets there and back. `go4wind -postcss-plugin` prints it.
//
// With Tailwind 4, autoprefixer isn't needed.
//
// Options:
//   command  the program, or a list of the program and its arguments (default: the one
//            that wrote this file)
//   base     the folder of the project, if it isn't the working directory
// For Tailwind 3:
//   config   the path of the Tailwind config, if it isn't in that folder. With the package
//            go4wind from npm it can also be the config itself, as can the options
// For Tailwind 4, the same as for @tailwindcss/postcss:
//   optimize            whether to optimize and minify the CSS, or { minify: false } to only
//                       optimize it (default: when NODE_ENV is 'production')
//   transformAssetUrls  whether to change the addresses in url(…) that come from other
//                       stylesheets, so that they start from this one (default: true)

/* eslint-disable */
// @ts-nocheck
'use strict'

const { spawn } = require('child_process')
const { createRequire } = require('module')
const { resolve } = require('path')

module.exports = (options = {}) => {
  if (typeof options === 'string') options = { config: options }
  const command = options.command ?? go4wind
  const base = options.base ?? '.'
  const config = options.config ?? ''
  const optimize = options.optimize ?? process.env.NODE_ENV === 'production'
  const transformAssetUrls = options.transformAssetUrls ?? true
  const known = ['command', 'base', 'config', 'optimize', 'transformAssetUrls']
  const isConfig = !config && Object.keys(options).some((key) => !known.includes(key)) // tailwindcss 3 takes one here
  // The package from npm has this function, to call the plugins in a config from go4wind
  const given = (isConfig || typeof config !== 'string') && module.exports.give?.(isConfig ? options : config)
  if (typeof config !== 'string' && !given) {
    throw new TypeError('go4wind: the option `config` is the path of a file. go4wind reads the config itself.')
  }
  const send = given || ((request) => ask(command, request))

  return {
    postcssPlugin: 'go4wind',
    async Once(root, { result, postcss }) {
      const { from } = result.opts
      const dir = resolve(base)
      const { rawCache } = root
      const request = { config: given ? '' : config, dir, tailwind4: true, nodes: true }
      const { answer: first, nodes, more } = await sendRoot(root, { result, postcss }, request, send)
      let answer = first

      const isTailwind4 = answer.version === 4
      let inputs = [] // the files of a tree
      if (isTailwind4 && !answer.unchanged) {
        const { tree, ...read } = toTree(root)
        inputs = read.inputs
        answer = await send({
          dir,
          from: from ? resolve(from) : '',
          tree,
          optimize: Boolean(optimize),
          minify: Boolean(typeof optimize === 'object' ? optimize.minify : optimize),
          rebaseUrls: Boolean(transformAssetUrls),
        })
        if (answer.tree) {
          for (const { path, text } of answer.tree.files) inputs.push(new postcss.Input(text, { from: path }))
        }
      }
      if (answer.unchanged) return

      const add = (message) => result.messages.push({ plugin: 'go4wind', parent: from, ...message })
      for (const file of answer.files) add({ type: 'dependency', file })
      for (const { dir, glob } of answer.globs) {
        // rollup-plugin-postcss knows only files, but watches a folder like one.
        if (process.env.ROLLUP_WATCH === 'true') add({ type: 'dependency', file: dir })
        else add({ type: 'dir-dependency', dir, glob })
      }
      // For webpack and Rspack: when one of these comes, it can have classes. Turbopack stops with
      // an error if it is not in its root
      const missing = process.env.TURBOPACK ? [] : answer.missing ?? []
      for (const file of missing) add({ type: 'missing-dependency', file })
      // These are about the config. But Angular needs a node of the stylesheet, and
      // webpack shows its text, so it is the first directive and not the root.
      const directive = root.nodes.find(({ type }) => type === 'atrule') || root.first || root
      const { warnings } = answer
      if (isConfig && !isTailwind4 && !given) warnings.push(leftOut)
      for (const warning of warnings) result.warn(warning, { node: directive })
      if (answer.error) {
        const { reason, offset, place } = answer.error
        if (place) {
          const { input, start } = toSource(place, inputs)
          throw input.error(reason, start.line, start.column, { plugin: 'go4wind' })
        }
        const node = isTailwind4 || (offset === 0 && !nodes.has(0)) ? root : nodes.get(offset)
        throw node ? node.error(reason, { plugin: 'go4wind' }) : new Error(reason)
      }

      if (!isTailwind4) {
        if (!answer.root) throw new Error(tooOld)
        replaceNodes(root, answer.root, { result, postcss, more, nodes })
        return
      }

      let built
      if (answer.tree) {
        built = postcss.root()
        append(built, answer.tree.nodes, inputs, postcss)
      } else {
        built = postcss.parse(answer.css, { from })
      }
      root.rawCache = rawCache // or PostCSS would indent the new nodes like the old ones
      root.raws.indent = '  '
      root.removeAll()
      root.append(built.nodes)
    },
  }
}
module.exports.postcss = true

// The plugin that has go4wind take rules out of other rules, for Tailwind 3 and in the
// place of tailwindcss/nesting. As there, `plugin` is another plugin for this, such as
// postcss-nesting, or its name. Without one, rules nest as in Sass.
//
//   plugins: [require('./go4wind.cjs').nesting(), require('./go4wind.cjs')(), …]
module.exports.nesting = (plugin) => {
  const isPlugin = typeof plugin === 'function' || typeof plugin === 'string' || plugin?.postcssPlugin
  return {
    postcssPlugin: 'tailwindcss/nesting',
    async Once(root, { result, postcss }) {
      if (!isPlugin && Object.keys(plugin ?? {}).length > 0) {
        throw new Error('tailwindcss/nesting should be loaded with a nesting plugin.')
      }
      for (const nesting of isPlugin ? ['before', 'after'] : ['all']) {
        const { answer, ...sent } = await sendRoot(root, { result, postcss }, { nesting }, (request) => ask(go4wind, request))
        if (answer.error) {
          const { reason, offset } = answer.error
          throw (sent.nodes.get(offset) || root).error(reason, { plugin: 'postcss-nested' })
        }
        if (!answer.unchanged) replaceNodes(root, answer.root, { result, postcss, ...sent })
        if (nesting === 'before') {
          const other = typeof plugin === 'string' ? createRequire(resolve('any.js'))(plugin) : plugin
          await postcss([other.default ?? other]).process(root, result.opts)
        }
      }
    },
  }
}
module.exports.nesting.postcss = true

// sendRoot asks go4wind for something about a stylesheet.
async function sendRoot(root, { result, postcss }, request, send) {
  const { from, parser, syntax } = result.opts
  const more = (parser || syntax) && moreThanCSS()
  const { css, nodes } = print(root, postcss, more)
  const { version } = result.processor || {}
  const answer = await send({ css, from, postcss: version, ...request })
  return { answer: more ? more.show(answer) : answer, nodes, more }
}

// replaceNodes puts the nodes of an answer for Tailwind 3 in the place of those in root.
function replaceNodes(root, answer, { result, postcss, more, nodes }) {
  const { syntax, stringifier } = result.opts
  // Each node gets the source of the one that it comes from. Other plugins need it to find
  // the files that a url() names, and source maps are made of it.
  if (root.source && !root.source.end) root.source.end = root.source.start
  const make = ({ type, source, nodes: _, orphan, ...parts }) => {
    const node = (more && more.restore(parts)) || postcss[type](parts)
    node.source = (nodes.get(source) || root).source
    return node
  }
  root.raws = { ...root.raws, ...answer.raws }
  root.removeAll()
  appendNodes(root, answer.nodes, make)
  if (stringifier || syntax) root.walkComments((comment) => endLine(comment, stringifier || syntax))
}

// print returns the CSS of a stylesheet, and its nodes by the byte where they
// begin in it.
function print(root, postcss, more) {
  let css = ''
  let length = 0
  const nodes = new Map()
  postcss.stringify(root, (text, node, type) => {
    if (node === root) return // a byte order mark, which stays with root
    if (node && type !== 'end') {
      nodes.set(length, node)
      if (more) text = more.hide(text, node)
    }
    css += text
    length += Buffer.byteLength(text)
  })
  return { css, nodes }
}

// moreThanCSS is for the parts of Sass and Less that CSS doesn't have. go4wind gets
// signs in their place, which no text has, and what it answers gets the parts back.
function moreThanCSS() {
  const kept = []
  const keep = (part) => `\ufdd3${kept.push(part) - 1}\ufdd4`
  const braces = ['#{', '@{', '}'] // of #{$name} and @{name}
  const sign = (text) => String.fromCharCode(0xfdd0 + braces.indexOf(text))

  // hide returns the text of a node without them.
  function hide(text, node) {
    if (node.type === 'comment') return `/*${keep(node)}*/`
    const isCall = node.mixin || node.function // .rounded(); and each(); in Less
    const isNested = node.type === 'decl' && node.nodes // font: bold { family: serif } in Sass
    let start = ''
    if (isCall || isNested) {
      start = `@${keep(node)}`
      const hasFunction = isCall && /\b(theme|screen)\(/.test(text)
      text = hasFunction ? text.slice(1 + node.name.length) : text.endsWith(';') ? ';' : ''
    }
    for (const raw of Object.values(node.raws)) {
      const own = raw && (raw.scss || raw.less) // where PostCSS has made /* */ of //
      if (own) text = text.replace(raw.raw, () => own)
    }
    text = text.replace(comments, (part) => (part.startsWith('//') ? `/*${keep(part)}*/` : part))
    for (let last; text !== last; ) {
      last = text
      text = text.replace(/([#@]\{)([^{}]*)\}/g, (_, open, name) => sign(open) + name + sign('}'))
    }
    return start + text
  }

  // show returns an answer with all of them but the nodes, and restore the node for
  // which one in the answer stands.
  function show(answer) {
    const json = JSON.stringify(answer)
      .replace(/\/\*\ufdd3(\d+)\ufdd4\*\//g, (_, i) => JSON.stringify(kept[i]).slice(1, -1))
      .replace(/[\ufdd0-\ufdd2]/g, (sign) => braces[sign.charCodeAt() - 0xfdd0])
    return JSON.parse(json)
  }
  function restore({ name, text, params, raws }) {
    const [, i] = /^\ufdd3(\d+)\ufdd4$/.exec(name ?? text) || []
    if (!i) return
    const node = kept[i].clone()
    node.raws.before = raws.before
    if (params) node.params = params
    return node
  }
  return { hide, show, restore }
}
// The other three can have a // that begins no comment.
const comments = /"(?:\\[^]|[^"\\])*"|'(?:\\[^]|[^'\\])*'|\/\*[^]*?\*\/|\burl\((?!\s*["'])(?:[^()]|\([^()]*\))*\)|\/\/[^\n\r\f]*/g

// endLine puts what comes behind a comment with // on the next line. Tailwind puts it
// on the same one, where it would be a part of the comment.
function endLine(comment, stringifier) {
  const { raws } = comment.next() || {}
  if (!raws || /[\n\r\f]/.test(raws.before ?? '\n')) return
  if (comment.toString(stringifier).startsWith('//')) raws.before = '\n' + raws.before
}

// appendNodes adds the nodes that Tailwind 3 made to parent, and returns that. It adds
// them all at once, or PostCSS would give them the raws of each other.
function appendNodes(parent, list, make) {
  parent.append(list.map((item) => (item.nodes ? appendNodes(make(item), item.nodes, make) : make(item))))
  // Some have no parent, as in Tailwind. PostCSS prints them in another way
  list.forEach(({ orphan }, i) => orphan && (parent.nodes[i].parent = undefined))
  return parent
}

const leftOut =
  "go4wind reads a Tailwind config from its file, so it left out the one that this plugin was given. Give it the path instead, such as { config: './tailwind.config.js' }"
const tooOld = 'go4wind: the program is older than this file with the plugin. Update it, or have it write the file again: go4wind -postcss-plugin'

// toTree returns the nodes of a stylesheet for Tailwind 4, which tells from where
// each part of the output comes.
function toTree(root) {
  const inputs = [root.source && root.source.input]
  const indexes = new Map([[inputs[0], 0]])
  const place = ({ input, start, end } = {}) => {
    if (!input || !start || !end) return
    if (!indexes.has(input)) indexes.set(input, inputs.push(input) - 1)
    return [indexes.get(input), start.offset, end.offset]
  }
  const children = (nodes) =>
    nodes
      .filter((node) => node.type !== 'comment' || node.text[0] === '!')
      .map(({ type, selector, name, params, prop, value, important, text, source, nodes }) => {
        const copy = { type, selector, name, params, prop, value, important, text, source: place(source) }
        return nodes ? { ...copy, nodes: children(nodes) } : copy
      })
  const nodes = children(root.nodes)
  const files = inputs.map(({ file, css } = {}) => ({ path: file || '', text: css || '' }))
  return { tree: { files, nodes }, inputs }
}

// toSource is the opposite of place in toTree.
function toSource([index, start, end], inputs) {
  const input = inputs[index]
  const point = (offset) => {
    const { line, col } = input.fromOffset(offset)
    return { line, column: col, offset }
  }
  return { input, start: point(start), end: point(end) }
}

// append adds the nodes of a tree to a node.
function append(parent, nodes = [], inputs, postcss) {
  for (const { type, nodes: children, source, ...node } of nodes) {
    let child
    if (type === 'rule') child = postcss.rule({ selector: '', raws: { semicolon: true }, ...node })
    else if (type === 'atrule') child = postcss.atRule({ name: '', params: '', raws: { semicolon: true }, ...node })
    else if (type === 'decl') child = postcss.decl({ value: '', important: false, ...node })
    else child = postcss.comment({ text: '', raws: { left: '', right: '' }, ...node })
    if (source) child.source = toSource(source, inputs)
    parent.append(child)
    append(child, children, inputs, postcss)
  }
}

