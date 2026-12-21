// PM decision 10a/10c: test inputs from lightningcss's own unit tests.
// Reads src/lib.rs of a lightningcss clone at v1.33.0 (crate
// 1.0.0-alpha.72, MPL-2.0), takes the first argument of every call to
// test(), minify_test() and prefix_test() that is a string literal (plain,
// raw or inside indoc!), and runs each input through npm lightningcss 1.33.0
// with Turbopack's options (as make-lightningcss-fixtures.cjs). The
// upstream expected outputs are not used: upstream tests use other options.
// Run: node harvest-lightningcss-tests.cjs <clone>
//   writes ../testdata/lightningcss/upstream.json: [[input, output], ...]
//   (distinct inputs, in source order)
const fs = require('fs'), path = require('path');
const { transform, browserslistToTargets, Features } = require('lightningcss');
const browserslist = require('browserslist');
const clone = process.argv[2];
if (!clone) throw new Error('usage: node harvest-lightningcss-tests.cjs <lightningcss clone at v1.33.0>');
const cargo = fs.readFileSync(path.join(clone, 'Cargo.toml'), 'utf8');
if (!/^version = "1\.0\.0-alpha\.72"$/m.test(cargo)) throw new Error('clone is not crate 1.0.0-alpha.72');
const npmVer = JSON.parse(fs.readFileSync(path.join(__dirname, 'node_modules', 'lightningcss', 'package.json'), 'utf8')).version;
if (npmVer !== '1.33.0') throw new Error('npm lightningcss must be 1.33.0, not ' + npmVer);
const targets = browserslistToTargets(browserslist('chrome 111, edge 111, firefox 111, safari 16.4'));
const run = (css) => {
  try {
    return transform({ filename: 'input.css', code: Buffer.from(css), minify: true, errorRecovery: true,
      targets, include: Features.MediaRangeSyntax | Features.Nesting }).code.toString();
  } catch (e) { return 'ERROR: ' + (e.message || String(e)); }
};
const src = fs.readFileSync(path.join(clone, 'src', 'lib.rs'), 'utf8').replace(/\r\n/g, '\n'); // a Windows checkout has CRLF
// readLit parses a Rust string literal at i (after whitespace), or returns null.
function readLit(i) {
  while (/\s/.test(src[i])) i++;
  if (src.startsWith('indoc!', i)) {
    i += 6;
    while (/\s/.test(src[i])) i++;
    if (src[i] !== '{' && src[i] !== '(') return null;
    const r = readLit(i + 1);
    if (!r) return null;
    return { s: indoc(r.s) };
  }
  if (src[i] === 'r') {
    let j = i + 1, h = 0;
    while (src[j] === '#') { h++; j++; }
    if (src[j] !== '"') return null;
    const end = '"' + '#'.repeat(h);
    const k = src.indexOf(end, j + 1);
    return { s: src.slice(j + 1, k) };
  }
  if (src[i] !== '"') return null;
  let s = '', j = i + 1;
  for (;;) {
    const c = src[j];
    if (c === '"') break;
    if (c === '\\') {
      const n = src[j + 1];
      if (n === 'n') { s += '\n'; j += 2; }
      else if (n === 't') { s += '\t'; j += 2; }
      else if (n === 'r') { s += '\r'; j += 2; }
      else if (n === '0') { s += '\0'; j += 2; }
      else if (n === '\\' || n === '"' || n === "'") { s += n; j += 2; }
      else if (n === '\n' || n === '\r') { j += 1; while (/\s/.test(src[j])) j++; }
      else if (n === 'u') { const k = src.indexOf('}', j); s += String.fromCodePoint(parseInt(src.slice(j + 3, k), 16)); j = k + 1; }
      else if (n === 'x') { s += String.fromCharCode(parseInt(src.slice(j + 2, j + 4), 16)); j += 4; }
      else throw new Error('escape \\' + n + ' at ' + j);
    } else { s += c; j++; }
  }
  return { s };
}
// indoc: strip the common leading whitespace and a leading newline.
function indoc(s) {
  if (s.startsWith('\n')) s = s.slice(1);
  const lines = s.split('\n');
  let min = Infinity;
  for (const l of lines) if (l.trim()) min = Math.min(min, l.match(/^ */)[0].length);
  return lines.map((l) => l.slice(Math.min(min, l.length))).join('\n');
}
const seen = new Set(), out = [];
const re = /\b(minify_test|prefix_test|test)\(/g;
let m, calls = 0, lits = 0;
while ((m = re.exec(src))) {
  if (/fn\s+$/.test(src.slice(Math.max(0, m.index - 4), m.index))) continue;
  calls++;
  const r = readLit(m.index + m[0].length);
  if (!r) continue;
  lits++;
  if (seen.has(r.s)) continue;
  seen.add(r.s);
  out.push([r.s, run(r.s)]);
}
const dest = path.join(__dirname, '..', 'testdata', 'lightningcss', 'upstream.json');
fs.writeFileSync(dest, '[' + out.map((e) => JSON.stringify(e)).join(',\n') + ']\n');
console.log(`${calls} calls, ${lits} with a literal input, ${out.length} distinct`);
