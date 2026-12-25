// Makes functions that use JavaScript's own functions as values, as the parts
// that many packages share do: they take them from a prototype, call them for
// another this, bind them, and ask for their names and texts. Then what goes
// with it: a Proxy around values of all kinds, regular expressions that go on
// where they were, JSON with a function that changes values, and templates
// with a function before them.
import { words } from './random.mjs'

/** What the programs of this kind also start with: a function that makes one with this as its first parameter, and tags. */
export const LIBRARY = `
const free = Function.prototype.bind.bind(Function.prototype.call)
const raw = (s, ...v) => [s, s.raw, v], keep = (s) => s
`

const LISTS = words(`concat slice join map filter forEach reduce reduceRight indexOf lastIndexOf includes some every find findIndex flat flatMap
  keys entries values at fill reverse sort push pop shift unshift splice toString`)
const TEXTS = words('slice split replace replaceAll toUpperCase toLowerCase trim trimStart trimLeft indexOf charAt padStart padEnd concat startsWith includes at repeat match search substring')
const OBJECTS = words('hasOwnProperty toString valueOf propertyIsEnumerable isPrototypeOf')
const FUNCTIONS = words('call apply bind toString')
const STATIC = words(`Object.keys Object.values Object.entries Object.assign Object.create Object.freeze Object.is Object.fromEntries Array.from Array.of Array.isArray
  Math.max Math.min Math.round Math.abs JSON.stringify String Number Boolean Object Array parseInt parseFloat isNaN String.fromCharCode Reflect.get Reflect.has
  Reflect.ownKeys Number.isInteger encodeURIComponent Symbol.for Error RegExp Map Set`)
const HOSTS = words('Object Array String Number Function Math JSON Reflect Symbol RegExp Map Set Promise Error')
const PROTOTYPES = words('Object Array String Number Function RegExp Map Set Error Boolean').map((h) => h + '.prototype')
const NAMES = words('length name prototype constructor toString map call from keys max parse PI get size has iterator exec trim toFixed message x')
const KEYS = words('a b c 0 1 length x name')

export function library(r) {
  const { pick, chance, upTo } = r
  const one = (...makes) => pick(makes)()
  const key = () => pick(KEYS)
  const value = () => pick(words(`1 2 0 -1 2.5 'x' '' 'b' '1' true null undefined [1] {} l o`))
  const self = () => pick(['o', 'l', 'null', 'undefined'])
  const args = (max = 2) => r.list(0, max, value)
  const at = (x, k) => (/^\d/.test(k) ? `${x}[${k}]` : `${x}.${k}`)
  const several = (min, max, make) => r.list(min, max, make).join(' ')
  const attempt = (code) => `attempt(log, () => ${code});`

  /** A function that takes any arguments. */
  const action = () => pick(['(x) => x', '(x, i) => i', '(x) => typeof x', '(x) => x > 1', '(a, b) => a + b', 'String', 'function () { return typeof this }', '(...all) => all.length'])

  /** One of JavaScript's own functions, with values that it is made for. */
  function own() {
    return one(
      () => {
        const name = pick(LISTS)
        const given = { concat: () => args(), join: () => [pick([`'-'`, 'undefined', '1'])], slice: () => [upTo(2)], at: () => [upTo(2) - 1], fill: () => [value(), '1'], push: () => args(), unshift: () => args(), splice: () => [upTo(2), upTo(2), ...args()] }[name]
        const plain = words('keys entries values reverse sort pop shift flat toString').includes(name)
        const search = words('indexOf lastIndexOf includes').includes(name)
        const reduces = name.startsWith('reduce')
        const by = given ? given() : plain ? [] : search ? [value()] : reduces ? [pick(['(a, b) => a + b', '(a, b, i) => [a, i]']), `''`] : [action()]
        return { f: pick([`Array.prototype.${name}`, `[].${name}`]), self: pick(['l', 'l', '[3, 1, 2]', '[[1], [2, 3]]']), given: by }
      },
      () => {
        const name = pick(TEXTS)
        const by = words('toUpperCase toLowerCase trim trimStart trimLeft').includes(name) ? [] : words('split search match indexOf startsWith includes concat').includes(name) ? [pick([`'b'`, `'-'`, `''`])] : name.startsWith('replace') ? [`'b'`, pick([`'$&$&'`, '(x) => x + x'])] : name.startsWith('pad') ? [`${upTo(6)}`, `'xy'`] : [`${upTo(3)}`]
        return { f: pick([`String.prototype.${name}`, `''.${name}`]), self: pick([`'ab-b'`, `' Ab '`, `'é😀b'`]), given: by }
      },
      () => {
        const name = pick(OBJECTS)
        const of = { __proto__: null, toString: 'o l f s m r 5 true null', valueOf: 'o l f s m r', isPrototypeOf: 'o l s r 5 null Array.prototype Object.prototype' }[name] ?? 'o l f'
        return { f: pick([`Object.prototype.${name}`, `({}).${name}`]), self: pick(words(of)), given: name === 'isPrototypeOf' ? [pick(['o', 'l'])] : /^has|^prop/.test(name) ? [`'${key()}'`] : [] }
      },
      () => {
        const name = pick(FUNCTIONS), of = pick(['f', 'Math.max', '(x) => [x]', '[].slice', 'String'])
        const by = of === '[].slice' ? 'l' : self()
        return { f: pick([`Function.prototype.${name}`, `f.${name}`]), self: of, given: name === 'toString' ? [] : name === 'apply' ? [by, `[${args()}]`] : [by, ...args()] }
      },
      () => {
        const f = pick(STATIC)
        const by = /^Object\.(keys|values|entries|freeze)$|^Reflect.ownKeys/.test(f) ? [pick(['o', 'l', `{ ${key()}: 1 }`])] : /^Object(\.create)?$/.test(f) ? [pick(['o', 'null', '{}'])] : f === 'Object.assign' ? ['{}', 'o', pick(['l', 'null', '{ z: 1 }'])] : /Entries|^Map$/.test(f) ? [`[['a', 1], ['b', 2]]`] : /^Reflect/.test(f) ? ['o', `'${key()}'`] : f === 'Symbol.for' ? [`'a'`] : f === 'Error' ? [`'m'`] : f === 'RegExp' ? [`'a+'`, `'g'`] : f === 'Set' || f === 'Array.from' ? [pick(['l', `'aab'`])] : r.list(1, 3, value)
        return { f, self: pick(['null', 'undefined', 'o']), given: by }
      },
    )
  }

  /** What can be asked about a function, or done with it. */
  function functions() {
    const { f, self, given } = own(), other = own()
    const list = (...all) => all.flat().join(', ')
    const calls = [
      () => `${f}.call(${list(self, given)})`,
      () => `${f}.apply(${self}, [${given}])`,
      () => `${f}.apply(${self}, ${pick(['l', `(function () { return arguments })(${given})`, 'undefined', '{ length: 1, 0: 2 }'])})`,
      () => `${f}.bind(${list(self, given.slice(0, 1))})(${given.slice(1)})`,
      () => `Reflect.apply(${f}, ${self}, [${given}])`,
      () => `free(${f})(${list(self, given)})`,
      () => `Function.prototype.call.call(${list(f, self, given)})`,
      () => `Function.prototype.apply.call(${f}, ${self}, [${given}])`,
      () => `[${self}, ${value()}].map(${f}.bind(${self}))`,
      () => `${f}.call(${list(chance(0.8) ? self : pick(['null', 'undefined', 'l']), args())})`,
    ]
    return one(
      ...calls,
      ...calls,
      () => `${f}.name`,
      () => `${f}.length`,
      () => pick([`String(${f})`, `${f} + ''`, `Function.prototype.toString.call(${f})`]),
      () => `${f} === ${chance(0.5) ? f : other.f}`,
      () => `[typeof ${f}, ${f}.prototype === undefined, ${f} instanceof Function]`,
      () => `[${f}.bind(null${args().map((x) => ', ' + x).join('')}).length, ${f}.bind(null).name]`,
      () => `new Set([${f}, ${other.f}, ${f}]).size`,
    )
  }

  /** What JavaScript's own objects have. */
  function hosts() {
    const h = pick(chance(0.5) ? HOSTS : PROTOTYPES), n = pick(NAMES)
    return one(
      () => `describe(${h}, '${n}')`,
      () => `['${n}' in ${h}, Object.hasOwn(${h}, '${n}'), ${h}.propertyIsEnumerable('${n}')]`,
      () => `typeof ${h}.${n}`,
      () => `Object.prototype.toString.call(${h})`,
      () => `[Object.keys(${h}), { ...${h} }]`,
      () => `[Object.prototype, Function.prototype, Array.prototype, null].indexOf(Object.getPrototypeOf(${h}))`,
      () => `Object.getPrototypeOf(${pick([value(), 'm', 's', 'r', 'f'])}) === ${pick(PROTOTYPES)}`,
      () => `${pick([value(), 'm', 's', 'r', 'f'])}.constructor === ${pick(HOSTS)}`,
      () => `Symbol.iterator in ${h}`,
    )
  }

  /** Something done with b, which is a bound function. */
  function bound() {
    return one(
      () => `b(${args()})`,
      () => `b.call(${[self(), ...args()]})`,
      () => `new b(${args()})`,
      () => `new b(${args()}) instanceof ${pick(['b', 'F'])}`,
      () => `[b.name, b.length, 'prototype' in b, typeof b]`,
      () => `(b.${pick(['x', 'a', 'default'])} = ${value()})`,
      () => `Object.assign(b, { a: ${value()}, b: 1 }) === b`,
      () => `[Object.keys(b), { ...b }, 'a' in b, b.a, b.x]`,
      () => `describe(b, '${pick(['a', 'x', 'length', 'prototype'])}')`,
      () => `b.bind(${[self(), ...args()]})(${args()})`,
      () => `String(b)`,
      () => `delete b.a`,
      () => `Reflect.construct(b, [${args()}])`,
      () => `l.map(b)`,
    )
  }

  /** The object with the functions of a Proxy, which write down that they are called. */
  function handler(isFunction) {
    const seen = (what, k = '') => `log('${what}'${k && ` + ' ' + String(${k})`}); `
    const parts = [
      () => `get(t, k, me) { ${seen('get', 'k')}return ${pick(['Reflect.get(t, k, me)', 'Reflect.get(t, k)', 't[k]', 't[k]', `k in t ? t[k] : 'none'`, `typeof k === 'string' && !(k in t) ? k + '!' : t[k]`])} }`,
      () => `set(t, k, x, me) { ${seen('set', 'k')}${pick(['return Reflect.set(t, k, x, me)', 'return Reflect.set(t, k, x)', 't[k] = x; return true', 't[k] = [x]; return 1', 'return false'])} }`,
      () => `has(t, k) { ${seen('has', 'k')}return ${pick(['k in t', 'k in t', 'Reflect.has(t, k)', `k === 'x' || k in t`])} }`,
      () => `deleteProperty(t, k) { ${seen('delete', 'k')}return ${pick(['delete t[k]', 'Reflect.deleteProperty(t, k)', 'false'])} }`,
    ]
    if (isFunction) {
      const known = parts.splice(1)
      parts.push(
        () => `apply(t, self, all) { ${seen('apply')}return ${pick(['t(...all)', 'Reflect.apply(t, self, all)', '[typeof self, all]', 't.apply(self, all)'])} }`,
        () => `construct(t, all, by) { ${seen('new')}return ${pick(['new t(...all)', 'Reflect.construct(t, all)', '{ all }', 'Reflect.construct(t, all, by)'])} }`,
        pick(known),
      )
    }
    return `{ ${r.list(0, 3, () => pick(parts)()).join(', ')} }`
  }

  /** Something done with p, which is a Proxy for an object, a list or a function. */
  function proxies(kind) {
    const k = kind === 'l' ? pick(words('0 1 2 3 length x')) : kind === 'f' ? pick(words('a b c x y')) : key(), x = at('p', k)
    const makes = [
      () => x,
      () => x,
      () => `(${x} = ${value()})`,
      () => `(${x} ${pick(words('+= ??= ||= &&= -='))} ${value()})`,
      () => `${x}${pick(['++', '--'])}`,
      () => `'${k}' in p`,
      () => `delete ${x}`,
      () => `[typeof p, Array.isArray(p), !p, p === p]`,
      () => `Reflect.get(p, '${k}', ${pick(['p', 'o', '{ a: 9 }'])})`,
      () => `Reflect.set(p, '${k}', ${value()})`,
      () => `[Reflect.has(p, '${k}'), Reflect.deleteProperty(p, '${k}')]`,
      () => `Object.assign(p, { a: ${value()}, b: 2 }) === p`,
      () => `p?.${pick(['a', 'x', 'y'])}?.${pick(['a', 'length'])}`,
      () => `(({ a, x = 5 }) => [a, x])(p)`,
    ]
    if (kind === 'f') makes.push(...[() => `p(${args()})`, () => `new p(${args()})`, () => `p.call(${[self(), ...args()]})`, () => `p.apply(o, [${args()}])`, () => `l.map(p)`].flatMap((x) => [x, x]))
    else makes.push(() => 'Object.keys(p)', () => 'JSON.stringify(p)', () => '({ ...p })', () => 'Object.entries(p)', () => 'Object.assign({}, p)', () => `(({ a, ...rest }) => [a, rest])(p)`, () => 'visits(p)')
    if (kind === 'l') makes.push(() => `[p.length, p[0], p[p.length - 1]]`)
    return pick(makes)()
  }

  /** Something done with r, a regular expression that knows where to go on, and with a text. */
  function searches() {
    return one(
      () => 'r.exec(t)',
      () => 'r.exec(t)?.index',
      () => 'r.test(t)',
      () => 'r.test(t)',
      () => `(r.lastIndex = ${pick(words('0 1 2 5 99 r.lastIndex+1'))})`,
      () => `t.${pick([`replace(r, '-')`, 'match(r)', 'search(r)', 'split(r)', `replace(r, (x, i) => x + r.lastIndex)`])}`,
      () => (chance(0.7) ? '[...t.matchAll(r)].map((x) => [x[0], x.index, r.lastIndex])' : `t.replaceAll(r, '$&$&')`),
      () => `((m, all) => { while ((m = r.exec(t)) && all.push(m[0] + m.index + r.lastIndex) < 9) if (!m[0]) r.lastIndex++; return all })(null, [])`,
      () => `[Object.keys(r), describe(r, 'lastIndex'), r.flags, r.source]`,
    )
  }

  /** JSON with a function or a list that chooses and changes values. */
  function json() {
    const data = pick([`{ a: 1, b: [2, { c: 'x', a: null }], 1: true }`, 'o', '[1, [2, 3], { b: undefined }]', '{ a: { a: { a: 1 } } }', `{ toJSON(k) { return [k, 1] } }`, 'l', 'm'])
    // What a function gives is asked again for each value in it, so it may only give an object where that ends
    const simple = () => pick([`'x'`, 'null', 'true', 'k', 'undefined', 'typeof v', 'String(v)', 'this[k] === v'])
    const changed = () => pick([simple, simple, () => '{ k, v }', () => '{ k: [v] }', () => 'v'])()
    const change = () => `function (k, v) { ${chance(0.5) ? `log([k, typeof v, Object.keys(this)]); ` : ''}return ${pick([() => `k === '${key()}' ? ${changed()}`, () => `typeof v === 'number' ? ${simple()}`, () => `Array.isArray(this) ? ${simple()}`, () => `k ? ${simple()}`, () => `typeof v === 'number' ? v + 1`])()} : v }`
    return one(
      () => `JSON.stringify(${data}, ${change()}${pick(['', ', 1', `, '-'`])})`,
      () => `JSON.stringify(${data}, ${change()})`,
      () => `JSON.stringify(${data}, [${r.list(0, 3, () => (chance(0.8) ? `'${key()}'` : value()))}]${pick(['', ', 2'])})`,
      () => `JSON.parse('${pick(['{"a":1,"b":[2,{"c":"x","a":null}]}', '[1,[2,3],{"b":0}]', '{"a":{"a":{"a":1}}}', '5'])}', ${change()})`,
    )
  }

  /** Templates with a function before them. */
  function templates() {
    const part = () => pick(['', 'a', ' ', '\\n', '\\\\', '\\x41', '\\u{1F600}', '\\$', '\\`', '$', '{', 'é', '\\q', '\\u', '\\0'])
    const template = () => '`' + part() + several(0, 2, () => '${' + value() + '}' + part()).replaceAll('} $', '}$') + '`'
    return one(
      () => `raw${template()}`,
      () => `String.raw${template()}`,
      () => `String.raw({ raw: ${pick(['l', `'abc'`, `['a', 'b']`, '[]'])} }, ${args(3)})`,
      () => `((f) => [f() === f(), Object.isFrozen(f()), Object.keys(f().raw)])(() => keep${template()})`,
      () => `o.tag${template()}`,
    )
  }

  const start = `const l = [3, 'b', 1], o = { a: 1, b: 'x', get c() { return this.a }, tag(s, ...v) { return [this === o, s.length, v] } }, s = new Set(l), m = new Map([['a', 1]]);
function f(x, y) { return [typeof this, x, y, arguments.length] }`
  const kind = pick(['l', 'o', 'f', 'f'])
  const parts = r.choose([
    [40, () => several(3, 8, () => attempt(chance(0.75) ? functions() : hosts()))],
    [15, () => `function F(x) { this.x = x; this.n = arguments.length } const b = ${pick(['F', 'F', 'f', 'Math.max', '((x, y) => [x, y])', 'class { constructor(...a) { this.a = a } }'])}.bind(${[pick(['o', 'null', '1']), ...args(1)]}); ${several(3, 8, () => attempt(bound()))}`],
    [30, () => `const p = new Proxy(${{ l: 'l', o: pick(['o', `{ a: 1, get b() { return this.a }, x: null }`]), f: pick(['f', 'class { constructor(x) { this.x = x } static a = 1 }', '((x) => x)', 'function (x) { this.a = x }']) }[kind]}, ${handler(kind === 'f')}); ${several(3, 9, () => attempt(proxies(kind)))} log([l, o]);`],
    [15, () => `const r = ${pick(['/b/g', '/a*/g', '/(\\w)(\\d)?/g', '/b/', '/[ab]+/gi', '/$/g', '/(?:)/g', '/B|-/gi'])}, t = ${pick([`'abcab-b'`, `'aab'`, `''`, `'é😀b'`, `'b1b2'`])}; ${several(3, 9, () => attempt(`[${searches()}, r.lastIndex]`))}`],
    [15, () => several(2, 5, () => attempt(json()))],
    [10, () => several(2, 6, () => attempt(templates()))],
  ])
  return `(log) => { ${chance(0.3) ? `'use strict'; ` : ''}${start}\n${parts.includes('const r = ') ? '' : 'const r = /a/g; '}${parts} }`
}
