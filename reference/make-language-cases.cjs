// Writes how Intl.NumberFormat writes numbers in English, with options, to
// internal/jslang/testdata/numbers.jsonl for the test there: a line is the
// options, the number as a text, and the result, or the name of the error.
//
//   node make-language-cases.cjs [COUNT [SEED [FILE]]]
const fs = require('fs'), path = require('path')
const [count = 600, seed = 1, file = path.join(__dirname, '../internal/jslang/testdata/numbers.jsonl')] = process.argv.slice(2)
let state = seed >>> 0
const random = () => {
  state = (state + 0x6d2b79f5) | 0
  let t = Math.imul(state ^ (state >>> 15), 1 | state)
  t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
  return ((t ^ (t >>> 14)) >>> 0) / 4294967296
}
const below = (n) => Math.floor(random() * n)
const pick = (list) => list[below(list.length)]
const special = [0, -0, 1, -1, 0.5, 1.5, 2.5, -2.5, 0.05, 0.005, 0.0005, 0.00049, 999, 1000, 9999, 9999.9995, 10000, 1e6, 999999.9999,
  1e21, 1.7976931348623157e308, 5e-324, 2 ** 53, 0.1 + 0.2, 1.005, 8.345, NaN, Infinity, -Infinity, 0.995, 99.95, 1e-7]
const number = () => {
  switch (below(6)) {
    case 0: return pick(special)
    case 1: return below(2e6) - 1e6
    case 2: return Math.round((random() - 0.3) * 1e6) / 10 ** below(7)
    case 3: return (random() - 0.5) * 10 ** (below(40) - 12)
    case 4: return Number(`${below(100000)}e${below(30) - 15}`)
  }
  return random() * 10 ** below(6)
}
const digits = () => (random() < 0.05 ? pick([-1, 0, 22, 101, 2.7, NaN, true]) : below(random() < 0.2 ? 21 : 6))
const options = () => {
  const o = {}
  const names = ['minimumFractionDigits', 'maximumFractionDigits', 'minimumSignificantDigits', 'maximumSignificantDigits', 'minimumIntegerDigits']
  if (random() < 0.7) for (const name of names.slice(0, 2)) if (random() < 0.6) o[name] = digits()
  if (random() < 0.3) for (const name of names.slice(2, 4)) if (random() < 0.6) o[name] = digits()
  if (random() < 0.15) o[names[4]] = digits()
  if (random() < 0.6) o.useGrouping = pick([true, false, 'auto', 'always', 'min2', 'true', 'false', ''])
  if (random() < 0.15) o.style = pick(['percent', 'decimal'])
  return o
}
let out = ''
for (let i = 0; i < count; i++) {
  const o = options(), x = number()
  let text, error
  try {
    text = new Intl.NumberFormat('en-US', o).format(x)
  } catch (e) {
    error = e.name
  }
  // JSON has no NaN
  const listed = Object.fromEntries(Object.entries(o).map(([k, v]) => [k, Number.isNaN(v) ? 'NaN' : v]))
  out += JSON.stringify([listed, Object.is(x, -0) ? '-0' : String(x), text ?? null, error ?? null]) + '\n'
}
fs.mkdirSync(path.dirname(file), { recursive: true })
fs.writeFileSync(file, out)
