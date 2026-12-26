// Oracle for the Go extractor port.
// 1. testdata/extractor-cases.json: Tailwind 3's defaultExtractor run on
//    the hand-written lines in extractor-lines.txt (committed: our own text).
// 2. out/postiz-files.txt: the content files fast-glob resolves for the Postiz
//    config, relative to postiz-src (kept in the ignored out/ dir).
// Random texts are in fuzz/extractor.mjs.
// Run: node dump-extractor.cjs
const fs = require('fs'), path = require('path');
const { defaultExtractor } = require('tailwindcss/lib/lib/defaultExtractor');
const fg = require('fast-glob');
const ex = defaultExtractor({ tailwindConfig: { separator: ':', prefix: '' } });
const lines = fs.readFileSync(path.join(__dirname, 'extractor-lines.txt'), 'utf8').split('\n').filter(Boolean);
const cases = lines.map((line) => ({ line, out: ex(line).filter((s) => s !== '!*') }));
fs.writeFileSync(path.join(__dirname, '..', 'testdata', 'extractor-cases.json'), JSON.stringify(cases, null, 1) + '\n');
console.log('cases', cases.length);
const fe = path.join(__dirname, 'postiz-src', 'apps', 'frontend');
if (fs.existsSync(fe)) {
  const cfg = require(path.join(fe, 'tailwind.config.cjs'));
  const pats = cfg.content.map((p) => path.resolve(fe, p).replace(/\\/g, '/'));
  const files = fg.sync(pats, { absolute: true }).map((f) => path.relative(path.join(__dirname, 'postiz-src'), f).replace(/\\/g, '/')).sort();
  fs.mkdirSync(path.join(__dirname, 'out'), { recursive: true });
  fs.writeFileSync(path.join(__dirname, 'out', 'postiz-files.txt'), files.join('\n') + '\n');
  console.log('files', files.length, pats);
}
