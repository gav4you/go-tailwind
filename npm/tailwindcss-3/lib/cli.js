#!/usr/bin/env node
// Stands in for the command tailwindcss 3. go4wind takes the same options.
process.env.GO4WIND_AS = 'tailwindcss@3'
// Tailwind takes these if they are installed next to it, with the browsers that they know
for (const name of ['autoprefixer', 'cssnano']) {
  try {
    process.env[`GO4WIND_${name.toUpperCase()}`] = require.resolve(name)
  } catch {}
}
require('go4wind/bin.cjs')
