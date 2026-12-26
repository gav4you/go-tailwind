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
//   command  the program, or a list of the program and its arguments (default: 'go4wind')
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
  const command = options.command ?? 'go4wind'
  const base = options.base ?? '.'
  const config = options.config ?? ''
  const optimize = options.optimize ?? process.env.NODE_ENV === 'production'
  const transformAssetUrls = options.transformAssetUrls ?? true
  if (typeof config !== 'string') {
    throw new TypeError('go4wind: the option `config` is the path of a file. go4wind reads the config itself.')
  }

  return {
    postcssPlugin: 'go4wind',
    async Once(root, { result, postcss }) {
      const { from } = result.opts
      const dir = resolve(base)
      const { css, nodes } = print(root, postcss)
      let answer = await ask(command, { css, from, config, dir, tailwind4: true })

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
      for (const warning of answer.warnings) result.warn(warning)
      if (answer.error) {
        const { reason, offset, place } = answer.error
        if (place) {
          const { input, start } = toSource(place, inputs)
          throw input.error(reason, start.line, start.column, { plugin: 'go4wind' })
        }
        const node = isTailwind4 ? root : nodes.get(offset)
        throw node ? node.error(reason, { plugin: 'go4wind' }) : new Error(reason)
      }

      let built
      if (answer.tree) {
        built = postcss.root()
        append(built, answer.tree.nodes, inputs, postcss)
      } else {
        built = postcss.parse(answer.css, { from })
      }
      if (isTailwind4) {
        root.raws.indent = '  '
      } else {
        // Each node gets the source of the one that it comes from. Other plugins
        // need it to find the files that a url() names, and source maps are made
        // of it.
        if (root.source && !root.source.end) root.source.end = root.source.start
        let i = 0
        built.walk((node) => {
          const origin = nodes.get(answer.sources[i++])
          node.source = origin ? origin.source : root.source
        })
        root.raws = built.raws
      }
      root.removeAll()
      root.append(built.nodes)
    },
  }
}
module.exports.postcss = true

// print returns the CSS of a stylesheet, and its nodes by the byte where they
// begin in it.
function print(root, postcss) {
  let css = ''
  let length = 0
  const nodes = new Map()
  const { rawCache } = root
  postcss.stringify(root, (text, node, type) => {
    if (node === root) return // a byte order mark, which stays with root
    text = text.replace(/\r\n/g, '\n')
    if (node && type !== 'end') nodes.set(length, node)
    css += text
    length += Buffer.byteLength(text)
  })
  root.rawCache = rawCache // or PostCSS would indent the new nodes like the old ones
  return { css, nodes }
}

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
    else if (type === 'atrule') child = postcss.atRule({ params: '', raws: { semicolon: true }, ...node })
    else if (type === 'decl') child = postcss.decl({ value: '', important: false, ...node })
    else child = postcss.comment({ text: '', raws: { left: '', right: '' }, ...node })
    if (source) child.source = toSource(source, inputs)
    parent.append(child)
    append(child, children, inputs, postcss)
  }
}

// The part of the plugins for PostCSS and Vite that starts go4wind and asks it for
// stylesheets.

// The programs that were started, by command. Each ends with this process. Vite
// loads its config anew when that is edited, and this file too, but goes on with
// the same programs.
const programs = (globalThis[Symbol.for('go4wind')] ??= new Map())

// ask returns the answer to a request. The program can ask back for a file, which
// find has to look for.
function ask(command, request, find) {
  command = [].concat(command)
  const key = JSON.stringify(command)
  if (!programs.has(key)) {
    programs.set(key, start(command, () => programs.delete(key)))
  }
  return programs.get(key)(request, find)
}

// start runs a program and returns the function that asks it for a stylesheet.
function start([file, ...args], onEnd) {
  const child = spawn(file, [...args, '-stdio'], { stdio: ['pipe', 'pipe', 'inherit'], windowsHide: true })
  const waiting = new Map()
  let lastId = 0

  // Node waits for the program only while there is an answer to come.
  for (const part of [child, child.stdin, child.stdout]) part.unref()

  let ended = false
  const end = (error) => {
    if (ended) return
    ended = true
    onEnd()
    for (const { reject } of waiting.values()) reject(error)
  }
  child.on('error', (error) => {
    end(error.code === 'ENOENT' ? new Error(notFound(file)) : error)
  })
  child.on('close', (code, signal) => {
    end(new Error(`go4wind: ${[file, ...args].join(' ')} -stdio ended (${signal || `exit code ${code}`})`))
  })
  child.stdin.on('error', () => {}) // it ended, which 'close' tells

  const send = (message) => child.stdin.write(JSON.stringify(message) + '\n')
  let rest = ''
  child.stdout.setEncoding('utf8')
  child.stdout.on('data', (text) => {
    const lines = text.split('\n')
    lines[0] = rest + lines[0]
    rest = lines.pop()
    for (const line of lines) {
      const answer = JSON.parse(line)
      const { id } = answer
      const { resolve, find } = waiting.get(id)
      if (answer.find) {
        find(answer.find).then(
          (found) => send({ id, found }),
          (error) => send({ id, error: error.message }),
        )
        continue
      }
      resolve(answer)
      waiting.delete(id)
    }
    if (waiting.size === 0) child.unref()
  })

  return (request, find) =>
    new Promise((resolve, reject) => {
      const id = ++lastId
      waiting.set(id, { resolve, reject, find })
      child.ref()
      send({ id, cwd: process.cwd(), ...request })
    })
}

const notFound = (file) => `go4wind: the program ${file} was not found. Install it with
  go install github.com/gav4you/go4wind/cmd/go4wind@latest
or say how to run it with the option \`command\`, such as ['go', 'tool', 'go4wind'].`
