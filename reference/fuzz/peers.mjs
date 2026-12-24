// The packages that npm tailwindcss has bundled in one file, for its command.
import fs from 'node:fs'
import Module, { createRequire } from 'node:module'
import path from 'node:path'

const require = createRequire(new URL('../package.json', import.meta.url))

/** Loads a new copy of them, after change has changed their code. */
export function peers(change = (code) => code) {
  const file = require.resolve('tailwindcss/peers/index.js')
  const module = new Module(file)
  module.filename = file
  module.paths = Module._nodeModulePaths(path.dirname(file))
  module._compile(change(fs.readFileSync(file, 'utf8')), file)
  return module.exports
}
