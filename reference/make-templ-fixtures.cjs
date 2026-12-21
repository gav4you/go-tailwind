// PM decision 9b: what Tailwind 3.4.17 itself extracts from templ and Go
// sources, as the oracle for the Go extractor (TestTemplContent in gotw/).
// Runs Tailwind as a PostCSS plugin over the hand-written fixtures in
// testdata/templ/ (no templ toolchain needed) with the default theme and
//   content: ['./**/*.{templ,go}']   (globs relative to cwd = testdata/templ)
// and writes testdata/templ/expected.json:
//   files: the files fast-glob matched (relative, sorted)
//   hit:   candidates that produced CSS (classCache keys, sorted)
//   miss:  candidates that produced nothing (notClassCache, sorted)
//   css:   postcss([tailwindcss]) output for "@tailwind utilities;"
// Run: cd reference && node make-templ-fixtures.cjs
const fs = require('fs'), path = require('path');
const postcss = require('postcss');
const tailwind = require('tailwindcss');
const shared = require('tailwindcss/lib/lib/sharedState');
const fg = require('fast-glob');
if (require('tailwindcss/package.json').version !== '3.4.17') throw new Error('tailwindcss must be 3.4.17');
const dir = path.join(__dirname, '..', 'testdata', 'templ');
const content = ['./**/*.{templ,go}'];
process.chdir(dir);
const input = '@tailwind utilities;\n';
postcss([tailwind({ content, theme: {}, plugins: [] })]).process(input, { from: path.join(dir, 'input.css') }).then((res) => {
  const ctxs = [...shared.contextSourcesMap.keys()];
  if (ctxs.length !== 1) throw new Error('expected one Tailwind context');
  const ctx = ctxs[0];
  const out = {
    content,
    files: fg.sync(content, { cwd: dir }).sort(),
    hit: [...ctx.classCache.keys()].filter((k) => typeof k === 'string').sort(),
    miss: [...ctx.notClassCache].filter((k) => typeof k === 'string').sort(),
    css: res.css,
  };
  fs.writeFileSync(path.join(dir, 'expected.json'), JSON.stringify(out, null, 1) + '\n');
  console.log('files', out.files.length, 'hit', out.hit.length, 'miss', out.miss.length, 'css bytes', out.css.length);
}).catch((e) => { console.error(e); process.exit(1); });
