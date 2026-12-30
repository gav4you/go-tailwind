// What programs use of Tailwind 3 besides the plugin for PostCSS. go4wind works it out, in Go.
'use strict'

const { spawn } = require('child_process')
const fs = require('fs')
const os = require('os')
const path = require('path')
const { Loader } = require('./loader.cjs')
const { go4wind, notFound } = require('./program.cjs')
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

/**
 * Builds like the command, with its options as in `{ '--input': 'app.css', '--watch': true }`.
 * The CSS goes through fs.promises.writeFile of this program, because NativeWind has a function
 * of its own there.
 */
exports.buildAsCommand = async ({ _: names = [], '--output': output, '--watch': watch, ...options }) => {
  const folder = fs.mkdtempSync(path.join(os.tmpdir(), 'go4wind-'))
  const file = path.join(folder, 'out.css')
  const args = ['-o', file]
  if (watch) args.push('--watch') // until the end of its input, which is that of this program
  if (!options['--input'] && names[1]) options['--input'] = names[1]
  for (const [name, value] of Object.entries(options)) {
    if (value === true) args.push(name)
    else if (value !== undefined && value !== false) args.push(`${name}=${value}`)
  }
  const child = spawn(go4wind, args, { stdio: [watch ? 'pipe' : 'ignore', 'inherit', 'pipe'], env: { GO4WIND_NODE: process.execPath, ...process.env } })
  const end = () => {
    child.kill()
    fs.rmSync(folder, { recursive: true, force: true })
  }
  process.once('exit', end)
  if (watch && watch !== 'always') process.stdin.on('end', () => process.exit(0)).resume()

  const save = async () => {
    const css = fs.readFileSync(file, 'utf8')
    if (!output || output === '-') return process.stdout.write(css)
    await fs.promises.mkdir(path.dirname(output), { recursive: true })
    await fs.promises.writeFile(output, css)
  }
  let saved = Promise.resolve()
  return new Promise((resolve, reject) => {
    let line = ''
    child.stderr.setEncoding('utf8').on('data', (text) => {
      process.stderr.write(text)
      const lines = (line + text).split('\n')
      line = lines.pop()
      if (!lines.some((line) => line.includes(file))) return // it says so when it has built again
      saved = saved.then(save)
      saved.then(resolve, reject)
    })
    child.on('error', (error) => reject(error.code === 'ENOENT' ? new Error(notFound(go4wind)) : error))
    child.on('close', (code) => {
      if (code) process.exit(code)
      if (!watch) saved = save()
      saved.finally(() => process.off('exit', end) && end()).then(resolve, reject)
    })
  })
}
