// Plugins and configs as source text, so that other engines can run them too.
import { createRequire } from 'node:module'
import { isDeepStrictEqual } from 'node:util'
import { compile } from 'tailwindcss'
import colors from 'tailwindcss/colors'
import defaultTheme from 'tailwindcss/defaultTheme'
import flattenColorPalette from 'tailwindcss/lib/util/flattenColorPalette'
import plugin from 'tailwindcss/plugin'

// What a module can use, with how it gets that
const names = {
  plugin: [plugin, `require('tailwindcss/plugin')`],
  colors: [colors, `require('tailwindcss/colors')`],
  defaultTheme: [defaultTheme, `require('tailwindcss/defaultTheme')`],
  flattenColorPalette: [flattenColorPalette, `require('tailwindcss/lib/util/flattenColorPalette')`],
  css: [String.raw, 'String.raw'],
  fn: [() => {}, '() => {}'], // tests count the calls of it
}

/** The text of a CommonJS module that exports the value. */
export function sourceOf(value) {
  const text = expression(value)
    .replace(/\bplugin_default\b/g, 'plugin')
    .replace(/\bdefault_theme_default\b/g, 'defaultTheme')
    .replace(/\bflatten_color_palette_default\b/g, 'flattenColorPalette')
  const used = Object.keys(names).filter((name) => new RegExp(`(?<![.\\w$'"-])${name}\\b(?!['"-]|:)`).test(text))
  return used.map((name) => `const ${name} = ${names[name][1]}\n`).join('') + `module.exports = ${text}\n`
}

function expression(value) {
  if (value === undefined || value === null) return String(value)
  if (value.made) return `plugin.withOptions(${value.made.map(expression).join(', ')})`
  if (typeof value === 'function') {
    const text = value.toString()
    for (const source of [text, `function ${text}`, text.replace(/^async /, 'async function ')]) {
      try {
        new Function(`(${source})`)
        return source
      } catch {}
    }
    throw new Error(`not the text of a function: ${text}`)
  }
  if (Array.isArray(value)) return `[${value.map(expression).join(', ')}]`
  if (typeof value === 'object') {
    if (Object.getPrototypeOf(value) !== Object.prototype && Object.getPrototypeOf(value) !== null) {
      throw new Error(`an object of its own kind: ${value.constructor?.name}`)
    }
    return `{ ${Object.entries(value).map(([k, v]) => `${JSON.stringify(k)}: ${expression(v)}`).join(', ')} }`
  }
  return Object.is(value, -0) ? '-0' : JSON.stringify(value) ?? String(value)
}

const installed = createRequire(import.meta.url)

/** Runs the text of a module. It can use what is in `names`, and packages that are installed here. */
export function run(source) {
  const module = { exports: {} }
  const require = (id) => Object.values(names).find(([, text]) => text === `require('${id}')`)?.[0] ?? installed(id)
  new Function('module', 'exports', 'require', source)(module, module.exports, require)
  return module.exports
}

/** Compiles a record again with its modules, and says what is not the same. */
export async function compileAgain(record) {
  const find = (list, id, base) => list?.find((x) => x.id === id && x.from === base)
  let compiled
  try {
    compiled = await compile(record.css, {
      ...(record.base !== undefined && { base: record.base }),
      ...(record.polyfills !== undefined && { polyfills: record.polyfills }),
      loadStylesheet: async (id, base) => find(record.sheets, id, base) ?? { path: '', base: '', content: '' },
      loadModule: async (id, base, kind) => {
        const module = record.modules.find((m) => m.id === id && m.from === base && m.kind === kind)
        return { path: '', base: module.base, module: run(module.source) }
      },
    })
  } catch (error) {
    return error.message === record.error ? '' : `error: ${error.message}`
  }
  if (record.error) return `no error: ${record.error}`
  for (const key of ['sources', 'root', 'features']) {
    if (!isDeepStrictEqual(compiled[key], record[key])) return `other ${key}`
  }
  for (const build of record.builds) {
    let css, error
    try {
      css = compiled.build(build.candidates)
    } catch (e) {
      error = e.message
    }
    if (css !== build.css || error !== build.error) return `other CSS${error ? `, error: ${error}` : ''}`
  }
  return ''
}
