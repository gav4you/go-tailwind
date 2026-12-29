// Runs the configs and plugins of a project for the program go4wind, which starts Node with
// this script and link.cjs. It gets a message on each line of its input and answers each with
// one line. It ends when its input does.
'use strict'

const fs = require('fs')
const module_ = require('module')
const path = require('path')
const { StringDecoder } = require('string_decoder')
const { pathToFileURL, fileURLToPath } = require('url')

// What a config prints is for people, and the output is for go4wind
process.stdout.write = process.stderr.write.bind(process.stderr)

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

function send(message) {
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

let link
const isPlugin = (value) => typeof value === 'function' || typeof value?.handler === 'function'
const isConfig = (value) => ['blocklist', 'content', 'darkMode', 'important', 'plugins', 'prefix', 'presets', 'theme'].some((name) => name in value)

async function load({ load: file, kind }) {
  const require = module_.createRequire(file)
  link = new Link((message) => (send(message), receive()), require)
  const exports = await importFile(file, require)
  let value = exports.default ?? exports
  // In a file that a compiler made CommonJS of, all exports are the default for Node
  if (kind && value?.__esModule && value.default && !(kind === 'plugin' ? isPlugin(value) : isConfig(value))) value = value.default
  for (const name of Object.keys(require.cache)) files.add(name)
  return { value: link.encode(value), files: [...files] }
}

// Node runs what it can. For the rest there is jiti, as with Tailwind, if the project has it.
async function importFile(file, require) {
  try {
    return await import(pathToFileURL(file).href)
  } catch (error) {
    const jiti = findJiti(require)
    if (!jiti) throw error
    if (jiti.createJiti) return { default: await jiti.createJiti(file, { fsCache: false }).import(file, { default: true }) }
    return { default: jiti(file, { interopDefault: true, cache: false })(file) }
  }
}

function findJiti(require) {
  for (const from of [require, module_.createRequire(path.join(process.cwd(), 'any.js'))]) {
    for (const name of ['jiti', 'tailwindcss/package.json']) {
      try {
        return name === 'jiti' ? from(name) : module_.createRequire(from.resolve(name))('jiti')
      } catch {}
    }
  }
}

;(async () => {
  for (;;) {
    const message = receive()
    if (message.load === undefined) {
      send(link.run(message))
      continue
    }
    try {
      send(await load(message))
    } catch (error) {
      send({ error: problem(error), missing: error?.code === 'MODULE_NOT_FOUND' || error?.code === 'ERR_MODULE_NOT_FOUND' })
    }
  }
})()
