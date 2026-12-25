// PM decision 8, first pass (kept for the record; superseded). It compared
// the stylesheet Postiz v2.26.4 ships (testdata/ref/shipped/0hyfa9l_9i0cn.css)
// with npm lightningcss run on the *expanded*-Sass pipeline output
// (testdata/ref/postiz-pipeline.css) and left 25 rules different. The causes
// were found later (NOTES.md, "Shipped CSS"): Postiz builds from *compressed*
// Sass, and Turbopack passes include = MediaRangeSyntax | Nesting. The exact
// chain is reference/make-shipped.cjs; in Go it is `go4wind -pipeline next`.
//
// Next 16.4.6 builds with Turbopack, which minifies CSS with the Rust crate
// lightningcss 1.0.0-alpha.72 (the path is in @next/swc-win32-x64-msvc
// 16.4.6's binary). npm lightningcss 1.33.0 is built from that same crate
// version (its Cargo.toml at tag v1.33.0), and Postiz's lockfile pins it too
// (through vite). This script runs it as the bundler stage on our output and compares.
//
// Run: node compare-shipped.cjs    (Node, analysis only; no build needs it)
//   writes out/shipped-ours.min.css (our sheet minified like the bundler)
//          out/shipped.pretty.css, out/shipped-ours.pretty.css,
//          out/pipeline.pretty.css (lightningcss's non-minified print, no
//          targets: a normaliser that keeps the rules as they are)
//   then compare rule by rule with: go run ./cmd/twdiff <a> <b>
const fs = require('fs'), path = require('path');
const { transform, browserslistToTargets } = require('lightningcss');
const browserslist = require('browserslist');
const ref = (f) => path.join(__dirname, '..', 'testdata', 'ref', f);
const out = (f) => path.join(__dirname, 'out', f);
fs.mkdirSync(path.join(__dirname, 'out'), { recursive: true });
const pipeline = fs.readFileSync(ref('postiz-pipeline.css'));
const shipped = fs.readFileSync(ref('shipped/0hyfa9l_9i0cn.css'));
const pretty = (code) => transform({ filename: 'x.css', code, minify: false }).code;
const lines = (b) => b.toString().replace(/}/g, '}\n').split('\n');
const webkit = (b) => (b.toString().match(/-webkit-/g) || []).length;
// Next's default targets without a browserslist config are chrome 111,
// edge 111, firefox 111, safari 16.4 (modern-browserslist-target.js). The
// shipped sheet keeps `min-width` media queries, which lightningcss only does
// below Safari 16.4 (range syntax needs 16.4); prefixes are the same either
// way. Both are reported.
for (const safari of ['16.4', '16.3']) {
  const targets = browserslistToTargets(browserslist(`chrome 111, edge 111, firefox 111, safari ${safari}`));
  const min = transform({ filename: 'postiz.css', code: pipeline, minify: true, targets }).code;
  const a = lines(shipped), b = lines(min);
  const diff = [];
  for (let i = 0; i < Math.max(a.length, b.length); i++) if (a[i] !== b[i]) diff.push(i);
  console.log(`targets safari ${safari}: ${min.length} bytes vs shipped ${shipped.length}; ${diff.length} of ${a.length} rule lines differ; -webkit- ${webkit(min)} vs ${webkit(shipped)}`);
  if (safari === '16.3') {
    for (const i of diff) console.log('  shipped:', a[i], '\n  ours:   ', b[i]);
    fs.writeFileSync(out('shipped-ours.min.css'), min);
    fs.writeFileSync(out('shipped-ours.pretty.css'), pretty(min));
  }
}
fs.writeFileSync(out('shipped.pretty.css'), pretty(shipped));
fs.writeFileSync(out('pipeline.pretty.css'), pretty(pipeline));
