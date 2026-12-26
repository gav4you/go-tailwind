// Builds the @import fixtures: self-written stylesheets that import each other
// through the Tailwind 3 CLI and postcss-import 15.1.0.
// Run: node make-import-fixtures.cjs
//   reads  ../testdata/imports/cases.json [{name, files: {path: text},
//          links: {path: target}, input, content}] (input: default in.css)
//   writes ../testdata/imports/expected.json {name: {cli, postcss, inline}},
//          each {css, warnings} or {error}, with the case's directory as DIR:
//          cli     the CLI with --no-autoprefixer (it prints no warnings)
//          postcss postcss([tailwindcss(config)])
//          inline  postcss([postcss-import, tailwindcss(config)])
// The config is Tailwind's default without preflight.
// fuzz/imports.mjs records random projects with the same function: what postcss-import
// alone makes of them, as imported, and what the CLI does. In their files /ROOT/ stands
// for the case's directory.
const fs = require('fs'), path = require('path'), os = require('os');
const postcss = require('postcss'), atImport = require('postcss-import'), tailwindcss = require('tailwindcss');
const pkg = path.join(__dirname, 'node_modules', 'tailwindcss');
const command = require.resolve('tailwindcss/lib/cli/build/plugin');

/** What the command does after it has read its arguments. */
async function cli(args) {
  delete require.cache[command]; // which remembers the config
  const say = console.error;
  console.error = () => {};
  try {
    await (await require(command).createProcessor(args, args['--config'])).build();
  } finally {
    console.error = say;
  }
  return { css: fs.readFileSync(args['--output'], 'utf8') };
}

/**
 * Adds to a case what the pipelines with these names make of it. Returns null if its
 * stylesheets import each other without an end, or if something crashes at them.
 */
async function record(project, names) {
  const { files, links, input = 'in.css', content = '' } = project;
  const dir = fs.realpathSync.native(fs.mkdtempSync(path.join(os.tmpdir(), 'go4wind-import-')));
  const inCSS = dir.replaceAll(path.sep, '/');
  const put = (name, write) => { const file = path.join(dir, name); fs.mkdirSync(path.dirname(file), { recursive: true }); write(file); };
  for (const name in files) put(name, (file) => fs.writeFileSync(file, files[name].replaceAll('/ROOT/', inCSS + '/')));
  for (const name in links) put(name, (file) => fs.symlinkSync(links[name], file));
  put('node_modules/tailwindcss', (file) => fs.symlinkSync(pkg, file));
  process.chdir(dir);

  const from = path.join(dir, input);
  const config = { content: [{ raw: content }], corePlugins: { preflight: false } };
  // In a circle of imports with media queries these can double each time around
  const loads = {};
  const load = (file) => {
    // Windows finds a.css also as a.css/, and postcss-import takes that for another file
    if (/[\\/]$/.test(file)) throw new RangeError('no file');
    loads[file] = (loads[file] ?? 0) + 1;
    if (loads[file] > 8) throw new RangeError('endless');
    return require('postcss-import/lib/load-content')(file);
  };
  const run = async (...plugins) => {
    const result = await postcss(plugins).process(fs.readFileSync(from, 'utf8'), { from });
    return { css: result.css, warnings: result.warnings().map(String) };
  };
  const pipelines = {
    imported: () => run(atImport({ load })),
    postcss: () => run(tailwindcss(config)),
    inline: () => run(atImport({ load }), tailwindcss(config)),
    cli: () => {
      const conf = path.join(dir, 'tailwind.config.cjs');
      fs.writeFileSync(conf, 'module.exports = ' + JSON.stringify(config));
      return cli({ '--input': from, '--output': path.join(dir, 'out.css'), '--config': conf, '--no-autoprefixer': true });
    },
  };
  const results = {};
  let crashed = false;
  for (const name of names) {
    try {
      results[name] = await pipelines[name]();
    } catch (e) {
      results[name] = { error: e.message };
      crashed ||= e instanceof TypeError || e instanceof RangeError;
    }
    if (crashed) break;
  }
  process.chdir(__dirname);
  fs.rmSync(dir, { recursive: true });
  const inDIR = (value, key) => {
    if (Array.isArray(value)) return value.map((v) => inDIR(v, key));
    if (typeof value === 'object') return Object.fromEntries(Object.entries(value).map(([key, v]) => [key, inDIR(v, key)]));
    const text = value.replaceAll(inCSS, 'DIR').replaceAll(dir, 'DIR');
    // On Windows, a path in a message has `\`
    return key === 'css' ? text : text.replaceAll(path.sep, '/');
  };
  return crashed ? null : { ...project, ...inDIR(results) };
}

async function main() {
  const folder = path.join(__dirname, '..', 'testdata', 'imports');
  const cases = JSON.parse(fs.readFileSync(path.join(folder, 'cases.json'), 'utf8'));
  const expected = {};
  for (const c of cases) {
    const { cli, postcss, inline } = await record(c, ['cli', 'postcss', 'inline']);
    expected[c.name] = { cli, postcss, inline };
  }
  fs.writeFileSync(path.join(folder, 'expected.json'), JSON.stringify(expected, null, 1) + '\n');
  console.log(cases.length, 'cases');
}

module.exports = { record };
if (require.main === module) main();
