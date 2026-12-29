// The config with all of its defaults. go4wind works it out in its own program, so there can
// only be data in it. For functions and plugins it takes the package tailwindcss itself.
'use strict'

const { callSync } = require('go4wind/sync')

module.exports = (config) => {
  const data = JSON.stringify(config.default ?? config, (name, value) => {
    if (typeof value !== 'function') return value
    throw new Error(`go4wind: resolveConfig takes no config with functions or plugins, such as "${name}"`)
  })
  return callSync('resolveConfig', { config: data })
}
