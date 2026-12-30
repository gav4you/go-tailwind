// What configs compute their values with: loops, and the functions that lists,
// texts, numbers and objects have. One property per case, as in values.ts.
// Random code of this kind is in ../random/programs.json.gz.
const colors = require('tailwindcss/colors')
const defaultTheme = require('tailwindcss/defaultTheme')

const text = '  Hello World-wide_web 2xl  ', words = ['sm', 'lg', '2xl', 'md'], n = [3, 1, 10, 2]
const sizes = [['b', 1], ['a', 1], ['c', 0], ['d', 1], ['e', 2]], many = Array.from({ length: 100 }, (_, i) => (i * 37) % 64)
const nested = { primary: { DEFAULT: '#123456', dark: '#000' }, 2: 'two', accent: 'red', 1: 'one' }
const run = (f) => { const log = []; const end = f((x) => { log.push(x); return x }); return [log, end] }

// from configs that people have
const flatten = (o, prefix = '') => Object.entries(o).reduce((all, [k, v]) => (typeof v === 'object' ? { ...all, ...flatten(v, `${prefix}${k}-`) } : { ...all, [k === 'DEFAULT' ? prefix.slice(0, -1) : prefix + k]: v }), {})
const rem = (px, base = 16) => `${+(px / base).toFixed(4)}rem`
const scale = {}
for (let i = 0; i <= 12; i += 4) scale[i] = rem(i)
const hex = (color) => color.replace(/^#/, '').match(/.{2}/g).map((x) => parseInt(x, 16)).join(' ')
const camel = (s) => s.split(/[-_ ]+/).filter(Boolean).map((w, i) => (i ? w[0].toUpperCase() + w.slice(1).toLowerCase() : w.toLowerCase())).join('')
let optional
try { optional = require('./not-there') } catch { optional = { fallback: true } }

function* unused() { yield 1 } // only what runs has to be read
const id = 'id-' + Date.now().toString(16) + (Math.random() * 16777216 | 0).toString(16), idOf = (x) => id + x

module.exports = {
  flatten: flatten(nested),
  scale,
  hex: hex('#ff8001'),
  camel: camel('font-size_LARGE x'),
  optional,
  safelist: ['bg', 'text'].flatMap((p) => ['red', 'blue'].map((c) => `${p}-${c}-500`)),
  range: [...Array(4).keys()].concat(Array.from({ length: 3 }, (_, i) => i * 2)),
  grid: Object.fromEntries(Array.from({ length: 3 }, (_, i) => [`cols-${i + 1}`, `repeat(${i + 1}, minmax(0, 1fr))`])),
  picked: Object.keys(colors).filter((name) => !/[A-Z]|inherit|current|transparent/.test(name) && typeof colors[name] === 'object').slice(0, 3),
  screens: Object.entries(defaultTheme.screens).map(([k, v]) => [k, parseInt(v, 10) - 0.02 + 'px']),

  loops: run((log) => {
    for (let i = 0, j = 10; i < j; i += 3, j--) { if (i === 3) continue; log([i, j]) }
    for (const x of ['a', 'b', 'c']) { if (x === 'c') break; log(x) }
    for (const [k, v] of Object.entries({ x: 1, y: 2 })) log(k + v)
    for (var key in { b: 1, a: 2, 3: 3 }) log(key)
    for (const i in ['p', 'q']) log(i)
    for (const c of 'aé😀') log(c)
    let k = 3
    while (k--) if (k === 1) log('one')
    do { k += 2 } while (k < 4)
    for (;;) { if (++k > 7) break }
    for (const f of [1, 2].map((x) => () => x)) log(f())
    const later = []
    for (let i = 0; i < 3; i++) later.push(() => i)
    for (var shared = 0; shared < 2; shared++) later.push(() => shared)
    log(later.map((f) => f()))
    return [k, key]
  }),
  loopsInside: run((log) => {
    for (const a of [1, 2, 3]) {
      for (const b of [1, 2, 3]) { if (b === a) break; if (b > 1) return 'found ' + a + b; log([a, b]) }
    }
  }),
  growing: run((log) => { const l = [1]; for (const x of l) { if (l.length < 4) l.push(x + 1) } l.forEach((x, i) => { if (i === 0) l.pop(); log(x) }); return l }),
  switches: ['a', 'b', 'c', 1, '1'].map((x) => { switch (x) { case 'a': return 'first'; case 'b': case 'c': x += '!'; case 1: x += '?'; break; default: x = 'none' } return x }),
  errors: run((log) => {
    try { log('in'); throw new Error('mine') } catch (e) { log([e.message, typeof e]) } finally { log('finally') }
    try { null.x } catch { log('caught') }
    try { throw { code: 5 } } catch ({ code }) { log(code) }
    try { try { throw 1 } finally { log('inner') } } catch (e) { log(e) }
    try { require('./not-there') } catch (e) { log(e.code) }
    const f = () => { try { return 'try' } finally { log('after') } }, g = () => { try { throw 1 } catch { return 'a' } finally { return 'b' } }
    return [f(), g()]
  }),
  thisInLists: run((log) => { // what comes after the function is this in it
    const list = [1, 2, 3], base = { size: 2, unit: 'rem' }, over = function (x) { return x > this.size }
    log(list.map(function (x) { return x * this.size + this.unit }, base))
    log([list.filter(over, base), list.find(over, base), list.findIndex(over, base), list.findLast(over, base), list.findLastIndex(over, base), list.some(over, base), list.every(over, base)])
    log([list.flatMap(function (x) { return [x, this.unit] }, base), Array.from('ab', function (x, i) { return x + i + this.unit }, base)])
    list.forEach(function (x) { this.size += x }, base)
    new Map([['a', 1]]).forEach(function (v, k) { this[k] = v }, base)
    new Set(['b']).forEach(function (v) { this[v] = this.size }, base)
    return [base, list.map(function () { return this === globalThis }), list.map(function () { 'use strict'; return this === undefined }), list.map((x) => x + this.length, 'ab').length]
  }),
  arguments: (function () { // the functions of lists take them too
    const { slice, map, forEach } = Array.prototype, all = []
    forEach.call(arguments, (x) => all.push(x))
    return [slice.call(arguments), slice.call(arguments, 1), map.call(arguments, (x) => x + 'px'), [].join.call(arguments, ' '),
      [].flat.call(arguments), [].reduce.call(arguments, (a, x) => a + x, ''), [].filter.call(arguments, (x) => x > 1),
      [].indexOf.call(arguments, 3), [].some.call(arguments, (x) => x === 3), [...[].entries.call(arguments)], all]
  })(1, [2], 3),
  async: run((log) => { // what they do before their first await, they do at once
    const early = async (x) => { log('in ' + x); try { if (x) throw x } catch { return log('caught') } finally { log('finally') } log('end') }
    const o = { async method(x = 1) { log(x); return this.async }, async: 2, async async() { log('async') }, async 'a b'() { log('a b') } }
    async function declared({ a } = { a: 'a' }, ...rest) { log(a + rest.length + arguments.length); const inner = () => log('inner'); inner() }
    const never = async () => { log('no await'); if (!log) await null; for (const x of []) await x }, plain = () => 1, async = 5
    const promises = [early(0), early(1), o.method(), o.async(), o['a b'](), declared(), declared({ a: 'b' }, 1), never(), (async x => log(x))('one'), (async function () { log('expression') })()]
    log('after')
    const text = Object.prototype.toString
    return [promises.map((x) => typeof x), promises.every(Boolean), Array.isArray(promises[0]), promises[0] === promises[1], typeof early,
      Object.getOwnPropertyNames(declared), text.call(early), text.call(declared), text.call(plain), early instanceof Function, async]
  }),
  safeIntegers: [1, -5, 0x1fffffffffffff, 0x20000000000000, 1.5, NaN, Infinity, '1'].map((n) => Number.isSafeInteger(n)),
  updates: run((log) => { let i = 1; const o = { n: 5, l: [1] }; log(i++ + ++i); log(o.n--); log(--o.n); o.l[0]++; o['l'][1] = i--; i <<= 3; i |= 1; i ^= 2; return [i, o, ~i, i & 9, i >> 1, -9 >>> 28] }),
  random: run((log) => {
    let start = Date.now(), name = `n${-Math.floor(Math.random() * 1e6)}`.slice(0, 5)
    start = 5
    console.log(start) // has a value now
    for (let i = 0, now = +(Date.now() / 1e3).toFixed(2); i < 2; i++) { const key = Math.random().toString(36).substring(2, 9); log(i) }
    var most = 0x20000000000000, any = (Math.random() * most) & 0x1fffff ? function () { return most } : function () { return 0 } // as in bignumber.js
    return [start, typeof idOf]
  }),
  timed: run(() => { const start = Date.now(), part = Math.random(); console.log(`read in ${Date.now() - start} ms`, part, { start }); return 'timed' }),
  escapedNames: run(() => { const \u03b1 = 1, B\u{63}d = 2, o = { \u0061_: 3, get é\u0062() { return 4 }, a\u200d1: 5 }; return [α, Bcd, o.a_, o.\u00e9b, o['a\u200d1'], \u{3b1} + 1] }),
  hoisted: run((log) => { log(typeof v); if (true) { var v = 1 } var v; log(v); return inner(); function inner() { return v + 1 } }),

  lists: {
    at: [n.at(-1), n.at(9) ?? 'none'],
    concat: n.concat([4, [5]], 6),
    every: [n.every((x) => x > 0), n.some((x) => x > 5), [].every(Boolean), [].some(Boolean)],
    fill: [Array(3).fill('x'), [1, 2, 3, 4].fill(0, 1, -1)],
    filter: [0, 1, '', 'a', null, NaN].filter(Boolean),
    find: [n.find((x) => x > 1), n.findLast((x) => x > 1), n.findIndex((x) => x === 1), n.findLastIndex((x) => x === 9), n.find((x) => x > 99) ?? 'none'],
    flat: [[1, [2, [3, [4]]]].flat(), [1, [2, [3, [4]]]].flat(Infinity), n.flatMap((x) => (x > 2 ? [x, [x]] : []))],
    includes: [n.includes(10), [NaN].includes(NaN), n.indexOf(2), [NaN].indexOf(NaN), [1, 2, 1].lastIndexOf(1), n.includes(3, 1)],
    iterators: [[...words.entries()], [...words.keys()], [...words.values()]],
    join: [words.join(), words.join(' '), [1, [2, [3]], null].join('-')],
    map: [n.map(String), ['1', '2', '3'].map(Number), ['10', '10', '10'].map(parseInt).map(String), words.map((w, i, all) => w + i + all.length)],
    mutating: run((log) => { const l = [1, 2, 3]; log(l.push(4, 5)); log(l.pop()); log(l.shift()); log(l.unshift(0)); log(l.splice(1, 2, 'a', 'b', 'c')); log(l.reverse()); l[l.length] = 'end'; l.length = 5; return l }),
    of: [Array.of(7), Array(1, 2), Array.isArray([]), Array.isArray('a'), Array.from('abc', (c) => c + c), Array.from(new Set([1, 1, 2]))],
    reduce: [n.reduce((a, b) => a + b), n.reduceRight((a, b) => a + '>' + b, ''), words.reduce((o, w, i) => { o[w] = i; return o }, {})],
    slice: [n.slice(1), n.slice(-2), n.slice(1, -1), n.slice()],
    sort: [[...n].sort(), [...n].sort((a, b) => a - b), [...words].sort(), [...words].sort((a, b) => parseInt(a) - parseInt(b)), [3, 1, 2].sort((a, b) => a > b), n.toSorted((a, b) => b - a), ['é', 'z', 'a', 'Z', undefined, null].sort()],
    // -0 is not less than 0, so equal items stay in their order. The functions after that are no order:
    // what they give depends on which items are compared, and Node has two ways for that, by the length
    falling: [sizes.toSorted((a, b) => -(a[1] - b[1])), [...sizes].sort((a, b) => (a[1] - b[1]) * -1)],
    unordered: [
      ['3xl', ...words, 'px', '0', '1.5', '10', '-1'].sort((a, b) => parseInt(a) - parseInt(b)), [3, 1, NaN, 2].sort((a, b) => b - a).map(String), [2, 1, 3].sort((a, b) => a < b),
      many.toSorted((a, b) => (a * 7 + b) % 5 - 2), many.toSorted((a, b) => (a < b ? -1 : 1)), many.toSorted((a, b) => (a % 7 ? a - b : NaN)),
    ],
    compared: run((log) => [5, 1, 4, 2, 3].sort((a, b) => { log([a, b]); return a - b })),
    compare: [null, undefined, '1', '-1', true, 'x', []].map((x) => [1, 2, 3].sort(() => x)),
    last: run((log) => { const l = [3, undefined, 1, undefined, 2]; log(l.toSorted((a, b) => b - a).map(String)); log(l.sort((a, b) => log(a) - b) === l); return l.map(String) }),
    holes: run((log) => {
      const l = [1, , 3]; l[5] = 6; l[1] = undefined
      l.forEach((x, i) => log(i)); l.map((x) => log(x))
      return [l.length, 1 in l, 3 in l, l.find((x, i) => i === 4) ?? 'found', l.findIndex((x) => x === undefined), l.filter(() => true).length, l.indexOf(undefined), Object.keys(l), l.some((x, i) => i === 3), [...l].map((x) => typeof x)]
    }),
    copies: [n.toReversed(), n.toSpliced(1, 1, 'x'), n.with(0, 'first'), n],
  },
  texts: {
    parts: [text.trim(), text.trimStart(), text.trimEnd(), text.slice(2, 7), text.slice(-6).trim(), text.substring(7, 2), 'abcdef'.substr(-3, 2), 'abc'.at(-1), 'abc'.charAt(1), 'abc'[2]],
    find: [text.indexOf('o'), text.lastIndexOf('o'), text.includes('World'), 'a.b'.startsWith('b', 2), 'a.b'.endsWith('a', 1), 'abc'.search(/c/)],
    change: ['aBc'.toUpperCase(), 'aBc'.toLowerCase(), 'ab'.repeat(3), '5'.padStart(3, '0'), 'ab'.padEnd(7, '12'), 'a'.concat('b', 1), 'straße'.toUpperCase()],
    split: ['a-b-c'.split('-'), 'a-b-c'.split('-', 2), 'abc'.split(''), 'a1b22c'.split(/\d+/), 'a1b'.split(/(\d)/), ''.split(','), 'abc'.split()],
    replace: ['a-b-c'.replace('-', '+'), 'a-b-c'.replaceAll('-', '+'), 'a-b-c'.replace(/-(\w)/g, (_, c) => c.toUpperCase()), '&:hover'.replace(/&(\S+)/, '.group$1 &'), 'aaa'.replace(/a/g, '[$&]'), '2024-05'.replace(/(?<y>\d+)-(?<m>\d+)/, '$<m>/$<y>')],
    encoded: [encodeURI('/a b?c=é&d#[1]'), decodeURI('/a%20b%3Fc%C3%A9'), decodeURIComponent('%F0%9F%98%80%2F'), btoa('a>b?'), atob('YT5iPw=='), atob(' YQ '), run((log) => ['%', '%80', 'é'].map((s, i) => { try { return (i < 2 ? decodeURIComponent : btoa)(s) } catch { return 'wrong' } }))],
    codes: ['aé😀'.length, 'é'.charCodeAt(0), '😀'.codePointAt(0), encodeURIComponent("a b&c/d'é"), 'a'.localeCompare('a')],
    match: ['sm:md:x'.match(/\w+(?=:)/g), 'x'.match(/y/), 'k: v'.match(/(\w): (\w)/).slice(1), [...'a1b2'.matchAll(/[a-z](\d)/g)].map((m) => [m[0], m[1], m.index]), 'v1.2'.match(/v(?<major>\d)/).groups.major],
  },
  regexps: run((log) => { const re = /\d/g; let m; while ((m = re.exec('a1b2')) !== null) log(m[0] + m.index); return [/^\d+$/.test('12'), new RegExp('^' + words[0], 'i').test('SMALL'), new RegExp('a/b').source, /a/gi.flags] }),
  numbers: [(1.005).toFixed(2), (1.45).toFixed(1), (0).toFixed(2), (-1.5).toFixed(0), (255).toString(16), (12).toString(), Math.round(2.5), Math.round(-2.5), Math.floor(-1.5), Math.ceil(1.2), Math.max(1, 3, 2), Math.min(...n), Math.abs(-3), Math.trunc(-1.7), Math.sign(-3), Math.sqrt(16), Math.pow(2, 0.5), Math.PI,
    Number.isInteger(5), Number.isNaN('a'), isNaN('a'), isFinite('12'), parseInt('0x1f'), parseInt('101', 2), parseFloat('1.5rem') * 2, Number.parseFloat('.5'), +'1e3', Math.max() < 0],
  precision: [(1.25).toPrecision(2), (1.35).toPrecision(2), (0).toPrecision(3), (-123456).toPrecision(2), (123456).toPrecision(6), (1e21).toPrecision(5), (0.00000123).toPrecision(2), (1.2e-9).toPrecision(4), (1 / 3).toPrecision(18), (5).toPrecision(), (99.99).toPrecision(3), NaN.toPrecision(1) == 'NaN'],
  angles: [Math.sin(1), Math.cos(-2.5), Math.tan(0.1), Math.asin(0.5), Math.acos(-1), Math.atan(3), Math.atan2(1, -2), Math.hypot(1, 2, 3), Math.hypot(), Math.sin(Math.PI), Math.cos(1000)],
  powers: [Math.exp(1.5), Math.log(10), Math.log2(8), Math.log2(5), Math.log10(1000), Math.log(0) < 0, Math.fround(0.1), Math.imul(0xffffffff, 5), Math.clz32(256)],
  objects: {
    keys: [Object.keys(nested), Object.values({ a: 1, b: 2 }), Object.entries({ a: 1, 2: 'b' }), Object.entries('ab'), Object.keys([7, 8])],
    has: [nested.hasOwnProperty('primary'), Object.hasOwn(nested, 'x'), 'accent' in nested, Boolean({}.x)],
    assign: Object.assign({ a: 1 }, { b: 2, a: 3 }, null, [4]),
    frozen: Object.freeze({ a: [1] }),
    functions: run(() => { const f = (x) => x; f.a = 1; Object.defineProperties(f, { name: { value: 'b', enumerable: true }, length: { value: 7, enumerable: true } }); return [Object.keys(f), Object.entries(f), { ...f }] }),
    removed: run(() => { const { accent, ...rest } = nested; const o = { ...rest, x: 1 }; delete o.x; return [o, delete o.nope] }),
  },
  setsAndMaps: run((log) => {
    const s = new Set(['b', 'a', 'b', NaN, NaN]), m = new Map([['k', 1], [2, 'v']])
    m.set('k', 5).set({}, 'object'); s.delete('b'); s.add('b')
    log([s.size, s.has('a'), m.size, m.get('k'), m.has(3), m.get(3) ?? 'none'])
    m.forEach((v, k) => log(typeof k + v))
    for (const [k, v] of m) log(typeof k + v)
    return [[...s].map(String), [...m.keys()].length, Object.fromEntries(new Map([['x', 1]]))]
  }),
  compiled: run((log) => { // what esbuild writes for require where there may be none
    const load = new Proxy((x) => { throw Error('no ' + x) }, { get: (f, name) => (typeof require !== 'undefined' ? require : f)[name] })
    try { load('fs') } catch (e) { log([e.message, e instanceof Error]) }
    const made = [TypeError('a'), RangeError('b')]
    return [typeof load, typeof load.resolve, load === load, made.map((e) => [e.message, e instanceof Error])]
  }),
  labels: run((log) => {
    rows: for (const a of [1, 2, 3, 4]) { for (const b of 'xyz') { if (a === 2) continue rows; if (a === 4) break rows; if (b === 'z') break; log(a + b) } log(a) }
    block: { log('in'); if (words.length) break block; log('never') }
  }),
  tagged: run(() => { const css = (parts, ...values) => String.raw({ raw: parts }, ...values) + parts.raw.length; return [css`a { color: ${'red'}; margin: ${1}px }`, String.raw`\d${1}\n`] }),
  functionTexts: [String(function (a, b) { return a + b }), `${(x) => x * 2}`, /native code/.test(Math.max), (() => 1) + '', String(class A { b() {} })],
  ownFunctions: run((log) => {
    const has = Function.prototype.call.bind(Object.prototype.hasOwnProperty), slice = Function.prototype.bind.bind(Function.prototype.call)([].slice)
    const f = Math.max.bind(null, 3); f.x = 1
    log([f(1), f(5), Object.keys(f), f.length, 'x' in f])
    return [has(nested, 'accent'), has(nested, 'x'), slice(words, 1), Object.keys.length, [].map.name, 'max' in Math, Object.getPrototypeOf(new Map()) === Map.prototype, Object.prototype.toString.call(JSON), String.fromCharCode(97, 98)]
  }),
  callee: (function (x) { return x < 2 ? 1 : x * arguments.callee(x - 1) })(5),
  proxies: run((log) => {
    const theme = new Proxy({ a: 1 }, { get: (o, k) => (k in o ? o[k] : `var(--${k})`), has: (o, k) => log(k) !== 'no', set(o, k, v) { log([k, v]); return Reflect.set(o, k, v) }, deleteProperty: (o, k) => delete o[k] })
    theme.b = 2
    const list = new Proxy([1, 2, 3], {}), call = new Proxy((x) => x, { apply: (f, self, all) => ['called', f(...all)] })
    const before = [theme.a, theme.b, theme.primary, 'yes' in theme, 'no' in theme]
    delete theme.a
    return [before, theme.a, Object.keys(theme), JSON.stringify(list), Array.isArray(list), call(5)]
  }),
  goingOn: run((log) => { const re = /\w(\d)/g; re.lastIndex = 2; log([re.exec('a1b2c3')[1], re.lastIndex]); log([...'a1b2c3'.matchAll(re)].length); re.lastIndex = 0; return ['a1'.replace(re, '-'), re.lastIndex, re.test('a1'), re.lastIndex] }),
  json: [JSON.stringify(nested, ['primary', 'dark']), JSON.stringify({ a: 1, b: [2, 'x'] }, (k, v) => (typeof v === 'number' ? v + 'px' : v)), JSON.stringify({ a: 1, b: 2 }, function (k, v) { return k === 'a' ? Object.keys(this) : v }, 1), JSON.parse('{"a":1,"b":[2]}', (k, v) => (typeof v === 'number' ? v * 2 : v))],
  urls: [require('url').URL === URL, typeof require('node:url').URL],
  comparedFunctions: ((f) => [f === f, f === run, f == 1, f === undefined, Math.max === Math.max, [f].includes(f), [run, f].indexOf(f), text.trim === 'a'.trim, words.map === n.map])((x) => x),
  comparedObjects: ((o, f) => [o == null, null == o, o == 'null', o == 0, o == o, o != {}, f == 'a', 'a' == f, f == o, [o] == '', [[1]] == 1])({ toString: () => null, valueOf: () => null }, Object.assign(() => {}, { toString: () => 'a' })),
  quiet: run((log) => { console.group('a'); console.info('b'); console.table([{ c: 1 }]); console.time('d'); console.timeEnd('d'); console.debug('e'); console.groupEnd(); log(typeof console.dir); return console.log('f') === undefined }),
  comparing: [1 == '1', '' == 0, null == 0, [1] == 1, 'a' == ['a'], ({}) == '[object Object]', '10' > 9, [2] > 1, 'b' > 'a', null >= 0],
  inLanguage: [
    ['b', 'B', 'a', 'A', 'a-1', 'a_1', 'a10', 'a2', '2xl', '10xl', '#x', ''].sort((a, b) => a.localeCompare(b, 'en')),
    ['p-10', 'p-2', 'P-2', 'p-02', 'p_2', 'p-'].sort((a, b) => a.localeCompare(b, ['de', 'en'], { numeric: true, sensitivity: 'base' })),
    ['b', 'B', 'a', 'A'].sort((a, b) => a.localeCompare(b, 'sv', { caseFirst: 'upper' })), 'a b-c'.localeCompare('abc', 'fr', { ignorePunctuation: true }), 'a'.localeCompare('B', 'en', undefined),
    'Big'.toLocaleUpperCase('en'), 'Big'.toLocaleLowerCase('de-AT'), (1234567.8915).toLocaleString('en-US'), (-0.0004).toLocaleString('en'),
  ],
  defining: ((o) => [Reflect.defineProperty(o, 'a', { value: 1 }), Reflect.defineProperty(o, 'a', { value: 2 }), Reflect.defineProperty(Object.freeze({}), 'b', { value: 1 }), o.a, Object.keys(o)])({}),
  resolved: run((log) => { // what needs no change is still the config's own, and a change to it is seen in both
    const resolveConfig = require('tailwindcss/resolveConfig'), plugin = require('tailwindcss/plugin')
    const handler = plugin(() => {}, { theme: { glow: { a: 1 }, extend: { spacing: { 5: '5px' } } } }), brand = ({ opacityValue = 1 }) => `x${opacityValue}`
    const o = {
      presets: [{ theme: { screens: { md: '1px' }, spacing: { 1: '1px' } } }], content: ['a.html'], safelist: ['b'], daisyui: { themes: ['a'] }, plugins: [handler, false],
      theme: { fontFamily: { sans: ['a', 'b'] }, width: ({ theme }) => theme('spacing'), extend: { colors: { x: { 1: 'red' }, brand }, height: { a: '1px' } } },
    }
    const c = resolveConfig(o), t = c.theme
    log([t.padding === t.spacing, t.width === t.spacing, t.spacing === o.presets[0].theme.spacing, t.screens === o.presets[0].theme.screens, t.fontFamily.sans === o.theme.fontFamily.sans])
    log([t.colors === o.theme.extend.colors, t.colors.x === o.theme.extend.colors.x, t.colors.brand === brand, t.colors.brand({}), c.presets === o.presets, c.content.files === o.content, c.safelist === o.safelist, c.daisyui === o.daisyui, c.theme === o.theme])
    log([c.plugins === o.plugins, c.plugins.indexOf(handler), c.plugins.length, c.corePlugins.length > 100, c.corePlugins.includes('preflight'), Object.keys(c.content), c.content.extract, c.prefix])
    t.colors.x[2] = 'blue'; t.colors.y = 'green'; t.spacing[9] = '9px'; t.glow.b = 2; t.newer = {}; c.content.files.push('b.html'); c.plugins.push(1)
    const again = resolveConfig(o)
    log([o.theme.extend.colors.x, o.theme.extend.colors.y, o.content, o.plugins.length, handler.config.theme.glow, again.theme.glow, again.theme.spacing, again.theme.colors.x, again.theme.newer])
    return [t.padding, t.width, t.backgroundColor.y, resolveConfig(c).theme.width]
  }),
  variables: run((log) => { // what is used again when code has run, and what stays
    const kept = [], b = 'outer'
    for (let i = 0; i < 3; i++) { const own = i * 2; kept.push(() => [i, own]); { let own = 9 - i; kept.push(() => own) } }
    for (const { a = 1, c = a + 1 } of [{}, { a: 5 }, { c: 7 }]) kept.push(() => [a, c])
    const walk = (n, all) => { const here = n + ':'; { const less = Math.max(0, n - 2); if (n) all = walk(n - 1, walk(less, all + here)) } return all + here }
    function sum(x, y) { return arguments.length > 2 ? [...arguments].reduce((p, q) => p + q) : x + y }
    function times(x) { var y; { const y = 9; kept.push(() => y) } y = [1, 2].map((z) => z * arguments.length + x); return y }
    function again(x, y = () => x) { var x; const before = x; x = 5; return [before, x, y()] }
    log([walk(4, ''), sum(1, sum(2, sum(3, 4, 5))), sum(sum(1, 2), 3, sum(4, 5)), times(3, 0, 0), again(1), ((x, x2) => [x, x2])(1), ((x) => x)(1, log('evaluated'))])
    for (const early of [({ a = b, b }) => a, () => { for (const { a = b, b } of [{}]) return a }, () => { try { throw {} } catch ({ a = b, b }) { return a } }]) {
      try { log(early({})) } catch (e) { log(typeof e) }
    }
    return kept.map((f) => f())
  }),
  sums: run((log) => {
    const of = (name, value) => ({ valueOf: () => log(name) && value }), a = 1.5
    return [of('x', 1) + of('y', 2) + a + 'px' + of('z', 4) + null + [1, [2]], 1 + 2 + 'a' + 1 + 2, '' + 1 + 2 + 3, 1 + +'2' + '3', 'a' + ('b' + 'c') + ('d' + 1 + 1), 0.1 + 0.2 + '' + -0 + 1e21, a + a + a, true + true + undefined + 'x']
  }),
  odd: [
    ...[() => new RegExp('a', 'gg'), () => (1.5).toPrecision(0), () => Object.create({}, null), () => Object.defineProperties({}, null)].map((f) => { try { return f() } catch (e) { return typeof e } }),
    Array.from((a, b) => a).length, Array.from(function (x) {}, (x, i) => i), String(NaN.toPrecision(200)),
    ...['123456789012345678901234567890', '9'.repeat(400), '0x' + 'f'.repeat(40), '1e3', ' -0012px'].map((s) => String(parseInt(s))), parseInt('zz'.repeat(9), 36), parseInt('21'.repeat(30), 3), parseInt('1'.repeat(70), 2),
    [Function.prototype, 1] + '',
  ],
  sites: [['b', 'a'], 'ba', { at: (i) => 'own ' + i }, Object.assign(['x'], { at: () => 'changed' }), [7], { __proto__: { at: () => 'from above' } }, 'c'].map((x) => x.at(0))
    .concat([12.5, 'text', [1, [2]], true, /re/g, 'x', 7].map((x) => x.toString())),
  cuts: ['tailwind', 'täilwind', 'il😀wind', ''].map((s) => [
    s.slice(1, -2), s.at(-1), s.charAt(1), String(s.charCodeAt(2)), s.codePointAt(2), s.indexOf('w'), s.indexOf('i', -5), s.indexOf('ä'), s.lastIndexOf('i'), s.lastIndexOf('i', 3), s.includes('wind', 4), s.includes('wind', 5),
    s.startsWith('l', 1), s.endsWith('win', 7), s.padEnd(11, 'ä-'), s.padStart(9), s.split('i'), s.split(/(l|n)/), s.split('w', 1), s.substr(-4, 2), s.substring(6, 4), s.length, s[1], s[20], s.concat(1, 'ß').toUpperCase(),
  ]),
  characters: ['abc'.split(''), 'äb'.split(''), [...'a😀'], '😀😀'.split('😀'), 'a😀b'.replace('😀', '$&$&'), 'a😀b'.replace(/b|$/g, '-'), Object.keys('äb'), 'x'.padEnd(3, '😀')],
  templates: ['$1', '$01', '$10', '$0', '$2$1', '$$', '$&$&', "[$`|$']", '$<word>', '$<none>', '$', '$x', '$1$', '$<word', 'ä$1'].map((to) => [
    '2xl-a'.replace(/(\d)(?<word>[a-z]+)/, to), '2xl-a'.replace('xl', to), 'é2xl 3xl'.replaceAll(/(\d)(x)/g, to), 'aXbX'.replaceAll('X', to), 'ab'.replaceAll('', to),
  ]),
  replacing: run((log) => ['a1b22'.replace(/([a-z])(\d+)/g, (...all) => log(all) && all[2].repeat(2) + 'ä'), 'aba'.replace('b', (...all) => log(all) && '$&'), 'aba'.replaceAll('a', (x, at) => x + at), 'ß1'.replace(/(\d)|(x)/, (x, one, none) => typeof none + one)]),
  tailwind: run(() => { colors.brand = '#abc'; delete colors.lightBlue; defaultTheme.fontFamily.sans.unshift('Inter'); return [require('tailwindcss/colors').brand, 'lightBlue' in colors, require('tailwindcss/defaultTheme').fontFamily.sans.slice(0, 2)] }),
}
