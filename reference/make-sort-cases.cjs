// Records in which order Array.prototype.sort leaves lists when the comparison
// contradicts itself, for TestSort in internal/jssort/jssort_test.go, which makes the
// same lists. Node 20 to 26 do the same.
//
// Run: node make-sort-cases.cjs
const fs = require('fs')
const path = require('path')

// The first is an order. The others are none, or hardly one: a can come before b,
// b before c and c before a.
const COMPARISONS = [
  (a, b) => a - b,
  (a, b, m) => ((a * 7 + b * 13) % m) - 3,
  (a, b, m) => ((a ^ b) % m === 0 ? (a % 5) - (b % 5) : a - b),
]

const cases = []
let seed = 1
for (const length of [0, 1, 2, 5, 31, 32, 33, 63, 64, 65, 100, 127, 128, 129, 300, 1000, 4000]) {
  for (const comparison of COMPARISONS.keys()) {
    for (const [run, range] of [[length + 1, 10], [length + 1, 100000], [40, 3], [150, 50]]) {
      const m = 7 + cases.length % 5
      let x = seed = (seed * 48271) % 2147483647
      const list = Array.from({ length }, (_, i) => {
        x = (x * 48271) % 2147483647
        return Math.floor(i / run) * 2 + (x % range) // each run is a little above the one before
      })
      let compared = 0
      const order = list.map((_, i) => i).sort((i, j) => (compared++, COMPARISONS[comparison](list[i], list[j], m)))
      const hash = order.reduce((hash, i) => (Math.imul(hash, 31) + i) >>> 0, 0)
      cases.push({ length, seed, run, range, comparison, m, compared, hash })
    }
  }
}
fs.writeFileSync(path.join(__dirname, '../testdata/sort.json'), `[\n${cases.map((c) => JSON.stringify(c)).join(',\n')}\n]\n`)
console.log(`${cases.length} cases`)
