// What `tailwindcss/lib/util/flattenColorPalette` gives: { 'red-500': … } for { red: { 500: … } }.
'use strict'

const { callSync } = require('go4wind/helpers')

module.exports = (colors) => {
  const functions = [] // which stay here
  const data = JSON.stringify(colors ?? {}, (_, value) => (typeof value === 'function' ? `\0${functions.push(value) - 1}` : value))
  const flat = callSync('flattenColors', { colors: data })
  for (const [name, value] of Object.entries(flat)) if (value?.[0] === '\0') flat[name] = functions[value.slice(1)]
  return flat
}
