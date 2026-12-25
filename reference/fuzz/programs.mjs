// Makes random programs of the kind that config files have, and records what
// Node gives for each: expressions with JavaScript's own functions
// (expressions.mjs) and lodash's (lodash.mjs), statements inside each other,
// generators, properties of objects (objects.mjs), classes and what they inherit
// (prototypes.mjs), JavaScript's own functions as values (library.mjs), names
// that are declared again and again and the order of steps (names.mjs), regular
// expressions on longer texts, and changes to stylesheets and selectors
// (nodes.mjs). Before these come the examples in programs.txt, which are not
// random.
// The same count and seed give the same programs.
//
// To compare the reader of configs on other ones than those in the fixture:
//   node programs.mjs <count> <seed> /tmp/programs.json.gz
//   CONFIG_PROGRAMS=/tmp/programs.json.gz go test -run TestConfigPrograms ../../tailwind
import fs from 'node:fs'
import { createRequire } from 'node:module'
import vm from 'node:vm'
import { gzipSync } from 'node:zlib'
import _ from 'lodash'
import postcss from 'postcss'
import js from 'postcss-js'
import parser from 'postcss-selector-parser'
import { expressions, START } from './expressions.mjs'
import { library, LIBRARY } from './library.mjs'
import { lodash, LODASH } from './lodash.mjs'
import { names, NAMES, order } from './names.mjs'
import { NODES, plugins, selectors, styles } from './nodes.mjs'
import { objects, OBJECTS } from './objects.mjs'
import { prototypes, PROTOTYPES } from './prototypes.mjs'
import { paragraphs, random, words } from './random.mjs'

const EXAMPLES = paragraphs(new URL('programs.txt', import.meta.url))

/**
 * Runs a function with statements, and writes down what it gives to log, what it
 * returns or throws, and what is in box afterwards and in the functions that it
 * keeps.
 */
const RUN = `
const run = (f) => {
  const out = [], box = { a: 1, b: 'x' }, kept = []
  const log = (v) => { if (out.length > 300) throw 'too much'; out.push(show(v)); return v }
  try { out.push('returned ' + show(f(log, box, kept))) } catch (e) { out.push('threw ' + (e instanceof Error ? 'an error' : show(e))) }
  out.push('box ' + show(box))
  kept.forEach((k) => { try { out.push('kept ' + show(k())) } catch { out.push('kept one that throws') } })
  return out.join('; ')
}
const tries = (f) => { try { return f() } catch (e) { return typeof e === 'string' ? 'threw ' + e : 'threw' } }
// An iterator with n values. The bits of has: it has return(), it has throw(), it goes on after these
const counted = (log, n, has) => ({ [Symbol.iterator]() {
  let i = 0
  const says = (name) => (...all) => { log(name + all.length + typeof all[0]); return { value: name, done: !(has & 4) } }
  const it = { next: (...all) => { log('next' + all.length + typeof all[0]); return { value: i, done: i++ >= n } } }
  if (has & 1) it.return = says('return')
  if (has & 2) it.throw = says('throw')
  return it
} })
`

/** Returns a function with statements. With generators set there are such functions among them. */
function statements(r, generators = false) {
  const { pick, chance, upTo } = r
  const one = (...makes) => pick(makes)()
  let names = 0
  const name = (letter) => letter + ++names

  // A scope has the names that can be read and those that can be assigned to,
  // and tells whether return, break and continue are possible, and with which labels.
  const inside = (scope, read = [], more = {}) => ({ ...scope, read: [...scope.read, ...read], assign: [...scope.assign], ...more })
  const called = (scope, ...read) => ({ ...inside(scope, read), function: true, yields: false, loop: false, switch: false, labels: [] })
  const changeable = (scope, ...read) => ({ ...scope, assign: [...scope.assign, ...read] })

  function value(scope, d) {
    const known = () => pick(scope.read)
    if (d <= 0) return one(known, known, known, () => String(upTo(4)), () => pick(words(`'a' 'b' '' true false null undefined 1.5 -1`)))
    d--
    if (scope.yields && chance(0.25)) return `(yield${chance(0.3) ? `* ${iterable(scope, d)}` : chance(0.9) ? ` ${value(scope, d)}` : ''})`
    const assigned = (make) => () => (scope.assign.length ? make(pick(scope.assign)) : known())
    return one(
      known,
      known,
      () => `(${value(scope, d)} ${pick(words('+ - * % < > <= >= === !== == != && || ?? & | ,'))} ${value(scope, d)})`,
      () => `(${value(scope, d)} ? ${value(scope, d)} : ${value(scope, d)})`,
      () => `!${value(scope, d)}`,
      () => `typeof ${value(scope, d)}`,
      () => `[${value(scope, d)}, ${value(scope, d)}]`,
      () => `({ k: ${value(scope, d)} }).k`,
      () => `log(${value(scope, d)})`,
      assigned((x) => `(${x} ${pick(words('= += -= *= ??= ||= &&= |='))} ${value(scope, d)})`),
      assigned((x) => x + pick(['++', '--'])),
      assigned((x) => pick(['++', '--']) + x),
      () => `box.${pick(['a', 'b', 'c'])}`,
      () => `box.${pick(['a', 'b'])}${pick(['++', '--'])}`,
      () => `(box.${pick(['a', 'b', 'c'])} ${pick(['=', '+=', '??='])} ${value(scope, d)})`,
      () => `(() => ${value({ ...scope, yields: false }, d)})()`,
      () => {
        const p = name('p')
        return `((${p}) => { ${several(changeable(called(scope, p), p), d, 2)} })(${value(scope, d)})`
      },
      () => {
        const p = name('p'), rest = name('r')
        return `(({ ${p} = ${value(scope, 0)}, ...${rest} }) => [${p}, ${rest}])({ ${p}: ${value(scope, d)}, z: 1 })`
      },
      () => {
        const p = name('p'), rest = name('r')
        return `(([${p}, ...${rest}]) => [${rest}, ${p}])([${value(scope, d)}, ${value(scope, 0)}, 2])`
      },
    )
  }

  /** What a loop, a pattern, a spread or yield* can go through. */
  function iterable(scope, d) {
    return one(
      () => pick(['[1, 2, 3]', `'ab'`, `new Set([1, 'q'])`, `new Map([['k', 1]])`]),
      () => `counted(log, ${upTo(3)}, ${upTo(7)})`,
      ...Array(3).fill(() => (scope.makes.length ? `${pick(scope.makes)}(${value(scope, d)})` : '[4, 5]')),
    )
  }

  /** A generator function, and somebody who asks it for values. */
  function generator(scope, d) {
    const g = name('g'), p = name('p'), x = name('x'), y = name('y'), it = name('it'), o = name('o')
    const inner = { ...changeable(called(scope, p, `arguments.length`), p), yields: true, makes: [...scope.makes] }
    const body = `{ ${several(inner, d, 4)} }`
    const [made, call] = one(
      () => [`function* ${g}(${p}) ${body}`, g],
      () => [`const ${g} = function* (${p}, ...${y}) ${body};`, g],
      () => [`const ${o} = { *${g}(${p} = 1) ${body} };`, `${o}.${g}`],
      () => [`class ${o} { static *${g}(${p}) ${body} }`, `${o}.${g}`],
    )
    scope.makes = [...scope.makes, call]
    const from = `${call}(${value(scope, 1)})`
    const loop = (...read) => inside(scope, read, { loop: true, switch: false })
    const ask = () => pick(['next', 'next', 'next', 'return', 'throw'])
    return `${made} ${one(
      ...Array(4).fill(() => `const ${it} = ${from}; ${r.list(1, 6, () => `log(tries(() => ${it}.${ask()}(${chance(0.8) ? value({ ...scope, yields: false }, 0) : ''})));`).join(' ')}`),
      () => `for (const ${x} of ${from}) { ${several(loop(x), d, 2)} }`,
      () => `for (const ${x} of ${from}) { log(${x}); if (${condition(loop(x))}) ${pick(['break', 'continue', `throw 'out'`])}; }`,
      () => `log([...${from}]);`,
      () => `const [${x}, ${y} = ${value({ ...scope, assign: [] }, 0)}] = ${from}; log([${x}, ${y}]);`,
      () => `const [, ...${x}] = ${from}; log(${x});`,
      () => `log(Array.from(${from}, (${x}, ${y}) => { log(${y}); ${chance(0.3) ? `if (${condition(called(scope, x, y))}) throw 'mapped'; ` : ''}return ${x} }));`,
      () => `log(tries(() => new ${pick(['Set', 'Map'])}(${from}).size));`,
    )}`
  }
  const condition = (scope) => one(
    () => value(scope, 1),
    () => `(${pick(scope.read)} ${pick(['<', '>', '===', '!='])} ${upTo(3)})`,
    () => pick(['true', 'false']),
  )

  /** Statements that have none inside, but for functions. */
  function simple(scope, d) {
    const declared = (n, kind) => {
      scope.read.push(n)
      if (kind !== 'const') scope.assign.push(n)
    }
    const log = () => `log(${value(scope, 2)});`
    return one(
      log,
      log,
      () => (scope.assign.length ? `${pick(scope.assign)} ${pick(['=', '+=', '-='])} ${value(scope, 2)};` : ';'),
      () => {
        const n = name('v'), kind = pick(['let', 'const', 'var']), v = value(scope, 2)
        declared(n, kind)
        return `${kind} ${n} = ${v};`
      },
      () => {
        const a = name('v'), b = name('v'), list = `[${value(scope, 1)}, ${value(scope, 1)}]`, other = value({ ...scope, assign: [] }, 0)
        declared(a, 'const')
        declared(b, 'const')
        return `const [${a}, ${b} = ${other}] = ${list};`
      },
      () => {
        const f = name('f'), p = name('p')
        return `function ${f}(${p}${chance(0.3) ? ` = ${value({ read: ['box'], assign: [] }, 0)}` : ''}) { ${several(changeable(called(scope, p), p), d - 1, 2)} } log(${f}(${value(scope, 1)}));`
      },
      () => `kept.push(() => ${pick(scope.read)});`,
      () => (scope.function && chance(0.5) ? `return ${value(scope, 2)};` : log()),
      () => (scope.loop && chance(0.6) ? `if (${condition(scope)}) ${pick(['break', 'continue'])};` : ';'),
      () => (scope.switch && chance(0.6) ? `if (${condition(scope)}) break;` : ';'),
      () => {
        if (!scope.labels.length) return log()
        const { label, loop } = pick(scope.labels)
        return `if (${condition(scope)}) ${loop ? pick(['break', 'continue']) : 'break'} ${label};`
      },
      () => (chance(0.3) ? `throw ${value(scope, 1)};` : `if (${condition(scope)}) throw ${one(() => pick([`new Error('no')`, `new TypeError('no')`]), () => value(scope, 0))};`),
    )
  }

  /** Statements with others inside. */
  function nested(scope, d) {
    d--
    if (generators && chance(0.4)) return generator(scope, d)
    const body = (inner) => one(
      ...Array(8).fill(() => `{ ${several(inner, d, 3)} }`),
      () => `log(${value(inner, 1)});`,
      () => (inner.loop && chance(0.5) ? pick(['break;', 'continue;']) : ';'),
    )
    const label = chance(0.25) ? name('L') : '', at = label && `${label}: `
    const labels = (loop) => (label ? [...scope.labels, { label, loop }] : scope.labels)
    const loop = (...read) => inside(scope, read, { loop: true, switch: false, labels: labels(true) })
    return one(
      () => `${at}{ ${several(inside(scope, [], { labels: labels(false) }), d, 3)} }`,
      () => `if (${condition(scope)}) ${body(inside(scope))}${chance(0.5) ? ` else ${body(inside(scope))}` : ''}`,
      () => {
        const i = name('i')
        return `${at}for (let ${i} = 0; ${i} < ${1 + upTo(3)}; ${pick([`${i}++`, `++${i}`, `${i} += 2`, `${i} = ${i} + 1`])}) ${body(loop(i))}`
      },
      () => {
        const i = name('i')
        return `${at}for (var ${i} = 3; ${i}; ${i}--) ${body(loop(i))} log(${i});`
      },
      () => {
        const x = name('x')
        return `${at}for (let ${x} of [1, ${value(scope, 1)}, 'z']) ${body(changeable(loop(x), x))}`
      },
      () => {
        const x = name('x')
        return `${at}for (const ${x} of ${pick(['[1, 2, 3]', `'ab'`, `new Set([1, 1, 'q'])`, 'Object.keys({ a: 1, b: 2 })'])}) ${body(loop(x))}`
      },
      () => {
        const x = name('x'), y = name('y')
        return `${at}for (const [${x}, ${y}] of ${pick(['Object.entries({ a: 1, b: [2] })', `new Map([['k', 1], [2, 'v']])`, `['x', 'y'].entries()`])}) ${body(loop(x, y))}`
      },
      () => {
        const x = name('x')
        return `${at}for (${pick(['const', 'let', 'var'])} ${x} in ${pick(['box', '{ b: 1, a: 2, 1: 3 }', '[5, 6]'])}) ${body(loop(x))}`
      },
      () => {
        const n = name('n')
        return `let ${n} = 0; ${at}while (${n}++ < ${1 + upTo(2)}) ${body(loop(n))} log(${n});`
      },
      () => {
        const n = name('n')
        return `let ${n} = 0; ${at}do ${body(loop(n))} while (++${n} < ${1 + upTo(2)}); log(${n});`
      },
      () => {
        // What a case declares stays in a block, so that no other can meet it too early
        const inner = inside(scope, [], { switch: true, loop: false })
        const then = () => (chance(0.5) ? `{ ${several(inner, d, 2)} }` : `log(${value(inner, 1)});`) + (chance(0.6) ? ' break;' : '')
        const cases = r.list(1, 4, () => `case ${value(inner, upTo(1))}: ${chance(0.8) ? then() : ''}`)
        if (chance(0.6)) cases.splice(upTo(cases.length), 0, `default: ${then()}`)
        return `switch (${value(scope, 1)}) { ${cases.join(' ')} }`
      },
      () => {
        const e = name('e'), caught = chance(0.8) ? ` (${e}) { log(${pick([`typeof ${e}`, `${e} && ${e}.message`])}); ` : ' { '
        return `try { ${several(inside(scope), d, 3)} } catch${caught}${several(inside(scope), d, 2)} }${chance(0.4) ? ` finally { ${several(inside(scope), d, 2)} }` : ''}`
      },
      () => `try { ${several(inside(scope), d, 3)} } finally { ${several(inside(scope), d, 2)} }`,
      () => {
        const x = name('x'), i = name('i')
        return `[3, 1, 2].forEach((${x}, ${i}) => { ${several(called(scope, x, i), d, 2)} });`
      },
      () => {
        const x = name('x')
        return `log([3, 1, 2].map((${x}) => { ${several(called(scope, x), d, 2)} }));`
      },
      () => {
        const f = name('f'), n = name('n')
        return `const ${f} = (${n}) => { if (${n} <= 0) return ${value(scope, 0)}; ${several(called(scope, n), d, 1)} return [${n}, ${f}(${n} - 1)] }; log(${f}(${upTo(3)}));`
      },
    )
  }

  /** One to max statements in a block of their own. */
  function several(scope, d, max) {
    const inner = inside(scope)
    return r.list(1, max, () => (d <= 0 || chance(0.42) ? simple(inner, d) : nested(inner, d))).join(' ')
  }
  const top = { read: ['box'], assign: [], function: true, labels: [], makes: [] }
  return `(log, box, kept) => { ${generators ? generator(top, 3) + ' ' : ''}${several(top, 3, 5)} }`
}

/** Returns a regular expression in all functions that take one, on a text with long runs. */
function search(r) {
  const { pick, chance, upTo } = r
  let groups = 0
  const unit = () => pick(words(String.raw`a b c - . \w \W \d \s [ab] [^a] [^-] [a-c-]`))
  const times = () => pick(['', '*', '+', '*?', '+?', '?', '{2,}', '{3}', '{1,40}', '{33,}?'])
  const several = (d) => r.list(1, 3, () => part(d)).join('')
  const part = (d) =>
    d <= 0 || chance(0.6)
      ? unit() + times()
      : pick([
          () => `(${groups++ ? '' : '?<g>'}${several(d - 1)})${times()}`,
          () => `(?:${several(d - 1)}|${several(d - 1)})${times()}`,
          () => `(?${pick(['=', '!'])}${several(d - 1)})`,
          () => `(?${pick(['<=', '<!'])}${several(0)}|${several(0)})`,
          () => (groups ? `\\${1 + upTo(groups - 1)}` : unit()),
          () => pick(['^', '$', '\\b', '\\B']),
        ])()
  const text = r.list(1, 6, () => `'${pick(['a', 'b', 'ab', 'aab', 'a-', '-', ' ', '1'])}'.repeat(${chance(0.5) ? upTo(5) : 20 + upTo(60)})`)
  return `((re, t) => [t.search(re), t.split(re), t.match(re), t.replace(re, (...all) => show(all))])(/${several(2)}/${pick(['', 'g', 'g', 'gi', 'gm', 'i'])}, ${text.join(' + ')})`
}

const [, , count, seed, out] = process.argv
const start = START + RUN + OBJECTS + PROTOTYPES + LIBRARY + NAMES + LODASH + NODES
const PACKAGES = { _: 'lodash', postcss: 'postcss', js: 'postcss-js', parser: 'postcss-selector-parser' }
Object.assign(globalThis, { postcss, js, parser })
console.warn = () => {} // postcss-js writes the warnings of plugins there
const cases = []

// Bundlers put lodash into the files of plugins. A program that calls own() gets it from there: the
// reader of configs has to run its code then, instead of the functions that it has itself.
const LODASH_FILE = 'lodash.min.js'
const code = fs.readFileSync(createRequire(import.meta.url).resolve('lodash/' + LODASH_FILE), 'utf8')

// The prototypes of JavaScript here, and the functions on them. Every program has
// its own, but lodash makes its arrays with these, and its defaultsDeep() writes to
// the functions that it finds: defaultsDeep([], [[]], [{ at: { x: 1 } }]) sets [].at.x
const own = [Array, Object, Function, String, Number, Boolean].flatMap(({ prototype }) =>
  [prototype, ...Object.values(Object.getOwnPropertyDescriptors(prototype)).map(({ value }) => value).filter((f) => typeof f === 'function')])

/** Records what a program gives, and returns false for one that is of no use. */
function record(name, src, nodes) {
  let script
  try {
    script = new vm.Script(nodes ? `(() => { ${start}return ${src} })()` : start + src)
  } catch {
    return false // -1 ** 2, for example, is not allowed
  }
  const c = { name, src }
  try {
    c.want = nodes ? script.runInThisContext({ timeout: 1000 }) : script.runInNewContext({ _, own: () => _ }, { timeout: 1000 })
    if (c.want.length > 10000) return false
  } catch (e) {
    if (e.code === 'ERR_SCRIPT_EXECUTION_TIMEOUT') return false
    c.error = `${e.name}: ${e.message}`
  } finally {
    // The next program would find what this one has left there
    for (const o of own) for (const key of Object.keys(o)) delete o[key]
  }
  return cases.push(c)
}
EXAMPLES.forEach((body, i) => {
  if (!record(`example-${i + 1}`, `run((log, box, kept) => {\n${body}\n})`)) throw new Error('this example does not work:\n' + body)
})
for (let i = 0; cases.length < +count + EXAMPLES.length; i++) {
  const r = random(+seed, i)
  const nodes = r.chance(0.2) // they run here, because postcss looks for a RegExp of its own context
  const src = nodes ? r.pick([styles, selectors, plugins])(r) : r.choose([
    [55, () => `show(${expressions(r)(1 + r.upTo(3))})`],
    [35, () => `run(${statements(r)})`],
    [25, () => `run(${statements(r, true)})`],
    [30, () => `run(${objects(r)})`],
    [30, () => `run(${prototypes(r)})`],
    [30, () => `run(${library(r)})`],
    [30, () => `run(${names(r)})`],
    [30, () => `run(${order(r)})`],
    [10, () => `show(${search(r)})`],
    [28, () => `noted(${lodash(r)})`],
    [2, () => `noted(((_) => ${lodash(r)})(own()))`],
  ])
  if (src.length <= 3000) record(`${seed}-${i}`, src, nodes)
}
const imports = Object.entries(PACKAGES).map(([name, from]) => `const ${name} = require('${from}')\n`).join('') + `const own = () => require('./${LODASH_FILE}')\n`
fs.writeFileSync(out, gzipSync(JSON.stringify({ version: process.version, start: imports + start, files: { ['/p/' + LODASH_FILE]: code }, cases }), { level: 9 }))
