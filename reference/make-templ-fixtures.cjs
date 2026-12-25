// PM decision 9b: what Tailwind 3 itself extracts from templ and Go
// sources, as the oracle for the Go extractor (TestTemplContent in go4wind/).
// Runs Tailwind as a PostCSS plugin over the hand-written fixtures in
// testdata/templ/ (no templ toolchain needed) with the default theme and
//   content: ['./**/*.{templ,go}']   (globs relative to cwd = testdata/templ)
// and writes testdata/templ/expected.json:
//   files: the files fast-glob matched (relative, sorted)
//   hit:   candidates that produced CSS (classCache keys, sorted)
//   miss:  candidates that produced nothing (notClassCache, sorted)
//   css:   postcss([tailwindcss]) output for "@tailwind utilities;"
//   cliCss: the Tailwind CLI binary's output for the same input and content,
//           with --no-autoprefixer (the config file is written to the OS temp
//           dir; the CLI resolves content from cwd = testdata/templ)
//   nextCss: css through npm lightningcss 1.33.0 with Turbopack's options (as
//           in make-lightningcss-fixtures.cjs): what `go4wind -pipeline next` must give
// Run: cd reference && node make-templ-fixtures.cjs
const fs = require('fs'), path = require('path');
const postcss = require('postcss');
const tailwind = require('tailwindcss');
const shared = require('tailwindcss/lib/lib/sharedState');
const fg = require('fast-glob');
const os = require('os');
const { spawnSync } = require('child_process');
const { transform, browserslistToTargets, Features } = require('lightningcss');
const browserslist = require('browserslist');
if (JSON.parse(fs.readFileSync(path.join(__dirname, 'node_modules', 'lightningcss', 'package.json'), 'utf8')).version !== '1.33.0') throw new Error('lightningcss must be 1.33.0');
const next = (css) => transform({ filename: 'input.css', code: Buffer.from(css), minify: true, errorRecovery: true,
  targets: browserslistToTargets(browserslist('chrome 111, edge 111, firefox 111, safari 16.4')),
  include: Features.MediaRangeSyntax | Features.Nesting }).code.toString();
if (require('tailwindcss/package.json').version !== require('./package.json').dependencies.tailwindcss) throw new Error('run npm ci first');
const dir = path.join(__dirname, '..', 'testdata', 'templ');
const content = ['./**/*.{templ,go}'];
process.chdir(dir);
const input = '@tailwind utilities;\n';
function cli() {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'templ-fixtures-'));
  const cfg = path.join(tmp, 'tailwind.config.cjs'), inp = path.join(tmp, 'input.css'), outp = path.join(tmp, 'out.css');
  fs.writeFileSync(cfg, 'module.exports = ' + JSON.stringify({ content, theme: {}, plugins: [] }) + ';\n');
  fs.writeFileSync(inp, input);
  const bin = path.join(__dirname, 'node_modules', 'tailwindcss', 'lib', 'cli.js');
  const r = spawnSync(process.execPath, [bin, '-c', cfg, '-i', inp, '-o', outp, '--no-autoprefixer'], { cwd: dir, stdio: ['ignore', 'inherit', 'inherit'] });
  if (r.status !== 0) throw new Error('tailwind CLI failed');
  const css = fs.readFileSync(outp, 'utf8');
  fs.rmSync(tmp, { recursive: true, force: true });
  return css;
}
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
    cliCss: cli(),
    nextCss: next(res.css),
  };
  fs.writeFileSync(path.join(dir, 'expected.json'), JSON.stringify(out, null, 1) + '\n');
  console.log('files', out.files.length, 'hit', out.hit.length, 'miss', out.miss.length, 'css bytes', out.css.length);
}).catch((e) => { console.error(e); process.exit(1); });
