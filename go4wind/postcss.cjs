// The PostCSS plugin of go4wind, which takes the place of tailwindcss.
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
// Options:
//   config   the path of the Tailwind config, if it isn't in the working directory
//   command  the program, or a list of the program and its arguments (default: 'go4wind')

/* eslint-disable */
// @ts-nocheck
'use strict'

const { spawn } = require('child_process')

module.exports = (options = {}) => {
  if (typeof options === 'string') options = { config: options }
  const { config = '', command = 'go4wind' } = options
  if (typeof config !== 'string') {
    throw new TypeError('go4wind: the option `config` is the path of a file. go4wind reads the config itself.')
  }

  return {
    postcssPlugin: 'go4wind',
    async Once(root, { result, postcss }) {
      const { from } = result.opts
      let css = ''
      let length = 0
      const nodes = new Map() // by the byte of css where they begin
      postcss.stringify(root, (text, node, type) => {
        if (node === root) return // a byte order mark, which stays with root
        text = text.replace(/\r\n/g, '\n')
        if (node && type !== 'end') nodes.set(length, node)
        css += text
        length += Buffer.byteLength(text)
      })

      const answer = await ask(command, { css, from, config, dir: process.cwd() })

      const add = (message) => result.messages.push({ plugin: 'go4wind', parent: from, ...message })
      for (const file of answer.files) add({ type: 'dependency', file })
      for (const { dir, glob } of answer.globs) {
        // rollup-plugin-postcss knows only files, but watches a folder like one.
        if (process.env.ROLLUP_WATCH === 'true') add({ type: 'dependency', file: dir })
        else add({ type: 'dir-dependency', dir, glob })
      }
      for (const warning of answer.warnings) result.warn(warning)
      if (answer.error) {
        const node = nodes.get(answer.error.offset)
        throw node ? node.error(answer.error.reason, { plugin: 'go4wind' }) : new Error(answer.error.reason)
      }

      // Each node gets the source of the one that it comes from. Other plugins
      // need it to find the files that a url() names, and source maps are made
      // of it.
      const built = postcss.parse(answer.css, { from })
      if (root.source && !root.source.end) root.source.end = root.source.start
      let i = 0
      built.walk((node) => {
        const origin = nodes.get(answer.sources[i++])
        node.source = origin ? origin.source : root.source
      })
      root.removeAll()
      root.append(built.nodes)
      root.raws = built.raws
    },
  }
}
module.exports.postcss = true

// The programs that are running, by command. Each ends with this process.
const programs = new Map()

function ask(command, request) {
  command = [].concat(command)
  const key = JSON.stringify(command)
  if (!programs.has(key)) {
    programs.set(key, start(command, () => programs.delete(key)))
  }
  return programs.get(key)(request)
}

// start runs a program and returns the function that asks it for a stylesheet.
function start([file, ...args], onEnd) {
  const child = spawn(file, [...args, '-stdio'], { stdio: ['pipe', 'pipe', 'inherit'], windowsHide: true })
  const waiting = new Map()
  let lastId = 0

  // The program keeps this process running only while there is an answer to
  // wait for.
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

  let rest = ''
  child.stdout.setEncoding('utf8')
  child.stdout.on('data', (text) => {
    const lines = text.split('\n')
    lines[0] = rest + lines[0]
    rest = lines.pop()
    for (const line of lines) {
      const answer = JSON.parse(line)
      waiting.get(answer.id).resolve(answer)
      waiting.delete(answer.id)
    }
    if (waiting.size === 0) child.unref()
  })

  return (request) =>
    new Promise((resolve, reject) => {
      const id = ++lastId
      waiting.set(id, { resolve, reject })
      child.ref()
      child.stdin.write(JSON.stringify({ id, ...request }) + '\n')
    })
}

const notFound = (file) => `go4wind: the program ${file} was not found. Install it with
  go install github.com/gav4you/go4wind/cmd/go4wind@latest
or say how to run it with the option \`command\`, such as ['go', 'tool', 'go4wind'].`
