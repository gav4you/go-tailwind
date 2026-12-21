// Exports the core plugins whose output does not depend on the config
// (only addBase/addDefaults/addComponents/addUtilities with literal styles)
// to JSON, so the Go port can embed them as data. Plugins that call theme(),
// config(), matchUtilities or variant APIs are reported as "dynamic" and are
// ported by hand. Data is from tailwindcss 3.4.17 (MIT).
const fs = require('fs')
const path = require('path')
const { corePlugins } = require('tailwindcss/lib/corePlugins')
const list = require('tailwindcss/lib/corePluginList').default
const out = { static: {}, dynamic: [] }
const reject = () => { throw new Error('dynamic') }
for (const name of list) {
  if (name === 'preflight') { out.dynamic.push(name); continue }
  const calls = []
  const rec = (type) => (styles, options) => calls.push({ type, styles: JSON.parse(JSON.stringify(styles)), options: options ?? null })
  const api = {
    addBase: rec('addBase'), addComponents: rec('addComponents'), addUtilities: rec('addUtilities'),
    addDefaults: (group, decls) => calls.push({ type: 'addDefaults', group, styles: decls }),
    matchUtilities: reject, matchComponents: reject, addVariant: reject, matchVariant: reject,
    theme: reject, config: reject, corePlugins: reject, e: reject, prefix: reject,
  }
  try {
    corePlugins[name](api)
    if (calls.some(c => typeof c.styles === 'function')) throw new Error('dynamic')
    out.static[name] = calls
  } catch (e) {
    if (e.message !== 'dynamic') throw e
    out.dynamic.push(name)
  }
}
fs.writeFileSync(path.join(__dirname, '..', 'tailwind', 'static_plugins.json'), JSON.stringify(out, null, 1) + '\n')
console.log('static', Object.keys(out.static).length, 'dynamic', out.dynamic.length)
console.log(out.dynamic.join(' '))
