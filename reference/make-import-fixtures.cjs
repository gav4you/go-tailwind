// Builds the @import fixtures: self-written stylesheets that import each other
// through the Tailwind 3.4.17 CLI and postcss-import 15.1.0.
// Run: node make-import-fixtures.cjs
//   reads  ../testdata/imports/cases.json [{name, files: {path: text},
//          links: {path: target}, input, content}] (input: default in.css)
//   writes ../testdata/imports/expected.json {name: {cli, postcss, inline}},
//          each {css, warnings} or {error}, with the case's directory as DIR:
//          cli     the CLI with --no-autoprefixer (it prints no warnings)
//          postcss postcss([tailwindcss(config)])
//          inline  postcss([postcss-import, tailwindcss(config)])
// The config is Tailwind's default without preflight.
const fs = require('fs'), path = require('path'), os = require('os');
const { execFile } = require('child_process');
const postcss = require('postcss'), atImport = require('postcss-import'), tailwindcss = require('tailwindcss');
const td = path.join(__dirname, '..', 'testdata', 'imports');
const pkg = path.join(__dirname, 'node_modules', 'tailwindcss');
const tmp = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), 'gotw-import-')));
const cases = JSON.parse(fs.readFileSync(path.join(td, 'cases.json'), 'utf8'));
const config = c => ({ content: [{ raw: c.content || '' }], corePlugins: { preflight: false } });
const put = (file, write) => { fs.mkdirSync(path.dirname(file), { recursive: true }); write(file); };

const cli = (c, dir, input) => new Promise(done => {
  const conf = path.join(dir, 'tailwind.config.cjs'), out = path.join(dir, 'out.css');
  fs.writeFileSync(conf, 'module.exports = ' + JSON.stringify(config(c)));
  execFile(process.execPath, [path.join(pkg, 'lib', 'cli.js'), '-c', conf, '-i', input, '-o', out, '--no-autoprefixer'], { cwd: dir }, (err, _, stderr) => {
    if (!err && fs.existsSync(out)) return done({ css: fs.readFileSync(out, 'utf8') });
    const m = /(?:CssSyntaxError|Error): ([^]*?)(?:\n\n|\n {4}at )/.exec(stderr);
    done({ error: m ? m[1] : stderr });
  });
});

(async () => {
  const expected = {};
  for (const c of cases) {
    const dir = path.join(tmp, c.name), input = path.join(dir, c.input || 'in.css');
    for (const f in c.files) put(path.join(dir, f), p => fs.writeFileSync(p, c.files[f]));
    for (const l in c.links) put(path.join(dir, l), p => fs.symlinkSync(c.links[l], p));
    put(path.join(dir, 'node_modules', 'tailwindcss'), p => fs.symlinkSync(pkg, p));
    const res = expected[c.name] = { cli: cli(c, dir, input) };
    process.chdir(dir);
    for (const [name, plugins] of [['postcss', []], ['inline', [atImport()]]]) {
      try {
        const r = await postcss([...plugins, tailwindcss(config(c))]).process(fs.readFileSync(input, 'utf8'), { from: input });
        res[name] = { css: r.css, warnings: r.warnings().map(String) };
      } catch (e) {
        res[name] = { error: e.message };
      }
    }
    if (Object.keys(expected).length % os.cpus().length === 0) await Promise.all(Object.values(expected).map(e => e.cli));
  }
  for (const name in expected) {
    expected[name].cli = await expected[name].cli;
    const dir = JSON.stringify(path.join(tmp, name)).slice(1, -1);
    expected[name] = JSON.parse(JSON.stringify(expected[name]).replaceAll(dir, 'DIR'));
  }
  fs.writeFileSync(path.join(td, 'expected.json'), JSON.stringify(expected, null, 1) + '\n');
  process.chdir(__dirname);
  fs.rmSync(tmp, { recursive: true, force: true });
  console.log(cases.length, 'cases');
})().catch(e => { console.error(e); process.exit(1); });
