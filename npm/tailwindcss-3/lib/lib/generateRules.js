// For linters and other tools, which use this inner part of Tailwind 3 although it was never
// meant for them. go4wind does the work, in Go.
'use strict'

exports.generateRules = require('go4wind/tailwind3').generateRules
