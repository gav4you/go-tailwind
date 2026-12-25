// What plugins and configs do with lodash 4, whose functions the reader has in Go, and with
// the package debug. One property per case, as in values.ts. Random calls of lodash are in
// ../random/programs.json.gz.
const _ = require('lodash')
const merge = require('lodash/merge'), get = require('lodash/get.js')
const mergePackage = require('lodash.merge'), kebabPackage = require('lodash.kebabcase')
const createDebug = require('debug'), debug = createDebug('config')
const colors = { red: { 50: '#fee', 500: '#f00', DEFAULT: 'red' }, blue: '#00f', none: null }
const users = [{ name: 'ann', age: 3, at: { x: 1 } }, { name: 'bob', age: 1, at: { x: 2 } }, { name: 'cy', age: 3, at: null }]
const shared = { list: [1, { two: 2 }] }, fn = () => 'called', pattern = /x/g
const logged = (f) => { const log = []; const end = f((...all) => { log.push(JSON.stringify(all)); return all[0] }); return [log, end] }
const caught = (f) => { try { return f() } catch { return 'caught' } }
const args = function () { return arguments }

module.exports = {
  loaded: [_, merge, get, mergePackage, kebabPackage, _.merge, _._].map((f) => typeof f).concat(_._ === _, _.VERSION.split('.')[0], 'chunk' in _),

  merged: merge({ a: [1, 2, 3], b: { c: 1 }, d: 'text', e: { f: 1 }, g: { h: 1 } }, { a: [4], b: { d: 2 }, d: { x: 1 }, e: null, g: undefined }, { a: { 1: 'x' } }),
  mergedLists: [merge([1, 2], { 0: 5 }), merge({ a: { b: 1 } }, { a: [4, 5] })],
  mergedParts: ((r) => [r.x === shared, r.x.list === shared.list, r.x === r.y, r.fn === fn, r.pattern === pattern])(merge({}, { x: shared, y: shared, fn, pattern })),
  mergedCircle: ((a) => { a.self = a; const r = mergePackage({}, a); return [r.self === r, r.self.self === r.self, r.b] })({ b: 1 }),
  mergedInto: ((a) => [merge(a, { b: 1 }) === a, a, merge(null, { a: 1 }), merge(undefined, null, { b: 2 }), merge()])({}),
  mergedIntoFunction: [merge({ a: fn }, { a: { b: 1 } }), _.defaultsDeep({ a: { b: 1 } }, { a: fn }), typeof merge({ a: { b: 1 } }, { a: fn }).a],
  mergedKeys: Object.keys(merge({ b: 1, 2: 1 }, { a: 1, 1: 1, none: undefined })),
  mergedWith: _.mergeWith({ a: [1], b: { c: [2] }, d: 1 }, { a: [3], b: { c: [4] }, d: 2 }, (o, s, key) => (Array.isArray(o) ? o.concat(s) : key === 'd' ? [o, s] : undefined)),
  mergedByReduce: [_.reduce([{ a: 1 }, { b: 2 }], _.merge, {}), [{ a: 1 }, { b: 2 }].reduce(_.assign, {})],
  mergedAsked: logged((log) => _.mergeWith({ a: { b: 1 } }, { a: { b: 2, c: [3] } }, (o, s, key) => { log(o, s, key) })),
  defaults: [_.defaults({ a: undefined, b: null }, { a: 1, b: 2 }, { a: 3, c: 4 }), _.defaultsDeep({ a: { b: 2 }, l: [1] }, { a: { b: 1, c: 3 }, l: [2, 3] }), _.assign({ a: 1 }, { a: 2 }, null, { b: 3 })],

  chain: _(colors).pickBy(_.isString).map((color, name) => [`.${name}`, { color }]).fromPairs().value(),
  chainOfTexts: _(['b', 'a', 'b']).uniq().map(_.upperCase).join('-'),
  chainToTheEnd: _.chain(users).map('name').join(' ').upperFirst().value(),
  chainLater: logged((log) => { const w = _([1, 2]).map((x) => log(x) * 2); log('not yet'); return [w.value(), w.filter((x) => x > 2).value(), _(w) === w] }),
  chainInJSON: JSON.stringify({ a: _([1, 2]).map(String) }),

  goneThrough: logged((log) => [_.map({ a: 1, b: 2 }, log), _.map(['a'], log), _.mapValues({ a: 1 }, log), _.pickBy({ a: 1, b: 0 }, log), _.groupBy([1.2, 1.5, 2], (...all) => Math.floor(log(...all)))]),
  stopped: logged((log) => _.forEach([1, 2, 3], (x) => log(x) !== 2)),
  shorthands: [_.map(users, 'at.x'), _.map([[1, 2], [3]], 0), _.keyBy(users, 'name'), _.filter(users, 'at'), _.find(users, 'at.x').name, _.partition(users, 'at').map((l) => l.length), _.some(users, 'nope')],
  asCallbacks: [_.map([[1, 1], [2]], _.uniq), _.map([1, 2, 3], _.range), ['a b', 'cD'].map(_.camelCase), _.map([' a ', 'b '], _.trim), _.map([[1, [2]]], _.flatten)],
  lists: [_.flatten([1, [2, [3]]]), _.flattenDeep([1, [2, [3, [4]]]]), _.compact([0, 1, '', NaN, 'a']), _.castArray(), _.castArray(null), _.castArray([1]), _.tail([1, 2]), _.last([1, 2]), _.head([])],
  sets: [_.uniq([-0, 0, NaN, NaN, '0', shared, shared]).length, _.union([2], [1, 2]), _.intersection([2, 1, 2], [2, 3]), _.difference([2, 1, 3], [2], [3]), _.without([1, 2, 1], 1), _.uniqBy([2.1, 1.2, 2.3], Math.floor)],
  pairs: [_.toPairs({ b: 1, a: 2 }), _.entries([5]), _.fromPairs([['a', 1], ['b', 2]]), _.zipObject(['a.b', 'c'], [1, 2, 3]), _.keys([5, 6]), _.values({ b: 1, 1: 2 }), _.mapKeys(colors, (v, k) => `${k}-x`)],
  picked: [_.pick(colors, ['blue', 'red.DEFAULT', 'none', 'nope']), _.pick(colors, 'red', ['blue']), _.omit(colors, ['red', 'none']), _.omit(colors, 'none', 'blue'), _.omitBy(colors, _.isObject)],
  numbers: [_.range(4), _.range(1, 5, 2), _.range(-3), _.range(0, 1, 0.25), _.range(1, 4, 0), _.range(5, 1), _.times(3, (i) => i * i), _.times(2)],
  paths: ['a[0].b', ['a', 0, 'b'], 'a.0.b', 'a[0]["b"]', 'a.b', 'x.y', '', 'a[1].b'].map((path) => _.get({ a: [{ b: 1 }], 'x.y': 2, x: { y: 3 } }, path, 'none')),
  pathsOfNothing: [_.get(null, 'a', 1), _.get({ a: null }, 'a', 1), _.get({ a: undefined }, 'a', 1), _.get('text', 'length'), _.has({ a: { b: undefined } }, 'a.b'), _.has({ a: 1 }, 'a.b'), _.has([1], 0), _.has({}, 'toString')],
  names: ['a[0].b["c.d"]', '.a', 'a..b', "['x y']", '', 'a[-1]', 'a[b]', ['a.b', 0]].map((path) => _.toPath(path)),
  put: [_.set({}, 'a[0].b', 1), _.set({ a: 1 }, 'a.b', 2), _.set([0], '[1]', 'x'), _.set({}, ['a', 'b.c'], 3), _.set(null, 'a', 1)],

  words: ['fooBar', '--foo-bar--', 'Foo Bar', '__FOO_BAR__', 'fooBar2xl', '2ndXML3', "don't stop", 'text-red-500', ''].map((s) => [_.camelCase(s), _.kebabCase(s), _.snakeCase(s), _.startCase(s), _.lowerCase(s), _.upperCase(s), kebabPackage(s)]),
  letters: [_.capitalize('FRED x'), _.upperFirst('fred X'), _.lowerFirst('FRED'), _.trim('\u00a0 a b \ufeff'), _.startsWith('abc', 'ab'), _.endsWith('abc', 'ab'), _.kebabCase(null), _.kebabCase(12.5)],
  kinds: [[], {}, fn, null, undefined, NaN, 5, 1.5, 'a', '', pattern, new Map(), Object.create(null), args()].map((v) =>
    ['isArray', 'isBoolean', 'isEmpty', 'isFinite', 'isFunction', 'isInteger', 'isNaN', 'isNil', 'isNull', 'isNumber', 'isObject', 'isObjectLike', 'isPlainObject', 'isRegExp', 'isString', 'isUndefined'].filter((is) => _[is](v)).join(' ')),
  cloned: ((r) => [r, r.shared === shared, r.shared === r.again, r.fn === fn])(_.cloneDeep({ shared, again: shared, fn, m: [1, [2]] })),
  others: [_.defaultTo(NaN, 1), _.defaultTo(0, 1), _.includes([1, NaN], NaN), _.includes('abc', 'bc'), _.includes({ a: 1 }, 1), _.join(['a', null, 'b'], '~'), _.over(Math.max, [Math.min])(1, 3), _.constant(1)(), _.identity(2, 3), _.noop(1), _.thru(1, (x) => x + 1), _.tap([1], (l) => { l.push(2) })],
  mistakes: [caught(() => _.fromPairs([null])), caught(() => _.map([1], (x) => x.y.z)), caught(() => _.keyBy([Object.create(null)], _.identity))],

  debug: [debug('a message', 1), createDebug.debug('a').extend('b')('%o', {}), createDebug.default === createDebug, createDebug.__esModule, typeof debug, Object.getOwnPropertyNames(createDebug)],
}
