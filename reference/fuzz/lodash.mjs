// Makes calls of the functions of lodash that the reader of configs has in Go,
// with values of all kinds, and chains of them.
import { lines, words } from './random.mjs'

/** What the programs of this kind also start with. note() keeps what a function is called with. */
export const LODASH = `
const users = [{ name: 'ann', age: 3, tags: ['a', 'b'], at: { x: 1 } }, { name: 'bob', age: 1, tags: [], at: { x: 2 } }, { name: 'cy', age: 3, at: null }]
const theme = { colors, spacing: { 1: '1px', '0.5': '.5px', sm: '2px' }, fontSize: ['a', ['b', { lineHeight: 1 }]] }, func = () => 'f', same = { s: [1, { t: 2 }] }
const calls = [], note = (...all) => { if (calls.length < 60) calls.push(all.map((x) => show(x)).join(' ')); return all[0] }
const noted = (x) => show(x) + ' | ' + calls.join('; ')
`

const KEYS = words(`a b c d a b 1 2 0 50 DEFAULT x 'a-b' 'a.b' 'b.c' '' 'a[0]'`)
const SIMPLE = [...words(`0 1 2 3 -1 1.5 -0 NaN 10 Infinity '' 'a' 'b' 'ab' 'a.b' '1' 'x' '-a' true false null undefined`), `'a b'`, `' s '`]
const OTHERS = words(`func /a/g same same.s theme theme.colors theme.spacing users`)
const PATHS = [
  ...words(String.raw`'a' 'a.b' 'a[0]' ['a','b'] ['a'] 'a.b.c' 'b[1].c' '' '.a' 'a..b' 'a["b"]' 0 '0' 1 'a[b]' 'a.0' 'a[-1]' '[0]' '[a]' 'a.' 'a[]'
    null undefined [] 'at.x' 'tags[0]' 'tags.length' 'name' 'a["b\\"c"]' 'a[1.5]' 'a[0][1]' 'length' ['a.b'] ['a',0] 1.5 'a["b.c"].d' 'colors.red.500'`),
  `"a['x y']"`,
]
const FUNCTIONS = lines(`
  (x) => x
  (x, k) => k
  (x, k) => note(k)
  (x, k, all) => note(k, all) && k
  (x) => note(x)
  (x) => !x
  (x) => typeof x
  (x) => [x, [x]]
  (x, k) => ({ [k]: x })
  (x, k) => [k, x]
  (x, k) => k + '-x'
  (x, k) => k !== 'b' && k !== 1
  (x) => x > 1
  (x) => { if (x === 2) return false }
  () => false
  () => undefined
  function (x) { return x }
`).concat(words(`undefined null 'a' 'name' 'at.x' 'tags' 'tags[0]' 0 1 'length' 'age' 'a.b' _.identity _.isString _.isNil _.castArray _.isEmpty
  _.noop _.constant(3) _.every _.some _.range _.uniq _.trim _.merge _.assign _.chunk _.take _.dropRight _.slice _.split _.words _.repeat
  _.parseInt _.sortBy _.max _.sum _.size _.initial _.toString _.invert _.clone _.negate(_.isNil) _.property('a')`),
  lines(`
  { a: 1 }
  { name: 'ann' }
  { at: { x: 1 } }
  { tags: ['b'] }
  { a: undefined, b: 'a' }
  {}
  ['a', 1]
  ['at.x', 2]
  ['name', 'bob']
  []
`))
const MERGERS = lines(`
  (o, s) => Array.isArray(o) ? o.concat(s) : undefined
  (o, s, k) => note(o, s, k) && undefined
  (o, s) => s === undefined ? null : undefined
  (o, s, k, to, from) => { note(k, to, from); return k === 'a' ? 1 : undefined }
  (o) => o
  undefined
`)
const REDUCERS = lines(`
  (a, x) => a + String(typeof x)
  (a, x, k) => note(a, x, k) && a
  (a, x) => [a, x]
  (a, x, k, all) => note(k, all) && k
`).concat(words('_.merge _.assign _.defaults _.identity undefined'))
const FILLERS = lines(`
  (r, x) => { r.push(x) }
  (r, x, k) => { r[k + 'x'] = x }
  (r, x, k) => { r[x] = note(k); return x !== 2 }
  (r, x, k, all) => { r[k] = typeof all }
`)
const COUNTS = words(`0 1 2 3 -1 1.5 '2' NaN null undefined 10 Infinity`)
const NUMBERS = words(`0 1 2 3 -1 -2.5 1.005 4.35 1234.5678 -0 NaN Infinity 1e21 1e-7 '4.5' '' ' 7 ' 'x' null undefined true 0.1 99.995`)
const TEXTS = [...words(`foo Bar XML 2 2nd 3RD 11th 1ST 4 10px - _ . -- aB ABc b2b H1 1a A1b2 : / ( ) # " fooBar space-x text-red-500 HTMLElement2 @media`),
  ' ', '  ', "don't", "'", 'Hello World']

export function lodash(r) {
  const { pick, chance } = r
  const several = (max, make) => r.list(0, max, make).join(', ')
  const any = (d = 2) => (d <= 0 || chance(0.35) ? pick(chance(0.07) ? OTHERS : SIMPLE) : chance(0.5) ? object(d) : list(d))
  const object = (d = 2) => `{ ${several(4, () => `${pick(KEYS)}: ${any(d - 1)}`)} }`
  const list = (d = 2) => `[${several(4, () => any(d - 1))}]`
  const simple = () => pick(SIMPLE)
  const flat = () => (chance(0.9) ? `[${several(5, simple)}]` : list())
  const all = (d = 2) => pick([object, object, list, list, list, () => pick(words('users theme theme.colors theme.spacing theme.colors.red same null undefined 5'))])(d)
  const f = () => pick(FUNCTIONS)
  const path = () => pick(PATHS)
  const count = () => pick(COUNTS)
  const number = () => pick(NUMBERS)
  const letters = () => pick(words(`'' 'ab' 'ab1' 'a.b' 'aab'`))
  const text = () => `'${r.list(0, 6, () => pick(TEXTS)).join(chance(0.3) ? pick(['', ' ', '-']) : '').replace(/[\\']/g, '\\$&')}'`

  // Each group is the names of functions, and what they are called with
  const call = (names, ...args) => () => `_.${pick(words(names))}(${args.map((arg) => arg()).join(', ')})`
  const changed = (names, ...args) => () => `((a, b, c) => [_.${pick(words(names))}(a, b, c), a, b, c])(${args.map((arg) => arg()).join(', ')})`
  const calls = [
    changed('assign defaults defaultsDeep merge', object, object, () => pick([object, list, () => 'undefined'])()),
    changed('merge defaultsDeep', all, all, all),
    changed('mergeWith', object, any, () => pick(MERGERS)),
    changed('set', () => all(3), path, simple),
    call('filter reject flatMap map groupBy keyBy mapKeys mapValues omitBy pickBy partition uniqBy each forEach every some find', all, f),
    call('filter reject flatMap map groupBy keyBy mapKeys mapValues omitBy pickBy partition uniqBy each forEach every some find', all, f),
    call('compact flatten tail uniq first head last fromPairs', flat),
    call('difference union intersection without zipObject', flat, flat),
    call('entries keys toPairs values isEmpty isPlainObject isObject isObjectLike isNil isNumber isInteger isFinite isNaN isArray isString isFunction isRegExp', any),
    call('omit pick', () => all(3), path, () => pick([path, () => `[${path()}, ${path()}]`])()),
    call('get', () => all(3), path, simple),
    call('has', () => all(3), path),
    call('camelCase kebabCase lowerCase snakeCase startCase upperCase capitalize lowerFirst upperFirst trim', text),
    call('camelCase kebabCase lowerCase snakeCase startCase upperCase capitalize lowerFirst upperFirst trim', text),
    call('includes defaultTo join castArray', flat, simple),
    call('toPath', path),
    call('fromPairs', () => `[${several(4, () => `[${any(1)}, ${any(1)}]`)}]`),
    call('range', () => several(3, () => pick(words(`0 1 2 5 -3 1.5 0.1 -1 3 10 '4' null undefined`)))),
    call('times', () => pick(words(`0 1 3 -1 2.7 '2' NaN undefined`)), f),
    call('reduce', all, () => pick(REDUCERS), () => pick(words(`{} [] '' undefined`))),
    call('tap thru', any, () => '(x) => note(x, x && x.a)'),
    changed('extend assignIn', object, object, object),
    call('chunk drop dropRight take takeRight nth repeat', flat, count),
    call('slice', flat, count, count),
    call('dropWhile dropRightWhile takeWhile takeRightWhile findIndex findLastIndex sortedUniqBy maxBy minBy sumBy meanBy', list, f),
    call('findLast findKey forOwn forIn eachRight forEachRight countBy sortBy flatMapDeep', all, f),
    call('each filter map flatMap reduce some find keyBy groupBy mapValues transform toArray size values toPairs', letters, f),
    call('sortBy', all, f, f),
    call('orderBy', all, () => `[${f()}, ${f()}]`, () => pick(words(`undefined 'desc' ['asc','desc'] ['desc'] [] true`))),
    call('reduceRight', all, () => pick(REDUCERS), () => pick(words(`{} [] '' undefined`))),
    call('transform', all, () => pick(FILLERS), () => pick(words(`{} [] undefined null`))),
    call('concat zip zipWith', () => pick([list, flat, simple])(), flat, () => pick([list, simple, () => '(a, b) => note(a, b)'])()),
    call('unzip', () => `[${several(3, flat)}]`),
    call('flattenDepth', () => list(3), count),
    call('flatMapDepth', list, f, count),
    call('initial sortedUniq max min sum mean toArray size invert', flat),
    call('invert size toArray clone isArrayLike isArrayLikeObject isError isDate isMap isSet isSymbol isArguments isLength isSafeInteger toString', any),
    call('indexOf', flat, simple),
    call('isEqual isMatch', any, any),
    () => {
      const value = any(3), other = value.replace(chance(0.5) ? /\b1\b/ : /'a'/, simple)
      return `[_.isEqual(${value}, ${value}), _.isEqual(${value}, ${other}), _.isMatch(${other}, ${value}), _.isMatch(${value}, _.pick(${other}, 'a', 'b'))]`
    },
    call('hasIn', () => all(3), path),
    call('add subtract multiply divide eq gt gte lt lte inRange', number, number),
    call('clamp inRange', number, number, number),
    call('ceil floor round', number, () => pick(words('undefined 0 1 2 3 -1 -2 2.5 20 300 null'))),
    call('toNumber toInteger toFinite toString', number),
    call('pad padEnd padStart', text, count, () => pick([`undefined`, `'-'`, `'ab'`, `''`, '0', 'null'])),
    call('trim trimEnd trimStart', text, () => pick([`undefined`, `' '`, `'-_ '`, `'ab'`, `''`, 'null'])),
    call('toLower toUpper words escapeRegExp toString', text),
    call('split', text, () => pick([`' '`, `'-'`, `''`, '/[a-c]/', 'undefined', 'null', '1']), () => pick(['undefined', '2', '0'])),
    call('replace', text, () => pick([`'a'`, '/[a-z]+/', '/o/g', '1']), () => pick([`'x'`, `'<$&>'`, '(x) => note(x)', 'undefined'])),
    call('words', text, () => pick(['/[a-z]+/g', '/x(y)?/', `'a'`, 'undefined'])),
    call('repeat parseInt', text, count),
    () => `_.${pick(words('flow flowRight'))}(${f()}, [${f()}, ${pick(words('note _.castArray _.identity _.size'))}])(${any()}, ${any()})`,
    () => `((g) => [g(${any()}, 1), g(${any()}), g(${simple()}), g(1)])(_.${pick([
      `iteratee(${f()})`, `matches(${object(1)})`, `matchesProperty(${path()}, ${any(1)})`, `property(${path()})`, `propertyOf(${object()})`, `negate(${f()})`,
      'once(note)', 'memoize(note)', 'memoize(note, (x, y) => y)'])})`,
    () => `_.over(${f()}, [${f()}])(${any()}, ${any()})`,
    () => `((a) => { const b = _.cloneDeep(a); if (_.isObject(b)) b.z = 1; return [a, b, a === b] })(${any(3)})`,
    () => {
      const steps = r.list(0, 4, () => pick([
        `${pick(words('map filter flatMap mapValues mapKeys reject sortBy'))}(${f()})`, `${pick(words('fromPairs toPairs keys values uniq castArray flatten compact chain sortedUniq toArray invert sort'))}()`,
        `${pick(words('merge assign defaults'))}(${object(1)})`, `${pick(words('omit pick'))}(${path()})`, `thru(${pick(words('note _.castArray _.identity _.keys'))})`,
      ]))
      const last = pick(['value()', 'value()', 'value()', `forEach(${f()})`, 'reduce(_.assign, {})', 'isEmpty()', `some(${f()})`, `get(${path()})`, `join('-')`, 'size()', 'max()', `split('-').value()`])
      const chain = chance(0.4)
      return `${chain ? '_.chain' : '_'}(${all()}).${[...steps, last].join('.')}${chain && last !== 'value()' ? '.value()' : ''}`
    },
  ]
  return pick(calls)()
}
