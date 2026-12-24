// Makes functions that define, list, change and call the properties of objects,
// functions and lists, as the code of compilers and older packages does.
import { words } from './random.mjs'

/** What the programs of this kind also start with: a way to try something, and to tell who `this` is. */
export const OBJECTS = `
const Y = Symbol.for('y')
const attempt = (log, f) => { try { log(f()) } catch { log('an error') } }
const describe = (o, k) => {
  const d = Object.getOwnPropertyDescriptor(o, k)
  if (!d) return 'none'
  return Object.keys(d).map((x) => x + ' ' + (x === 'get' || x === 'set' ? typeof d[x] : show(d[x])))
}
`

const KEYS = words(`a b c d default __esModule 1 0 length name Y`)
const PLAIN = KEYS.filter((k) => !words('length name Y').includes(k))
const VALUES = words(`1 0 'x' '' true false null undefined NaN 2.5 o p l f g [1] {}`)

const METHODS = words(`concat slice join call apply bind prototype caller arguments toString hasOwnProperty constructor valueOf map x`)
const LIBRARY = words(`assign create is isFrozen setPrototypeOf from isArray of PI E pow sin random EPSILON isInteger NaN for iterator
  observable raw fromCharCode parse stringify ownKeys apply decorate construct now UTC all resolve keys nothing hasOwnProperty`)

export function objects(r) {
  const { pick, chance, upTo } = r
  const one = (...makes) => pick(makes)()
  const key = (list = KEYS) => pick(list)
  const quoted = (k) => (k === 'Y' ? 'Y' : `'${k}'`)
  const member = (o, k) => (k === 'Y' ? `${o}[Y]` : /^\d/.test(k) ? `${o}[${k}]` : chance(0.8) ? `${o}.${k}` : `${o}['${k}']`)
  const any = () => pick(words('o o o p p q n f g h l'))
  const object = () => pick(words('o o p q n'))
  const value = () => pick(VALUES)
  const who = () => pick([`this === o ? 'o' : typeof this`, 'arguments.length', `this && this.a`, 'arguments[0]', 'x', '[...arguments]', 'typeof this'])
  const func = () =>
    one(
      () => `function (x) { return ${who()} }`,
      () => `function (x) { 'use strict'; return ${who()} }`,
      () => `(x) => ${pick(['x', '1', 'o.a', 'typeof o'])}`,
      () => pick(['f', 'g', 'h']),
    )
  const flag = () => pick(['true', 'true', 'false', '1', `''`, 'undefined'])
  const descriptor = () => {
    const parts = []
    const getter = chance(0.4)
    if (getter ? chance(0.9) : false) parts.push(one(() => `get: ${func()}`, () => `get() { return ${value()} }`, () => `get: () => ${pick(['p', 'o', 'l'])}[${quoted(key())}]`, () => 'get: undefined'))
    if (getter && chance(0.3)) parts.push(`set(x) { log(['set', x]) }`)
    if (!getter && chance(0.8)) parts.push(`value: ${value()}`)
    if (!getter && chance(0.5)) parts.push(`writable: ${flag()}`)
    if (chance(0.6)) parts.push(`enumerable: ${flag()}`)
    if (chance(0.5)) parts.push(`configurable: ${flag()}`)
    return `{ ${parts.join(', ')} }`
  }
  const literal = () => {
    const parts = r.list(0, 4, () => {
      const k = key(PLAIN)
      return one(
        () => `${k}: ${value()}`,
        () => `${k}: ${func()}`,
        () => `get ${k}() { return ${pick([value(), 'this === o', 'Object.keys(this)'])} }`,
        () => `get ${k}() { return 1 }, set ${k}(x) { log(['set', x]) }`,
        () => `${k}(x) { return ${who()} }`,
        () => `[${quoted(key())}]: ${value()}`,
        () => `...${any()}`,
      )
    })
    if (chance(0.08)) parts.push('__proto__: null')
    return `{ ${parts.join(', ')} }`
  }

  // What gives a value to write down
  const read = () => {
    const x = any(), k = key()
    return one(
      () => member(x, k),
      () => `typeof ${member(x, k)}`,
      () => `${quoted(k)} in ${x}`,
      () => `Object.${pick(['keys', 'values', 'entries', 'getOwnPropertyNames'])}(${x})`,
      () => `Object.keys(${x})`,
      () => `describe(${x}, ${quoted(k)})`,
      () => `Object.getOwnPropertyNames(${x})`,
      () => `Object.keys(Object.getOwnPropertyDescriptors(${x}))`,
      () => `Object.getOwnPropertySymbols(${x}).length`,
      () => `${object()}.hasOwnProperty(${quoted(k)})`,
      () => `Object.prototype.hasOwnProperty.call(${x}, ${quoted(k)})`,
      () => `Object.prototype.propertyIsEnumerable.call(${x}, ${quoted(k)})`,
      () => `Object.hasOwn(${x}, ${quoted(k)})`,
      () => `Object.prototype.toString.call(${pick([x, value()])})`,
      () => `Object.getPrototypeOf(${x}) === ${pick(['Object.prototype', 'Array.prototype', 'null', 'Object.getPrototypeOf(f)'])}`,
      () => `{ ...${x} }`,
      () => `[${x}, ${any()}, ${any()}].map((v) => typeof v)`,
      () => `${object()} === ${object()}`,
      () => `${member(x, k)} === ${member(any(), k)}`,
      () => `${x}.constructor === ${pick(['Object', 'Array'])}`,
      () => `Object(${x}) === ${x}`,
      () => `Array.prototype.${pick([`slice.call(l, ${upTo(2)})`, 'concat.apply([], [l, [1]])', `map.call(l, (v) => typeof v)`, `join.call(l, '-')`, `indexOf.call(l, 1)`])}`,
      () => `${pick([x, value(), '/a/', 'new Map()', 'new Set()', 'new Error()'])} instanceof ${pick(words('Object Array Function Map Set RegExp Date Promise Error'))}`,
      () => `Reflect.ownKeys(${x}).map((k) => typeof k === 'symbol' ? 1 : k)`,
      () => `Reflect.${pick([`has(${x}, ${quoted(k)})`, `apply(f, ${x}, [${value()}])`, `getPrototypeOf(${x}) === Object.prototype`, `getOwnPropertyDescriptor(${x}, ${quoted(k)}) && 1`])}`,
      () => `Object.is(${pick([x, value(), '-0'])}, ${pick([any(), value(), '0'])})`,
      () => `${quoted(pick(METHODS))} in ${x}`,
      () => `[typeof ${pick(words('Object Array Math Number Symbol String JSON Reflect Date Map Promise'))}.${pick(LIBRARY)}, typeof ${pick(LIBRARY)}]`,
      () => `Array.prototype.slice.call(${pick([`{ length: ${upTo(3)}, 0: ${value()}, 1: ${value()} }`, `'abc'`, 'l', 'l.values()', `{ get length() { return 1 }, get 0() { return ${value()} } }`])}${pick(['', ', 1', ', -1', ', 0, 1'])})`,
      () => iterator(),
      () => `Object.getPrototypeOf(Object.setPrototypeOf(${literal()}, ${pick(['null', 'Object.prototype'])})) === null`,
      () => `${pick(['o', 'p', 'q'])}?.${pick(PLAIN.filter((k) => !/^\d/.test(k)))}?.a`,
      () => `delete ${member(object(), k)}`,
      () => `Object.assign(${pick([object(), '{}', '{}'])}, ${any()}${chance(0.4) ? ', ' + any() : ''}) && 1`,
      () => `(${member(object(), k)} = ${value()})`,
    )
  }
  const iterator = () => {
    const make = pick(['l[Symbol.iterator]()', 'l.values()', 'l.entries()', 'l.keys()', `'aé😀'[Symbol.iterator]()`, 'new Map([[1, l], [o, 2]]).entries()', 'new Set([1, 1, 2]).values()', `'a1b2'.matchAll(/\\d/g)`])
    const step = () => pick(['i.next()', 'i.next().value', 'i.next().done', '[...i]', 'i[Symbol.iterator]() === i', 'typeof i.return', 'i.length', 'i[0]', 'Array.from(i).length', 'typeof i.next', '(l.push(1), i.next().done)', 'i.next.call(i)', 'Object.keys(i.next())', '((n) => n())(i.next.bind(i))'])
    return `((i) => [${r.list(1, 5, step).join(', ')}])(${make})`
  }
  const call = () => {
    const args = r.list(0, 3, value).join(', ')
    const fn = pick(['f', 'g', 'h', member('o', key()), member('p', key())])
    return one(
      () => `${fn}(${args})`,
      () => `${fn}.call(${[object(), args].filter(Boolean).join(', ')})`,
      () => `${fn}.call(${value()})`,
      () => `${fn}.apply(${object()}, [${args}])`,
      () => `${fn}.apply(${object()}, l)`,
      () => `${fn}.bind(${[object(), args].filter(Boolean).join(', ')})(${value()})`,
      () => `(0, ${fn})(${args})`,
    )
  }
  const change = () => {
    const x = any(), k = key()
    return one(
      () => `${member(x, k)} = ${pick([value(), func()])}`,
      () => `${member(object(), k)} = ${value()}`,
      () => `Object.defineProperty(${x}, ${quoted(k)}, ${descriptor()})`,
      () => `Object.defineProperty(${object()}, ${quoted(k)}, ${descriptor()})`,
      () => `Object.defineProperty(${object()}, ${quoted(k)}, { enumerable: true, get: () => ${member(any(), key())} })`,
      () => `Object.defineProperties(${object()}, { ${r.list(1, 3, () => `${key(PLAIN)}: ${descriptor()}`).join(', ')} })`,
      () => `Object.assign(${object()}, ${r.list(1, 2, any).join(', ')})`,
      () => `delete ${member(object(), k)}`,
      () => `Object.freeze(${object()})`,
      () => `q = ${literal()}`,
      () => `p = Object.assign({}, ${any()}, ${literal()})`,
      () => `n = Object.create(${pick(['null', 'Object.prototype'])}, { ${key(PLAIN)}: ${descriptor()} })`,
      () => `Object.defineProperty(${object()}, ${quoted(k)}, Object.getOwnPropertyDescriptor(${x}, ${quoted(key())}) || { value: 1 })`,
    )
  }
  const statement = (d) =>
    one(
      () => `attempt(log, () => ${pick([read, read, call])()});`,
      () => `attempt(log, () => ${read()});`,
      () => `attempt(log, () => { ${change()} });`,
      () => `attempt(log, () => { ${change()} });`,
      () => `attempt(log, () => { ${change()} });`,
      () => `attempt(log, () => { for (const k in ${any()}) log(k) });`,
      () => (d > 0 ? `if (${pick([`${quoted(key())} in ${object()}`, `${member(object(), key())}`, `!${member(object(), key())}`])}) { ${body(d - 1, 2)} }` : ';'),
    )
  const body = (d, max) => r.list(1, max, () => statement(d)).join(' ')
  const strict = chance(0.4) ? `'use strict'; ` : ''
  const names = `let o = {}, p = {}, q = {}, n = Object.create(null); const l = [1, 'z', o];`
  const functions = `function f(x) { return ${who()} } const g = (x) => x, h = function (x, y) { 'use strict'; return ${who()} };`
  const all = `for (const x of [o, p, q, n, f, g, h, l]) attempt(log, () => Object.keys(x).map((k) => describe(x, k)));`
  return `(log) => { ${strict}${names} ${functions} p = ${literal()}; q = ${literal()}; ${r.list(3, 9, () => statement(1)).join(' ')} ${all} return Object.getOwnPropertyNames(o) }`
}
