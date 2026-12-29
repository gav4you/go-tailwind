// What `tailwindcss/plugin` gives: it puts a plugin and its config into one object. go4wind
// reads the file with the plugin itself. This is for other tools that load the file.
'use strict'

const plugin = (handler, config) => ({ handler, config })

plugin.withOptions = (makeHandler, makeConfig = () => ({})) =>
  Object.assign((options) => ({ __options: options, handler: makeHandler(options), config: makeConfig(options) }), {
    __isOptionsFunction: true,
    __pluginFunction: makeHandler,
    __configFunction: makeConfig,
  })

module.exports = plugin
