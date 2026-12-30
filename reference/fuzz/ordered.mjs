// Random projects whose files write down that they run, to compare the order in which they do
// so, and how often. Tailwind does not care, but the files can: one can change what others
// have.
//
// ../tailwind4/loading.mjs and loading3.mjs record them with their own projects.
import { random } from './random.mjs'

const MODULES = ['.cjs', '.cjs', '.mjs', '.mjs', '.js', '.ts', '.mts']

/**
 * Returns count random projects { css, files }, the same ones each time. What is only for
 * Tailwind 3: files in CommonJS that require an ES module, at which Node 24 can crash, and ES
 * modules in .js files that only later versions of Node take for that.
 */
export const orderedProjects = (count, seed, isFor3) => Array.from({ length: count }, (_, i) => project(random(seed, i), isFor3))

function project(r, isFor3) {
  const type = r.pick(['module', 'module', undefined])
  const files = { 'package.json': JSON.stringify({ name: 'me', type }), 'list.cjs': 'module.exports = []\n' }
  const modules = type || isFor3 ? MODULES : MODULES.filter((extension) => extension !== '.js')
  const kinds = Object.fromEntries([...'abcdef'].slice(0, 2 + r.upTo(4)).map((name) => [name, r.pick(modules)]))
  const names = Object.keys(kinds)
  kinds.main = r.pick(['.mjs', '.js', '.ts', '.mts', '.cjs'])
  // Node stops at a require() in an ES module, but not before it has run what that imports. Such
  // a project asks for no names of a file in CommonJS: go4wind leaves these to Tailwind's loader
  const calls = Boolean(type) && r.chance(0.25)
  // Most files import only those after them, so that few import each other
  const imports = [...names, 'main'].map((name) => [name, names.filter((other) => other !== name && r.chance(name === 'main' ? 0.6 : other > name ? 0.4 : 0.05))])
  const isRound = imports.some(([name, others]) => name !== 'main' && others.some((other) => other < name))
  for (const [name, others] of imports) {
    if (r.chance(0.5)) others.reverse()
    // Of files that import each other, one runs before another has its exports, so none uses these
    const uses = name === 'main' || !isRound
    files[name + kinds[name]] = (kinds[name] === '.cjs' ? commonJS : esModule)(r, name, others, kinds, { isFor3, calls, uses }).join('\n') + '\n'
  }
  return { css: `@tailwind utilities; @config "./main${kinds.main}";`, files }
}

const CONFIG = `{ theme: { spacing: { a: 'x' + list.join('') + 'px' } } }`

function commonJS(r, name, others, kinds, { isFor3 }) {
  const lines = others.filter((other) => kinds[other] === '.cjs' || (isFor3 && r.chance(0.3))).map((other) => `require('./${other}${kinds[other]}')`)
  if (name !== 'main') lines.splice(r.upTo(lines.length), 0, `list.push('${name}')`)
  return [`const list = require('./list.cjs')`, ...lines, name === 'main' ? `module.exports = ${CONFIG}` : 'exports.v = 1']
}

function esModule(r, name, others, kinds, { isFor3, calls, uses }) {
  const [lines, used] = [[], []]
  // Some have two statements for the same file. The second one gets names of its own
  for (const other of [...others, ...others.filter(() => r.chance(0.1)).map((other) => other + 2)]) {
    const [file, isCommon] = [other[0], kinds[other[0]] === '.cjs']
    const [line, value] = importOf(r, other, `./${file}${r.chance(0.75) ? kinds[file] : ''}`, kinds[name].endsWith('ts'), !(calls && isCommon))
    lines.splice(file === other ? lines.length : r.upTo(lines.length), 0, line)
    if (value && uses && r.chance(0.5)) used.push(r.chance(0.8) ? `if (${value} === 5) throw 1` : `export { ${value} }`)
    if (calls && isCommon && r.chance(0.3)) used.push(`require('./${file}.cjs')`)
  }
  const at = r.upTo(lines.length)
  lines.splice(at, 0, `import list from './list.cjs'`)
  // Tailwind 3 leaves import statements where they are, so the list has to come first there
  const first = isFor3 ? at + 1 : 0
  if (name !== 'main') lines.splice(first + r.upTo(lines.length - first), 0, `list.push('${name}')`)
  // Tailwind 3's loader has another compiler for files with this
  if (isFor3 && r.chance(0.1)) used.push('if (!import.meta.url) throw 1')
  return [...lines, ...used, ...(name === 'main' ? [`export default ${CONFIG}`] : ['export const v = 1', 'export default 2'])]
}

/** An import statement for a file, and what it has from there, which gets a name that ends in name. */
function importOf(r, name, file, isTypeScript, hasNames) {
  const from = `from '${file}'`
  const v = r.chance(0.08) ? 'missing' : 'v'
  return r.choose([
    [3, () => [`import '${file}'`]],
    [1, () => [r.pick(['import', 'export']) + ` {} ${from}`]],
    [3, () => [`import d${name} ${from}`, `d${name}`]],
    ...(!isTypeScript ? [] : [
      [1, () => [r.pick(['import type', 'export type']) + ` { T as T${name} } ${from}`]],
      [1, () => [r.pick(['import', 'export']) + ` { type T as T${name} } ${from}`]],
      [0.5, () => [`import r${name} = require('${file}')`, `r${name}`]],
    ]),
    ...(!hasNames ? [] : [
      [3, () => [`import { ${v} as v${name} } ${from}`, `v${name}`]],
      [2, () => [`import * as n${name} ${from}`, `n${name}`]],
      [1, () => [`import d${name}, { ${v} as v${name} } ${from}`, r.pick(['d', 'v']) + name]],
      [1, () => [`import d${name}, * as n${name} ${from}`, r.pick(['d', 'n']) + name]],
      [1, () => [`export { ${v} as e${name} } ${from}`]],
      [1, () => [`export * ${from}`]],
      [1, () => [`export * as e${name} ${from}`]],
    ]),
  ])
}
