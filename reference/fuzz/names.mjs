// Random programs about names and about the order of steps. They use what START
// (expressions.mjs) and OBJECTS (objects.mjs) declare.
import { words } from './random.mjs'

/** What the programs use besides that. */
export const NAMES = `
const call = (f, x) => (typeof f === 'function' ? f(x) : f)
const steps = (log) => ({
  s: (name, v) => { log(name); return v },
  key: (k) => ({ toString() { log('text ' + k); return k } }),
  num: (n) => ({ valueOf() { log('number ' + n); return n } }),
  list: (n) => ({ [Symbol.iterator]() { let i = 0; log('list'); return { next() { log('next'); return { done: i >= n, value: i++ } } } } }),
  o: { get a() { log('get a'); return this.b }, set a(x) { log('set a'); log(x) }, b: 1, f(...x) { log('f'); return x }, get g() { log('get g'); return this.f } },
})
`

/**
 * Returns a function in which few names are declared again and again: in blocks and
 * functions inside each other, as variables, functions and parameters. They are used
 * before that too, and by functions that run later.
 */
export function names(r) {
  const { pick, chance, upTo } = r
  const name = () => pick(['a', 'a', 'b', 'b', 'c', 'f'])
  const list = (make, max) => r.list(1, max, make).join(', ')

  function value(d) {
    const inner = () => value(d - 1)
    if (d <= 0) return pick([name, name, () => String(upTo(5)), () => pick(words(`'x' null undefined true`))])()
    return pick([
      name,
      name,
      () => `typeof ${name()}`,
      () => `(${name()} ${pick(words('= = = += ??= ||= &&='))} ${inner()})`,
      () => name() + pick(['++', '--']),
      () => `(() => ${inner()})()`,
      () => `[${inner()}, ${inner()}]`,
      () => `(${inner()} ${pick(words('+ === ?? || && ,'))} ${inner()})`,
      () => `call(${name()}, ${inner()})`,
      () => pick(['arguments[0]', 'arguments[1]', 'arguments.length', '[...arguments]', `(arguments[0] = ${inner()})`]),
      () => `[].${pick(['shift', 'pop', 'reverse'])}.call(arguments)`,
      () => `[].${pick(['push', 'unshift', 'fill'])}.call(arguments, ${inner()})`,
      () => `(${func(d - 1)})(${pick(['', inner(), `${inner()}, ${inner()}`, 'undefined, 1, 2'])})`,
      () => `kept.push(() => ${inner()})`,
    ])()
  }

  function parameters(d) {
    if (chance(0.5)) return pick(['', name(), 'a, b', 'b, a, c', `${name()}, ${name()}`])
    const one = () => pick([
      name,
      () => `${name()} = ${value(d)}`,
      () => `${name()} = () => ${value(d)}`,
      () => `{ ${name()} } = {}`,
      () => `{ x: ${name()} = ${value(d)} } = {}`,
      () => `[${name()}, ${name()} = ${value(d)}] = [1]`,
    ])()
    return [...r.list(1, 3, one), ...(chance(0.2) ? [`...${name()}`] : [])].join(', ')
  }

  const func = (d) => pick([
    () => `(${parameters(d)}) => ${value(d)}`,
    () => `(${parameters(d)}) => { go(); ${several(d)} return ${value(1)} }`,
    () => `function ${pick(['', name()])}(${parameters(d)}) { ${chance(0.2) ? `'use strict'; ` : ''}go(); ${several(d)} return ${value(1)} }`,
  ])()

  function statement(d) {
    const block = () => `{ ${several(d - 1)} }`
    const attempt = (inside) => `try { ${inside} } catch { log('an error') }`
    const simple = [
      () => attempt(`log(${value(2)})`),
      () => attempt(`log(${value(2)})`),
      () => attempt(`${name()} ${pick(['=', '+='])} ${value(1)}`),
      () => `${pick(['let', 'const', 'var'])} ${name()} = ${value(1)};`,
      () => `${pick(['let', 'const', 'var'])} ${name()} = ${value(1)};`,
      () => `${pick(['let', 'var'])} ${name()};`,
      () => `${pick(['let', 'var', ''])} [${name()}, ${name()} = ${value(1)}] = [${value(1)}];`,
      () => `kept.push(() => ${value(1)});`,
      () => `function ${name()}(${parameters(1)}) { go(); ${several(d - 1)} return ${value(1)} }`,
      () => `class ${name()} { static x = ${value(0)}; m() { return ${name()} } }`,
    ]
    if (d <= 0) return pick(simple)()
    return pick([
      ...simple,
      block,
      () => `if (${value(1)}) ${block()} else ${block()}`,
      () => `if (${value(0)}) function ${name()}() { return ${value(1)} }`,
      () => attempt(several(d - 1)),
      () => `try { ${several(d - 1)} } catch (${pick([name(), name(), `{ message: ${name()} }`])}) ${block()}`,
      () => `try { throw ${value(0)} } catch (${name()}) ${block()} finally ${block()}`,
      () => {
        const i = name()
        return `for (${pick(['let', 'var'])} ${i} = ${pick(['0', '0', name()])}; ${i} < 2; ${i}++) { go(); ${several(d - 1)} }`
      },
      () => `for (${pick(['let ', 'const ', 'var ', ''])}${name()} ${pick([`of [${value(0)}, ${value(0)}]`, 'in { x: 1, y: 2 }'])}) { go(); ${several(d - 1)} }`,
      () => `switch (${upTo(2)}) { case 0: ${several(d - 1)} case ${value(0)}: ${several(d - 1)} ${pick(['break;', ''])} default: ${several(d - 1)} }`,
    ])()
  }
  const several = (d) => r.list(1, 3, () => statement(d)).join(' ')

  const start = pick(['let a = 1, b = 2;', 'var a = 1; let c = [1, 2];', 'const f = (x) => [x];', 'let b = 1; function f(x) { return arguments.length }', ''])
  return `function (log, box, kept) { let calls = 0; const go = () => { if (++calls > 50) throw 'too many' };
${start} ${list(() => '0', 1) && r.list(2, 4, () => statement(2)).join('\n')} }`
}

/**
 * Returns a function that writes down each step of what it does: which object, name and
 * value it takes first, how often it asks for a text, and how far it comes if that fails.
 */
export function order(r) {
  const { pick, chance, upTo } = r
  const thing = () => pick([`s('o', o)`, `s('o', o)`, 'o', 'l', `s('l', l)`, `s('null', null)`, `s('undefined', undefined)`, `s('text', 'abc')`])
  const key = () => pick([`key('a')`, `key('b')`, `key('0')`, `s('name', 'b')`, `s('index', 1)`, `num(1)`, `'a'`])
  const target = (d) => pick([
    () => `${thing()}[${key()}]`,
    () => `${thing()}.${pick(['a', 'b', 'length'])}`,
    () => `${thing()}.${pick(['a', 'b', 'f'])}[${key()}]`,
    () => pick(['x', 'x', 'fixed', 'late', 'nowhere']),
  ])()

  function value(d) {
    const inner = () => value(d - 1)
    if (d <= 0) return pick([() => `s('${pick(words('p q r'))}', ${pick(words(`0 1 '' 'x' null undefined`))})`, () => target(0), thing, key, () => `num(${upTo(3)})`])()
    const property = () => pick([
      () => `[${key()}]: ${inner()}`,
      () => `...${thing()}`,
      () => `get [${key()}]() { return ${inner()} }`,
      () => `c: ${inner()}`,
    ])()
    const args = () => r.list(0, 3, () => (chance(0.2) ? `...list(${upTo(2)})` : inner())).join(', ')
    return pick([
      () => target(d),
      () => `(${target(d)} = ${inner()})`,
      () => `(${target(d)} = ${inner()})`,
      () => `(${target(d)} ${pick(words('+= -= ??= ||= &&='))} ${inner()})`,
      () => pick([(x) => `${x}++`, (x) => `--${x}`])(target(d)),
      () => `delete ${thing()}[${key()}]`,
      () => `${thing()}?.[${key()}]${pick(['', '.b', `[${key()}]`, `(${args()})`])}`,
      () => `${thing()}.${pick(['f', 'g', 'nope', 'slice', 'concat'])}(${args()})`,
      () => `${thing()}[${pick([key(), `key('f')`])}](${args()})`,
      () => `new ${pick(['(o.f)', '(function () { this.b = 1 })', 'nowhere', '(s(1, null))'])}(${args()})`,
      () => `([${r.list(1, 3, () => pick([target(d), `${target(d)} = ${inner()}`, ''])).join(', ')}${pick(['', `, ...${target(d)}`])}] = ${pick([`list(${upTo(3)})`, `[1, , 3]`, thing()])})`,
      () => `({ ${r.list(1, 3, () => `${pick([`[${key()}]`, 'a', 'b'])}: ${target(d)}${pick(['', ` = ${inner()}`])}`).join(', ')}${pick(['', `, ...${target(d)}`])} } = ${thing()})`,
      () => `(${inner()} ${pick(words('+ - * < >= == === in instanceof , && || ??'))} ${inner()})`,
      () => `(num(1) ${pick(words('+ - < >= =='))} num(2))`,
      () => `(${key()} in ${thing()})`,
      () => `\`\${${inner()}}-\${${inner()}}\``,
      () => `(${inner()} ? ${inner()} : ${inner()})`,
      () => `${pick(words('! typeof void - +'))} ${inner()}`,
      () => `[${r.list(1, 3, () => (chance(0.3) ? `...list(${upTo(2)})` : inner())).join(', ')}]`,
      () => `({ ${r.list(1, 3, property).join(', ')} })`,
      () => {
        const name = () => pick([`key('a')`, `key('b')`, `s('name', 'b')`, `'c'`])
        return `Object.keys(class { static [${name()}] = ${inner()}; [${key()}]() {} static { log('block') } static [${name()}] = ${inner()} })`
      },
      () => `(() => { ${pick(['const', 'let', 'var'])} { ${pick([`[${key()}]`, 'a'])}: v = ${inner()}, ...w } = ${thing()}; return [v, w] })()`,
      () => `(([v, w = ${inner()}] = ${inner()}, u = ${inner()}) => [u, v, w])(${args()})`,
      () => `(() => { let n = 0; for (${target(0)} of list(${upTo(2)})) if (++n > 3) break; return n })()`,
      () => `[].concat(${args()})`,
      () => `Math.max(${args()})`,
      () => `String(${inner()})`,
    ])()
  }
  return `(log) => { const { s, key, num, list, o } = steps(log), l = [1, 2], fixed = 1; let x = 1;
${r.list(2, 5, () => `attempt(log, () => ${value(2)});`).join(' ')} log([o, l, x]); let late = 2 }`
}
