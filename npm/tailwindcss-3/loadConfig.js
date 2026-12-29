// Loads a config with Node itself, for tools that want it as an object. go4wind reads the
// file by itself. For a config in TypeScript this takes Node 22.18 or newer.
'use strict'

const { resolve } = require('path')

module.exports = (path) => {
  const config = require(resolve(path))
  return config.default ?? config
}
