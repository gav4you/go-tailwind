// What Tailwind 3.4.17 makes of a project with a Go back end and a Node front
// end, as the oracle for TestMixedContent (gotw/) and examples/mixed.
//
// 1. testdata/mixed/ has a small file of every type that such a project has
//    class names in. Tailwind runs over them as a PostCSS plugin with the
//    default theme and the globs that gotw.Options{Frontend: {"web"}} uses.
//    Writes testdata/mixed/expected.json:
//      content:    the globs (cwd = testdata/mixed)
//      candidates: per file, everything Tailwind looked up as a class, sorted
//      css:        postcss([tailwindcss]) output for "@tailwind utilities;"
//      cliCss:     the Tailwind CLI's output for the same, --no-autoprefixer
//      nextCss:    css through npm lightningcss 1.33.0 with Turbopack's options
// 2. examples/mixed/ is an app that can be run. Writes web/tailwind.json (the
//    export of web/tailwind.config.js that gotw reads) and static/app.css (the
//    stylesheet, by the Tailwind CLI).
// Run: cd reference && node make-mixed-fixtures.cjs
const fs = require('fs'), os = require('os'), path = require('path');
const { spawnSync } = require('child_process');
const postcss = require('postcss');
const tailwind = require('tailwindcss');
const resolveConfig = require('tailwindcss/resolveConfig');
const shared = require('tailwindcss/lib/lib/sharedState');
const fg = require('fast-glob');
const { transform, browserslistToTargets, Features } = require('lightningcss');
const browserslist = require('browserslist');
if (require('tailwindcss/package.json').version !== '3.4.17') throw new Error('tailwindcss must be 3.4.17');
if (JSON.parse(fs.readFileSync(path.join(__dirname, 'node_modules', 'lightningcss', 'package.json'), 'utf8')).version !== '1.33.0') throw new Error('lightningcss must be 1.33.0');

const next = (css) => transform({ filename: 'input.css', code: Buffer.from(css), minify: true, errorRecovery: true,
  targets: browserslistToTargets(browserslist('chrome 111, edge 111, firefox 111, safari 16.4')),
  include: Features.MediaRangeSyntax | Features.Nesting }).code.toString();

// The globs of gotw's Frontend option (gotw/frontend.go) for a front end in
// web/, whose config has globs of its own or not.
const frontend = (own) => [...own.map((g) => g.replace(/^(!?)(\.\/)?/, '$1web/')),
  './**/*.{templ,go,gohtml,gotmpl,tmpl,tpl,html}', '!./**/node_modules',
  ...(own.length ? [] : ['web/**/*.{html,js,jsx,mjs,cjs,ts,tsx,mts,cts,vue,svelte,astro,md,mdx}', '!web/{public,static}/**/*.{js,mjs,cjs}']),
  '!web/**/node_modules', '!web/{dist,build,out,coverage}'];

function cli(cwd, config, input, args) {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'mixed-fixtures-'));
  const cfg = path.join(tmp, 'tailwind.config.cjs'), inp = path.join(tmp, 'input.css'), out = path.join(tmp, 'out.css');
  fs.writeFileSync(cfg, config);
  fs.writeFileSync(inp, input);
  const bin = path.join(__dirname, 'node_modules', 'tailwindcss', 'lib', 'cli.js');
  const r = spawnSync(process.execPath, [bin, '-c', cfg, '-i', inp, '-o', out, ...args], { cwd, stdio: 'inherit' });
  if (r.status !== 0) throw new Error('tailwind CLI failed');
  const css = fs.readFileSync(out, 'utf8');
  fs.rmSync(tmp, { recursive: true });
  return css;
}

// run is postcss([tailwindcss]): the CSS, and all that was looked up.
async function run(content, input) {
  const before = new Set(shared.contextSourcesMap.keys());
  const { css } = await postcss([tailwind({ content })]).process(input, { from: path.resolve('input.css') });
  const ctxs = [...shared.contextSourcesMap.keys()].filter((c) => !before.has(c));
  if (ctxs.length !== 1) throw new Error('expected one new Tailwind context');
  const looked = [...ctxs[0].classCache.keys(), ...ctxs[0].notClassCache];
  return { css, candidates: [...new Set(looked.filter((c) => typeof c === 'string' && c !== '*'))].sort() };
}

async function files() {
  const dir = path.join(__dirname, '..', 'testdata', 'mixed'), input = '@tailwind utilities;\n';
  process.chdir(dir);
  const content = frontend([]), candidates = {};
  for (const f of fg.sync(content).sort()) candidates[f] = (await run([f], input)).candidates;
  const { css } = await run(content, input);
  const cliCss = cli(dir, 'module.exports = ' + JSON.stringify({ content }), input, ['--no-autoprefixer']);
  fs.writeFileSync('expected.json', JSON.stringify({ content, candidates, css, cliCss, nextCss: next(css) }, null, 1) + '\n');
  console.log(Object.entries(candidates).map(([f, c]) => `${f} ${c.length}`).join(', '), '| css bytes', css.length);
}

function example() {
  const dir = path.join(__dirname, '..', 'examples', 'mixed'), file = path.join(dir, 'web', 'tailwind.config.js');
  const config = require('tailwindcss/loadConfig')(file);
  const resolved = resolveConfig(config);
  const keys = ['darkMode', 'prefix', 'important', 'separator', 'content', 'theme', 'corePlugins', 'safelist', 'blocklist', 'future', 'experimental'];
  fs.writeFileSync(path.join(dir, 'web', 'tailwind.json'), JSON.stringify(Object.fromEntries(keys.map((k) => [k, resolved[k]])), (k, v) => (typeof v === 'function' ? undefined : v)) + '\n');
  const content = frontend(config.content);
  const css = cli(dir, 'module.exports = ' + JSON.stringify({ ...config, content }), '@tailwind base;\n@tailwind components;\n@tailwind utilities;\n', []);
  fs.writeFileSync(path.join(dir, 'static', 'app.css'), css);
  console.log('example', content, css.length);
}

files().then(example).catch((e) => { console.error(e); process.exit(1); });
