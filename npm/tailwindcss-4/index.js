// Stands in for the package tailwindcss 4. go4wind does the work, in Go.
'use strict'

const { compile, loadDesignSystem } = require('go4wind')

module.exports = () => {
  throw new Error('For PostCSS, Tailwind 4 has the plugin @tailwindcss/postcss. That of go4wind is go4wind/postcss.')
}
module.exports.compile = compile
module.exports.compileAst = compile
module.exports.__unstable__loadDesignSystem = loadDesignSystem
Object.assign(module.exports, require('./constants.js'))
