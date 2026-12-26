// What packages ask Node for that a bundler has put into one file with others, such as lodash: of what
// class a value is, and parts of Node by their old names. One property per case, as in library.js.
const { types } = require('util')

const text = Object.prototype.toString
class Mistake extends Error {}
const values = {
  text: 'a', number: 1, none: undefined, nothing: null, symbol: Symbol('a'), object: {}, list: [], bare: Object.create(null), args: (function () { return arguments })(),
  func() {}, arrow: () => 1, async: async () => 1, generator: function* () {}, running: (function* () {})(), bound: (async () => 1).bind(), native: Array.isArray, class: Mistake,
  map: new Map(), set: new Set(), weakMap: new WeakMap(), weakSet: new WeakSet(), expression: /a/, promise: Promise.resolve(1), called: (async () => 1)(),
  error: new TypeError('a'), own: new Mistake('a'), like: Object.create(new Error('a')), proxy: new Proxy({}, {}), proxyOf: new Proxy(() => 1, {}),
  aText: Object('a'), aNumber: new Number(1), aBoolean: new Boolean(false), aSymbol: Object(Symbol('a')), bytes: new Uint8Array(2), numbers: new Float64Array(2), clamped: new Uint8ClampedArray(1),
  buffer: Buffer.from('a'), memory: new ArrayBuffer(1), view: new DataView(new ArrayBuffer(1)),
  textPrototype: String.prototype, numberPrototype: Number.prototype, mapPrototype: Map.prototype, listPrototype: Array.prototype,
}
const kinds = `isAnyArrayBuffer isArgumentsObject isArrayBuffer isArrayBufferView isAsyncFunction isBigInt64Array isBigIntObject isBigUint64Array isBooleanObject isBoxedPrimitive isCryptoKey isDataView
  isDate isExternal isFloat32Array isFloat64Array isGeneratorFunction isGeneratorObject isInt16Array isInt32Array isInt8Array isKeyObject isMap isMapIterator isModuleNamespaceObject
  isNativeError isNumberObject isPromise isProxy isRegExp isSet isSetIterator isSharedArrayBuffer isStringObject isSymbolObject isTypedArray isUint16Array isUint32Array isUint8Array
  isUint8ClampedArray isWeakMap isWeakSet`.split(/\s+/)

module.exports = {
  types: Object.entries(values).map(([name, v]) => [name, ...kinds.filter((kind) => types[kind](v))].join(' ')),
  typesAre: [typeof types, kinds.every((kind) => typeof types[kind] === 'function'), types.isDate(), require('node:util').types === types],
  binding: [Object.keys(process.binding('util')).filter((name) => process.binding('util')[name] === types[name]).length > 9, process.binding('util').isMap(new Map())],
  require: [typeof module.require, module.require === require, module.require('util').types === types, 'require' in module, Object.keys(module.require('./data.json'))],
  // as lodash finds it
  util: (() => {
    const free = typeof exports == 'object' && exports && !exports.nodeType && exports, mod = free && typeof module == 'object' && module && !module.nodeType && module
    const root = typeof global == 'object' && global && global.Object === Object && global, has = mod && mod.exports === free && root.process
    const found = (() => { try { const types = mod && mod.require && mod.require('util').types; return types || (has && has.binding && has.binding('util')) } catch (e) {} })()
    return [found && found.isTypedArray(values.bytes), found && found.isTypedArray(values.buffer), found && found.isMap(values.list), found === types]
  })(),
  tags: Object.values(values).map((v) => text.call(v)),
  tagsOfNode: [process, console, global, module, require, Buffer, types.isMap, process.cwd, setTimeout].map((v) => text.call(v)),
  tagSet: ['object', 'list', 'func', 'async', 'generator', 'running', 'class', 'map', 'set', 'weakMap', 'promise', 'called', 'own', 'bytes', 'buffer', 'memory', 'view', 'aSymbol', 'mapPrototype'].map((name) => {
    const v = values[name], own = v.hasOwnProperty(Symbol.toStringTag), tag = v[Symbol.toStringTag]
    v[Symbol.toStringTag] = 'mine'
    const now = text.call(v), has = v.hasOwnProperty(Symbol.toStringTag)
    return [name, own, tag, now, has, own || delete v[Symbol.toStringTag], text.call(v)].join(' ')
  }),
  isBuffer: Object.values(values).filter((v) => !types.isProxy(v)).map((v) => Buffer.isBuffer(v)).filter(Boolean).length,
  clocks: [typeof performance.now(), performance.now() >= performance.now() - 1000, Date.now() - Date.now() <= 0, new Set([Math.random(), Math.random(), Math.random()]).size > 1],
  clones: (() => {
    const match = /(?<year>\d+)-(\w)/.exec('on 2024-x'), list = Object.assign([1, [2]], { by: 'me', deep: { a: [1] } }), copy = structuredClone(list), again = structuredClone(match)
    return [copy.by, copy.deep !== list.deep, copy.deep, Object.keys(copy), again.index, again.input, { ...again.groups }, again.groups !== match.groups, Object.keys(again), again.length]
  })(),
  inBlocks: [1, 2].map((x) => { // without strict mode, the code around a block can use its functions too
    const before = typeof inside
    if (x > 1) { function inside(y) { return y ? 'inside ' + y : inside(x) } }
    { function other() { return 1 } other = () => 5 }
    return [before, typeof inside, inside && inside(), other()]
  }),
  noPrototype: [Object.getPrototypeOf(structuredClone(Object.create(null))) === Object.prototype, Object.getPrototypeOf(structuredClone(/(?<a>b)/.exec('b')).groups) === Object.prototype],
}
