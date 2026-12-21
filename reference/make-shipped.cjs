// PM decision 9a: rebuilds the stylesheet Postiz v2.26.4 ships
// (testdata/ref/shipped/0hyfa9l_9i0cn.css) from the sources, the way the
// pinned image's `next build` (Next 16.4.6, Turbopack) makes it, and checks
// that it is byte-identical. Node is needed only to make the references; no
// build needs it.
//
// Steps, each read from the sources (see NOTES "Shipped CSS"):
//  1. Sass 1.97.3 compiles apps/frontend/src/app/global.scss with style
//     "compressed" (Turbopack's sass step runs in production mode). dart-sass
//     starts compressed output with a BOM when the CSS has non-ASCII text.
//     -> out/global.min.css (committed as testdata/ref/global.min.css)
//  2. Postiz's PostCSS config: postcss 8.5.26 + tailwindcss 3.4.17, from
//     apps/frontend (as make-pipeline.cjs). postcss keeps the BOM.
//     -> out/postiz-pipeline.min.css (committed as testdata/ref/)
//  3. Turbopack (turbopack-css process.rs at v16.4.6): strip the BOM, parse
//     with lightningcss 1.0.0-alpha.72 (npm lightningcss 1.33.0 is built from
//     the same crate and the same cssparser 0.37.0 / parcel_selectors 0.28.3)
//     with error_recovery, minify() with targets = Next's browserslist
//     (chrome 111, edge 111, firefox 111, safari 16.4) and include =
//     MediaRangeSyntax | Nesting, then to_css with minify: true and the same
//     targets. -> out/shipped-repro.css, compared with the shipped file.
// Run: node make-shipped.cjs   (after npm install; needs reference/postiz-src)
const fs = require('fs'), path = require('path');
const sass = require('sass');
const postcss = require('postcss');
const tailwindcss = require('tailwindcss');
const { transform, browserslistToTargets, Features } = require('lightningcss');
const browserslist = require('browserslist');
if (require('postcss/package.json').version !== '8.5.26') throw new Error('postcss must be 8.5.26');
const fe = path.join(__dirname, 'postiz-src', 'apps', 'frontend');
const out = (f) => path.join(__dirname, 'out', f);
fs.mkdirSync(path.join(__dirname, 'out'), { recursive: true });
(async () => {
  const scss = path.join(fe, 'src', 'app', 'global.scss');
  const min = sass.compile(scss, { style: 'compressed', loadPaths: [path.join(__dirname, 'node_modules')] }).css;
  fs.writeFileSync(out('global.min.css'), min);
  const cwd = process.cwd();
  process.chdir(fe);
  const tw = (await postcss([tailwindcss({ config: path.join(fe, 'tailwind.config.cjs') })]).process(min, { from: scss, to: scss, map: false })).css;
  process.chdir(cwd);
  fs.writeFileSync(out('postiz-pipeline.min.css'), tw);
  const targets = browserslistToTargets(browserslist('chrome 111, edge 111, firefox 111, safari 16.4'));
  const code = Buffer.from(tw.replace(/^\uFEFF/, ''));
  const shipped = transform({
    filename: scss, code, minify: true, errorRecovery: true,
    targets, include: Features.MediaRangeSyntax | Features.Nesting,
  }).code;
  fs.writeFileSync(out('shipped-repro.css'), shipped);
  const want = fs.readFileSync(path.join(__dirname, '..', 'testdata', 'ref', 'shipped', '0hyfa9l_9i0cn.css'));
  console.log('global.min.css', Buffer.byteLength(min), 'bytes; postiz-pipeline.min.css', Buffer.byteLength(tw),
    'bytes; shipped-repro.css', shipped.length, 'bytes:', shipped.equals(want) ? 'BYTE-IDENTICAL to the shipped sheet' : 'DIFFERS from the shipped sheet');
  if (!shipped.equals(want)) process.exit(1);
})().catch((e) => { console.error(e); process.exit(1); });
