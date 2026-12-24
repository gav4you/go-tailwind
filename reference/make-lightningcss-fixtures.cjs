// PM decision 9a: test data for the Go port of lightningcss (package
// internal/lightningcss/). The oracle is npm lightningcss 1.33.0 (= crate
// 1.0.0-alpha.72, what Next 16.4.6's Turbopack runs) with Turbopack's exact
// options, the same as reference/make-shipped.cjs:
//   errorRecovery, minify, targets = chrome 111, edge 111, firefox 111,
//   safari 16.4, include = MediaRangeSyntax | Nesting.
// Run: node make-lightningcss-fixtures.cjs
//   writes ../testdata/lightningcss/
//     decls.json  every distinct declaration of postiz-pipeline.min.css, alone
//                 in `a{...}`: [[input, output], ...]
//     rules.json  every top-level rule or at-rule of postiz-pipeline.min.css,
//                 alone: [[input, output], ...]
//     heldout.json the 42 fixture outputs (4 fixtures expect errors, so have no css) (testdata/*/expected-postcss.json):
//                 {name: [input, output]}
//   and ../testdata/ref/postiz-pipeline.next.css: postiz-pipeline.css (the
//   expanded-Sass sheet) through the same options, a second whole-sheet
//   reference next to the shipped one.
// Inputs have a leading BOM removed first, as Turbopack does.
const fs = require('fs'), path = require('path');
const postcss = require('postcss');
const { transform, browserslistToTargets, Features } = require('lightningcss');
const browserslist = require('browserslist');
const td = path.join(__dirname, '..', 'testdata');
const targets = browserslistToTargets(browserslist('chrome 111, edge 111, firefox 111, safari 16.4'));
const run = (css) => {
  try {
    return transform({
      filename: 'input.css', code: Buffer.from(css.replace(/^\uFEFF/, '')), minify: true, errorRecovery: true,
      targets, include: Features.MediaRangeSyntax | Features.Nesting,
    }).code.toString();
  } catch (e) { return 'ERROR: ' + (e.message || String(e)); }
};
const sheet = fs.readFileSync(path.join(td, 'ref', 'postiz-pipeline.min.css'), 'utf8').replace(/^\uFEFF/, '');
const root = postcss.parse(sheet);
const decls = new Map();
root.walkDecls((d) => {
  const k = d.prop + ':' + d.value + (d.important ? (d.raws.important || '!important') : '');
  if (!decls.has(k)) decls.set(k, run('a{' + k + '}'));
});
const rules = [];
const seenRules = new Set();
root.each((n) => {
  const s = n.toString();
  if (seenRules.has(s)) return;
  seenRules.add(s);
  rules.push([s, run(s)]);
});
const heldout = {};
for (const dir of ['apply', 'autoprefixer', 'extractor-e2e']) {
  const exp = JSON.parse(fs.readFileSync(path.join(td, dir, 'expected-postcss.json'), 'utf8'));
  for (const [name, v] of Object.entries(exp)) if (v.css !== undefined) heldout[dir + '/' + name] = [v.css, run(v.css)];
}
const out = path.join(td, 'lightningcss');
fs.mkdirSync(out, { recursive: true });
const dump = (f, v) => fs.writeFileSync(path.join(out, f), "[" + v.map((e) => JSON.stringify(e)).join(",\n") + "]\n");
dump('decls.json', [...decls]);
dump('rules.json', rules);
fs.writeFileSync(path.join(out, 'heldout.json'), JSON.stringify(heldout, null, 1) + '\n');
fs.writeFileSync(path.join(td, 'ref', 'postiz-pipeline.next.css'), run(fs.readFileSync(path.join(td, 'ref', 'postiz-pipeline.css'), 'utf8')));
console.log(decls.size, 'decls,', rules.length, 'rules,', Object.keys(heldout).length, 'held-out fixtures');
