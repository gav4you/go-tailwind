// Makes functions with classes, constructor functions and objects that inherit
// from each other, as the packages that work with colors have them.
import { words } from './random.mjs'

/**
 * What the programs of this kind also start with: the names of all that an
 * object inherits from, what the compilers call for a class that extends
 * another one (TypeScript's way and Babel's), and a class made from any other.
 */
export const PROTOTYPES = `
const above = (x, known) => {
  const out = []
  for (let p = Object.getPrototypeOf(x); p && out.length < 9; p = Object.getPrototypeOf(p)) out.push((known.find(([, v]) => v === p) || ['?'])[0])
  return out.join(' ')
}
const visits = (x) => { const out = []; for (const k in x) out.push(k); return out }
const typescript = function (d, b) {
  Object.setPrototypeOf(d, b)
  function __() { this.constructor = d }
  d.prototype = b === null ? Object.create(b) : (__.prototype = b.prototype, new __())
}
const babel = function (d, b) {
  if (typeof b !== 'function' && b !== null) throw new TypeError('no class')
  d.prototype = Object.create(b && b.prototype, { constructor: { value: d, writable: true, configurable: true } })
  Object.defineProperty(d, 'prototype', { writable: false })
  if (b) d.__proto__ = b
}
const mixin = (Base) => class extends Base { m(x) { return ['mixin', x, super.m && typeof super.m] } get g() { return 'mixed' } }
`

const KEYS = words('a a b b c m m n g g t')
const VALUES = words(`1 0 2.5 'x' '' '7' true null undefined [1] {}`)
const LIBRARY = words('Error TypeError Object')

export function prototypes(r) {
  const { pick, chance, upTo } = r
  const one = (...makes) => pick(makes)()
  const makers = [], objects = []
  const key = () => pick(KEYS)
  const quoted = () => `'${key()}'`
  const value = () => pick(VALUES)
  const maker = () => pick(makers).name
  const object = () => pick(objects)

  // What a function can read. at tells where it is: in a method, a constructor, a static one
  function expression(at, d = 2) {
    const other = () => (d > 0 ? expression(at, d - 1) : value())
    return one(
      () => `this.${key()}`,
      () => `this.${key()}`,
      () => 'x',
      value,
      () => `[this.${key()}, ${other()}]`,
      () => `(${other()} ${pick(words('+ - === || && ?? <'))} ${other()})`,
      () => `this.${key()}(${value()})`,
      () => `this.${key()}?.(${other()})`,
      () => `typeof this.${key()}`,
      () => (at.super ? `super.${key()}` : `this.${key()}`),
      () => (at.super ? `super.${key()}(${other()})` : 'arguments.length'),
      () => (at.super ? `typeof super.${key()}` : 'typeof this'),
      () => (at.private ? `this.${pick(at.private)}` : `'${key()}' in this`),
      () => (at.private ? `${pick(at.private)} in ${pick(['this', '{}', 'x'])}` : 'Object.keys(this).join()'),
      () => (makers.length && chance(0.3) ? pick([`this instanceof ${maker()}`, `new ${maker()}(${value()}).${key()}`]) : 'arguments[0]'),
      () => (at.arrow ? 'x' : pick(['new.target === undefined', 'typeof new.target', 'this.constructor === Object'])),
      () => `(() => this.${key()})()`,
    )
  }
  function statement(at) {
    return one(
      () => `this.${key()} = ${expression(at)};`,
      () => `this.${key()} = ${expression(at)};`,
      () => `log(${expression(at)});`,
      () => `if (${expression(at, 1)}) this.${key()} = ${expression(at, 1)};`,
      () => `this.${key()} ${pick(words('+= ??= ||= &&='))} ${expression(at, 1)};`,
      () => `this.${key()}${pick(['++', '--'])};`,
      () => (chance(0.3) ? `delete this.${key()};` : ''),
      () => (at.private ? `this.${pick(at.private)} ${pick(['=', '+='])} ${expression(at, 1)};` : ''),
    )
  }
  const body = (at, returns = 0.8) => `{ go(); ${r.list(0, 2, () => statement(at)).join(' ')}${chance(returns) ? ` return ${expression(at)}` : ''} }`

  const getter = (at) => `() ${body(at, 0.95)}`
  const setter = (at) => `(x) { go(); ${one(() => `this.${pick(['a', 'b', 'c'])} = ${pick(['x', expression(at, 1)])}`, () => `log(['set', x])`)} }`
  // The functions that JavaScript calls itself
  const special = (at) =>
    one(
      () => `toString() ${body(at, 0.95)}`,
      () => `valueOf() ${body(at, 0.95)}`,
      () => `[Symbol.toPrimitive](x) ${body(at, 0.95)}`,
      () => `toJSON() ${body(at, 0.95)}`,
      () => `get [Symbol.toStringTag]() { return ${pick([`'Mine'`, 'this.a'])} }`,
      () => `[Symbol.iterator]() { let i = 0; return { next: () => ({ value: this.a, done: i++ > ${upTo(2)} }) } }`,
    )

  /** The members of an object that is written with braces. */
  function literal(parent) {
    const at = { super: true }
    const parts = r.list(1, 4, () =>
      one(
        () => `${key()}: ${value()}`,
        () => `${key()}(x) ${body(at)}`,
        () => `${key()}(x) ${body(at)}`,
        () => `${key()}: function (x) ${body({})}`,
        () => `get ${key()}${getter(at)}`,
        () => { const k = key(); return `get ${k}${getter(at)}, set ${k}${setter(at)}` },
        () => `['${key()}']: ${value()}`,
        () => special(at),
      ))
    if (parent) parts.splice(upTo(parts.length), 0, `__proto__: ${parent}`)
    return `{ ${parts.join(', ')} }`
  }

  function aClass(name, parent) {
    const hidden = chance(0.3) ? words('#p #q').slice(0, 1 + upTo(1)) : null
    const at = { super: true, private: hidden }, own = []
    if (hidden) own.push(...hidden.map((p) => one(() => `${p} = ${value()};`, () => `${p};`, () => `${p}(x) ${body(at)}`, () => `get ${p}${getter(at)} set ${p}${setter(at)}`)))
    if (chance(0.7)) {
      const calls = `super(${pick(['x', '', value(), '...arguments'])}); `
      const first = parent ? (chance(0.9) ? calls : chance(0.5) ? `${statement(at)} ${calls}` : `if (x) ${calls}`) : ''
      const last = chance(0.1) ? ` return ${pick(['{ a: 5 }', '1', 'this', 'undefined'])};` : ''
      own.push(`constructor(${pick(['x', 'x', 'x, y', 'x = 1', '...x'])}) { go(); ${first}${r.list(0, 3, () => statement(at)).join(' ')}${last} }`)
    }
    own.push(...r.list(1, 5, () => {
      const s = chance(0.25) ? 'static ' : ''
      return one(
        () => `${s}${key()}(x) ${body(at)}`,
        () => `${s}${key()}(x) ${body(at)}`,
        () => `${s}get ${key()}${getter(at)}`,
        () => { const k = key(); return `${s}get ${k}${getter(at)} ${s}set ${k}${setter(at)}` },
        () => `${s}${key()} = ${pick([value(), expression({ ...at, arrow: true }, 1), `() => this.${key()}`, '(log(1), 2)'])};`,
        () => `${s}['${key()}'](x) ${body(at)}`,
        () => (chance(0.3) ? `static { log(${pick(['typeof this', `this.${key()}`])}); this.${key()} = ${value()} }` : `${s}${key()};`),
        () => `${chance(0.1) ? 'static ' : ''}${special(at)}`,
        () => (chance(0.3) ? `static [Symbol.hasInstance](x) { return ${pick(['x === 1', 'typeof x', 'false'])} }` : `${key()}(x) { return this }`),
      )
    }))
    const code = `${parent ? ` extends ${parent}` : ''} { ${own.join(' ')} }`
    return one(() => `class ${name}${code}`, () => `class ${name}${code}`, () => `const ${name} = class${chance(0.3) ? ' Inner' : ''}${code};`)
  }

  function aFunction(name, parent) {
    const known = makers.find((m) => m.name === parent), out = []
    const self = chance(0.3) ? `if (!(this instanceof ${name})) return new ${name}(x); ` : ''
    const up = !parent ? '' : known && !known.isClass && chance(0.7) ? pick([`${parent}.call(this, x); `, `${parent}.apply(this, arguments); `]) : ''
    const last = chance(0.1) ? ` return ${pick(['{ a: 5 }', '1', 'this'])};` : ''
    const code = `(${pick(['x', 'x', 'x, y', ''])}) { ${pick(['', '', `'use strict'; `])}go(); ${self}${up}${r.list(1, 3, () => statement({})).join(' ')}${last} }`
    out.push(chance(0.8) ? `function ${name}${code}` : `var ${name} = function${code};`)
    if (parent) {
      out.push(pick([
        `${name}.prototype = Object.create(${parent}.prototype); ${name}.prototype.constructor = ${name};`,
        `${name}.prototype = new ${parent}(1);`,
        `${name}.prototype.__proto__ = ${parent}.prototype;`,
        `Object.setPrototypeOf(${name}.prototype, ${parent}.prototype);`,
        `typescript(${name}, ${parent});`,
        `babel(${name}, ${parent});`,
      ]))
    }
    out.push(...r.list(1, 4, () => {
      const to = chance(0.8) ? `${name}.prototype` : name
      return one(
        () => `${to}.${key()} = function (x) ${body({})};`,
        () => `${to}.${key()} = function (x) ${body({})};`,
        () => `${to}.${key()} = ${value()};`,
        () => `Object.assign(${to}, ${literal()});`,
        () => `Object.defineProperty(${to}, ${quoted()}, { ${pick([`get${getter({})}`, `get${getter({})}, set${setter({})}`, `value(x) ${body({})}`])}${chance(0.5) ? ', enumerable: true' : ''}${chance(0.5) ? ', configurable: true' : ''} });`,
        () => (chance(0.4) && !parent ? `${name}.prototype = ${literal()};` : ''),
        () => `${to}.${pick(['toString', 'valueOf'])} = function () ${body({}, 0.95)};`,
      )
    }))
    return out.join(' ')
  }

  const lines = r.list(1, 4, (i) => {
    const name = 'ABCD'[i], isClass = chance(0.6)
    const parent = makers.length && chance(0.75) ? (chance(0.12) ? `mixin(${maker()})` : maker()) : chance(0.12) ? (isClass && chance(0.1) ? 'null' : pick(LIBRARY)) : ''
    const code = isClass ? aClass(name, parent) : aFunction(name, parent.startsWith('mixin') ? '' : parent)
    makers.push({ name, isClass })
    return code
  })
  // One that can't be made is left out, so that the others are still there
  const create = r.list(2, 4, (i) => {
    const name = 'opqs'[i]
    const code = one(
      ...Array(3).fill(() => `new ${maker()}(${r.list(0, 2, value).join(', ')})`),
      () => (i ? `Object.create(${object()})` : `Object.create(${maker()}.prototype)`),
      () => literal(i ? object() : `${maker()}.prototype`),
      () => `Object.create(${pick([`${maker()}.prototype`, 'null'])}, { ${key()}: { value: ${value()}, enumerable: ${pick(['true', 'false'])}, writable: ${pick(['true', 'false'])} } })`,
      () => `Object.assign(Object.create({ ${key()}: ${value()} }), { ${key()}: ${value()} })`,
    )
    objects.push(name)
    return `let ${name} = {}; attempt(log, () => { ${name} = ${code}; return ${name} });`
  })

  const some = () => (chance(0.7) ? object() : pick([maker(), `${maker()}.prototype`]))
  const read = () => {
    const x = some(), k = key()
    return one(
      () => `${x}.${k}`,
      () => `${object()}.${k}`,
      () => `${object()}.${k}(${value()})`,
      () => `${object()}.${k}(${value()})`,
      () => `${maker()}.${k}(${value()})`,
      () => `typeof ${x}.${k}`,
      () => `'${k}' in ${x}`,
      () => `${x}.hasOwnProperty('${k}')`,
      () => `Object.${pick(['keys', 'values', 'entries', 'getOwnPropertyNames'])}(${x})`,
      () => `visits(${x})`,
      () => `visits(${x})`,
      () => `({ ...${x} })`,
      () => `JSON.stringify(${object()})`,
      () => `${object()} instanceof ${pick([maker(), maker(), 'Object', 'Function', 'Error', 'Array', 'TypeError'])}`,
      () => `${maker()} instanceof ${pick(['Object', 'Function', maker()])}`,
      () => `above(${x}, known)`,
      () => `above(${x}, known)`,
      () => pick([`String(${object()})`, '`${' + object() + '}`', `${object()} + ''`, `[${object()}, 1].join('-')`, `({ [${object()}]: 1 })`]),
      () => pick([`${object()} + 1`, `${object()} * 2`, `${object()} < ${object()}`, `${object()} == ${value()}`, `+${object()}`, `${object()} >= 1`, `isNaN(${object()})`, `Math.max(${object()}, 1)`]),
      () => `describe(${x}, '${k}')`,
      () => `${some()}.isPrototypeOf(${object()})`,
      () => `${maker()}.prototype.${k}.call(${object()}, ${value()})`,
      () => `${object()}.constructor === ${pick([maker(), 'Object'])}`,
      () => `[${maker()}.length, typeof ${maker()}, typeof ${maker()}.prototype]`,
      () => `Object.prototype.toString.call(${object()})`,
      () => pick([`[...${object()}]`, `Array.from(${object()})`, `(([a, b]) => [b, a])(${object()})`]),
      () => `${maker()}(${value()})`,
      () => `new ${maker()}(${value()})`,
      () => `new (${object()}.constructor)(${pick(['', 'null', object()])})`,
      () => `Reflect.construct(${maker()}, [${value()}], ${maker()})`,
      () => `Reflect.${pick([`get(${x}, '${k}', ${object()})`, `has(${x}, '${k}')`, `ownKeys(${x}).length`, `getPrototypeOf(${x}) === ${maker()}.prototype`])}`,
      () => `((${k}) => ${k})(${object()}.${k})`,
      () => `(({ ${k}, ...x }) => [${k}, x])(${object()})`,
      () => `${object()}?.${k}?.${key()}`,
    )
  }
  const change = () => {
    const x = some(), k = key()
    return one(
      () => `${x}.${k} = ${value()}`,
      () => `${object()}.${k} = ${value()}`,
      () => `${object()}.${k} ${pick(words('+= ??= ||='))} ${value()}`,
      () => `${maker()}.prototype.${k} = ${pick([value(), `function (x) ${body({})}`])}`,
      () => `delete ${x}.${k}`,
      () => `Object.assign(${object()}, ${object()})`,
      () => `Object.setPrototypeOf(${object()}, ${pick([object(), `${maker()}.prototype`, 'null', 'Object.prototype'])})`,
      () => (chance(0.3) ? `${object()}.__proto__ = ${pick([object(), `${maker()}.prototype`, 'null', '1'])}` : ''),
      () => `Object.defineProperty(${x}, '${k}', { ${pick([`value: ${value()}`, `value: ${value()}, writable: true`, `get${getter({})}`, `set${setter({})}`])}, ${pick(['', 'enumerable: true', 'configurable: true'])} })`,
      () => (chance(0.3) ? `Object.freeze(${pick([object(), `${maker()}.prototype`])})` : ''),
      () => (chance(0.3) ? `${maker()}.prototype = ${literal()}` : `${object()} = new ${maker()}(${value()})`),
      () => `${object()}.${pick(['toString', 'valueOf'])} = ${pick([`() => ${value()}`, value()])}`,
    )
  }
  const steps = r.list(4, 12, () => `attempt(log, () => ${chance(0.65) ? read() : `{ ${change()} }`});`)
  const known = [...makers.flatMap(({ name }) => [`['${name}.prototype', ${name}.prototype]`, `['${name}', ${name}]`]), `['Object', Object.prototype]`, `['Function', Function.prototype]`, `['Error', Error.prototype]`]
  const all = `for (const x of [${[...objects, ...makers.flatMap(({ name }) => [name, `${name}.prototype`])].join(', ')}]) attempt(log, () => [above(x, known), Object.keys(x).map((k) => k + ' ' + describe(x, k))]);`
  return `(log) => { ${chance(0.3) ? `'use strict'; ` : ''}let calls = 0; const go = () => { if (++calls > 50) throw 'too many' }; ${lines.join('\n')}
const known = [${known.join(', ')}];
${create.join(' ')}
${steps.join(' ')}
${all} }`
}
