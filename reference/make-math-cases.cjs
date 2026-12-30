// Writes what x ** y, Math.cbrt(x) and other functions give in Node to pow.txt,
// cbrt.txt and so on in internal/jsmath/testdata, for the tests there: a line is
// the arguments and the result, each as the bits of the number. In number.txt, parse.txt,
// integer.txt, format.txt, precision.txt and base.txt one of them is a text, as JSON.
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

// the angles of transforms and arcs, and anything that is no more than a hundred
// thousand turns
const angles = special.filter((x) => !(Math.abs(x) > 1e5 && Math.abs(x) < Infinity)).map((x) => [x])
for (let i = -8; i <= 8; i++) angles.push([(i * Math.PI) / 4], [(i * Math.PI) / 6], [i])
for (let i = 0; i < 200; i++) angles.push([(Math.round(random() * 7200 - 3600) / 10) * (Math.PI / 180)], [(random() - 0.5) * 10 ** Math.round(random() * 8 - 2)])
for (const f of ['sin', 'cos', 'tan', 'atan']) write(f + '.txt', angles, Math[f])
const ratios = special.map((x) => [x])
for (let i = 0; i < 300; i++) ratios.push([random() * 2 - 1], [Math.round(random() * 2000 - 1000) / 1000], [(random() - 0.5) * 10 ** -Math.round(random() * 20)])
for (const f of ['asin', 'acos']) write(f + '.txt', ratios, Math[f])

const lengths = special.flatMap((x) => special.map((y) => [x, y]))
for (let i = 0; i < 300; i++) lengths.push([Math.round(random() * 20000 - 10000) / 100, Math.round(random() * 20000 - 10000) / 100], [random() * 10 ** Math.round(random() * 40 - 20), random()])
write('hypot.txt', lengths, Math.hypot)
write('atan2.txt', lengths, Math.atan2)

const numbers = special.map((x) => [x])
for (const x of [1.5, 2.5, 0.49999999999999994, 4503599627370497.5, 1e21, 1e-7, 123456789012345680000]) numbers.push([x], [-x])
for (let i = 0; i < 300; i++) numbers.push([(random() - 0.5) * 10 ** Math.round(random() * 30 - 8)], [Math.round(random() * 1e5 - 5e4) / 8], [Math.round(random() * 1e7) / 10 ** Math.round(random() * 7)])
write('round.txt', numbers, Math.round)
write('fixed.txt', numbers.flatMap(([x]) => [[x, 0], [x, 2], [x, 3], [x, 6]]), (x, digits) => Number(x.toFixed(digits)))

const texts = (file, lines) => fs.writeFileSync(path.join(__dirname, '../internal/jsmath/testdata', file), lines.map((l) => l.join(' ') + '\n').join(''))
texts('format.txt', numbers.map(([x]) => [bits(x), JSON.stringify(String(x))]))
// the number of digits, then the text; the first numbers are halfway between two
const halves = [0.5, 1.5, 2.5, 25, 1250, 0.125, 9.5, 99.5, 0.0625, 2 ** 60 + 2 ** 7].flatMap((x) => [1, 2, 3, 17].map((digits) => [x, digits]))
texts('precision.txt', [...halves, ...numbers.map(([x], i) => [x, 1 + (i % 23)]), [5e-324, 100], [-1.7976931348623157e308, 100], [0.1, 60]]
  .map(([x, digits]) => [bits(x), JSON.stringify(digits + ' ' + x.toPrecision(digits))]))
// the base, then the text; some end with a digit that is rounded up
const bases = [0.1, 1 / 3, 2 / 3, 0.7999999999999999, 0.99999999999999, 1 - 2 ** -53, 255.99999999999997, 35.99999999999999, 1e21, 2 ** 53 + 2, 1.7976931348623157e308, 127.5, -0.75]
  .flatMap((x) => [2, 3, 8, 16, 32, 36].map((base) => [x, base]))
texts('base.txt', [...bases, ...numbers.map(([x], i) => [x, 2 + (i % 35)])].map(([x, base]) => [bits(x), JSON.stringify(base + ' ' + x.toString(base))]))
const parsed = ['', ' ', '0', '-0', '+1', '1.', '.5', '.', '-.5e3', '1e400', '-1e400', '1e-400', '1e', '1e+', '1_000', '1 2', '12px', '0x10', '0XfF', '-0x10', '0x', '0x+1', '0xg', '0x123456789abcdef0123456789',
  '0o17', '0O8', '0b101', '0b2', 'Infinity', '-Infinity', '+Infinity', 'infinity', 'inf', 'NaN', 'nan', '\u00a0 7\ufeff', '\u20285\u2029', '\u200b5', '--1', '1-', '007', '0.1e1', '1E5', '123456789012345678901234567890', '0.30000000000000004', '5e-324', '2e-324']
texts('number.txt', parsed.map((s) => [bits(Number(s)), JSON.stringify(s)]))
texts('parse.txt', [...parsed, 'a', 'px', '-', '.e1', '1e333px', ' \t-1.5e+3deg', '1.2.3', '+.5%', '1e5e5', '1e-5-5', '-Infinitypx', '+ 1', '\u00a08,9']
  .map((s) => [bits(parseFloat(s)), JSON.stringify(s)]))

const powers = special.map((x) => [x])
for (let i = -12; i <= 12; i++) powers.push([i / 4], [2 ** i], [10 ** i], [i * Math.LN2])
for (let i = 0; i < 300; i++) powers.push([random() * 2], [(random() - 0.5) * 1500], [random() * 10 ** Math.round(random() * 600 - 300)], [1 + (random() - 0.5) * 10 ** -Math.round(random() * 14)])
for (const f of ['exp', 'log', 'log2', 'log10']) write(f + '.txt', powers, Math[f])
const several = [[], [3], [-3], [NaN], [NaN, 1, Infinity], [0, -0, 0]]
for (let i = 0; i < 300; i++) several.push(Array.from({ length: 1 + (i % 6) }, () => (random() - 0.5) * 10 ** Math.round(random() * 4)))
write('hypots.txt', several, Math.hypot)

// the base, then the text, with numbers of up to 80 digits in each base, and larger than any
const integers = [...parsed, '0X', '-0x', '0x0x1', '+0XfF.5', '-12.9px', 'zz', 'Zz9 9', '08', '000123456789012345678901234567890', '9007199254740993', '-9007199254740993'].flatMap((s) => [0, 10, 16, 36].map((base) => [base, s]))
for (let base = 2; base <= 36; base++) {
  for (const digits of [3, 12, 20, 40, 80]) integers.push([base, (digits % 8 ? '-' : '00') + Array.from({ length: digits }, () => Math.floor(random() * base).toString(base)).join('') + ['', 'z', '.5', ' 1'][base % 4]])
  integers.push([base, '1' + '0'.repeat(60) + '1'], [base, (base - 1).toString(base).repeat(1100)])
}
integers.push([1, '1'], [37, '1'], [-1, '1'], [2 ** 31, '1'])
texts('integer.txt', integers.map(([base, s]) => [bits(parseInt(s, base)), JSON.stringify(base + ' ' + s)]))
