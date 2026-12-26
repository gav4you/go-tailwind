// JavaScript that the engine doesn't have by itself, or has differently: each
// property is compared with Node's value (reference/make-config-fixtures.cjs).
const attempt = (f) => { try { return f() } catch (e) { return e.name } }
const text = (list) => list.map(String)

function OldError(message) {
  this.message = message
  Error.captureStackTrace(this, OldError)
}
OldError.prototype = Object.create(Error.prototype, { name: { value: 'OldError' } })

const names = ['10xl', '2xl', 'sm', 'lg', 'xs', '1/2', '1/12', 'B', 'a', 'á', 'b', '-1', '1.5']
const sizes = {}
let x = 1.2
x **= 3
for (const i of [-2, -1, 0, 1, 2, 3, 4, 5, 6]) sizes[i] = 1.2 ** i + 'rem'

module.exports = {
  power: [sizes, x, Math.pow(1.333, 2.5), 2 ** 10, 2 ** -1, (-8) ** (1 / 3) !== 0, 2 ** 3 ** 2, '2' ** '3'],
  bigint: text([3n ** 40n, (-2n) ** 63n, Math.max(...[1n, 2n].map(Number))]).concat(attempt(() => 2n ** -1n), attempt(() => 2n ** 1)),
  sorted: [
    names.slice().sort((a, b) => a.localeCompare(b)),
    names.slice().sort((a, b) => a.localeCompare(b, undefined, { numeric: true })),
    names.slice().sort((a, b) => a.localeCompare(b, 'en', { sensitivity: 'base' })),
    ['z', 'ä', 'a'].sort((a, b) => a.localeCompare(b, 'sv')),
    ...['sort', 'toSorted'].map((f) => { const list = [3, , 1, undefined], sorted = list[f]((a, b) => a - b); return [Object.entries(sorted), sorted.length, sorted === list, Array.isArray(sorted)] }),
    Array.prototype.sort.call({ length: 2, 0: 'b', 1: 'a' }, (a, b) => (a < b ? -1 : 1)), attempt(() => Object.freeze([2, 1]).sort((a, b) => a - b)), attempt(() => [2, 1].sort(() => { throw new RangeError('no') })),
    'a'.localeCompare('A', undefined, { sensitivity: 'accent' }),
    attempt(() => 'a'.localeCompare('b', 'no such language')),
  ],
  leftOut: [
    (list) => list.sort((a, b) => a - b), (list) => list.sort(), (list) => list.toSorted((a, b) => b - a), (list) => list.toSorted(),
    (list) => Array.prototype.sort.call({ ...list, length: 4 }, (a, b) => b - a), (list) => list.sort({}),
  ].map((sort) => attempt(() => { const list = [30, , 10, undefined, 20], out = sort(list); return [out === list, out.length, Object.entries(out).join(' ')] })),
  numbers: [1234567.891, 0.0005, -1234.5, 999.9996, 12, 0, -0, 1e21].map((n) => n.toLocaleString('en-US')).concat((5000).toLocaleString()),
  errors: [new OldError('x').stack.split('\n')[0], new OldError('x') instanceof Error, Object.keys(new OldError('x')), typeof Error.stackTraceLimit],
  syntax: [
    ((a = 1, { b = 2, ...rest } = { c: 3 }, ...more) => [a, b, rest, more])(undefined, undefined, 4),
    [1, [2, [3]]].flat(Infinity), Object.groupBy([1, 2, 3], (n) => (n % 2 ? 'odd' : 'even')), [3, 1, 2].toSorted(), 'a-b'.replaceAll('-', '$&$&'),
    /(?<year>\d+)-(?<month>\d+)/.exec('2024-05').groups.month, 'sm:md:x'.match(/[\w-]+(?=:)/g), 'fooBar'.replace(/(?<=o)[A-Z]/, '_'), 'é'.normalize('NFD').length,
    [...'a\u{1f600}'].length, String.raw`a\n${1}`, 1_000, [1, 2, 3].at(-1), null ?? 'x', undefined?.a.b, `${[1, 2]}`,
    (() => { class A { static #n = 1; static get n() { return A.#n } static { A.m = 2 } } return [A.n, A.m] })(),
    (() => { const seen = []; async function* f(n) { for (let i = 0; i < n; i++) { seen.push(i); yield i } } const all = f(2); all.next(); (async () => { for await (const x of f(1)) seen.push(x) })(); return [seen.join(), typeof all[Symbol.asyncIterator], f.name, f.length] })(),
    Array.from({ length: 3 }, (_, i) => i * 0.1), [0.1, 0.2].reduce((a, b) => a + b), (0.000001234).toString(), (1e21).toString(), (255).toString(16), (12.345).toFixed(2), (0.1).toPrecision(3),
  ],
  order: Object.keys({ b: 1, 10: 1, a: 1, 2: 1, '01': 1 }),
}
