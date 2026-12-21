// Records how npm lightningcss 1.33.0 (crate 1.0.0-alpha.72) classifies
// every declaration of the oracle corpora: typed, or Property::Unparsed
// (PM decision 10a: the Go port must hold a declaration unparsed exactly
// when upstream does). A Declaration visitor sees the parsed sheet before
// minification; custom and unknown properties are skipped.
//   node reference/make-parse-classes.cjs
// writes testdata/lightningcss/classes.json.gz:
//   {corpus: {input: "name:t name:u ..." (sorted) | "ERROR"}}
const fs = require('fs');
const path = require('path');
const zlib = require('zlib');
const { transform } = require('lightningcss');

const dir = path.join(__dirname, '..', 'testdata', 'lightningcss');
const read = (f) => {
  let b = fs.readFileSync(path.join(dir, f));
  if (f.endsWith('.gz')) b = zlib.gunzipSync(b);
  const v = JSON.parse(b.toString('utf8'));
  return Array.isArray(v) ? v : Object.values(v);
};
const corpora = {
  decls: ['decls.json', true], rules: ['rules.json', false], heldout: ['heldout.json', false],
  upstream: ['upstream.json', false], 'twfull-decls': ['twfull-decls.json.gz', true],
};
const classify = (css) => {
  const out = [];
  try {
    transform({
      filename: 'input.css', code: Buffer.from(css), errorRecovery: true,
      visitor: {
        Declaration(d) {
          if (d.property === 'custom') return;
          if (d.property === 'unparsed') out.push(d.value.propertyId.property + ':u');
          else out.push(d.property + ':t');
        },
      },
    });
  } catch (e) {
    return 'ERROR';
  }
  return out.sort().join(' ');
};
const result = {};
for (const [name, [file, wrap]] of Object.entries(corpora)) {
  const m = {};
  for (const [input] of read(file)) {
    const css = wrap ? 'a{' + input + '}' : input;
    m[css] = classify(css);
  }
  result[name] = m;
  console.log(name, Object.keys(m).length);
}
fs.writeFileSync(path.join(dir, 'classes.json.gz'), zlib.gzipSync(JSON.stringify(result)));
