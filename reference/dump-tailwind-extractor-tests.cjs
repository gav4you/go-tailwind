// Turns Tailwind's own extractor tests (tailwindcss v3.4.17
// tests/default-extractor.test.js, MIT, copied verbatim into
// reference/tailwind-tests/) into Go test data (PM decision 5).
// The test file is evaluated with tiny stand-ins for jest's test/it.each/
// beforeEach/expect; the real compiled defaultExtractor (tailwindcss 3.4.17)
// is wrapped to record each input and its exact output, and every
// toContain / not.toContain assertion is recorded and checked against it.
// Run: node dump-tailwind-extractor-tests.cjs
//   writes ../testdata/tailwind-extractor-tests.json
//          [{name, input, out, includes, excludes}]
const fs = require('fs'), path = require('path');
const real = require('tailwindcss/lib/lib/defaultExtractor').defaultExtractor;
const src = fs.readFileSync(path.join(__dirname, 'tailwind-tests', 'default-extractor.test.js'), 'utf8')
  .replace(/^import .*$/gm, '');
const cases = [];
let current = null;
const hooks = [];
const createDefaultExtractor = (ctx) => {
  const ex = real(ctx);
  return (input) => {
    const out = ex(input);
    current.calls.push({ input, out });
    return out;
  };
};
const runCase = (name, fn, args) => {
  current = { name, calls: [], includes: [], excludes: [] };
  hooks.forEach((h) => h());
  fn(...args);
  if (current.calls.length !== 1) throw new Error(`${name}: ${current.calls.length} extractor calls`);
  const { input, out } = current.calls[0];
  for (const s of current.includes) if (!out.includes(s)) throw new Error(`${name}: JS output lacks ${s}`);
  for (const s of current.excludes) if (out.includes(s)) throw new Error(`${name}: JS output has ${s}`);
  cases.push({ name, input, out, includes: current.includes, excludes: current.excludes });
};
const test = (name, fn) => runCase(name, fn, []);
const it = { each: (table) => (name, fn) => table.forEach((row, i) => runCase(name.replace('%#', String(i)), fn, row)) };
const expect = (actual) => ({
  toContain: (v) => current.includes.push(v),
  not: { toContain: (v) => current.excludes.push(v) },
});
const beforeEach = (fn) => hooks.push(fn);
new Function('html', 'createDefaultExtractor', 'test', 'it', 'expect', 'beforeEach', src)(
  String.raw, createDefaultExtractor, test, it, expect, beforeEach);
fs.writeFileSync(path.join(__dirname, '..', 'testdata', 'tailwind-extractor-tests.json'), JSON.stringify(cases, null, 1) + '\n');
console.log(cases.length, 'cases,', cases.reduce((n, c) => n + c.includes.length + c.excludes.length, 0), 'assertions (all pass on the real extractor)');
