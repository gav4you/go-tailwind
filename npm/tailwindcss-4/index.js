// Stands in for the package tailwindcss 4. go4wind does the work, in Go.
'use strict'

const { compile, loadDesignSystem } = require('go4wind')

module.exports = () => {
  // Tailwind's own words, because people look for them
  throw new Error("It looks like you're trying to use `tailwindcss` directly as a PostCSS plugin. The PostCSS plugin has moved to a separate package, so to continue using Tailwind CSS with PostCSS you'll need to install `@tailwindcss/postcss` and update your PostCSS configuration. That of go4wind is `go4wind/postcss`.")
}
module.exports.compile = compile
module.exports.compileAst = compile
module.exports.__unstable__loadDesignSystem = loadDesignSystem
Object.assign(module.exports, require('./constants.js'))
