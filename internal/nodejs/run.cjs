// Runs the configs and plugins of a project for the program go4wind, which starts Node with
// this script, link.cjs, load.cjs and around.cjs. It gets a message on each line of its input and answers
// each with one line. It ends when its input does.
'use strict'

const { Around, Link, Loader, problem } = exports
const fs = require('fs')
const module_ = require('module')
const path = require('path')
const { StringDecoder } = require('string_decoder')
const { pathToFileURL, fileURLToPath } = require('url')

// With a script of its option -e, Node has these in all files, and its own modules by name too
function dropGlobals() {
  for (const name of ['require', 'exports', '__filename', '__dirname', ...module_.builtinModules]) {
    if (!['crypto', 'console', 'process'].includes(name)) delete globalThis[name]
  }
}

// What a config prints is for people, and the output is for go4wind. Node must not open it
// either, because then each 64 KB would wait for a thousandth of a second
Object.defineProperty(process, 'stdout', { get: () => process.stderr, configurable: true, enumerable: true })

const pause = new Int32Array(new SharedArrayBuffer(4))
// again calls a function until the pipe is ready
function again(f) {
  for (;;) {
    try {
      return f()
    } catch (error) {
      if (error.code === 'EOF') return 0
      if (error.code !== 'EAGAIN') throw error
      Atomics.wait(pause, 0, 0, 1)
    }
  }
}

const decoder = new StringDecoder('utf8')
const block = Buffer.alloc(1 << 16)
let parts = []
let lines = []
function receive() {
  while (!lines.length) {
    const size = again(() => fs.readSync(0, block))
    if (size === 0) process.exit()
    const [first, ...others] = decoder.write(block.subarray(0, size)).split('\n')
    parts.push(first)
    for (const next of others) {
      lines.push(parts.join(''))
      parts = [next]
    }
  }
  return JSON.parse(lines.shift())
}

// The environment variables that a config has asked for. A build that keeps what it made, as
// Turbopack does, has to know them
const variables = new Set()
const environment = process.env
const asked = (name) => typeof name === 'string' && variables.add(name)
process.env = new Proxy(environment, {
  get(_, name) {
    asked(name)
    return environment[name]
  },
  has(_, name) {
    asked(name)
    return name in environment
  },
  set(_, name, value) {
    environment[name] = value
    return true
  },
})
let told = 0

function send(message) {
  if (variables.size > told) {
    message.variables = [...variables].slice(told)
    told = variables.size
  }
  let text = Buffer.from(JSON.stringify(message) + '\n')
  while (text.length) text = text.subarray(again(() => fs.writeSync(1, text)))
}

// The files that a config imports, so that a change in one of them counts
const files = new Set()
const add = (url) => url.startsWith('file:') && files.add(fileURLToPath(url.replace(/[?#].*/, '')))
module_.registerHooks?.({
  load(url, context, next) {
    add(url)
    return next(url, context)
  },
})

// Node warns about files that it can't run as they are, which is no news here
const known = /^(Failed to load the ES module|Type Stripping|Support for loading ES Module in require)/
const listeners = process.listeners('warning')
process.removeAllListeners('warning')
process.on('warning', (warning) => {
  if (!known.test(warning.message)) for (const listener of listeners) listener.call(process, warning)
})

let link
let loader
const exchange = (message) => (send(message), receive())
// ask is exchange for a question of the loader
function ask(message) {
  const answer = exchange(message)
  if (answer.error) throw link.error(answer.error)
  return answer
}

let around
async function runAround({ postcss: request, ...sheet }) {
  dropGlobals()
  const require = module_.createRequire(request.config || request.also[0])
  link ??= new Link(exchange, require)
  around ??= new Around(importFile, require, exchange)
  const answer = await around.run(request, sheet)
  for (const name of Object.keys(require.cache)) files.add(name)
  return { ...answer, files: [...files] }
}

const isPlugin = (value) => typeof value === 'function' || typeof value?.handler === 'function'
const isConfig = (value) => ['blocklist', 'content', 'darkMode', 'important', 'plugins', 'prefix', 'presets', 'theme'].some((name) => name in value)

async function load({ load: file, kind }) {
  dropGlobals()
  const require = module_.createRequire(file)
  link ??= new Link(exchange, require)
  const exports = await importFile(file, require, kind)
  let value = exports.default ?? exports
  // In a file that a compiler made CommonJS of, all exports are the default for Node
  if (kind && value?.__esModule && value.default && !(kind === 'plugin' ? isPlugin(value) : isConfig(value))) value = value.default
  for (const name of Object.keys(require.cache)) files.add(name)
  return { value: link.encode(value), files: [...files], missesImports: !module_.registerHooks }
}

// Node runs what it can, as with Tailwind. For the rest there is the loader.
async function importFile(file, require, kind) {
  try {
    return kind ? await import(pathToFileURL(file).href) : require(file)
  } catch {
    loader ??= new Loader(ask, Boolean(kind))
    try {
      return await loader.main(file)
    } finally {
      for (const name of loader.files) files.add(name)
    }
  }
}

;(async () => {
  await null // Node sets the globals after this script has run
  for (;;) {
    const message = receive()
    if (message.load === undefined && !message.postcss) {
      send(link.run(message))
      continue
    }
    try {
      send(await (message.postcss ? runAround(message) : load(message)))
    } catch (error) {
      send({ error: problem(error), missing: error?.code === 'MODULE_NOT_FOUND' || error?.code === 'ERR_MODULE_NOT_FOUND' })
    }
  }
})()
