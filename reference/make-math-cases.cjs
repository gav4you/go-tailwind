// Writes what x ** y and Math.cbrt(x) are in Node to pow.txt and cbrt.txt in
// internal/jsmath/testdata, for the tests there: a line is the arguments and the
// result, each as the bits of the number.
//
// Since Node 24, x ** y is what the C library of the computer gives. Run this on
// Linux with glibc, on a processor that has FMA:
//
//   node make-math-cases.cjs
const fs = require('fs'), path = require('path')
if (parseInt(process.versions.node) < 24) throw new Error('needs Node 24 or newer')
const view = new DataView(new ArrayBuffer(8))
const bits = (x) => (view.setFloat64(0, x), view.getBigUint64(0).toString(16).padStart(16, '0'))
let seed = 1
const random = () => (seed = (seed * 48271) % 2147483647) / 2147483647
const write = (file, cases, f) =>
  fs.writeFileSync(path.join(__dirname, '../internal/jsmath/testdata', file), cases.map((c) => [...c, f(...c)].map(bits).join(' ') + '\n').join(''))

const special = [0, -0, 1, -1, 2, -2, 0.5, -0.5, 3, -7, NaN, Infinity, -Infinity, 1e300, 5e-324, -1e-310, 2 ** 32 + 1, 2 ** 53, 2 ** 65,
  0.9999999999999999, 1.0000000000000002, 1.000001, 1024, -1075]
const pow = special.flatMap((x) => special.map((y) => [x, y]))
// the steps of type scales, powers of ten, colours, and anything
for (const x of [1.067, 1.125, 1.2, 1.25, 1.333, 1.414, 1.5, 1.618]) for (let y = -6; y <= 12; y++) pow.push([x, y], [x, y / 2])
for (let y = -40; y <= 40; y++) pow.push([10, y])
// close to the largest and the smallest number, and beyond
for (let y = -330; y <= 310; y += 5) pow.push([10, y], [1.618, y * 4.78], [9.9e-310, -y / 310])
for (let i = 0; i < 300; i++) pow.push([Math.round(random() * 1000) / 1000, i % 2 ? 2.4 : 1 / 2.4], [random() * 1000, random() * 100 - 50], [-Math.round(random() * 99), Math.round(random() * 20) - 10])
write('pow.txt', pow, (x, y) => x ** y)

const cbrt = special.map((x) => [x])
for (let i = 0; i < 250; i++) cbrt.push([random()], [(random() - 0.5) * 10 ** Math.round(random() * 600 - 300)])
write('cbrt.txt', cbrt, Math.cbrt)
