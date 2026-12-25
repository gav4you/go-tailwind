// Builds the CLI fixtures: self-written inputs (no third-party CSS) run
// through the Tailwind 3 CLI with the default config.
// Run: node make-apply-fixtures.cjs [dir ...]   (default: apply autoprefixer extractor-e2e layers)
//   reads  ../testdata/<dir>/cases.json   [{name, css, content, autoprefixer, config}]
//          (autoprefixer: true keeps the CLI's default autoprefixer pass,
//          otherwise --no-autoprefixer; config: settings to change)
//   writes ../testdata/<dir>/expected.json {name: {css} | {error}}
//          ../testdata/<dir>/expected-postcss.json: the same inputs through
//          postcss([tailwindcss(config)]) (the PostCSS-plugin pipeline a
//          bundler runs; no autoprefixer, no postcss-import, no formatNodes)
//          ../testdata/default-resolved-config.json
const fs = require('fs'), path = require('path'), os = require('os');
const { spawnSync } = require('child_process');
const resolveConfig = require('tailwindcss/resolveConfig');
const td = path.join(__dirname, '..', 'testdata');
const cfg = resolveConfig({ content: [] });
fs.writeFileSync(path.join(td, 'default-resolved-config.json'), JSON.stringify(
  { darkMode: cfg.darkMode, prefix: cfg.prefix, important: cfg.important, separator: cfg.separator, content: [], theme: cfg.theme, plugins: 0 },
  (k, v) => typeof v === 'function' ? undefined : v));
const bin = path.join(__dirname, 'node_modules', 'tailwindcss', 'lib', 'cli.js');
const postcss = require('postcss');
const tailwindcss = require('tailwindcss');
const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'go4wind-apply-'));
// An error's text as postcss writes it for CSS that is in no file.
const message = s => s.replace('tailwindcss: ', '').replace(path.join(tmp, 'in.css'), '<css input>');
(async () => {
for (const dir of process.argv.slice(2).length ? process.argv.slice(2) : ['apply', 'autoprefixer', 'extractor-e2e', 'layers']) {
const cases = JSON.parse(fs.readFileSync(path.join(td, dir, 'cases.json'), 'utf8'));
const expected = {}, expectedPostcss = {};
for (const c of cases) {
  const config = { content: [{ raw: c.content || '' }], ...c.config };
  try {
    const res = await postcss([tailwindcss(config)])
      .process(c.css, { from: path.join(tmp, 'in.css') });
    expectedPostcss[c.name] = { css: res.css };
  } catch (e) {
    expectedPostcss[c.name] = { error: message(e.message) };
  }
  const conf = path.join(tmp, 'tailwind.config.cjs');
  fs.writeFileSync(conf, 'module.exports = ' + JSON.stringify(config));
  fs.writeFileSync(path.join(tmp, 'in.css'), c.css);
  const outFile = path.join(tmp, 'out.css');
  try { fs.unlinkSync(outFile); } catch {}
  const args = [bin, '-c', conf, '-i', 'in.css', '-o', outFile];
  if (!c.autoprefixer) args.push('--no-autoprefixer');
  const r = spawnSync(process.execPath, args, { cwd: tmp, encoding: 'utf8' });
  if (fs.existsSync(outFile) && r.status === 0) {
    expected[c.name] = { css: fs.readFileSync(outFile, 'utf8') };
  } else {
    const m = /(?:CssSyntaxError|Error): ([^]+?)(?=\n\n|\n +at |$)/.exec(r.stderr); // without the lines of CSS or code
    expected[c.name] = { error: m ? message(m[1]) : r.stderr.trim() };
  }
}
fs.writeFileSync(path.join(td, dir, 'expected.json'), JSON.stringify(expected, null, 1) + '\n');
fs.writeFileSync(path.join(td, dir, 'expected-postcss.json'), JSON.stringify(expectedPostcss, null, 1) + '\n');
console.log(dir, Object.keys(expected).length, 'cases');
}
fs.rmSync(tmp, { recursive: true, force: true });
})().catch(e => { console.error(e); process.exit(1); });
