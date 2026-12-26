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
//   config   the path of the Tailwind config, if it isn't in that folder
// For Tailwind 4, the same as for @tailwindcss/postcss:
//   optimize            whether to optimize and minify the CSS, or { minify: false } to only
//                       optimize it (default: when NODE_ENV is 'production')
//   transformAssetUrls  whether to change the addresses in url(…) that come from other
//                       stylesheets, so that they start from this one (default: true)

/* eslint-disable */
// @ts-nocheck
'use strict'

const { spawn } = require('child_process')
const { resolve } = require('path')

module.exports = (options = {}) => {
  if (typeof options === 'string') options = { config: options }
  const command = options.command ?? go4wind
  const base = options.base ?? '.'
  const config = options.config ?? ''
  const optimize = options.optimize ?? process.env.NODE_ENV === 'production'
  const transformAssetUrls = options.transformAssetUrls ?? true
  if (typeof config !== 'string') {
    throw new TypeError('go4wind: the option `config` is the path of a file. go4wind reads the config itself.')
  }
  const known = ['command', 'base', 'config', 'optimize', 'transformAssetUrls']
  const isConfig = !config && Object.keys(options).some((key) => !known.includes(key)) // tailwindcss 3 takes one here

  return {
    postcssPlugin: 'go4wind',
    async Once(root, { result, postcss }) {
      const { from, parser, syntax, stringifier } = result.opts
      const isCSS = !parser && !syntax
      const dir = resolve(base)
      const { rawCache } = root
      const { css, nodes } = print(root, postcss, isCSS)
      const { version } = result.processor || {}
      let answer = await ask(command, { css, from, config, dir, tailwind4: true, nodes: true, postcss: version })
      if (!isCSS) answer = JSON.parse(show(JSON.stringify(answer)))

      const isTailwind4 = answer.version === 4
      let inputs = [] // the files of a tree
      if (isTailwind4 && !answer.unchanged) {
        const { tree, ...read } = toTree(root)
        inputs = read.inputs
        answer = await ask(command, {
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
      // These are about the config. But Angular needs a node of the stylesheet, and
      // webpack shows its text, so it is the first directive and not the root.
      const directive = root.nodes.find(({ type }) => type === 'atrule') || root.first || root
      const { warnings } = answer
      if (isConfig && !isTailwind4) warnings.push(leftOut)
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
        // Each node gets the source of the one that it comes from. Other plugins
        // need it to find the files that a url() names, and source maps are made
        // of it.
        if (root.source && !root.source.end) root.source.end = root.source.start
        const make = ({ type, nodes: children, source, orphan, ...parts }) => {
          const origin = nodes.get(source) || root
          // In Sass or Less, a node that was there before can be more than CSS knows: a
          // .mixin() is an at-rule too. So only what Tailwind changes in one is new
          const isOld =
            !isCSS && !children && origin.type === type.toLowerCase() && origin.name === parts.name && origin.prop === parts.prop
          const node = isOld ? origin.clone() : postcss[type](parts)
          if (isOld) {
            const { params, value, important, raws } = parts
            if (type === 'atRule') node.params = params
            if (type === 'decl') Object.assign(node, { value, important })
            node.raws.before = raws.before
          }
          node.source = origin.source
          return node
        }
        root.raws = { ...root.raws, ...answer.root.raws }
        root.removeAll()
        appendNodes(root, answer.root.nodes, make)
        const printer = stringifier || syntax
        if (printer) root.walkComments((comment) => endLine(comment, printer))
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

// print returns the CSS of a stylesheet, and its nodes by the byte where they
// begin in it.
function print(root, postcss, isCSS) {
  let css = ''
  let length = 0
  const nodes = new Map()
  postcss.stringify(root, (text, node, type) => {
    if (node === root) return // a byte order mark, which stays with root
    if (node && type !== 'end') nodes.set(length, node)
    if (!isCSS) text = hide(text, node)
    css += text
    length += Buffer.byteLength(text)
  })
  return { css, nodes }
}

// Sass and Less have #{$name} and @{name} where CSS can't have braces, and a comment
// that begins with // can have the end of another one in it. In place of these, go4wind
// gets signs that no text has, and show puts them back.
const signs = ['#{', '@{', '}', '*/']
const sign = (text) => String.fromCharCode(0xfdd0 + signs.indexOf(text))
const show = (text) => text.replace(/[\ufdd0-\ufdd3]/g, (sign) => signs[sign.charCodeAt() - 0xfdd0])
const hide = (text, node) =>
  node && node.type === 'comment'
    ? text.replace(/\*\/(?!$)/g, sign)
    : text.replace(/([#@]\{)([^{}]*)\}/g, (_, start, name) => sign(start) + name + sign('}'))

// endLine puts what comes behind a comment with // on the next line. Tailwind puts it
// on the same one, where it would be a part of the comment.
function endLine(comment, printer) {
  const { raws } = comment.next() || {}
  if (raws && !/[\n\r\f]/.test(raws.before) && comment.toString(printer).startsWith('//')) raws.before = '\n' + raws.before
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

