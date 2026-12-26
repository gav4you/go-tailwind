// Random expressions with the functions that JavaScript has for lists, objects,
// texts and numbers. They use the names that START declares.
import { lines, words } from './random.mjs'

/**
 * What each program starts with: values to work with, and show, which writes a
 * value as a text that tells all of them apart.
 */
export const START = `
const n = 3, zero = 0, word = 'héllo', text = 'one two-three', list = [1, 'two', [3, 4], null], names = ['red', 'green', 'blue', 'red']
const object = { a: 1, b: { c: 'deep', 5: 0 }, 2: 'n', 1: 'm' }, colors = { red: { 50: '#fee', 500: '#f00', DEFAULT: 'red' }, blue: '#00f', none: undefined }
const show = (v, depth = 0) => {
  if (depth > 6) return '...'
  if (v === null || v === undefined || typeof v === 'boolean') return String(v)
  if (typeof v === 'number') return v === 0 && 1 / v < 0 ? '-0' : String(v)
  if (typeof v === 'string') return '"' + v + '"'
  if (typeof v === 'function') return 'function'
  if (Array.isArray(v)) return '[' + [...v].map((x) => show(x, depth + 1)).join(' ') + ']'
  return '{' + Object.entries(v).map(([k, x]) => k + ': ' + show(x, depth + 1)).join(', ') + '}'
}
`

const NUMBERS = words(`n zero 0 1 2 3 4 7 10 16 100 255 -1 -2 0.5 2.5 -2.5 .25 1.005 1.45 12.345 33.333333 1e21 1e-7 -0 NaN Infinity -Infinity
  2147483648 4294967297`)
const STRINGS = [...words(String.raw`text word '' 'a' 'b' 'abc' '10' '0x1f' '#ff8800' 'a-b-c' 'aXbXc' '1px' 'é😀x' '😀' 'a.b.c' '--color-red-500'
  'aaa' 'abcabc' 'x,y,,z' 'var(--x)' '1.5rem' '&:hover' '\u00a0a\ufeff' 'straße'`), `' 12 px '`, `'hello world'`, `'Hello World'`, `'ÀÉ ñ'`, `'$1 $& $$'`, `'\\t x\\n'`]
const REGEXPS = [...words(String.raw`/a/ /b/g /[a-c]+/ /[a-c]/g /(\w)(\w)?/ /(\w)(\w)?/g /\s+/ /\s+/g /-/g /-(\w)/g /([a-z])([A-Z])/g /(?<first>\w)(?<second>\d)?/
  /(?<k>[a-z]+)-/g /x/i /X/gi /(?:)/g /(?:)/ /$/ /$/m /^/g /\d+(?=px)/ /(\d+)|(px)/g /[^\w]/g /\./g /(a)|(b)|(c)/g /,/ /(,)/ /a*/g /a*?/ /\b/g
  /.$/ /(?!a)./g /(.)\1/ /😀/ /./g /&(\S+)/`), String.raw`/^(\w+)[ -](\w+)$/`]
const PLACES = words(`0 1 2 3 7 -1 -2 1.7 -1.2 -0 '2' null true undefined NaN Infinity -Infinity`)
const REPLACEMENTS = lines(`
  '-'
  ''
  '$1'
  '$2$1'
  '[$&]'
  '$$'
  '$\`|$\\''
  '$0$3$10$01$11'
  '$<first>$<nope>.$<k'
  '$'
  'x$'
  undefined
  5
  () => undefined
  () => '$1'
  (_, x) => x
  (all) => all.toUpperCase()
  (all, a, b) => \`\${a}|\${b}\`
  (...all) => all.length
  (all, ...rest) => rest.map((x) => typeof x).join()
`)
const ORDERS = lines(`
  (a, b) => a - b
  (a, b) => b - a
  (a, b) => (a < b ? -1 : a > b ? 1 : 0)
  (a, b) => (a < b ? -1 : 1)
  (a, b) => a > b
  (a, b) => a < b
  (a, b) => String(a).length - String(b).length
  (a, b) => a % 5 - b % 5
  (a, b) => (a * 7 + b) % 5 - 2
  (a) => a - 3
  () => -1
  (a, b) => String(a).localeCompare(b, 'en')
  (a, b) => String(a).localeCompare(b, 'en', { numeric: true })
`)
const COMPARISONS = lines(`
  undefined
  { numeric: true }
  { sensitivity: 'base' }
  { numeric: 1, sensitivity: 'base' }
  { caseFirst: 'upper' }
  { caseFirst: 'lower', numeric: false }
  { sensitivity: 'accent', caseFirst: 'upper' }
  { sensitivity: 'case', caseFirst: 'upper' }
  { ignorePunctuation: true, usage: 'sort' }
`)

/** Returns functions that make an expression each, of a depth, by its kind. */
export function expressions(r) {
  const { pick, chance } = r
  /** Runs one of some functions. */
  const one = (...makes) => pick(makes)()
  /** The first few of some arguments, for a function that needs none. */
  const some = (...makes) => {
    const missing = makes.findIndex(() => chance(0.35))
    return makes.slice(0, missing < 0 ? makes.length : missing).map((make) => make()).join(', ')
  }
  const place = () => pick(PLACES)
  const from = () => (chance(0.35) ? `, ${place()}` : '')
  const many = (min, max, make) => r.list(min, max, make).join(', ')

  function number(d) {
    if (d <= 0) return pick(NUMBERS)
    d--
    return one(
      () => pick(NUMBERS),
      () => pick(NUMBERS),
      () => `(${number(d)} ${pick(words('+ - * / % **'))} ${number(d)})`,
      () => `(${number(d)} ${pick(words('& | ^ << >> >>>'))} ${number(d)})`,
      () => `(~${number(d)})`,
      () => `(+${string(0)})`,
      () => `${pick([string, array])(d)}.length`,
      () => `${string(d)}.${pick(['indexOf', 'lastIndexOf'])}(${string(0)}${from()})`,
      () => `${array(d)}.${pick(['indexOf', 'lastIndexOf'])}(${any(0)}${from()})`,
      () => `${array(d)}.${pick(['findIndex', 'findLastIndex'])}(${test(d)})`,
      () => `Math.${pick(words('abs ceil floor round sign sqrt trunc cbrt'))}(${number(d)})`,
      () => `Math.${pick(['max', 'min'])}(${many(0, 3, () => number(d))})`,
      () => `Math.max(...${array(d)}.map(Number))`,
      () => `Math.pow(${number(0)}, ${number(0)})`,
      () => `Math.${pick(words('PI E SQRT2 SQRT1_2 LN2 LN10 LOG2E LOG10E'))}`,
      () => `parseInt(${string(d)}${chance(0.5) ? `, ${pick(words(`10 16 2 36 0 undefined 8 1 37 '16'`))}` : ''})`,
      () => `${pick(['parseFloat', 'Number', 'Number.parseFloat'])}(${string(d)})`,
      () => `${string(d)}.${pick(['charCodeAt', 'codePointAt'])}(${some(place)})`,
      () => `${string(d)}.search(${pick(REGEXPS)})`,
      () => `${array(d)}.reduce((a, b) => a + Number(b), ${number(0)})`,
      () => `new Set(${array(d)}).size`,
      () => `${string(d)}.localeCompare(${string(d)}, ${pick([`'en'`, `'en-US'`, `'de'`, `['sv', 'da']`])}${chance(0.5) ? `, ${pick(COMPARISONS)}` : ''})`,
    )
  }

  function string(d) {
    if (d <= 0) return pick(STRINGS)
    d--
    const replaced = () => `${string(d)}.${pick(['replace', 'replace', 'replaceAll'])}(${chance(0.7) ? pick(REGEXPS) : string(0)}, ${pick(REPLACEMENTS)})`
    return one(
      () => pick(STRINGS),
      () => pick(STRINGS),
      replaced,
      replaced,
      () => `${string(d)}.${pick(['slice', 'substring', 'substr'])}(${some(place, place)})`,
      () => `${string(d)}.${pick(words('trim trimStart trimEnd trimLeft trimRight toLowerCase toUpperCase toString'))}()`,
      () => `${string(d)}.${pick(['padStart', 'padEnd'])}(${pick(words(`0 5 12 -1 '7' NaN 6.9`))}${chance(0.6) ? `, ${pick(words(`'0' 'ab' '' '-' undefined 1`))}` : ''})`,
      () => `${string(d)}.repeat(${pick(words(`0 1 2 3 2.9 '2' -1 NaN -0.5`))})`,
      () => `${string(d)}.charAt(${some(place)})`,
      () => `${string(d)}.concat(${many(0, 2, () => any(0))})`,
      () => `${string(d)}.split(${pick([`''`, `'-'`, `' '`, '/-/'])}).map((w, i) => i ? w.charAt(0).toUpperCase() + w.slice(1) : w).join('')`,
      () => `${array(d)}.join(${pick(['', `'-'`, `''`, `', '`, 'undefined', '1'])})`,
      () => `${array(d)}.toString()`,
      () => `${array(d)}.${pick(['reduce', 'reduceRight'])}((a, b, i) => a + b + i, ${pick([`''`, `'x'`])})`,
      () => `\`\${${any(d)}}|\${${any(d)}}\``,
      () => `(${string(d)} + ${any(d)})`,
      () => `String(${any(d)})`,
      () => `(typeof ${any(d)})`,
      () => `(${number(d)}).toFixed(${pick(['', '0', '1', '2', '3', '10', `'2'`, 'undefined'])})`,
      () => `(${number(d)}).toString(${pick(['', '', '16', '2', '36', '10', '8', 'undefined'])})`,
      () => `encodeURIComponent(${string(d)})`,
      () => `new RegExp(${pick([`'a/b'`, `'^' + word`, `'[/]x/'`, `''`, String.raw`'\\d+\\/'`, String.raw`/x\/y/g`])}${chance(0.4) ? `, 'g'` : ''}).source`,
    )
  }

  function boolean(d) {
    d--
    const compare = () => pick(words('< > <= >= === !== == !='))
    return one(
      () => pick(['true', 'false']),
      () => `${string(d)}.${pick(['startsWith', 'endsWith', 'includes'])}(${string(0)}${from()})`,
      () => `${array(d)}.includes(${any(0)}${from()})`,
      () => `${array(d)}.${pick(['some', 'every'])}(${test(d)})`,
      () => `${pick(REGEXPS)}.test(${string(d)})`,
      () => `Array.isArray(${any(d)})`,
      () => `(${number(d)} ${compare()} ${number(d)})`,
      () => `(${string(d)} ${compare()} ${string(0)})`,
      () => `(${any(0)} ${pick(['==', '!='])} ${any(0)})`,
      () => `!${any(d)}`,
      () => `Boolean(${any(d)})`,
      () => `${pick(['isNaN', 'isFinite'])}(${pick([number, string])(d)})`,
      () => `Number.${pick(['isInteger', 'isNaN', 'isFinite'])}(${any(d)})`,
      () => `${record(d)}.hasOwnProperty(${string(0)})`,
      () => `Object.hasOwn(${any(d)}, ${pick(words(`'a' 'length' 0 '1'`))})`,
      () => `(${pick(words(`'a' 0 '1' 'length'`))} in ${record(d)})`,
      () => `new Set(${array(d)}).has(${any(0)})`,
    )
  }

  function array(d) {
    if (d <= 0) {
      return pick(['list', 'names', '[]', '[1, 2, 3]', `['b', 'a', 'c']`, '[3, 1, 2, 10]', `['x', undefined, null, 'y']`, '[[1, 2], [3, [4, [5]]]]',
        `[1, '1', true]`, '[NaN, 0, -0]', `['10', '9', '1']`, '[0.5, 0.25, 1]'])
    }
    d--
    return one(
      () => `[${many(0, 4, () => (chance(0.15) ? `...${iterable(d)}` : any(d)))}]`,
      () => `[...${iterable(d)}]`,
      () => `${array(d)}.map(${change(d)})`,
      () => `${array(d)}.map(${pick(words('String Number parseInt parseFloat Boolean Math.round Array Array.isArray Object.keys encodeURIComponent'))})`,
      () => `${array(d)}.filter(${chance(0.5) ? test(d) : 'Boolean'})`,
      () => `${array(d)}.slice(${some(place, place)})`,
      () => `${array(d)}.concat(${many(0, 2, () => any(d))})`,
      () => `${array(d)}.flat(${pick(['', '1', '2', '0', 'Infinity', 'undefined'])})`,
      () => `${array(d)}.flatMap((x, i) => ${pick(['[x, i]', 'x', '[[x]]', '[]', 'i % 2 ? [] : [x]'])})`,
      () => `Object.${pick(['keys', 'values', 'entries'])}(${pick([record, record, record, array, string, any])(d)})`,
      () => `${string(d)}.split(${pick([`''`, `'-'`, `' '`, `','`, `'a'`, 'undefined', '1', ...REGEXPS])}${chance(0.3) ? `, ${pick(['0', '1', '2', '-1', 'undefined', '3.7'])}` : ''})`,
      () => `[...${array(d)}].sort(${chance(0.3) ? '' : pick(ORDERS)})`,
      () => `Array.from({ length: ${pick(['5', '12', '31', '63', '70', '200'])} }, (_, i) => (i * ${pick(['7', '37', '1', '-1', '13'])}) % ${pick(['10', '101', '64', '3'])}).sort(${chance(0.1) ? '' : pick(ORDERS)})`,
      () => `[...${array(d)}].reverse()`,
      () => `${array(d)}.${one(() => 'toReversed()', () => 'toSorted()', () => `toSpliced(${some(place, place, () => any(0))})`, () => `with(${place()}, 'w')`)}`,
      () => `Array.from(${one(() => `{ length: ${pick(words(`3 0 '2' 2.7 -1 NaN`))} }`, () => iterable(d), () => any(d))}${chance(0.5) ? `, ${pick(['(_, i) => i', '(x, i) => [x, i]', '(x) => x + 1', 'String'])}` : ''})`,
      () => `[...Array(${pick(['3', '0', '1, 2', `'2'`])})${pick(['', '.keys()', '.entries()'])}]`,
      () => `Array(${pick(['2', '3'])}).fill(${any(0)})`,
      () => `Array.of(${many(0, 3, () => any(0))})`,
      () => `(${string(d)}.match(${pick(REGEXPS)}) || [])`,
      () => `[...${string(d)}.matchAll(${pick(REGEXPS)})]`,
      () => `${array(d)}.reduce((all, x) => { all.${pick(['push', 'unshift'])}(x); return all }, [])`,
      () => `((r) => { const m = r.exec(${string(d)}); return m ? [m[0], m.index, m.input, { ...m.groups }] : [m] })(${pick(REGEXPS)})`,
      () => block(d),
    )
  }

  /** Something that a loop can go over. */
  function iterable(d) {
    return one(
      () => array(d),
      () => string(d),
      () => `new Set(${array(d)})`,
      () => `new Map(Object.entries(${record(d)}))`,
      () => `new Map(${array(d)}.map((x, i) => [x, i]))`,
      () => `${array(d)}.${pick(['entries', 'keys', 'values'])}()`,
      () => `new Set(${string(d)}).${pick(['values', 'entries', 'keys'])}()`,
    )
  }

  // An object that names a key twice after a spread has V8's own order in Node and go4wind, and
  // that of the standard in go4windjs. So the first of the two is left out.
  function withoutTwins(entries) {
    const key = (entry) => /^(\w+|"x y"): /.exec(entry)?.[1]
    const spread = entries.findIndex((entry) => entry.startsWith('...'))
    return entries.filter((entry, i) => spread < 0 || i < spread || !key(entry) || entries.slice(i + 1).every((later) => key(later) !== key(entry)))
  }

  function record(d) {
    if (d <= 0) return pick(['object', 'colors', '({})', '({ a: 1, b: 2 })', `({ 2: 'x', 1: 'y', z: 0 })`, `({ DEFAULT: '1px', sm: '2px' })`])
    d--
    const entry = () => (chance(0.2) ? `...${any(d)}` : `${one(() => pick(['a', 'b', '1', '2', 'length', `"x y"`, '[`c${1}`]']), () => `[${string(d)}]`)}: ${any(d)}`)
    return one(
      () => `({ ${withoutTwins(r.list(0, 4, entry)).join(', ')} })`,
      () => `Object.fromEntries(Object.entries(${record(d)}).map(([k, v]) => ${pick(['[k, v]', '[`--${k}`, v]', '[k + 1, [v]]', '[v, k]', '[k.toUpperCase(), v]'])}))`,
      () => `Object.fromEntries(Object.entries(${record(d)}).filter(([k]) => k ${pick(['!==', '>', '<='])} ${string(0)}))`,
      () => `Object.fromEntries(${array(d)}.map((x, i) => [${pick(['x, i', 'i, x', 'i * 4, `${i / 4}rem`', '`k${x}`, x'])}]))`,
      () => `Object.assign({}, ${record(d)}, ${any(d)})`,
      () => `${array(d)}.reduce((all, x, i) => ({ ...all, [${pick(['x', 'i', '`w-${x}`'])}]: ${pick(['x', 'i', '[x]', 'all'])} }), {})`,
      () => `Object.keys(${record(d)}).reduce((all, k) => { all[k + '-x'] = ${pick(['k', 'k.length', '{ k }'])}; return all }, {})`,
      () => `((o) => { ${pick([
        'for (const k in o) if (k > "a") delete o[k]',
        'o.added = Object.keys(o).length',
        'for (const [k, v] of Object.entries(o)) o[`${k}${v}`] = v',
        'Object.keys(o).forEach((k, i) => { o[i] = k })',
      ])}; return o })({ ...${record(d)} })`,
      () => `((m) => { ${pick([
        `m.set('q', 1).set('q', 2)`,
        `m.delete('a')`,
        'm.clear()',
        `m.set(NaN, 'n').set(NaN, 'N').set(0, 'z').set(-0, 'm')`,
        'for (const [k] of m) if (m.size < 9) m.set(k + 1, k)',
      ])}; return { size: m.size, all: [...m], a: m.get('a'), b: m.has('b'), keys: [...m.keys()], values: Array.from(m.values()) } })(new Map(Object.entries(${record(d)})))`,
    )
  }

  function any(d) {
    if (d <= 0) return one(() => pick(NUMBERS), () => pick(STRINGS), () => pick(['true', 'false', 'null', 'undefined']), () => array(0), () => record(0))
    const kind = () => pick([number, string, string, boolean, array, array, record])(d)
    d--
    return one(
      kind, kind, kind, kind, kind, kind, kind,
      () => `(${any(d)} ${pick(['&&', '||', '??'])} ${any(d)})`,
      () => `(${boolean(d)} ? ${any(d)} : ${any(d)})`,
      () => `${record(d)}.${pick(['a', 'b', 'nope', 'length'])}`,
      () => `${record(d)}[${any(0)}]`,
      () => `${array(d)}[${pick(['0', '1', '-1', '"0"', '9', '1.5'])}]`,
      () => `${array(d)}.${pick(['at(0)', 'at(-1)', 'find((x) => x)', 'find((x, i) => i === 1)', `findLast((x) => typeof x === 'string')`])}`,
      () => block(d),
    )
  }

  /** A function that answers yes or no. */
  const test = (d) => one(
    () => pick(['(x) => x', '(x) => !x', '(x, i) => i > 0', '(x, i, all) => all.indexOf(x) === i', `(x) => typeof x === 'string'`, 'function (x) { return x !== undefined }']),
    () => `(x) => x > ${number(0)}`,
    () => `(x) => String(x).includes(${string(0)})`,
    () => `(x) => ${boolean(d)}`,
  )

  /** A function that makes something else of an item. */
  const change = (d) => one(
    () => pick(['(x) => x', '(x, i) => [i, x]', '(x) => `${x}px`', '(x, i) => x * i', '(x, i, all) => all.length - i', '(x) => ({ x, y: x })',
      '(x) => { if (!x) return; return x }', 'function (x) { return typeof x }']),
    () => `(x) => (${record(0)})[x]`,
    () => `(x) => ${any(d)}`,
  )

  /** A function with statements, which is called at once. */
  function block(d) {
    return `(() => { ${one(
      () => `const out = []; for (const x of ${iterable(d)}) { ${pick(['out.push(x)', 'if (!x) continue; out.push(x)', 'if (out.length > 2) break; out.push([x])', 'out[out.length] = x', 'out.unshift(x)', 'if (x === 1) return x; out.push(x)'])} } return out`,
      () => `const out = []; for (let i = ${pick(['0', '1', '5'])}; i ${pick(['<', '<=', '!=='])} ${pick(['3', '5', '6'])}; ${pick(['i++', 'i += 1', '++i', 'i = i + 2'])}) { if (out.length > 9) break; out.push(${pick(['i', '() => i', '`${i * 4}px`', 'i % 2', '[i, i ** 2]'])}) } return out.map((f) => typeof f === 'function' ? f() : f)`,
      () => `const out = {}; for (const k in ${pick([record, array, any])(d)}) { ${pick(['out[k] = 1', 'out[`x-${k}`] = k', `if (k === 'a') continue; out[k] = k.length`, 'out[k + k] = typeof k'])} } return out`,
      () => `let i = ${pick(['0', '3', '10'])}, out = []; while (i-- > 0) { ${pick(['out.push(i)', 'if (i === 2) continue; out.push(i)', 'if (i < 4) break; out.push(--i)'])} } return [i, out]`,
      () => `let n = 0; do { n += ${pick(['1', '2', '3'])}; ${pick(['', 'if (n === 4) continue', 'if (n > 5) break'])} } while (n < ${pick(['0', '7'])}); return n`,
      () => `const kind = (v) => { switch (${pick(['v', 'typeof v', 'v && v.length', 'true'])}) { case 'string': ${pick(['', 'return 1;', 'break;'])} case 1: case true: return 'one'; ${pick(['default: return "d";', 'default:', ''])} case ${pick(['3', 'v === 2', `'number'`])}: { return [v] } } return 'end' }; return ${array(d)}.map((x) => kind(x))`,
      () => `const l = [...${array(d)}]; const r = l.${one(
        () => pick(['pop()', 'shift()', 'push(1, 2)', 'unshift(0)', 'sort()', 'reverse()', 'length']),
        () => `splice(${some(place, place, () => any(0))})`,
        () => `fill(${some(() => any(0), place, place)})`,
      )}; return [r, l]`,
      () => `try { ${one(
        () => pick([`throw 'x'`, 'throw { a: 1 }', 'null.x', 'return 1', 'nope()', `throw new Error('m')`, 'const c = 1; c = 2']),
        () => `return ${any(d)}`,
      )} } catch${pick(['', ' (e)'])} { ${pick([`return 'caught'`, '', 'return [1]'])} } ${pick(['', 'finally { }'])} return 'after'`,
      () => `let e2; try { throw ${any(d)} } catch (e) { e2 = [e] } finally { ${pick(['', `if (e2) return 'fin'`, 'e2 = [e2]'])} } return e2`,
      () => `let a = ${number(0)}, b = [...${array(0)}]; const c = [a++, a, ++a, a--, --a, -a]; b[0]++; c.push(b); ${pick(['a &= 3', 'a |= 8', 'a ^= 1', 'a <<= 2', 'a >>= 1', 'a >>>= 1', 'a **= 2'])}; return [a, c]`,
      () => `const seen = new Set(); ${array(d)}.forEach((x) => { seen.add(x) }); return [...seen]`,
      () => `const re = ${pick(REGEXPS.filter((re) => re.endsWith('g') && !/\*|\?:|\^|\\b/.test(re)))}, out = []; let m; while ((m = re.exec(${string(0)})) !== null) { out.push(m[0], m.index); if (out.length > 20) break } return out`,
      () => `const t = ${string(d)}; let out = ''; for (let i = 0; i < t.length; i++) { ${pick(['out += t.charAt(i) + i', 'out = t.charAt(i) + out', `if (t.charAt(i) === '-') out += '_'; else out += t.charAt(i)`])} } return out`,
    )} })()`
  }

  return any
}
