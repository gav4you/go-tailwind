// Writes what x ** y is in Node, for the test of internal/jsmath: a line is x,
// y and the result, each as the bits of the number.
//
//   node make-pow-cases.cjs > ../internal/jsmath/testdata/pow.txt
const view = new DataView(new ArrayBuffer(8))
const bits = (x) => (view.setFloat64(0, x), view.getBigUint64(0).toString(16).padStart(16, '0'))
let seed = 1
const random = () => (seed = (seed * 48271) % 2147483647) / 2147483647
const special = [0, -0, 1, -1, 2, -2, 0.5, -0.5, 3, -7, NaN, Infinity, -Infinity, 1e300, 5e-324, -1e-310, 2 ** 32 + 1, 2 ** 53, 2 ** 65,
  0.9999999999999999, 1.0000000000000002, 1.000001, 1024, -1075]
const cases = special.flatMap((x) => special.map((y) => [x, y]))
// the steps of type scales, powers of ten, colours, and anything
for (const x of [1.067, 1.125, 1.2, 1.25, 1.333, 1.414, 1.5, 1.618]) for (let y = -6; y <= 12; y++) cases.push([x, y], [x, y / 2])
for (let y = -40; y <= 40; y++) cases.push([10, y])
for (let i = 0; i < 300; i++) cases.push([Math.round(random() * 1000) / 1000, i % 2 ? 2.4 : 1 / 2.4], [random() * 1000, random() * 100 - 50], [-Math.round(random() * 99), Math.round(random() * 20) - 10])
process.stdout.write(cases.map(([x, y]) => [x, y, x ** y].map(bits).join(' ') + '\n').join(''))
