// Lets the plugin for PostCSS build with a config for Tailwind 3 that a program has as an
// object, with functions in it.
'use strict'

const { GivenLink, request } = require('./sync.cjs')

// The result asks go4wind for a stylesheet, which calls the functions while it makes that.
module.exports = (config) => {
  const link = new GivenLink()
  return (message) => request({ ...message, given: { link: link.number, config: link.encode(config.default ?? config) } })
}
