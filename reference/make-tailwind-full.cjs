// PM decision 10c: Tailwind 3's full utility set as a lightningcss
// corpus. Tailwind (postcss plugin, default theme, no plugins) with
// safelist [{pattern: /.*/}] and no content generates every utility and
// component class it can name, without variants. Its output goes through
// npm lightningcss 1.33.0 with Turbopack's options (as
// make-lightningcss-fixtures.cjs).
// Run: node make-tailwind-full.cjs
//   writes ../testdata/lightningcss/
//     twfull.css.gz       the Tailwind output (input of the Next step)
//     twfull.next.css.gz  lightningcss's output for it
//     twfull-decls.json.gz every distinct declaration, alone in a{}: [[input, output], ...]
const fs = require('fs'), path = require('path'), zlib = require('zlib');
const postcss = require('postcss'), tailwind = require('tailwindcss');
const { transform, browserslistToTargets, Features } = require('lightningcss');
const browserslist = require('browserslist');
const ver = (p) => JSON.parse(fs.readFileSync(path.join(__dirname, 'node_modules', p, 'package.json'), 'utf8')).version;
const pinned = require('./package.json').dependencies;
if (['lightningcss', 'tailwindcss'].some((p) => ver(p) !== pinned[p])) throw new Error('run npm ci first');
const targets = browserslistToTargets(browserslist('chrome 111, edge 111, firefox 111, safari 16.4'));
const run = (css) => {
  try {
    return transform({ filename: 'input.css', code: Buffer.from(css), minify: true, errorRecovery: true,
      targets, include: Features.MediaRangeSyntax | Features.Nesting }).code.toString();
  } catch (e) { return 'ERROR: ' + (e.message || String(e)); }
};
(async () => {
  const res = await postcss([tailwind({ content: [{ raw: '' }], safelist: [{ pattern: /.*/ }], theme: {}, plugins: [] })])
    .process('@tailwind base;\n@tailwind components;\n@tailwind utilities;\n', { from: undefined });
  const out = path.join(__dirname, '..', 'testdata', 'lightningcss');
  const gz = (f, s) => fs.writeFileSync(path.join(out, f), zlib.gzipSync(Buffer.from(s), { level: 9, mtime: 0 }));
  gz('twfull.css.gz', res.css);
  gz('twfull.next.css.gz', run(res.css));
  const decls = new Map();
  res.root.walkDecls((d) => {
    const k = d.prop + ':' + d.value + (d.important ? '!important' : '');
    if (!decls.has(k)) decls.set(k, run('a{' + k + '}'));
  });
  gz('twfull-decls.json.gz', '[' + [...decls].map((e) => JSON.stringify(e)).join(',\n') + ']\n');
  console.log(res.css.length, 'bytes,', decls.size, 'distinct declarations');
})();
