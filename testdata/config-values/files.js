// What configs read files with, and what they do with the text: Node's fs, path and url,
// JSON, and require.resolve(). One property per case, as in library.js.
const fs = require('node:fs')
const path = require('path')
const url = require('url')
const special = require('./special.json')

const here = (name) => path.join(__dirname, name)
const inside = (file) => path.relative(__dirname, file)
// what a mistake is, without its text, which is another one in each version of Node
const attempt = (f) => { try { return f() } catch (e) { return ['mistake', e.code] } }
const show = (v) => (Object.is(v, -0) ? '-0' : typeof v === 'number' ? String(v) : Array.isArray(v) ? v.map(show) : v && typeof v === 'object' ? Object.entries(v).map(([k, v]) => [k, show(v)]) : v)

const texts = [
  '1', ' -0 ', '1.50e+2', '1E-7', '-1.5', '123456789012345678901234567890', '1e999', '01', '1.', '.5', '+1', '-', '1e', '0x10', 'NaN', '- 1',
  'true', 'false', 'null', 'nul', 'undefined', '', '  ', '\ufeff1', '\u00a01', '1 2', '1,', "'a'", '/**/1',
  '"a"', '"\\u0041\\/\\b\\f\\n\\r\\t\\\\\\""', '"\\ud83d\\ude00"', '"\\u00zz"', '"\\u12"', '"\\x41"', '"\t"', '"a\nb"', '"\u2028"', '"open', '"\\', '"é😀"',
  '[]', '[ ]', '[1, [2, [3]], "x"]', '[1,]', '[,1]', '[1', '[1 2]', '{}', '{ "a" : 1 , "b" : { } }', '{"b":1,"a":2,"10":3,"9":4,"b":5}', '{"a":1,}', '{a:1}', "{'a':1}", '{"a"}', '{"a":}', '{"a":1', '{"a":1]', '{"":0,"__proto__":{"x":1},"constructor":2}',
]
const self = { name: 'self' }
self.list = [self]
const custom = { toJSON: (key) => `key <${key}>` }
const values = [
  undefined, null, true, 1.5, -0, 1e21, 1e-7, NaN, Infinity, 'a"b\\c\n\u0001\u007f\u2028é😀/', [], {}, [undefined, null, () => 1, Symbol('x')], { a: undefined, b: null, c() {}, d: NaN, e: Symbol('x') },
  { b: 1, a: { 2: 'two', 1: 'one' }, '': [] }, [[1, [2]], { x: [{}] }], custom, { custom, list: [custom, custom] }, /x/g, new Map([[1, 2]]), new Set([1]), Object.create(null), new URL('./data.json', 'file:///a/b'),
  self,
]

const paths = ['', '.', '..', '/', 'a', 'a.b', '.a', '.a.b', 'a.', 'a.b.c', 'a/b.c', 'a/b.c/', './a', '../a.b', '/a', '/a/b.c', '/a/b.c//', 'a//b', '/a/../b.c/..', 'a b/c d.e f', '...', 'a/.', 'é/😀.x']
const kinds = (entry) => [entry.isFile(), entry.isDirectory(), entry.isSymbolicLink()]

module.exports = {
  parse: texts.map((text) => [text, show(attempt(() => JSON.parse(text)))]),
  parseOther: [JSON.parse(1.5), JSON.parse(null), JSON.parse(['1']), attempt(() => JSON.parse()), attempt(() => JSON.parse({}))],
  parsedKeys: Object.keys(JSON.parse('{"b":1,"a":2,"10":3,"9":4,"b":5}')),
  parsedProto: [JSON.parse('{"__proto__":{"x":1}}').x, Object.keys(JSON.parse('{"__proto__":1}'))],
  parsedIsNew: JSON.parse('[1]') === JSON.parse('[1]'),
  stringify: values.map((v) => attempt(() => JSON.stringify(v))),
  stringifyLines: values.map((v) => attempt(() => JSON.stringify(v, null, 2))),
  stringifySpace: [1, 12, -1, 0, '--', 'more than ten characters', true, NaN, Infinity, -Infinity, undefined].map((space) => JSON.stringify({ a: [1, { b: [] }], c: {} }, null, space)),
  stringifyNoValue: [typeof JSON.stringify(), typeof JSON.stringify(() => 1), JSON.stringify(undefined) === undefined],
  copies: JSON.parse(JSON.stringify({ colors: { a: '#fff', b: [1, 2, { c: null }] }, gone: undefined })),
  json: [typeof JSON, typeof JSON.parse, JSON.nope],
  special: [special.a, special.b[0] === null, special.n === undefined, special.n ?? 'nothing', typeof special.n, show(special.b), special[''].c, Object.keys(special)],
  specialText: [fs.readFileSync(here('special.json'), 'utf8').charCodeAt(0), attempt(() => JSON.parse(fs.readFileSync(here('special.json'), 'utf8')))],

  exists: ['data.json', 'dir', 'dir/', 'nope', 'data.json/', 'data.json/x', '', '.'].map((name) => fs.existsSync(here(name))),
  existsOther: [fs.existsSync(), fs.existsSync(1), fs.existsSync(''), fs.existsSync(null)],
  text: fs.readFileSync(here('data.json'), 'utf8'),
  textAgain: ['utf-8', { encoding: 'utf8' }, { encoding: 'UTF8', flag: 'r' }].map((o) => fs.readFileSync(here('data.json'), o) === fs.readFileSync(here('data.json')).toString()),
  textOf: [String(fs.readFileSync(here('data.json'))), `${fs.readFileSync(here('data.json'))}`, fs.readFileSync(here('data.json')) + ''].map((text) => text.length),
  bytes: [fs.readFileSync(here('data.json')).length, fs.readFileSync(here('data.json'), 'base64'), fs.readFileSync(here('data.json')).toString('base64'), typeof fs.readFileSync(here('data.json'))],
  parsedFile: JSON.parse(fs.readFileSync(here('data.json'))),
  byURL: JSON.parse(fs.readFileSync(url.pathToFileURL(here('data.json')), 'utf8')),
  buffers: ['', 'a', 'é😀'].map((text) => [Buffer.from(text).toString('base64'), Buffer.from(text).length, Buffer.from(text).toString()]),
  noFolder: ['ENOTDIR', 'ENOENT'].includes(attempt(() => fs.readFileSync(here('data.json/x')))[1]), // the second one on Windows
  noFile: [() => fs.readFileSync(here('nope.json')), () => fs.readFileSync(here('dir')), () => fs.readFileSync(), () => fs.readdirSync(here('nope')), () => fs.readdirSync(here('data.json')), () => fs.statSync(here('nope')), () => fs.lstatSync(here('nope'))].map(attempt),
  notOnWindows: ['what?', 'a*b.json', 'line\nbreak'].map((name) => [fs.existsSync(here(name)), fs.statSync(here(name), { throwIfNoEntry: false }), attempt(() => fs.readFileSync(here(name)))[1], attempt(() => fs.readdirSync(here(name)))[1]]), // no file can have this name there
  folder: ['dir', 'node_modules', 'node_modules/@scope/kit/dist'].map((name) => fs.readdirSync(here(name))),
  folderKinds: fs.readdirSync(here('node_modules/@scope/kit'), { withFileTypes: true }).map((entry) => [entry.name, ...kinds(entry)]),
  stats: ['data.json', 'dir'].map((name) => [...kinds(fs.statSync(here(name))), ...kinds(fs.lstatSync(here(name)))]),
  statOr: [fs.statSync(here('nope'), { throwIfNoEntry: false }), fs.statSync(here('dir'), { throwIfNoEntry: false }).isDirectory(), fs.statSync(here('nope'), { throwIfNoEntry: false })?.isFile()],
  fs: [typeof fs, typeof fs.writeFileSync, typeof fs.promises, typeof fs.nope, require('fs') === fs, 'existsSync' in fs],

  paths: paths.map((p) => [p, Object.values(path.parse(p)), path.basename(p), path.basename(p, '.c'), path.extname(p), path.dirname(p), path.normalize(p), path.isAbsolute(p)]),
  relative: [['/a/b', '/a/c/d'], ['/a', '/a'], ['/a/b/c', '/'], ['a', 'b']].map(([from, to]) => path.relative(from, to)),
  pathMistakes: [() => path.basename(), () => path.extname(1), () => path.relative('a'), () => path.parse(null)].map((f) => attempt(f)[0]),
  urls: [url.pathToFileURL('/a b/(c)/[d]/ü#?%.js').href, url.pathToFileURL('/x/').href, String(url.pathToFileURL('/x')), url.fileURLToPath('file:///a%20b/%C3%BC'), url.fileURLToPath(new URL('./a b.js', url.pathToFileURL('/x/y.js')))],
  newURL: ['./x', 'x/y.js', '../z', '.', './', '../../../w', '.x', 'a b(c)'].slice(0, 7).map((ref) => new URL(ref, 'file:///a/(b)/c%20d.js').href),
  addresses: ['/a/b.js', '///a/b.js', '/a b/(c)/[d]/ü😀~+@$&=,;\'!*"<>`{}.js', 'C:/Users/a.js', '/C:/a', '/'].map((path) => new URL('file:' + path).href),
  shims: [
    (() => typeof document === 'undefined' ? new (require('url'.replace('', '')).URL)('file:' + __filename).href : document.currentScript && document.currentScript.src || new URL('main.js', document.baseURI).href)(),
    'u' < typeof document ? new URL(`file:${__filename}`).href : (document.currentScript && document.currentScript.src) || new URL('main.js', document.baseURI).href,
  ].map((href) => [url.fileURLToPath(href) === __filename, require('module').createRequire(href)('./data.json').nested.a.b]),
  urlParts: [new URL('x.js', 'file:///a/b').pathname, new URL('x.js', 'file:///a/b').protocol, `${new URL('x.js', 'file:///a/b')}`],
  noURL: ['http://x.y/z', '/a/b', ''].map((u) => attempt(() => url.fileURLToPath(u))[0]),

  resolve: ['./cjs', './data.json', './dir', './es-module.cjs'].map((name) => inside(require.resolve(name))),
  resolvePaths: [inside(require.resolve('./index', { paths: [here('dir'), __dirname] })), attempt(() => require.resolve('./cjs', { paths: [here('dir')] })), attempt(() => require.resolve('./cjs', { paths: [] }))],
  resolveNode: [require.resolve('fs'), require.resolve('node:path'), require.resolve('path')],
  resolveNothing: ['./nope', 'no-such-package', 'no-such-package/x.json', ''].map((name) => attempt(() => require.resolve(name))),
  require: [typeof require, typeof require.resolve],
  system: [typeof process.platform, process.platform === 'aix', typeof process.arch],
  util: (() => {
    const { deprecate, inherits, promisify, inspect } = require('util')
    const old = deprecate(function (a) { return [this.x, a] }, 'old')
    function Shape() { this.a = 1 }
    function Box() { Shape.call(this) }
    inherits(Box, Shape)
    return [old.call({ x: 1 }, 2), new Box() instanceof Shape, { ...new Box() }, Box.super_ === Shape, Object.keys(Box), typeof promisify(() => {}), typeof inspect]
  })(),
  stack: (() => {
    const before = Error.prepareStackTrace
    const calls = () => { Error.prepareStackTrace = (_, calls) => calls; try { return new Error('x').stack } finally { Error.prepareStackTrace = before } }
    const more = () => calls()
    const found = more()
    return [inside(found[0].getFileName()), inside(found[1].getFileName()), inside(found.slice(1)[0].getFileName()), inside(found.slice(2)[0].getFileName()), typeof found, Error.prepareStackTrace === before]
  })(),
}
