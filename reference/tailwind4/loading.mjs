// Projects whose plugin or config imports other files, and the CSS that npm
// Tailwind makes with them, to compare how the files are loaded: which file an
// import finds, and what it gives.
//
// Tailwind lets Node load the plugin or config. If that fails, for example at an
// import without a file extension, it uses the package jiti, which has rules of
// its own.
//
// A project is { css, files }. It is recorded with the CSS for CANDIDATES, or
// with the error. make-cli-fixtures.mjs records loading.json.gz. Run by itself,
// this script makes random projects, and half as many from ../fuzz/ordered.mjs:
//   node loading.mjs <count> <seed> /tmp/loading.json.gz
//   TAILWIND4_LOADING=/tmp/loading.json.gz go test -run TestLoading ./go4windjs ./tailwind4
import { spawnSync } from 'node:child_process'
import fs from 'node:fs'
import { createRequire } from 'node:module'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { gunzipSync, gzipSync } from 'node:zlib'
import { orderedProjects } from '../fuzz/ordered.mjs'
import { numbers, random } from '../fuzz/random.mjs'
import { typescript } from '../fuzz/typescript.mjs'

const NAMES = ['zeta', 'alpha', 'mid', 'Beta', '_x']

// The spacing of a project is what it imported, so the classes tell what is in
// that. The objects that stand for a module or a JSON file are copied, because
// Tailwind crashes at some of them.
const KEYS = [...NAMES, 'default', 'module.exports', 'a', 'b', 'c', 'd', 'e', 'f', 'g', '0', '1', '2', '3', '4']
const MODULES = ['m0', 'm1', 'm2']
export const CANDIDATES = [
  ...KEYS, ...MODULES.flatMap((m) => [m, ...KEYS.flatMap((key) => [`${m}-${key}`, ...KEYS.map((inner) => `${m}-${key}-${inner}`)])]),
].map((name) => `p-${name}`).concat('p-a/0', 'p-a/any', 'v:p-a', 'v-0:p-a', 'v-a:p-a')

// What a config or a plugin in an ES module can be, with the type of its package. Only the
// first two are for every version of Node; the others can be for jiti.
const MAINS = [['main.mjs'], ['main.js', 'module'], ['main.js'], ['main.ts', 'module'], ['main.ts'], ['main.mts']]

/** A project with a config: main imports the rest, and has the spacing. */
const config = (main, files) => ({ css: `@tailwind utilities; @config "./${main}";`, files })
const plugin = (main, files) => ({ css: `@tailwind utilities; @plugin "./${main}";`, files })

// The start of a file that a bundler made in CommonJS, as daisyui.js is
const BUNDLED = `
var __defProp = Object.defineProperty
var __toCommonJS = (all) => {
  var to = __defProp({}, '__esModule', { value: true })
  for (var name in all) __defProp(to, name, { get: all[name], enumerable: true })
  return to
}
`

// How compilers write an import: TypeScript, SWC and Babel, and esbuild
const DEFAULT = `(this && this.__importDefault || function (mod) { return (mod && mod.__esModule) ? mod : { default: mod } })`
const STAR = `((mod, all = {}) => {
  if (!mod || !mod.__esModule) Object.defineProperty(all, 'default', { value: mod, enumerable: true })
  for (const key of Object.getOwnPropertyNames(mod)) {
    if (!Object.prototype.hasOwnProperty.call(all, key)) {
      Object.defineProperty(all, key, { get: () => mod[key], enumerable: Object.getOwnPropertyDescriptor(mod, key).enumerable })
    }
  }
  return all
})`

// The default export of a module x, as compilers write it for `import y from 'x'` (TypeScript,
// SWC and Babel, two versions of TypeScript's for `import * as`, esbuild for the two kinds of
// files, webpack, and two of Rollup) and as people do
const TO_ESM = `((mod, isNode) => {
  const { getPrototypeOf, defineProperty, getOwnPropertyNames, getOwnPropertyDescriptor } = Object
  const to = mod != null ? Object.create(getPrototypeOf(mod)) : {}
  if (isNode || !mod || !mod.__esModule) defineProperty(to, 'default', { value: mod, enumerable: true })
  if ((mod && typeof mod === 'object') || typeof mod === 'function')
    for (const key of getOwnPropertyNames(mod))
      if (!Object.prototype.hasOwnProperty.call(to, key)) defineProperty(to, key, { get: () => mod[key], enumerable: getOwnPropertyDescriptor(mod, key).enumerable })
  return to
})`
const DEFAULTS = [
  `${DEFAULT}(x).default`,
  `${STAR}(x).default`,
  `(function (mod) { if (mod && mod.__esModule) return mod; const all = {}; if (mod != null) for (const k in mod) all[k] = mod[k]; all.default = mod; return all })(x).default`,
  `${TO_ESM}(x).default`,
  `${TO_ESM}(x, 1).default`,
  `((module) => module && module.__esModule ? () => module.default : () => module)(x)()`,
  `(x && x.__esModule && Object.prototype.hasOwnProperty.call(x, 'default') ? x.default : x)`,
  `((e) => e && typeof e === 'object' && 'default' in e ? e : { default: e })(x).default`,
  `(x && x.__esModule ? x.default : x)`,
  `(x.default || x)`,
  `(() => { let y = x; if (y.default) y = y.default; return y })()`,
  'x.default',
  'x.__esModule',
]

export const EXAMPLES = [
  // Each kind of module from an ES module
  config('main.mjs', {
    'main.mjs': `
import a, { alpha as b } from './es.mjs'
import * as m0 from './es.mjs'
import c, { alpha as d } from './common.cjs'
import * as m1 from './common.cjs'
import e, { alpha as f } from './types.mts'
import m2 from './converted.cjs'
export default { theme: { spacing: { a, b, c, d, e, f, m0: { ...m0 }, m1: { ...m1 }, m2 } } }
`,
    'es.mjs': `export const alpha = '1px'\nexport default '2px'\n`,
    'common.cjs': `exports.alpha = '3px'\nexports.zeta = '4px'\n`,
    'types.mts': `export const alpha: string = '5px'\nexport default '6px' as const\n`,
    'converted.cjs': `Object.defineProperty(exports, '__esModule', { value: true })\nexports.alpha = '7px'\nexports.default = '8px'\n`,
  }),
  // The same with an import that only jiti finds
  config('main.mjs', {
    'main.mjs': `
import a, { alpha as b } from './es'
import * as m0 from './es'
import c, { alpha as d } from './common.cjs'
import * as m1 from './common.cjs'
import e, { alpha as f } from './types.js'
import m2, { zeta as g } from './converted.cjs'
export default { theme: { spacing: { a, b, c, d, e, f, g, m0: { ...m0 }, m1: { ...m1 }, m2 } } }
`,
    'es.mjs': `export const alpha = '1px'\nexport default '2px'\n`,
    'common.cjs': `exports.alpha = '3px'\nexports.zeta = '4px'\n`,
    'types.ts': `export const alpha: string = '5px'\nexport default '6px' as const\n`,
    'converted.cjs': `Object.defineProperty(exports, '__esModule', { value: true })\nexports.alpha = '7px'\nexports.default = '8px'\n`,
  }),
  // And from a CommonJS module
  config('main.cjs', {
    'main.cjs': `
const m0 = require('./es.mjs')
const m1 = require('./common')
const m2 = require('./converted.cjs')
module.exports = { theme: { spacing: { a: m0.default, b: m1.default, c: m2.default, m0: { ...m0 }, m1: { ...m1 }, m2: { ...m2 } } } }
`,
    'es.mjs': `export const alpha = '1px'\nexport default '2px'\n`,
    'common.js': `exports.alpha = '3px'\nexports.zeta = '4px'\n`,
    'converted.cjs': `Object.defineProperty(exports, '__esModule', { value: true })\nexports.alpha = '7px'\nexports.default = '8px'\n`,
  }),
  config('main.cjs', {
    'main.cjs': `
const m0 = require('./es')
const m1 = require('./common')
const m2 = require('./converted.cjs')
module.exports = { theme: { spacing: { a: m0.default, b: m1.default, c: m2.default, m0: { ...m0 }, m1: { ...m1 }, m2: { ...m2 } } } }
`,
    'es.mjs': `export const alpha = '1px'\nexport default '2px'\n`,
    'common.js': `exports.alpha = '3px'\nexports.zeta = '4px'\n`,
    'converted.cjs': `Object.defineProperty(exports, '__esModule', { value: true })\nexports.alpha = '7px'\nexports.default = '8px'\n`,
  }),

  // An ES module without a default export gives all of it, but only with jiti
  config('main.mjs', {
    'main.mjs': `import m0 from './es.mjs'\nimport * as m1 from './es.mjs'\nexport default { theme: { spacing: { m0: { ...m0 }, m1: { ...m1 } } } }\n`,
    'es.mjs': `export const alpha = '1px'\nexport const zeta = '2px'\n`,
  }),
  // A type that looks like a value, as in many configs: Node does not find it
  config('tailwind.config.ts', {
    'tailwind.config.ts': `
import { Config } from 'tailwindcss'
import a from 'ui'
export default { theme: { spacing: { a } } } satisfies Config
`,
    'node_modules/ui/index.js': `Object.defineProperty(exports, '__esModule', { value: true })\nexports.default = '1px'\n`,
  }),
  config('tailwind.config.ts', {
    'tailwind.config.ts': `
import type { Config } from 'tailwindcss'
import m0, { type Missing } from 'ui'
export default { theme: { spacing: { m0 } } } satisfies Config
`,
    'node_modules/ui/index.js': `Object.defineProperty(exports, '__esModule', { value: true })\nexports.default = '1px'\nexports.alpha = '2px'\n`,
  }),
  // TypeScript that is more than types, which Node does not run: it would find the
  // other file of the package
  ...['enum Size { Small = "1px" }', 'const Size = { Small: "1px" }'].map((size) => config('main.ts', {
    'main.ts': `${size}\nimport { alpha as b } from 'ui'\nexport default { theme: { spacing: { a: Size.Small, b } } }\n`,
    'node_modules/ui/package.json': JSON.stringify({ exports: { 'module-sync': './es.mjs', default: './common.cjs' } }),
    'node_modules/ui/es.mjs': `export const alpha = '2px'\n`,
    'node_modules/ui/common.cjs': `exports.alpha = '3px'\n`,
  })),

  // What a file finds by itself
  config('main.js', {
    'package.json': '{ "type": "module" }',
    'main.js': `
import { createRequire } from 'node:module'
import fs from 'node:fs'
import path, { basename } from 'node:path'
import { fileURLToPath } from 'node:url'
const require = createRequire(import.meta.url)
const __dirname = path.dirname(fileURLToPath(import.meta.url))
const sizes = JSON.parse(fs.readFileSync(path.join(__dirname, 'sizes.json'), 'utf8'))
export default {
  theme: {
    spacing: {
      a: sizes.alpha,
      b: require('./common.cjs').alpha,
      c: basename(import.meta.dirname) === basename(__dirname) ? '5px' : '6px',
      d: typeof module === 'undefined' ? '7px' : '8px',
      e: import.meta.filename.endsWith('main.js') ? '9px' : '10px',
    },
  },
}
`,
    'sizes.json': '{ "alpha": "3px" }',
    'common.cjs': `exports.alpha = '4px'\n`,
  }),
  // Other places to look from. Some packages name the root of the file system,
  // because they only want Node's own modules
  config('main.mjs', {
    'main.mjs': `
import { createRequire } from 'node:module'
const a = createRequire('/')('node:path').basename('x/1px')
const b = createRequire(new URL('./sizes/', import.meta.url))('./all.cjs').alpha
export default { theme: { spacing: { a, b } } }
`,
    'sizes/all.cjs': `exports.alpha = '2px'\n`,
  }),
  // JSON, which an import statement can't have in Node without saying so
  config('main.mjs', {
    'main.mjs': `import m0, { alpha as a } from './sizes.json'\nimport * as m1 from './sizes.json'\nexport default { theme: { spacing: { a, m0: { ...m0 }, m1: { ...m1 } } } }\n`,
    'sizes.json': '{ "alpha": "1px", "zeta": "2px" }',
  }),
  config('main.cjs', { 'main.cjs': `module.exports = { theme: { spacing: require('./sizes') } }\n`, 'sizes.json': '{ "alpha": "1px" }' }),
  config('tailwind.config.json', { 'tailwind.config.json': '{ "theme": { "spacing": { "alpha": "1px" } } }' }),
  // jiti makes it its own default export, unless it has one. The object is Node's, so a file
  // that Node runs has that too, if it comes later
  ...[`const m0 = require('./sizes.json')\nconst m1 = require('./two')`, `const m1 = require('./two')\nconst m0 = require('./sizes.json')`].map((lines) => config('main.cjs', {
    'main.cjs': `${lines}\nmodule.exports = { theme: { spacing: { a: m0.default.alpha, m1 } } }\n`,
    'two.cjs': `const m0 = require('./sizes.json')\nmodule.exports = { a: m0.default ? m0.default.alpha : '1px', b: m0.default === m0 ? '2px' : '3px', c: Object.keys(m0).length + 'px' }\n`,
    'sizes.json': '{ "alpha": "4px" }',
  })),
  config('main.mjs', {
    'main.mjs': `import './empty'\nimport m0, { alpha as a } from './sizes.json'\nimport * as m1 from './sizes.json'\nexport default { theme: { spacing: { a, b: m0.zeta ?? '1px', m0: { ...m0 }, m1: { ...m1 } } } }\n`,
    'empty.mjs': '',
    'sizes.json': '{ "default": { "alpha": "2px", "zeta": "3px" }, "alpha": "4px" }',
  }),
  config('main.cjs', {
    'main.cjs': `require('./empty')\nconst m0 = require('./sizes.json')\nmodule.exports = { theme: { spacing: { a: m0.alpha, b: m0.default.alpha, m0 } } }\n`,
    'empty.mjs': '',
    'sizes.json': '{ "default": { "alpha": "2px" }, "alpha": "4px" }',
  }),
  ...['5', '0', '["1px"]', '{ "default": null, "alpha": "1px" }', '{ "alpha": "1px" }'].flatMap((text) => [
    config('main.cjs', {
      'main.cjs': `require('./empty')\nconst m0 = require('./sizes.json')\nmodule.exports = { theme: { spacing: { a: m0 && m0.default === m0 ? '1px' : '2px', b: typeof m0, c: String(m0 && m0.__esModule) } } }\n`,
      'empty.mjs': '',
      'sizes.json': text,
    }),
    config('main.mjs', {
      'main.mjs': `import './empty'\nimport m0 from './sizes.json'\nexport default { theme: { spacing: { a: m0 && m0.default === m0 ? '1px' : '2px', b: typeof m0 } } }\n`,
      'empty.mjs': '',
      'sizes.json': text,
    }),
  ]),

  // Which file of a package it is
  ...[
    { exports: { import: './es.mjs', require: './common.cjs' } },
    { exports: { require: './common.cjs', default: './es.mjs' } },
    { exports: { node: './common.cjs', default: './es.mjs' } },
    { exports: { 'module-sync': './es.mjs', default: './common.cjs' } },
    { exports: { '.': [{ import: './es.mjs' }, './common.cjs'] } },
    { exports: { import: './missing.mjs', default: './es.mjs' } },
    { exports: './es.mjs', main: 'common.cjs' },
    { main: 'common', module: 'es.mjs' },
    { module: 'es.mjs' },
  ].flatMap((fields) => [
    `import * as m0 from 'ui'\nimport { alpha as a } from 'ui'\nexport default { theme: { spacing: { a, m0: { ...m0 } } } }\n`,
    `import { createRequire } from 'module'\nconst m0 = createRequire(import.meta.url)('ui')\nexport default { theme: { spacing: { m0: { ...m0 } } } }\n`,
    `import './empty'\nimport * as m0 from 'ui'\nexport default { theme: { spacing: { m0: { ...m0 } } } }\n`,
  ].map((main) => config('main.mjs', {
    'main.mjs': main,
    'empty.mjs': '',
    'node_modules/ui/package.json': JSON.stringify({ name: 'ui', ...fields }),
    'node_modules/ui/es.mjs': `export const alpha = '1px'\nexport default '2px'\n`,
    'node_modules/ui/common.cjs': `exports.alpha = '3px'\n`,
    'node_modules/ui/index.js': `exports.alpha = '4px'\n`,
  }))),
  // Node stops at such a package in a file that it runs for another one, also when jiti has
  // run that file. So jiti runs both
  ...['one.js', 'one.cjs', 'one.mjs'].map((one) => config('main.js', {
    'main.js': `const m0 = require('./common.cjs')\nconst m1 = require('./${one}')\nmodule.exports = { theme: { spacing: { m0: { ...m0 }, m1: { ...m1 } } } }\n`,
    'common.cjs': `const { alpha } = require('ui')\nmodule.exports = { alpha }\n`,
    [one]: one === 'one.mjs' ? `import m0 from './common.cjs'\nexport const alpha = m0.default ? '1px' : '2px'\n` : `const m0 = require('./common.cjs').default\nmodule.exports = { alpha: m0 ? '1px' : '2px', zeta: m0 }\n`,
    'node_modules/ui/package.json': '{ "exports": { "import": "./es.mjs" } }',
    'node_modules/ui/es.mjs': `export const alpha = '3px'\n`,
  })),
  // Private names of a package, and a package that uses its own name
  config('main.js', {
    'package.json': '{ "name": "me", "type": "module", "imports": { "#sizes": "./sizes.js", "#deep/*": "./deep/*.js" }, "exports": { "./own": "./own.js" } }',
    'main.js': `import * as m0 from '#sizes'\nimport { alpha as a } from '#deep/one'\nimport { alpha as b } from 'me/own'\nexport default { theme: { spacing: { a, b, m0: { ...m0 } } } }\n`,
    'sizes.js': `export const alpha = '1px'\n`,
    'deep/one.js': `export const alpha = '2px'\n`,
    'own.js': `export const alpha = '3px'\n`,
  }),
  // What a file passes on from others. All of a CommonJS module has a name too, and
  // is what require() then gives. A name that two others have is left out, but not if
  // both mean the same.
  ...[
    `import * as m0 from './pass.mjs'\nimport * as m1 from './common.cjs'\nimport { 'module.exports' as m2 } from './common.cjs'\nexport default { theme: { spacing: { m0: { ...m0 }, m1: { ...m1 }, m2 } } }\n`,
    `import * as m0 from './pass.mjs'\nexport default { theme: { spacing: { m0: { ...m0 } } } }\n`,
    `import { alpha } from './pass.mjs'\nexport default { theme: { spacing: { alpha } } }\n`,
    `const m0 = require('./pass.mjs')\nmodule.exports = { theme: { spacing: { m0: { ...m0 } } } }\n`,
  ].flatMap((main) => [
    `export * from './common.cjs'\nexport const Beta = '1px'\n`,
    `export * from './again.mjs'\nexport * from './common.cjs'\n`,
    `export * from './common.cjs'\nexport * from './es.mjs'\nexport const mid = '2px'\n`,
    `export * from './common.cjs'\nexport * from './other.cjs'\n`,
    `export * from './es.mjs'\nexport * from './same.mjs'\n`,
    `export * from './same.mjs'\nexport { alpha } from './es.mjs'\nexport * from './named.mjs'\n`,
    `export { default, zeta as 'module.exports' } from './common.cjs'\nexport * from './common.cjs'\n`,
  ].map((pass) => config(main.startsWith('import') ? 'main.mjs' : 'main.cjs', {
    [main.startsWith('import') ? 'main.mjs' : 'main.cjs']: main,
    'pass.mjs': pass,
    'again.mjs': `export * from './common.cjs'\nexport const Beta = '3px'\n`,
    'common.cjs': `exports.alpha = '4px'\nexports.zeta = { mid: '5px' }\n`,
    'other.cjs': `exports.alpha = '4px'\nexports.mid = '6px'\n`,
    'es.mjs': `export const alpha = '4px'\nexport const mid = '7px'\nexport const _x = '8px'\n`,
    'same.mjs': `export const alpha = '4px'\nexport const mid = '9px'\nexport const Beta = '10px'\n`,
    'named.mjs': `import { Beta } from './same.mjs'\nexport { Beta }\nexport { mid } from './es.mjs'\n`,
  }))),
  // With jiti also the characters of a text
  ...['', `import './empty'\n`].map((first) => config('main.mjs', {
    'main.mjs': `${first}import * as m0 from './pass.mjs'\nexport default { theme: { spacing: { m0: { ...m0 } } } }\n`,
    'empty.mjs': '',
    'pass.mjs': `export * from './text.cjs'\nexport const alpha = '1px'\n`,
    'text.cjs': `module.exports = '234'\n`,
  })),
  // Files run in the order of the statements, also when a statement only passes on
  ...['main.mjs', 'main.js'].flatMap((main) => [
    `import './change.mjs'\nexport { default } from './config.mjs'\n`,
    `export { default } from './config.mjs'\nimport './change.mjs'\n`,
    `export * from './change.mjs'\nexport { default } from './config.mjs'\n`,
  ].map((text) => config(main, {
    [main]: text,
    'change.mjs': `import shared from './shared.cjs'\nshared.a = '2px'\nexport const alpha = '3px'\n`,
    'config.mjs': `import shared from './shared.cjs'\nexport default { theme: { spacing: { ...shared } } }\n`,
    'shared.cjs': `module.exports = { a: '1px' }\n`,
  }))),
  // Files that import each other
  config('main.mjs', {
    'main.mjs': `import { alpha as a, both as b } from './one.mjs'\nexport default { theme: { spacing: { a, b: b() } } }\n`,
    'one.mjs': `import { zeta } from './two.mjs'\nexport const alpha = '1px'\nexport const both = () => zeta() \n`,
    'two.mjs': `import { alpha } from './one.mjs'\nexport const zeta = () => 'calc(' + alpha + ' * 2)'\n`,
  }),
  config('main.cjs', {
    'main.cjs': `const one = require('./one.cjs')\nmodule.exports = { theme: { spacing: { a: one.alpha, b: one.zeta() } } }\n`,
    'one.cjs': `exports.alpha = '1px'\nexports.zeta = require('./two.cjs').zeta\nexports.alpha = '2px'\n`,
    'two.cjs': `const one = require('./one.cjs')\nconst early = one.alpha\nexports.zeta = () => 'calc(' + early + ' + ' + one.alpha + ')'\n`,
  }),
  // jiti keeps what a file reads from another one before that has run
  config('main.mjs', {
    'main.mjs': `import { early as a, late as b } from './one'\nexport default { theme: { spacing: { a, b: b() } } }\n`,
    'one.mjs': `import { zeta } from './two'\nexport const early = zeta()\nexport const alpha = '1px'\nexport const late = () => zeta()\n`,
    'two.mjs': `import * as one from './one'\nexport const zeta = () => 'calc(2px + ' + (one.alpha ?? '3px') + ')'\n`,
  }),
  config('main.mjs', {
    'main.mjs': `import m0 from './one'\nexport default { theme: { spacing: { a: '1px', m0 } } }\n`,
    'one.mjs': `import { alpha as own } from './one'\nexport const zeta = own\nexport const alpha = '2px'\nexport default own\n`,
  }),

  // Plugins and configs that were compiled to CommonJS
  plugin('main.js', {
    'main.js': `${BUNDLED}module.exports = __toCommonJS({ default: () => main, sizes: () => sizes })
var sizes = { alpha: '1px' }
var main = ({ matchUtilities }) => matchUtilities({ p: (padding) => ({ padding }) }, { values: sizes })
`,
  }),
  plugin('main.mjs', {
    'main.mjs': `import main from './bundled.cjs'\nexport default main\n`,
    'bundled.cjs': `${BUNDLED}module.exports = __toCommonJS({ default: () => ({ addUtilities }) => addUtilities({ '.p-a': { padding: '1px' } }) })\n`,
  }),
  config('main.js', { 'main.js': `${BUNDLED}module.exports = __toCommonJS({ default: () => ({ theme: { spacing: { alpha: '1px' } } }), zeta: () => '2px' })\n` }),
  // Functions that have themselves as their default export, for every kind of import
  ...[`const main = require('fancy')`, `const main = require('fancy').default`, `const { default: main } = ${STAR}(require('fancy'))`, `const { default: main } = ${DEFAULT}(require('fancy'))`].map((line) =>
    config('main.cjs', {
      'main.cjs': `${line}\nmodule.exports = { plugins: [main, main({ sizes: { zeta: '2px' } })] }\n`,
      'node_modules/fancy/index.js': `
const fancy = (options) => {
  if (options.addUtilities) return options.addUtilities({ '.p-a': { padding: '1px' } })
  return ({ matchUtilities }) => matchUtilities({ p: (padding) => ({ padding }) }, { values: options.sizes })
}
module.exports = fancy
module.exports.default = fancy
`,
    }),
  ),
  // These are a plugin and a config without their default export, too
  plugin('main.cjs', {
    'main.cjs': `
module.exports = ({ addUtilities }) => addUtilities({ '.p-a': { padding: '1px' } })
module.exports.default = ({ addUtilities }) => addUtilities({ '.p-a': { padding: '2px' } })
module.exports.__esModule = true
`,
  }),
  config('main.cjs', { 'main.cjs': `exports.__esModule = true\nexports.theme = { spacing: { alpha: '1px' } }\nexports.default = { theme: { spacing: { alpha: '2px' } } }\n` }),

  // Each setting is an export of its own
  ...MAINS.map(([main, type = 'commonjs']) => config(main, {
    'package.json': `{ "type": "${type}" }`,
    [main]: `
import { alpha as a } from './es.mjs'
const plugins = [({ addUtilities }) => addUtilities({ '.p-b': { padding: '2px' } })]
export const theme = { screens: { x: '3px' }, spacing: { a }, extend: { spacing: ({ theme }) => ({ c: theme('screens.x') }) } }
export const content = ['./*.html'], darkMode = 'selector', important = true
export let presets = [{ theme: { extend: { spacing: { d: '4px' } } } }]
export { plugins }
`,
    'es.mjs': `export const alpha = '1px'\n`,
  })),
  ...[`export const prefix = 'tw'`, `export var blocklist = ['p-a']`, `export * from './more.mjs'`, `export const other = 1`].map((line) =>
    config('main.mjs', { 'main.mjs': `export const theme = { spacing: { a: '1px' } }\n${line}\n`, 'more.mjs': `export const important = true\n` }),
  ),
  config('main.cjs', { 'main.cjs': `exports.theme = { spacing: { a: '1px' } }\nexports.important = true\n` }),
  ...['main.mjs', 'main.ts'].map((main) => plugin(main, {
    [main]: `
export const config = { theme: { sizes: { a: '1px' } } }
export const handler = ({ matchUtilities, theme }) => matchUtilities({ p: (padding) => ({ padding }) }, { values: theme('sizes') })
`,
  })),

  // All that a file exports is a config, or a part of one
  ...[
    [`export default all`, `export const theme = { spacing: { a: '1px' } }, important = true`],
    [`export * as default from './all.mjs'`, `export const theme = { spacing: { a: '1px' } }, important = true`],
    [`export default { presets: [all] }`, `export const theme = { spacing: { a: '1px' } }, important = true`],
    [`export default { theme: all }`, `export const spacing = { a: '1px' }, extend = { spacing: { b: '2px' } }`],
    [`export default { theme: { extend: all } }`, `export const spacing = { a: '1px' }`],
    [`export default { plugins: [all] }`, `
export const config = { theme: { spacing: { a: '1px' } } }
export const handler = ({ addUtilities }) => addUtilities({ '.p-b': { padding: '2px' } })`],
    [`
export default { plugins: [({ addUtilities, matchUtilities }) => {
  addUtilities({ '.p-b': all })
  matchUtilities({ p: (padding) => ({ padding }) }, { values: all })
}] }`, `export const a = '1px', color = 'red', borderWidth = '2px'`],
    // Here jiti also has the properties of the default
    [`export default all`, `export const theme = { spacing: { a: '1px' } }\nexport default { important: true }`],
    [`export default { presets: [all] }`, `export const theme = { spacing: { a: '1px' } }\nexport default { important: true }`],
  ].flatMap(([text, all]) => MAINS.map(([main, type = 'commonjs']) => config(main, {
    'package.json': `{ "type": "${type}" }`,
    [main]: `import * as all from './all.mjs'\n${text}\n`,
    'all.mjs': `${all}\n`,
  }))),
  ...['main.mjs', 'main.ts'].flatMap((main) => [
    config(main, { [main]: `import * as all from './all.cjs'\nexport default all\n`, 'all.cjs': `exports.theme = { spacing: { a: '1px' } }\nexports.important = true\n` }),
    plugin(main, { [main]: `import * as all from './all.mjs'\nexport default all\n`, 'all.mjs': `export const handler = ({ addUtilities }) => addUtilities({ '.p-a': { padding: '1px' } })\n` }),
  ]),

  // The modules of Tailwind
  config('main.mjs', {
    'main.mjs': `
import colors from 'tailwindcss/colors'
import defaultTheme from 'tailwindcss/defaultTheme'
import plugin from 'tailwindcss/plugin'
import flattenColorPalette from 'tailwindcss/lib/util/flattenColorPalette'
const flat = flattenColorPalette.default ?? flattenColorPalette
export default {
  theme: { spacing: { a: defaultTheme.spacing[4], b: Object.keys(flat({ x: { y: colors.red[500] } }))[0] + 'px', c: typeof plugin.withOptions } },
  plugins: [plugin(({ addUtilities }) => addUtilities({ '.p-d': { color: colors.red[500] } }))],
}
`,
  }),
  // They are ES modules with one export. What is missing, only jiti finds, which runs
  // the file if Node fails at that. But then it is too late in a function of the theme.
  ...['main.mjs', 'main.js'].flatMap((main) => [
    `{ a: Object.keys(colors).length + 'px' }`, `{ a: typeof colors.red }`, `{ a: colors.red[500] }`, `{ a: colors.default.red[500] }`,
    `{ a: colors.red?.[500] ?? '1px' }`, `(() => { try { return { a: colors.red[500] } } catch { return { a: '1px' } } })()`,
    `() => ({ a: colors.red[500] })`,
  ].map((spacing) => config(main, {
    [main]: `import * as colors from 'tailwindcss/colors'\nexport default { theme: { spacing: ${spacing} } }\n`,
  }))),
  config('main.js', {
    'main.js': `
import * as defaultTheme from 'tailwindcss/defaultTheme'
import * as plugin from 'tailwindcss/plugin'
export default {
  theme: { spacing: { a: defaultTheme.spacing[4], b: defaultTheme.fontFamily.sans.length + 'px', c: Object.keys({ ...defaultTheme.screens }).length + 'px' } },
  plugins: [plugin.withOptions(() => ({ addUtilities }) => addUtilities({ '.p-c': { color: 'red' } }))()],
}
`,
  }),
  // What require() gives of them. jiti has a proxy, with a default export and __esModule.
  // Node has no require() in an ES module, and an object without them in CommonJS.
  ...['main.cjs', 'main.js', 'main.ts'].flatMap((main) => ['module.exports =', 'export default'].flatMap((exports) => [
    `const flat = require('tailwindcss/lib/util/flattenColorPalette').default`,
    `const { default: flat } = require('tailwindcss/lib/util/flattenColorPalette')`,
    `const flat = ((all) => all.default ?? all)(require('tailwindcss/lib/util/flattenColorPalette'))`,
    `const flat = ((name) => typeof require === 'undefined' ? String : require(name).default)('tailwindcss/lib/util/flattenColorPalette')`,
    `const { default: flat } = ${STAR}(require('tailwindcss/lib/util/flattenColorPalette'))`,
    `const { default: flat } = ${DEFAULT}(require('tailwindcss/lib/util/flattenColorPalette'))`,
  ].flatMap((line) => [
    `{ theme: { spacing: flat({ m0: { alpha: '1px' } }) } }`,
    `{ plugins: [({ matchUtilities }) => matchUtilities({ p: (padding) => ({ padding }) }, { values: flat({ m0: { alpha: '1px' } }) })] }`,
  ].map((made) => config(main, { [main]: `${line}\n${exports} ${made}\n` }))))),
  ...['main.cjs', 'main.js', 'main.ts'].flatMap((main) => ['module.exports =', 'export default'].flatMap((exports) => [
    `const colors = require('tailwindcss/colors')\nconst b = colors.default ? '1px' : '2px', c = colors.__esModule ? '3px' : '4px'`,
    `const { default: colors, ...rest } = require('tailwindcss/colors')\nconst b = colors.black + '1px', c = Object.keys(rest).length + 'px'`,
    `const colors = { ...require('tailwindcss/colors') }\nconst b = 'default' in colors ? '1px' : '2px', c = Object.keys(colors).length + 'px'`,
    `const { withOptions, default: plugin } = require('tailwindcss/plugin')\nconst b = typeof withOptions, c = typeof plugin.withOptions`,
    `const theme = require('tailwindcss/defaultTheme').default\nconst b = theme.spacing[4], c = theme.fontFamily.sans.length + 'px'`,
    `const { basename } = require('path').default\nconst b = basename('x/1px'), c = '2px'`,
  ].map((lines) => config(main, { [main]: `${lines}\n${exports} { theme: { spacing: { a: '0', b, c } } }\n` })))),
  // The same in a package in CommonJS. Node runs that also when jiti runs the config, so a
  // require() in it gives no proxy. But when Node can't, jiti does all of it: here it finds a
  // file without its extension, or older versions of Node can't load an ES module like that.
  ...[
    [`import x from 'ui'`, ''], [`import x from 'ui'`, `require('./es')\n`], [`import x from 'ui'`, `require('./es.mjs')\n`],
    [`import './es'\nimport x from 'ui'`, ''], [`import './es'\nimport x from 'ui'`, `require('./es.mjs')\n`], [`import x from 'ui'\nconst own = require('ID')`, ''],
  ].flatMap(([line, first], i) => (i === 0 ? ['main.mjs', 'main.js', 'main.ts'] : ['main.ts']).flatMap((main) =>
    ['tailwindcss/plugin', 'tailwindcss/colors', 'tailwindcss/lib/util/flattenColorPalette', 'path', './other.js', './converted.js'].flatMap((id) =>
      DEFAULTS.map((made) => config(main, {
        [main]: `${line.replace('ID', id.replace('./', 'ui/'))}\nexport default { theme: { spacing: { a: '3px', m0: x } } }\n`,
        'es.mjs': '',
        'node_modules/ui/es.mjs': '',
        'node_modules/ui/index.js': `${first}const x = require('${id}')\nconst y = ${made}\nmodule.exports = { alpha: [typeof y, typeof y?.withOptions, y?.black, typeof y?.basename, y?.alpha].join('-') }\n`,
        'node_modules/ui/other.js': `exports.alpha = '1px'\n`,
        'node_modules/ui/converted.js': `Object.defineProperty(exports, '__esModule', { value: true })\nexports.alpha = '2px'\nexports.default = { alpha: '4px' }\n`,
      })),
    ),
  )),
  // A file without a default export that passes on one in CommonJS: all of it has one more name
  // since Node 23
  ...['main.mjs', 'main.ts'].flatMap((main) => ['lib.mjs', 'lib.ts'].flatMap((lib) => ['x', `Object.keys(x).join('-')`, 'x.zeta'].map((use) => config(main, {
    [main]: `import x from './${lib}'\nexport default { theme: { spacing: { a: '3px', m0: ${use} } } }\n`,
    [lib]: `export const alpha = '1px'\nexport * from './other.cjs'\n`,
    'other.cjs': `exports.zeta = '2px'\n`,
  })))),
  // What is no preset, no plugin or no list of files. Of a function that is a preset the
  // properties count, because only Tailwind 3 calls it
  ...[
    'undefined', 'null', `''`, '0', 'false', `'x'`, '{}', '{ a: {} }', '[]', '[[]]', '() => {}', `[{ theme: { spacing: { b: '2px' } } }]`, `() => ({ theme: { spacing: { b: '2px' } } })`,
    `Object.assign(() => ({}), { theme: { spacing: { b: '2px' } } })`, `Object.assign([], { theme: { spacing: { b: '2px' } } })`, `class { static theme = { spacing: { b: '2px' } } }`,
  ].flatMap((x) => [`presets: ${x}`, `presets: [${x}]`, `presets: [{ presets: [${x}] }]`, `plugins: ${x}`, `plugins: [${x}]`, `content: ${x}`, ...(/'x?'/.test(x) ? [] : [`content: { files: ${x} }`])].map((setting) =>
    config('main.mjs', { 'main.mjs': `export default { theme: { extend: { spacing: { a: '3px' } } }, ${setting} }\n` }),
  )),
  // What a plugin gives to Tailwind's functions that is no object: a text has its
  // letters, and other values have nothing. A plugin can catch what they throw
  ...[
    `addBase('ab')`, `addBase('a', { b: { c: 'd' } })`, `addBase(['a', { b: { c: 'd' } }, [['e']]])`, `addBase({ a: ['b', ['cd']], b: 'e' })`, `addBase('é😀')`,
    `addBase(5)`, `addBase(true)`, `addBase([])`, `addBase('')`, `addBase(() => ({ a: { b: 'c' } }))`, `addBase({ a: 5, b: true, c: false, d: null, e: undefined })`,
    `addUtilities('ab')`, `addUtilities('')`, `addUtilities(5)`, `addUtilities({ '.p-a': 'bc' })`, `addUtilities({ '.p-a': ['b', { c: 'd' }] })`, `addUtilities(() => ({}))`,
    `matchUtilities('ab')`, `matchUtilities({ p: () => 'ab' }, { values: { a: '1px' } })`,
    ...[`{ values: 'ab' }`, `{ values: ['1px', '2px'] }`, `{ values: 5 }`, `{ values: () => ({ a: '1px' }) }`, `{ values: { a: '1px' }, modifiers: 'ab' }`, `{ values: { a: '1px' }, modifiers: ['3px'] }`]
      .map((options) => `matchUtilities({ p: (padding, { modifier }) => ({ padding, margin: modifier }) }, ${options})`),
    ...[`{ values: 'ab' }`, `{ values: ['&:hover'] }`, `{ values: { a: 'b' }, sort: 'c' }`]
      .map((options) => `addUtilities({ '.p-a': { padding: '1px' } })\nmatchVariant('v', (value) => \`&:is(\${value})\`, ${options})`),
    `addUtilities({ '.p-a': { padding: '1px' } })\naddVariant('v', () => '&:hover')`,
    ...[`addUtilities({ '.p-a': { padding: '1px' }, 'p': { padding: '2px' } })`, `addUtilities({ '@keyframes k': { to: { color: 'red' } }, '.-p': {} })`, `addComponents([{ '.P': {} }])`,
      `matchUtilities({ p: (padding) => ({ padding }), P: () => ({}) }, { values: { a: '1px' } })`, `addVariant('~', '&:hover')`]
      .flatMap((call) => [
        call, `try { ${call} } catch {}`, `try { ${call} } catch (e) { addBase({ a: { b: String(e), c: [e.name, e instanceof Error, e.constructor === Error, Object.keys(e).length].join() } }) }`,
        `try { ${call} } finally { addBase({ a: { b: 'c' } }) }`, `try { ${call} } catch (e) { throw new Error('d', { cause: e }) }`, `try { ${call} } catch (e) { throw e }`,
      ]),
  ].map((call) => config('main.js', {
    'main.js': `module.exports = { plugins: [({ addBase, addUtilities, addComponents, addVariant, matchUtilities, matchVariant }) => {\n${call}\n}] }\n`,
  })),
  // A function in the theme makes values such as the 7 in border-7. It gets into the CSS
  // when a plugin makes a class for each value
  ...[`theme(name)`, `Object.fromEntries(Object.entries(theme(name)).map(([key, value]) => [key, \`calc(\${value})\`]))`].map((values) => config('main.js', {
    'main.js': `
const sections = ['aspectRatio', 'borderWidth', 'columns', 'colors', 'gridTemplateRows', 'opacity', 'rotate', 'spacing', 'transitionDelay']
module.exports = {
  plugins: [({ addBase, addUtilities, theme }) => {
    for (const name of sections) {
      const values = ${values}
      addBase({ [name]: { bare: values.__BARE_VALUE__ } })
      addUtilities(Object.entries(values).map(([key, value]) => ({ [\`.p-\${key.replace(/[^a-z]/g, '')}\`]: { [name]: value } })))
    }
  }],
}
`,
  })),
  ...[`theme('own').get`, `theme('own').list[0]`, `theme('own.bare').__BARE_VALUE__`, `config('theme.own').get`].flatMap((f) => [
    `addBase({ a: { b: ${f} } })`, `addBase({ a: { b: String(${f}) } })`, `addBase({ a: { b: typeof ${f}, c: ${f} === ${f}, d: ${f} === get, e: ${f}.length } })`,
    `addBase({ a: { b: ${f}({ value: '7' }) } })`,
  ]).map((call) => config('main.js', {
    'main.js': `
function get({ value } = {}) { return [this?.size, value].join() }
module.exports = {
  theme: { own: { size: '1px', get, list: [get], bare: { __BARE_VALUE__: ({ value }) => value } } },
  plugins: [({ addBase, config, theme }) => ${call}],
}
`,
  })),
  // Which names of CommonJS there are, when Node or jiti runs the file
  ...MAINS.flatMap(([main, type = 'commonjs']) => [
    `const has = [typeof require, typeof module, typeof exports, typeof __filename, typeof __dirname]`,
    `import './empty'\nconst has = [typeof require, typeof module, typeof exports, typeof __filename, typeof __dirname]`,
    `const { sep } = require('path')\nconst has = [typeof require, typeof module, typeof exports, typeof __filename, typeof __dirname]`,
    `const has = [__dirname.length > 1 ? '1px' : '2px', typeof require]`,
    `let has = []\ntry { has = [require('path').basename('x/1px')] } catch { has = ['2px'] }`,
    `const load = ((x) => typeof require !== 'undefined' ? require : typeof Proxy !== 'undefined' ? new Proxy(x, { get: (a, b) => (typeof require !== 'undefined' ? require : a)[b] }) : x)(function (x) { return '1px' })\nconst has = [typeof load]`,
  ].map((has) => config(main, {
    'package.json': `{ "type": "${type}" }`,
    [main]: `${has}\nexport default { theme: { spacing: { ...[has].flat().map(String) }, extend: { spacing: { a: () => typeof require } } } }\n`,
    'empty.mjs': '',
  }))),
  // Packages that find a Tailwind of their own, as npm gives it to one that needs
  // another version. An import with no extension only jiti finds.
  ...['tailwindcss/colors.js', 'tailwindcss/colors'].map((colors) => config('main.mjs', {
    'main.mjs': `
import a from 'es'
import b from 'common'
import c from 'without'
import { black as d } from 'tailwindcss/colors'
export default { theme: { spacing: { a, b, c, d } } }
`,
    'node_modules/es/package.json': '{ "type": "module", "main": "index.js" }',
    'node_modules/es/index.js': `import colors from '${colors}'\nexport default colors.black\n`,
    'node_modules/es/node_modules/tailwindcss/package.json': '{ "version": "3.4.19" }',
    'node_modules/es/node_modules/tailwindcss/colors.js': `module.exports = { black: '1px' }\n`,
    'node_modules/common/index.js': `module.exports = require('tailwindcss/colors').black\n`,
    'node_modules/common/node_modules/tailwindcss/package.json': '{ "version": "2.2.19" }',
    'node_modules/common/node_modules/tailwindcss/colors.js': `module.exports = { black: '2px' }\n`,
    'node_modules/without/index.js': `module.exports = require('tailwindcss/colors').black\n`,
  })),
  // A config that computes
  config('main.js', {
    'main.js': `
class Scale {
  #step
  constructor(step) { this.#step = step }
  *steps(...names) { for (const [i, name] of names.entries()) yield [name, this.#step * 2 ** i + 'px'] }
}
const { a, ...others } = Object.fromEntries(new Scale(3).steps('a', 'b', 'c', 'd'))
module.exports = {
  darkMode: 'selector',
  presets: [{ theme: { extend: { spacing: ({ theme }) => ({ e: theme('screens.x', '1px') }) } } }],
  theme: { screens: { x: '10px' }, spacing: { a, ...others }, extend: { spacing: ({ breakpoints, theme }) => ({ f: theme('screens').x }) } },
}
`,
  }),
  plugin('main.ts', {
    'main.ts': `
import plugin from 'tailwindcss/plugin'
interface Options { size?: string; names: string | string[] }
export default plugin.withOptions<Options>(
  ({ size = '1px', names }) => ({ matchUtilities, theme }) => {
    matchUtilities({ p: (value: string, { modifier }) => ({ padding: value, margin: modifier ?? size }) }, { values: theme('sizes'), modifiers: 'any' })
  },
  ({ names }) => ({ theme: { sizes: Object.fromEntries([names].flat().map((name, i) => [name, i + 'px'])) } }),
)
`,
  }),
]
EXAMPLES.at(-1).css = '@tailwind utilities; @plugin "./main.ts" { names: a, b, c; size: 5px; }'

// jiti makes what is in a JSON file its own default export. Node keeps the same object, so the
// files that it runs later find that, but not those that it ran before it stopped at one that
// only jiti finds. They stay as they are
const SHOW = `const show = (x) => ({ zeta: typeof x.default, alpha: String('default' in x), mid: String(x.default === x), Beta: Object.getOwnPropertyNames(x).join('-') })\n`
const SIZES = {
  'sizes.json': '{ "a": "1px", "b": "2px" }',
  'list.json': '["1px", "2px"]',
  'own.json': '{ "default": "3px", "a": "1px" }',
  'plain.mjs': `import x from './own.json'\nexport default x.a\n`,
  'throws.mjs': `const x = require('./own.json')\nexport default x.a\n`,
  'lazy.cjs': `${SHOW}exports.ask = () => show(require('./sizes.json'))\n`,
  ...Object.fromEntries(['before.cjs', 'after.cjs'].map((name) => [name, `${SHOW}exports.sizes = show(require('./sizes.json'))\nexports.list = show(require('./list.json'))\nexports.own = show(require('./own.json'))\n`])),
}
for (const [main, lines, spacing] of [
  ['main.cjs', `require('./sizes.json')\nconst after = require('./after.cjs')`, 'm0: after.sizes, m1: after.own'],
  ['main.cjs', `const before = require('./before.cjs')\nrequire('./sizes.json')\nconst after = require('./after')`, 'm0: before.sizes, m1: after.sizes, m2: after.list'],
  ['main.cjs', `const after = require('./after')\nrequire('./sizes.json')`, 'm0: after.sizes'],
  ['main.cjs', `const x = require('./own.json')\nconst after = require('./after')`, 'm0: show(x), m1: after.own, a: x.default'],
  ['main.cjs', `const m0 = show(require('./sizes.json'))\nconst m1 = show(require('./list.json'))\nrequire('./after')`, 'm0, m1'],
  ['main.mts', `import x from './sizes.json'\nimport after from './after.cjs'`, 'm0: show(x), m1: after.sizes'],
  ['main.mjs', `import x from './sizes.json' with { type: 'json' }\nimport after from './after.cjs'`, 'm0: show(x), m1: after.sizes'],
  ['main.mjs', `import x from './sizes.json' with { type: 'json' }\nimport after from './after'`, 'm0: show(x), m1: after.sizes'],
  // Node looks for all that import statements name before it runs anything
  ['main.mjs', `import x from './sizes.json' with { type: 'json' }\nimport after from './after.cjs'\nimport y from './own.json'`, 'm0: show(x), m1: after.sizes, a: y.a'],
  ['main.mjs', `import before from './before.cjs'\nimport x from './sizes.json' with { type: 'json' }\nimport y from './own.json'`, 'm0: show(x), m1: before.sizes, a: y.a'],
  ['main.mjs', `import x from './sizes.json' with { type: 'json' }\nimport after from './after.cjs'\nimport a from './plain.mjs'`, 'm0: show(x), m1: after.sizes, a'],
  ['main.mjs', `import { a } from './sizes.json' with { type: 'json' }\nimport after from './after.cjs'`, 'a, m1: after.sizes'],
  ['main.mjs', `import x from './sizes.json' with { type: 'json' }\nimport after from './after.cjs'\nimport a from './throws.mjs'`, 'm0: show(x), m1: after.sizes, a'],
  ['main.mjs', `import a from './throws.mjs'\nimport x from './sizes.json' with { type: 'json' }\nimport after from './after.cjs'`, 'm0: show(x), m1: after.sizes, a'],
  ['main.mjs', `import x from './sizes.json' with { type: 'json' }\nimport { ask } from './lazy.cjs'\nimport a from './throws.mjs'`, 'm0: show(x), m1: ask(), a'],
]) {
  const value = `{ theme: { spacing: { ${spacing} } } }\n`
  EXAMPLES.push(config(main, { [main]: `${SHOW}${lines}\n${main === 'main.cjs' ? 'module.exports =' : 'export default'} ${value}`, ...SIZES }))
}
for (const line of [`import { size as a } from './size.ts'`, `import { size as a } from './size'`, `import { size as a } from './list.cjs'`]) {
  EXAMPLES.push(config('main.mjs', {
    'main.mjs': `import './push.mjs'\nimport list from './list.cjs'\n${line}\nexport default { theme: { spacing: { a: String(a), b: 'x' + list.join('-') } } }\n`,
    'list.cjs': 'module.exports = []\n',
    'push.mjs': `import list from './list.cjs'\nlist.push('1px')\n`,
    'size.ts': `enum Size { a = 4 }\nexport const size = Size.a + 'px'\n`,
  }))
}
// An import statement in a file can stop a require() of it, and a try statement around that catches it
EXAMPLES.push(config('main.mjs', {
  'main.mjs': `import { alpha as a } from './tries.cjs'\nexport default { theme: { spacing: { a } } }\n`,
  'tries.cjs': `try { exports.alpha = require('./stops.mjs').alpha } catch { exports.alpha = '2px' }\n`,
  'stops.mjs': `import './missing.mjs'\nexport const alpha = '1px'\n`,
}))
// Node goes on after it, also if jiti could run the file
for (const file of ['json.mjs', 'short.mjs', 'name.mjs', 'enum.mjs', 'size.ts']) {
  EXAMPLES.push(config('main.cjs', {
    'main.cjs': `let b = 'none'\ntry { require('./${file}') } catch { b = 'stops' }\nmodule.exports = { theme: { spacing: { a: '1px', b } } }\n`,
    'json.mjs': `import sizes from './sizes.json'\nexport default sizes\n`,
    'short.mjs': `export * from './json'\n`,
    'name.mjs': `import { name } from './size.cjs'\nexport default name\n`,
    'enum.mjs': `export * from './size.ts'\n`,
    'size.ts': `enum Size { a = 4 }\nexport const size = Size.a + 'px'\n`,
    'size.cjs': `exports.size = '4px'\n`,
    'sizes.json': '{ "a": "1px" }',
  }))
}
// A file that Node can't run, because of what it needs, is no more for Node when another one needs it
EXAMPLES.push(config('main.cjs', {
  'main.cjs': `const m0 = require('./stops.cjs')\nconst m1 = require('./needs.cjs')\nmodule.exports = { theme: { spacing: { m0, m1 } } }\n`,
  'stops.cjs': `require('./empty')\nmodule.exports = { alpha: '1px' }\n`,
  'needs.cjs': `const x = require('./stops.cjs')\nmodule.exports = { a: typeof x.default, b: String(x.__esModule), c: x.alpha }\n`,
  'empty.mjs': '',
}))
// How often files run: each writes its name into a list. Node stops at ./empty, which only jiti
// finds. Then some of what Node has run already runs once more
const LIST = `const list = require('./list.cjs')\n`
const LISTED = `{ theme: { spacing: { a: 'x' + list.join('') + 'px' } } }\n`
for (const files of [
  { 'main.cjs': `${LIST}list.push('m')\nrequire('./c.cjs')\nrequire('./empty')\nmodule.exports = ${LISTED}`, 'c.cjs': `${LIST}list.push('c')\n` },
  {
    'main.mjs': `import list from './list.cjs'\nimport './d.cjs'\nimport './c.cjs'\nexport default ${LISTED}`,
    'c.cjs': `${LIST}list.push('c')\nrequire('./empty')\n`,
    'd.cjs': `${LIST}list.push('d')\n`,
  },
  {
    'main.ts': `import list from './list.cjs'\nimport './d.cjs'\nimport './e'\nexport default ${LISTED}`,
    'c.cjs': `${LIST}list.push('c')\nrequire('./empty')\n`,
    'd.cjs': `${LIST}list.push('d')\nrequire('./c.cjs')\n`,
    'e.cjs': `${LIST}require('./c.cjs')\nlist.push('e')\n`,
  },
  // Node sees that it can't run e.mjs because of ./empty before it runs any of what it imports
  {
    'main.ts': `import list from './list.cjs'\nimport './d.mjs'\nexport default ${LISTED}`,
    'd.mjs': `import './c.cjs'\nimport './e.mjs'\n`,
    'e.mjs': `import './c.cjs'\nimport './empty'\n`,
    'c.cjs': `${LIST}list.push('c')\n`,
  },
  {
    'main.ts': `import list from './list.cjs'\nimport './d.cjs'\nimport './c'\nexport default ${LISTED}`,
    'c.cjs': `${LIST}list.push('c')\nrequire('./empty')\n`,
    'd.cjs': `${LIST}try { require('./c.cjs') } catch { list.push('d') }\n`,
  },
]) EXAMPLES.push(config(Object.keys(files)[0], { ...files, 'list.cjs': 'module.exports = []\n', 'empty.mjs': '' }))

// Which import statements let a file run, and in which place. The compilers have a rule for each
const lists = (name, imports = '') => `${imports}import list from './list.cjs'\nlist.push('${name}')\nexport const v = 1\nexport default 2\n`
const [USED, UNUSED] = [`import v from './a.mjs'\nif (v === 5) throw 1`, `import v from './a.mjs'`]
const STOPS = `import list from './list.cjs'\nlist.push('s')\nrequire('./list.cjs')\nexport default 2\n`
const REFUSED = `new Function('return 1')()\n` // by the reader without an engine
const CHANGES = {
  'd.cjs': `exports.n = 1\nexports.more = () => { exports.n = 2 }\n`,
  'e.mjs': `export { n, more } from './d.cjs'\n`,
  'f.mjs': `import { n, more } from './d.cjs'\nmore()\nexport { n }\n`,
  'g.mjs': `import { more } from './d.cjs'\nmore()\n`,
  'h.mjs': `import d from './d.cjs'\nd.more()\n`,
}
for (const [main, body, files] of [
  // Two statements for the same file
  ...[[UNUSED, `import './a.mjs'`], [UNUSED, `import {} from './a.mjs'`], [`export {} from './a.mjs'`, USED], [`import {} from './a.mjs'`, USED], [`import w from './a.mjs'`, USED]]
    .map(([first, second]) => ['main.mjs', `${first}\nimport './b.mjs'\n${second}`]),
  ...[USED, UNUSED].map((second) => ['main.ts', `import { type T } from './a'\nimport './b'\n${second.replace('.mjs', '')}`]),
  ['main.ts', `import {} from './a'\nimport './b'\nexport { type T } from './c.cjs'`],
  // import x = require('y')
  ['main.ts', `import r = require('./a')\nimport './b'\nif (r === 5) throw 1`],
  ['main.ts', `import r = require('./a')\nimport './b'`],
  ['main.ts', `import './b.mjs'\nimport r = require('./c.cjs')\nif (r === 5) throw 1`],
  // Statements after code, also in a file with a word that go4windjs would take for its own
  ['main.mjs', `list.push('m')\nimport './b.mjs'\nimport v from './a.mjs'\nif (!import.meta.url) throw 1`],
  ['main.ts', `list.push('m')\nimport './b'\nimport v from './a'\nimport r = require('./c.cjs')\nif (!import.meta.url) throw 1`],
  ['main.mjs', `let _at0\n_at0 = 'm'\nlist.push(_at0)\nimport './b.mjs'\n_at0 = 'n'\nlist.push(_at0)\n${USED}`],
  // The names that a file passes on
  ...[
    `import list from './list.cjs'\nlist.push('d')\nexport * from './a.mjs'\nexport * as n from './a.mjs'\nexport { v as y } from './a.mjs'\nexport const own = 1\nexport * from './a.mjs'\n`,
    `export * from './a.mjs'\nexport const own = 1\nimport './a.mjs'\n`,
  ].map((text) => ['main.mjs', `import * as all from './d.mjs'\nlist.push('-', ...Object.keys(all))`, { 'd.mjs': text }]),
  // An ES module that stops in Node, where it has no require()
  ['main.mjs', `import './s.mjs'`, { 's.mjs': STOPS }],
  ['main.ts', `import './d'\nimport './s'`, { 'd.mjs': lists('d', `import './s.mjs'\n`), 's.mjs': STOPS }],
  // A name that a CommonJS file doesn't have, or that isn't in its text
  ...[`exports.v = 1`, `const make = () => ({ v: 1 })\nmodule.exports = make()`].map((text) => [
    'main.ts', `import './a'\nimport './d.mjs'`, { 'd.mjs': lists('d', `import './b.mjs'\nimport { missing } from './e.cjs'\n`), 'e.cjs': `${LIST}list.push('e')\n${text}\n` },
  ]),
  // Names that a file doesn't have, or has not yet
  ['main.mjs', `import './d.mjs'`, { 'd.mjs': `export { nothing }\n` }],
  ['main.ts', `import { w } from './d'\nlist.push(w)`, { 'd.ts': `export { v as w } from './e'\n${lists('d')}`, 'e.ts': `import { v } from './d'\nexport { v }\n` }],
  // Files that need an engine
  ['main.ts', `import {} from './d'\nimport './a'`, { 'd.mjs': REFUSED + lists('d') }],
  ['main.ts', `import v, * as all from './d'\nimport './a'\nexport const f = () => [v, all]`, { 'd.mjs': lists('d') + REFUSED }],
  // Files that import each other
  ['main.ts', `import './d.mjs'\nimport r = require('./e.mjs')\nif (r === 5) throw 1`, { 'd.mjs': lists('d', `import { v as w } from './e.mjs'\n`), 'e.mjs': lists('e', `import { v as w } from './d.mjs'\n`) }],
  ['main.ts', `import './d'`, { 'd.mjs': lists('d', `import './e.mjs'\n`), 'e.mjs': lists('e', `import { v as w } from './d.mjs'\n`).replace(`list.push('e')`, `list.push('e' + w)`) }],
  ['main.ts', `import './d'`, { 'd.mjs': `${lists('d', `import './e.mjs'\n`)}export function f() { return 'f' }\nexport var x = 1\n`, 'e.mjs': lists('e', `import { f, x } from './d.mjs'\n`).replace(`'e'`, `'e' + f() + x`) }],
  ['main.ts', `import './d'`, { 'd.mjs': lists('d', `import * as e from './e.mjs'\nexport * from './a.mjs'\n`), 'e.mjs': lists('e', `export * from './d.mjs'\nimport './b.mjs'\n`) }],
  // One of them asks for something that the other does not have yet. Node stops there, and what ran before runs again
  ...['main.ts', 'main.mjs'].flatMap((main) => [['{ v as w }', 'w'], ['w', 'w'], ['* as w', 'w.v'], ['* as w', 'w.default']].map(([names, value]) => [
    main, `import './d${main === 'main.ts' ? '' : '.mjs'}'`,
    { 'd.mjs': lists('d', `import './e.mjs'\n`), 'e.mjs': `${lists('e', `import ${names} from './d.mjs'\n`)}list.push('f' + ${value})\n` },
  ])),
  ['main.mjs', `import './d.mjs'`, { 'd.mjs': `import './e.mjs'\nimport list from './list.cjs'\nlist.push('d')\nvar d_default = 1\nexport { d_default as default }\n`, 'e.mjs': `${lists('e', `import w from './d.mjs'\n`)}list.push('f' + w)\n` }],
  // Or it uses that later
  ...['mjs', 'ts'].flatMap((ext) => [['w', 'w'], ['* as w', 'w.default'], ['{ v as w }', 'w']].map(([names, value]) => [
    'main.ts', `import { f } from './d'\nlist.push(f())`,
    { [`d.${ext}`]: `import { f } from './e'\nexport const v = 1\nexport default 2\nexport { f }\n`, 'e.ts': `import ${names} from './d'\nexport const f = () => String(${value})\n` },
  ])),
  // Values that change after the import
  ...[['main.mjs', './d.mjs'], ['main.ts', './d']].flatMap(([main, name]) => [`import w, { n, more } from '${name}'\n`, `import w, { n, more } from '${name}'\nlist.push(n.v, w.v)\n`, `import * as d from '${name}'\nconst more = d.more\n`, `import * as d from '${name}'\nconst more = d.more\nif (!import.meta.url) throw 1\n`].map((first) => [
    main, `${first}more()\nlist.push(${first.includes('* as') ? 'd.n.v, d.default.v' : 'n.v, w.v'})`,
    { [main === 'main.ts' ? 'd.ts' : 'd.mjs']: `let n = { v: 1 }, w = { v: 1 }\nexport const more = () => { n = w = { v: 2 } }\nexport { n, w as default }\n` },
  ])),
  // Those of a CommonJS file, which Node keeps. Without an engine only the last four can be read
  ...[['main.mjs', './d.cjs'], ['main.ts', './d.cjs'], ['main.ts', './e']].flatMap(([main, name]) => [
    [main, `import { n, more } from '${name}'\nmore()\nlist.push(n)`, CHANGES],
    [main, `import * as d from '${name}'\nd.more()\nlist.push(d.n)`, CHANGES],
  ]),
  ...['main.mjs', 'main.ts'].flatMap((main) => ['./g.mjs', './h.mjs'].map((name) => [main, `import '${name}'\nimport { n } from './d.cjs'\nlist.push(n)`, CHANGES])),
  ...['main.mjs', 'main.ts'].map((main) => [main, `import { n, more } from './d.cjs'\nlist.push(n)\nmore()\nlist.push(n)`, CHANGES]),
  ['main.ts', `import d from './d.cjs'\nd.more()\nlist.push(d.n)`, CHANGES],
  ['main.ts', `const { n } = require('./f')\nlist.push(n)`, CHANGES],
]) {
  EXAMPLES.push(config(main, {
    [main]: `import list from './list.cjs'\n${body}\nexport default ${LISTED}`,
    'a.mjs': lists('a'),
    'b.mjs': lists('b'),
    'c.cjs': `${LIST}list.push('c')\nexports.v = 1\n`,
    ...files,
    'list.cjs': 'module.exports = []\n',
  }))
}
// Newer versions of Node can require() a file in TypeScript. There an import that nothing uses counts too
for (const [name, text] of [
  ['c.cjs', `exports.v = 1\n`], ['c.cjs', `exports.other = 1\n`], ['c.cjs', `exports.other = 1 // and no v\n`],
  ['stops.cjs', `exports.v = 1\nthrow 1\n`], ['stops.mjs', `throw 1\n`],
]) {
  EXAMPLES.push(config('main.cjs', {
    'main.cjs': `let x = {}\ntry { x = require('./types.mts') } catch {}\nmodule.exports = { theme: { spacing: { a: 'x' + Object.keys(x).join('-') + 'px' } } }\n`,
    'types.mts': `import ${name === 'c.cjs' ? '{ v }' : 'v'} from './${name}'\nexport const alpha = '1px'\n`,
    [name]: text,
  }))
}

// Everything that code does with the result of a require(), x, for every kind of file,
// in Node and in jiti. They differ in much of this.
const FILES = [
  ['x.mjs', `export const alpha = '1px'\nexport default '2px'\n`],
  ['x.mjs', `export const alpha = '1px'\nexport default { zeta: '2px' }\n`],
  ['x.mjs', `export const alpha = '1px'\n`],
  ...[
    `exports.alpha = '1px'\nexports.default = '2px'\n`, `exports.alpha = '1px'\nexports.default = { zeta: '2px' }\n`,
    `exports.alpha = '1px'\n`, `exports.alpha = '1px'\nexports.default = undefined\n`,
  ].flatMap((text) => [['x.cjs', `Object.defineProperty(exports, '__esModule', { value: true })\n${text}`], ['x.cjs', text]]),
  ['x.cjs', `module.exports = { alpha: '1px' }\nmodule.exports.default = module.exports\n`],
  ['x.cjs', `module.exports = () => '1px'\n`],
  ['x.cjs', `module.exports = () => '1px'\nmodule.exports.alpha = '2px'\nmodule.exports.default = module.exports\n`],
  ['x.cjs', `module.exports = '1px'\n`],
  ...[`'2px'`, `undefined`].map((value) => ['x.cjs', `${BUNDLED}module.exports = __toCommonJS({ alpha: () => a, default: () => b })\nconst a = '1px', b = ${value}\n`]),
  ['x.json', `{ "alpha": "1px" }`],
]
const text = (expression) => `(() => {
  try {
    const value = ${expression}
    return typeof value === 'object' && value ? value : typeof value === 'function' ? 'function' : String(value)
  } catch { return 'throws' }
})()`
const USES = [
  '{ ...x }', 'Object.assign({}, x)', '(({ alpha, ...rest }) => rest)(x)', text(`Object.entries(x).map(([key, value]) => key + typeof value).join('-')`),
  text('x.alpha'), text('x.default'), text('x.zeta'), text('x.__esModule'), text('(x.default ?? x).zeta'), text('(x.default || x).alpha'),
  ...[`${DEFAULT}(x)`, `${STAR}(x)`].flatMap((all) => [`{ ...${all} }`, text(`${all}.alpha`), text(`${all}.default`)]),
  text(`Object.keys(x).join('-')`), text(`Object.getOwnPropertyNames(x).join('-')`), text(`['default' in x, '__esModule' in x, 'zeta' in x].join('-')`),
  text(`[x.hasOwnProperty('default'), Object.hasOwn(x, '__esModule')].join('-')`), text(`typeof x + Object.prototype.toString.call(x)`),
  text('Object.getPrototypeOf(x) === Object.prototype'), text('x === x.default'),
]
const USES_IN_ANOTHER = [text('x.default'), text('x.__esModule'), `{ ...${DEFAULT}(x) }`, `{ ...${STAR}(x) }`]
const REQUIRED = FILES.flatMap(([name, body]) => {
  // Node does not find this file without its extension, and then jiti runs all of it.
  // Some versions of Node can't load an ES module like that, so jiti does it there too.
  const inJiti = `require('./empty')\n`
  const files = { [name]: body, 'empty.mjs': '' }
  return (name === 'x.mjs' ? [inJiti] : ['', inJiti]).flatMap((first) => [
    ...USES.map((use) =>
      config('main.cjs', { 'main.cjs': `${first}const x = require('./${name}')\nmodule.exports = { theme: { spacing: { a: '3px', m0: ${use} } } }\n`, ...files }),
    ),
    // When jiti runs the config, it still lets Node run the files that this needs, if Node can
    ...USES_IN_ANOTHER.map((use) =>
      config('main.cjs', {
        'main.cjs': `${inJiti}module.exports = { theme: { spacing: { a: '3px', m0: require('./another.cjs').value } } }\n`,
        'another.cjs': `${first}const x = require('./${name}')\nexports.value = ${use}\n`,
        ...files,
      }),
    ),
  ])
})

// The same with a statement that only TypeScript has
const REQUIRED_IN_TYPES = FILES.flatMap(([name, body]) =>
  [['x.alpha', 'x.default', 'x.__esModule'], [`Object.keys(x).join('-')`, '(x.default ?? x).alpha', 'x === x.default']].map((uses) =>
    config('main.ts', {
      'main.ts': `import x = require('./${name}')\nexport default { theme: { spacing: { a: '3px', ${uses.map((use, i) => `m${i}: ${text(use)}`).join(', ')} } } }\n`,
      [name]: body,
    }),
  ),
)

// The same with import x, and some more files, most of them with a function as the default.
// Node runs the first of these configs and jiti the last two, one of them for a require().
// What runs the others depends on the version of Node.
const IMPORTED = [
  ...FILES.filter(([name]) => name !== 'x.json'),
  ...['.js', '.ts'].map((extension) => [`x${extension}`, `export const alpha = '1px'\nexport const zeta = () => {}\n`]),
  ...[`exports.default = () => '2px'\n`, `exports.default = Object.assign(() => '2px', { alpha: '4px' })\nexports.alpha = '1px'\n`, `module.exports = () => '1px'\nmodule.exports.default = () => '2px'\n`]
    .flatMap((text) => [['x.cjs', `Object.defineProperty(exports, '__esModule', { value: true })\n${text}`], ['x.cjs', text]]),
  ['x.cjs', `${BUNDLED}module.exports = __toCommonJS({ default: () => b })\nfunction b() {}\n`],
].flatMap(([name, body]) =>
  [
    ['x.alpha', 'x.default', 'x.__esModule'], [`Object.keys(x).join('-')`, `typeof x + Object.prototype.toString.call(x)`, '(x.default ?? x).alpha'],
    [`['default' in x, 'zeta' in x].join('-')`, '(x.default || x).zeta', 'x === x.default'],
  ].flatMap((uses) => {
    const main = `import x from './${name}'\nexport default { theme: { spacing: { a: '3px', ${uses.map((use, i) => `m${i}: ${text(use)}`).join(', ')} } } }\n`
    const files = { [name]: body, 'empty.mjs': '' }
    return [
      ...['main.mjs', 'main.js', 'main.ts'].map((name) => config(name, { [name]: main, ...files })),
      config('main.mjs', { 'main.mjs': `import './empty'\n${main}`, ...files }),
      config('main.cjs', { 'main.cjs': `require('./empty')\nmodule.exports = require('./imports.mjs').default\n`, 'imports.mjs': main, ...files }),
    ]
  }),
)

// What an ES module finds that such a config imports. jiti compiles it only if Node can't run
// it, or for a require(). In a package of ES modules that includes files in CommonJS
const UMD = `(function (global, factory) {
  typeof exports === 'object' && typeof module !== 'undefined' ? factory(exports) :
  (global = typeof globalThis !== 'undefined' ? globalThis : global || self, factory(global.Umd = {}))
})(this, function (exports) { exports.alpha = '1px' })
`
const INSIDE = [
  ...['require', 'module', 'exports', '__dirname', 'this'].map((name) => `export default typeof ${name}\n`),
  `let a = 'none'\ntry { a = typeof require('path').join } catch {}\nexport default a\n`,
  `import './empty'\nexport default typeof require\n`,
  `import './types.ts'\nexport default typeof require\n`,
  `import * as x from 'tailwindcss/colors'\nexport default [typeof x.red, typeof x.default.red, typeof x.default.default].join('-')\n`,
  `import x from './other.cjs'\nexport default [x.alpha, typeof x.default, typeof x.__esModule].join('-')\n`,
  `import * as x from './other.cjs'\nexport default [x.alpha, typeof x.default, typeof x.default.default].join('-')\n`,
  `import * as x from './bundled.cjs'\nexport default [x.alpha, typeof x.__esModule].join('-')\n`,
  `import x from './converted.cjs'\nexport default [x.alpha, typeof x, typeof x.default].join('-')\n`,
  `import x from 'common'\nexport default typeof x.alpha\n`,
  ...[`import x from 'umd'\nexport default typeof x`, `import * as x from 'umd'\nexport default typeof x.alpha`, `import 'umd'\nexport default typeof globalThis.Umd`]
    .map((lines) => `${lines}\nglobalThis.Umd = undefined\n`), // the next project runs in the same process
].flatMap((lib) => {
  const files = {
    'lib.mjs': lib,
    'empty.mjs': '',
    'types.ts': 'export const alpha: number = 1\n',
    'other.cjs': `exports.alpha = '1px'\n`,
    'converted.cjs': `Object.defineProperty(exports, '__esModule', { value: true })\nexports.alpha = '2px'\nexports.default = () => {}\n`,
    'bundled.cjs': `${BUNDLED}module.exports = __toCommonJS({ alpha: () => a })\nvar a = '3px'\n0 && (module.exports = { alpha })\n`,
    'node_modules/umd/package.json': '{ "type": "module", "main": "index.js" }',
    'node_modules/umd/index.js': UMD,
    'node_modules/common/package.json': '{ "type": "module", "main": "index.js" }',
    'node_modules/common/index.js': `module.exports = { alpha: '1px' }\n`,
  }
  const used = Object.fromEntries(Object.entries(files).filter(([name]) => name === 'empty.mjs' || Object.values({ lib }).some((text) => name.startsWith('node_modules/') ? text.includes(`'${name.split('/')[1]}'`) : name === 'lib.mjs' || text.includes(name))))
  const main = `import x from './lib.mjs'\nexport default { theme: { spacing: { a: '3px', m0: x } } }\n`
  return [
    config('main.mjs', { 'main.mjs': main, ...used }),
    config('main.ts', { 'main.ts': main, ...used }),
    config('main.mjs', { 'main.mjs': `import './empty'\n${main}`, ...used }),
    config('main.cjs', { 'main.cjs': `require('./empty')\nmodule.exports = { theme: { spacing: { a: '3px', m0: require('./lib.mjs').default } } }\n`, ...used }),
  ]
})

export const TABLE = [...REQUIRED, ...REQUIRED_IN_TYPES, ...IMPORTED, ...INSIDE]

/** Returns count random projects, the same ones each time. */
export function randomProjects(count, seed, { tries = false } = {}) {
  const next = numbers(seed)
  const chance = (p) => next() < p
  const upTo = (max) => Math.floor(next() * (max + 1))
  const pick = (list) => list[upTo(list.length - 1)]
  let sizes = 0
  const size = () => (chance(0.8) ? `'${++sizes}px'` : `{ ${pick(NAMES)}: '${++sizes}px' }`)

  const shown = (made, x) => `((x) => { const y = ${made}; return y && typeof y === 'object' ? { ...y } : typeof y === 'function' ? 'function' : String(y) })(${x})`

  // The text of a module that imports others. In CommonJS it has its exports in
  // a form in which Node sees their names.
  function moduleText(isES, imports) {
    const lines = []
    const values = imports.map(([id, , name], i) => {
      const [value, other] = [`i${i}`, `j${i}`]
      const [line, result] = pick(isES
        ? [
            [`import ${value} from '${id}'`, value], [`import * as ${value} from '${id}'`, `{ ...${value} }`], [`import { ${name} as ${value} } from '${id}'`, value],
            [`import ${value}, { ${name} as ${other} } from '${id}'`, chance(0.5) ? other : value],
            [pick([`import ${value} from '${id}'`, `import * as ${value} from '${id}'`]), shown(pick(DEFAULTS), value)],
          ]
        : [
            [`const ${value} = require('${id}')`, `{ ...${value} }`], [`const { ${name}: ${value} } = require('${id}')`, value], [`const ${value} = require('${id}').default`, value],
            [`const ${value} = ${DEFAULT}(require('${id}'))`, `${value}.default`], [`const ${value} = ${STAR}(require('${id}'))`, pick([`${value}.${name}`, `{ ...${value} }`])],
            [`const ${value} = require('${id}')`, `Object.keys(${value}).join('-') + 'px'`], [`const ${value} = require('${id}')`, shown(pick(DEFAULTS), value)],
          ])
      lines.push(line)
      return result === value && id.endsWith('.json') ? `{ ...${value} }` : result
    })
    const names = NAMES.filter(() => chance(0.5))
    const any = () => (values.length > 0 && chance(0.4) ? pick(values) : size())
    if (isES) {
      for (const name of names) lines.push(`export const ${name} = ${any()}`)
      if (imports.length > 0 && chance(0.2)) lines.push(pick([`export * from '${imports[0][0]}'`, `export { default as Beta2 } from '${imports[0][0]}'`]))
      if (chance(0.7)) lines.push(`export default ${pick([any, () => `{ ${NAMES.map((name) => `${name}: ${any()}`).join(', ')} }`])()}`)
    } else if (chance(0.2)) {
      lines.push(`module.exports = ${size().replace(/^\{ (\w+): (.*) \}$/, (_, name, value) => (lines.push(`const ${name} = ${value}`), `{ ${name} }`))}`)
    } else if (chance(0.5)) {
      for (const name of names) lines.push(`const ${name} = ${any()}`)
      lines.push(`module.exports = { ${names.join(', ')} }`)
    } else if (chance(0.3)) {
      const all = chance(0.5) ? [...names, 'default'] : names
      for (const [i] of all.entries()) lines.push(`const x${i} = ${any()}`)
      lines.push(`${BUNDLED}module.exports = __toCommonJS({ ${all.map((name, i) => `${name}: () => x${i}`).join(', ')} })`, `0 && (module.exports = { ${names.join(', ')} })`)
    } else {
      if (chance(0.5)) lines.push(`Object.defineProperty(exports, '__esModule', { value: true })`)
      for (const name of chance(0.5) ? [...names, 'default'] : names) lines.push(`exports.${name} = ${any()}`)
    }
    return lines.join('\n') + '\n'
  }

  function project() {
    const type = pick(['module', 'module', 'commonjs', undefined, undefined])
    const files = { 'package.json': JSON.stringify({ name: 'me', type }) }
    const isES = (extension, type) => /^\.m/.test(extension) || (!/^\.c/.test(extension) && (type ? type === 'module' : chance(0.5)))
    const modules = [] // what can be imported: [id, isES, a name]
    const add = (id, isES) => modules.push([id, isES, pick(NAMES)])

    for (const name of ['ui', '@org/ui']) {
      if (chance(0.5)) continue
      const folder = `node_modules/${name}/`
      const type = pick(['module', 'commonjs', undefined])
      const es = type === 'module' ? pick(['es.js', 'es.mjs']) : 'es.mjs'
      const common = type === 'module' ? 'common.cjs' : pick(['common.js', 'common.cjs'])
      files[folder + es] = moduleText(true, [])
      files[folder + common] = moduleText(false, [])
      files[folder + 'index.js'] = moduleText(type === 'module', [])
      const [e, c] = ['./' + es, './' + common]
      const fields = pick([
        { main: common }, { main: es }, { main: common.slice(0, -4), module: es }, { module: es }, { exports: e }, { exports: c },
        ...[{ import: e, require: c }, { require: c, default: e }, { node: c, default: e }, { 'module-sync': e, default: c }, { default: c }, { import: e }, { require: c }].map((exports) => ({ exports })),
        { exports: { '.': { import: { node: e }, require: { default: c } }, './sub': c, './deep/*': './*' } },
      ])
      files[folder + 'package.json'] = JSON.stringify({ name, type, ...fields })
      add(name)
      if (fields.exports?.['./sub']) (add(name + '/sub'), add(`${name}/deep/${es}`, true))
      if (!fields.exports) (add(`${name}/${common}`), add(`${name}/${es.slice(0, es.lastIndexOf('.'))}`, true))
    }

    // Some versions of Node can't load a TypeScript file in CommonJS that needs an
    // ES module, or one that they take for that
    const isSure = ([id, es]) => es === false && Object.keys(files).filter((file) => ('./' + file).startsWith(id)).length === 1
    const some = (max, isTypes, isES) => modules.filter((m) => !isTypes || isES || isSure(m)).filter(() => chance(0.6)).slice(0, max)
    for (let n = 1 + upTo(2); n > 0; n--) {
      const extension = pick(['.js', '.js', '.mjs', '.cjs', '.ts', '.json', '.mts', '.cts'])
      const name = pick(['one', 'two', 'dir/index', 'dir/three'])
      if (files[name + extension]) continue
      const es = isES(extension, type)
      // Files in a folder would need other paths
      const imports = some(1, extension.endsWith('ts'), es).filter(([id]) => !(id.startsWith('.') && name.startsWith('dir')))
      files[name + extension] = extension === '.json' ? JSON.stringify({ alpha: `${++sizes}px`, zeta: `${++sizes}px` }) : moduleText(es, imports)
      const short = [name, name.replace(/\/index$/, ''), ...(extension === '.ts' ? [name + '.js'] : [])]
      add('./' + (chance(0.6) ? name + extension : pick(short)), es)
    }

    const extension = pick(['.js', '.js', '.mjs', '.cjs', '.ts', '.mts', '.cts'])
    const es = isES(extension, type)
    const imports = some(MODULES.length, extension.endsWith('ts'), es)
    const lines = []
    const spacing = imports.map(([id, , name], i) => {
      const m = `m${i}`
      if (!es) lines.push(`const ${m} = require('${id}')`)
      else lines.push(pick([`import ${m} from '${id}'`, `import * as ${m} from '${id}'`, `import { ${name} as ${m} } from '${id}'`]))
      return !es || lines.at(-1).includes('*') || id.endsWith('.json') ? `${m}: { ...${m} }` : m
    })
    const isPlugin = chance(0.3)
    if (isPlugin) lines.unshift(es ? `import plugin from 'tailwindcss/plugin'` : `const plugin = require('tailwindcss/plugin')`)
    const theme = `{ spacing: { ${["a: '1px'", ...spacing].join(', ')} } }`
    const value = isPlugin ? `plugin(() => {}, { theme: ${theme} })` : `{ theme: ${theme} }`
    const named = isPlugin ? [] : es ? [`export const theme = ${theme}`, `const it = ${theme}\nexport { it as theme }\nexport const important = true`] : [`exports.theme = ${theme}`]
    if (es) lines.push(pick([`export default ${value}`, `const it = ${value}\nexport { it as default }`, `export default ${value}\nexport const other = 1`, ...named]))
    else lines.push(pick([`module.exports = ${value}`, `module.exports = ${value}`, `Object.defineProperty(exports, '__esModule', { value: true })\nexports.default = ${value}`, ...named]))
    files['main' + extension] = lines.join('\n') + '\n'

    // Node takes a JSON file only with this. All imports have it, none, or every other one
    let imported = 0
    const hasType = [() => true, () => false, () => imported++ % 2 === 0][sizes % 3]
    for (const file in files) files[file] = files[file].replace(/ from '[^']*\.json'/g, (from) => from + (hasType() ? ` with { type: 'json' }` : ''))

    // In a try statement Node goes on without a file that only jiti can run
    if (tries && sizes % 5 === 0) for (const file in files) files[file] = files[file].replace(/^const (\w+) = (require\('[^']*'\))$/gm, 'let $1 = {}\ntry { $1 = $2 } catch {}')

    // Node crashes when a file requires an ES module that is part of an import which
    // failed, and jiti gives the file another module then
    const twice = ['ui', '@org/ui'].filter((name) => {
      const users = Object.values(files).filter((text) => text.includes(`'${name}'`))
      return users.length > 1 && files[`node_modules/${name}/package.json`].includes('module-sync')
    })
    const texts = Object.values(files).join()
    const ids = (pattern) => [...texts.matchAll(pattern)].map((m) => m[1].replace(/\.\w+$/, '').replace(/\/index$/, ''))
    const required = ids(/require\('(\.[^']*)'\)/g)
    if (twice.length > 0 || ids(/from '(\.[^']*)'/g).some((id) => required.includes(id))) return project()
    // jiti can pass on the letters of a module that is a text, which go4windjs does not do
    if (texts.includes('export * from') && Object.values(files).some((text) => text.startsWith(`module.exports = '`))) return project()
    return (isPlugin ? plugin : config)(chance(0.9) ? 'main' + extension : 'main', files)
  }

  // One in eight is a single file with types in all the places where they can be
  function typed(i) {
    const type = pick(['module', 'commonjs', undefined])
    return config('typed.ts', { 'package.json': JSON.stringify({ name: 'me', type }), 'typed.ts': typescript(random(seed, i)) })
  }
  return Array.from({ length: count }, (_, i) => (i % 8 === 7 ? typed(i) : project()))
}

/** Reports whether a project has a mistake in its types, or a form of them that Tailwind can't read. */
export const isMistyped = ({ files, error }) => error !== undefined && 'typed.ts' in files

// npm's Tailwind takes all exports of a CommonJS module. Its standalone program
// takes the default export where a file was compiled to CommonJS, because its
// runtime, Bun, does. So does this, where npm's would find no plugin or no setting
// of a config. Tailwind asks this function first for the module.
const SETTINGS = ['blocklist', 'content', 'darkMode', 'important', 'plugins', 'prefix', 'presets', 'theme']
globalThis.__tw_load = async (file) => {
  const exports = (await import(file).catch(() => {}))?.default
  const isUsable = typeof exports === 'function' || [...SETTINGS, 'handler'].some((key) => exports?.[key])
  if (exports?.__esModule && exports.default && !isUsable) return exports
}

// What it says where it was handed one of the objects described above
const CRASHES = ['Cannot convert a Symbol value to a string', 'Maximum call stack size exceeded']

/** Adds what Tailwind makes of a project: the CSS, or an error. */
async function build(project, folder) {
  // Not at the start, because ../fuzz/loading3.mjs needs the projects where only Tailwind 3 is installed
  const { compile } = await import('@tailwindcss/node')
  for (const [file, text] of Object.entries(project.files)) {
    fs.mkdirSync(path.dirname(path.join(folder, file)), { recursive: true })
    fs.writeFileSync(path.join(folder, file), text)
  }
  fs.mkdirSync(path.join(folder, 'node_modules'), { recursive: true })
  const tailwind = path.dirname(createRequire(import.meta.url).resolve('tailwindcss/package.json'))
  fs.symlinkSync(tailwind, path.join(folder, 'node_modules/tailwindcss'))
  try {
    const compiler = await compile(project.css, { base: folder, onDependency() {} })
    return { ...project, want: compiler.build(CANDIDATES) }
  } catch (error) {
    return { ...project, error: String(error.message).split('\n')[0].replaceAll(folder, '') }
  }
}

export async function record(projects) {
  process.removeAllListeners('warning') // Node has some about files like these
  // Node loses the mistake in a CommonJS file that is imported once more: the import
  // seems to work, and then the mistake ends the program
  let hasCrashed = false
  process.on('unhandledRejection', () => (hasCrashed = true))
  const root = fs.mkdtempSync(path.join(fs.realpathSync.native(os.tmpdir()), 'tw4-loading-'))
  const recorded = []
  for (const [i, project] of projects.entries()) {
    hasCrashed = false
    const result = await build(project, path.join(root, String(i)))
    await new Promise(setImmediate)
    if (!hasCrashed && !CRASHES.includes(result.error) && !isMistyped(result)) recorded.push(result)
  }
  fs.rmSync(root, { recursive: true })
  return { candidates: CANDIDATES, projects: recorded }
}

/**
 * Returns random projects of ../fuzz/ordered.mjs with the CSS. Versions of Node before 22.18 leave
 * a file in TypeScript to Tailwind's loader, and that can change the order in which files run. So
 * these are only projects that give the same in both.
 */
export async function recordOrdered(count, seed) {
  const folder = fs.mkdtempSync(path.join(os.tmpdir(), 'tw4-ordered-'))
  const out = path.join(folder, 'older.json.gz')
  const flags = ['strip-types'].filter((name) => process.allowedNodeEnvironmentFlags.has(`--experimental-${name}`)).map((name) => `--no-experimental-${name}`)
  const args = [...process.execArgv, ...flags, fileURLToPath(import.meta.url), String(count), String(seed), out]
  const { status } = spawnSync(process.execPath, args, { stdio: 'inherit', env: { ...process.env, OLDER_NODE: '1' } })
  if (status !== 0) throw new Error('the version of Node without types stops')
  const texts = ({ projects }) => new Set(projects.filter(({ want }) => want).map((project) => JSON.stringify(project)))
  const older = texts(JSON.parse(gunzipSync(fs.readFileSync(out))))
  fs.rmSync(folder, { recursive: true })
  return [...texts(await record(orderedProjects(count, seed)))].filter((project) => older.has(project)).map((project) => JSON.parse(project))
}

if (process.argv[1]?.endsWith('loading.mjs')) {
  const [, , count, seed, out] = process.argv
  const recorded = await record(process.env.OLDER_NODE ? orderedProjects(+count, +seed) : randomProjects(+count, +seed, { tries: true }))
  if (!process.env.OLDER_NODE) recorded.projects.push(...(await recordOrdered(Math.ceil(count / 2), +seed)))
  const { VERSION } = await import('./lib.mjs')
  fs.writeFileSync(out, gzipSync(JSON.stringify({ version: VERSION, ...recorded })))
}
