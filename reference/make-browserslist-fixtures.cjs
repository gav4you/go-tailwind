// What Tailwind 3's autoprefixer makes of a project's browserslist config, as
// the oracle for tailwind/browserslist.go and autoprefixer_gradient.go
// (TestBrowserslist). Both come bundled in tailwindcss/peers/index.js, which the
// Tailwind CLI uses when a project has no autoprefixer of its own.
// Writes ../testdata/browserslist.json:
//   now:      the time that "last 2 years" counts from
//   queries:  [{ queries, browsers } or { queries, error }], from the bundled
//             browserslist, without the versions of Node.js that it selects
//   projects: [{ name, files, input, env, css } or { …, error }], from the CLI
//             in a folder with these files. One has stdin instead of input: a
//             stylesheet that is in no file.
// Run: cd reference && node make-browserslist-fixtures.cjs
const fs = require('fs'), os = require('os'), path = require('path'), Module = require('module');
const { spawnSync } = require('child_process');
if (require('tailwindcss/package.json').version !== require('./package.json').dependencies.tailwindcss) throw new Error('run npm ci first');
for (const name of ['BROWSERSLIST', 'BROWSERSLIST_CONFIG', 'BROWSERSLIST_ENV', 'NODE_ENV']) delete process.env[name];

const file = require.resolve('tailwindcss/peers/index.js');
const m = new Module(file, module);
m.filename = file;
m.paths = Module._nodeModulePaths(path.dirname(file));
m._compile(fs.readFileSync(file, 'utf8') + '\nmodule.exports.__browserslist = require_browserslist();\n', file);
const browserslist = m.exports.__browserslist;

const now = Date.UTC(2025, 0, 15, 12, 30);
const queries = [
  // What projects write
  ['defaults'], ['last 2 versions', '> 1%'], ['last 2 versions'], ['> 1%, last 2 versions, not dead, not ie 11'], ['>0.2%', 'not dead', 'not op_mini all'],
  ['> 0.5%, last 2 versions, Firefox ESR, not dead'], ['last 1 chrome version', 'last 1 firefox version', 'last 1 safari version'], ['> 1%', 'ie >= 9'],
  ['chrome 64', 'edge 79', 'firefox 67', 'opera 51', 'safari 12'], ['last 4 versions', 'Firefox ESR', 'not ie < 11'], ['last 2 Chrome versions, last 2 Edge major versions, last 2 iOS major versions'],
  ['>= 0.5%', 'last 2 major versions', 'not dead', 'Chrome >= 60', 'Firefox >= 60', 'Firefox ESR', 'iOS >= 12', 'Safari >= 12', 'not Explorer <= 11'],
  ['>= 1%', 'last 1 major version', 'not dead', 'Chrome >= 45', 'Edge >= 12', 'Explorer >= 10', 'iOS >= 9', 'Android >= 4.4', 'Opera >= 30'],
  // Every kind of query
  ['dead'], ['last 0 versions'], ['last 3 major versions'], ['last 12 ie versions'], ['last 1 safari major version'], ['LAST 2 CHROME VERSIONS'],
  ['last 2 android versions'], ['last 93 android versions'], ['last 94 android versions'], ['last 1 android major version'], ['last 95 android major versions'],
  ['last 2 op_mob versions'], ['last 67 op_mob versions'], ['last 70 op_mob versions'], ['last 0 op_mob versions'], ['last 2 op_mini versions', 'last 1 op_mini major version'],
  ['unreleased versions'], ['unreleased Chrome versions'], ['unreleased ie versions'], ['last 2 years'], ['last 1.5 years'], ['last 1,5 years'],
  ['since 2024'], ['since 2023-06 and chrome > 0'], ['since 2024-06-11 and chrome > 0'], ['since 2023-13-32 and safari > 0'],
  ['> 5%'], ['>= 5%'], ['> .5% and < 1%'], ['chrome > 0 and <= 0.004403%'], ['cover 50%'], ['cover 95.5%'], ['cover 97%'], ['cover 100%'], ['cover 0%'],
  ['ie 6-8'], ['safari 3.1 - 5'], ['ios 15.3-16.2'], ['op_mini 1-5'], ['ios > 15.3'], ['ios >= 15.3'], ['ios < 15.3'], ['ios <= 15.3'], ['android < 4.4.4'], ['baidu > 0', 'op_mini > 0'],
  ['fx esr'], ['OperaMini all'], ['phantomjs 1.9'], ['phantomjs 2.1'], ['ios 15.3'], ['ios 15.2-15.3'], ['chrome 50.0'], ['safari 10'], ['safari tp'], ['op_mini 8', 'ExplorerMobile 11', 'QQAndroid 1'],
  ['node 18, ie 11'], ['node >= 14', 'node 10 - 12', 'last 2 node versions', 'last 2 node major versions', 'unreleased electron versions'],
  // and, or, not
  ['last 5 versions and > 1%'], ['last 2 versions and not ie <= 11'], ['chrome > 100 and not chrome > 120 or ie 11'], ['ie 10 and ie 11'], ['ie 10 AND ie 10 Or ie 9'],
  ['last 2 versions', 'not last 1 version'], ['last 2 versions,not dead'], ['ie 9 or not ie 9'], [',ie 9'], [''], [],
  // Errors
  ['not ie 11'], ['ie 9', 'not'], ['chrome 999'], ['chrome'], ['ie 9, not ie'], ['foo'], ['foo 1'], ['last 2 foo versions'], ['last 2 versions '], ['ie 9,'], ['last versions'], ['> 1'], ['baseline widely available'],
];
const realNow = Date.now;
Date.now = () => now;
const warn = console.warn;
console.warn = () => {}; // that its data is old
const asked = queries.map((q) => {
  try {
    return { queries: q, browsers: browserslist(q, { path: os.tmpdir() }).filter((b) => !b.startsWith('node ')).sort() };
  } catch (e) {
    if (e.name !== 'BrowserslistError') throw e;
    return { queries: q, error: e.message };
  }
});
Date.now = realNow;
console.warn = warn;

const css = `.a {
  display: flex;
  user-select: none;
  background: linear-gradient(to right, red, blue);
  transition: transform 1s;
  -moz-border-radius: 1px;
}
.a::placeholder {
  color: red;
}
@media (min-resolution: 2dppx) {
  .a {
    width: fit-content;
  }
}
`;
// Gradients in the syntaxes that the first browsers had for them
const gradients = ['to right, red, blue', 'red, blue', 'to top left, red 0%, blue 50%, green 100%', 'TO Left, red 10%, blue', 'to left  bottom , red,blue 90%', 'left, red, blue', 'top right, red, blue',
  '0deg, red, blue', '0, red, blue', '90deg, red, blue', '-90deg, red, blue', '180deg, red, blue', '45deg, red, blue', '370.5deg, red, blue', '0.3125deg, red, blue', '0.25turn, red, blue', '100grad, red, blue', '1.57rad, red, blue',
  'to right, red 10px, blue', 'to right, red', 'to right, var(--stops)', 'red, green, 30%, blue', 'rgba(0, 0, 0, .5) 10%, hsl(1, 2%, 3%) 20% 30%'];
const radial = ['red, blue', 'circle, red, blue', 'circle at center, red, blue', 'circle at 10px 20px, red 5%, blue', 'at top left, red, blue', 'farthest-corner  at  center , red, blue'];
const lines = [...gradients.map((g, i) => `background-image: ${i % 4 === 3 ? 'repeating-' : ''}linear-gradient(${g})`), ...radial.map((g, i) => `background: ${i % 3 === 2 ? 'repeating-' : ''}radial-gradient(${g}) no-repeat`),
  'background: url(a.png), linear-gradient(to left, red, blue), linear-gradient(red, blue)', 'mask-image: linear-gradient(red, blue)', 'mask: radial-gradient(red, blue)', 'list-style-image: linear-gradient(red, blue)',
  'list-style: linear-gradient(red, blue)', 'border-image: linear-gradient(to right, red, blue) 1', '-webkit-mask-image: linear-gradient(red, blue)', '--x: linear-gradient(red, blue)', 'content: linear-gradient(red, blue)'];
const gradientCSS = lines.map((l, i) => `.g${i} {\n  ${l};\n}\n`).join('');

const pkg = (list) => JSON.stringify({ name: 'x', browserslist: list }), old = ['ie 10', 'chrome 20'];
const projects = [
  { name: 'an array in package.json', files: { 'package.json': pkg(['last 2 versions', '> 1%']) }, input: 'in.css' },
  { name: 'a string in package.json', files: { 'package.json': pkg('ie 10, chrome 20') }, input: 'in.css' },
  { name: 'in a folder above', files: { '.browserslistrc': 'ie 10\n', 'web/package.json': '{}' }, input: 'web/css/in.css' },
  { name: 'the nearest one', files: { 'package.json': pkg(old), 'web/package.json': pkg(['chrome 129']), 'web/css/deeper/browserslist': 'ie 10' }, input: 'web/css/in.css' },
  { name: 'sections', files: { 'package.json': pkg({ production: ['ie 10'], development: ['chrome 129'], defaults: 'firefox 20' }) }, input: 'in.css' },
  { name: 'NODE_ENV', files: { 'package.json': pkg({ production: ['ie 10'], development: ['chrome 129'] }) }, input: 'in.css', env: { NODE_ENV: 'development' } },
  { name: 'BROWSERSLIST_ENV', files: { 'package.json': pkg({ production: ['ie 10'], old: 'firefox 10' }) }, input: 'in.css', env: { NODE_ENV: 'development', BROWSERSLIST_ENV: 'old' } },
  { name: 'the section defaults', files: { 'package.json': pkg({ development: ['ie 10'], defaults: 'firefox 20' }) }, input: 'in.css' },
  { name: 'no section that fits', files: { 'package.json': pkg(old), 'web/package.json': pkg({ development: ['ie 10'] }) }, input: 'web/in.css' },
  { name: 'an empty string', files: { 'package.json': pkg('') }, input: 'in.css' },
  { name: 'an empty array', files: { 'package.json': pkg([]) }, input: 'in.css' },
  { name: '.browserslistrc', files: { '.browserslistrc': '\ufeff# what we support\r\nie 10 # yes\r\n\r\n  chrome 20, firefox 10\r\n' }, input: 'in.css' },
  { name: 'sections in browserslist', files: { browserslist: 'opera 12\n[ production staging ]\nie 10\n[modern]\nchrome 129\n' }, input: 'in.css', env: { NODE_ENV: 'staging' } },
  { name: 'an empty .browserslistrc', files: { '.browserslistrc': '\n' }, input: 'in.css' },
  { name: 'a package.json that is not JSON', files: { 'package.json': pkg(old), 'web/package.json': '{ "browserslist": ["ie 9"], }' }, input: 'web/in.css' },
  { name: 'a folder with the name', files: { '.browserslistrc': 'ie 10', 'web/browserslist/in.css': '' }, input: 'web/browserslist/in.css' },
  { name: 'BROWSERSLIST', files: { 'package.json': pkg(old) }, input: 'in.css', env: { BROWSERSLIST: 'firefox 10, opera 12' } },
  { name: 'BROWSERSLIST_CONFIG', files: { 'package.json': pkg(old), 'other/browsers': 'firefox 10' }, input: 'in.css', env: { BROWSERSLIST_CONFIG: 'other/browsers' } },
  { name: 'standard input', files: { 'package.json': pkg(old) }, stdin: css },
  { name: 'gradients for BlackBerry 7', files: { '.browserslistrc': 'last 2 versions', 'in.css': gradientCSS }, input: 'in.css' },
  { name: 'gradients for the first browsers', files: { '.browserslistrc': 'safari 5, chrome 20, firefox 10, opera 12, ie 9', 'in.css': gradientCSS }, input: 'in.css' },
  { name: 'two configs', files: { 'package.json': pkg(old), '.browserslistrc': 'ie 10' }, input: 'in.css' },
  { name: 'two files', files: { browserslist: 'ie 10', '.browserslistrc': 'ie 10' }, input: 'in.css' },
  { name: 'a misspelled key', files: { 'package.json': '{ "browserlist": ["ie 10"] }' }, input: 'in.css' },
  { name: 'not a string', files: { 'package.json': pkg({ production: ['ie 10', 11] }) }, input: 'in.css' },
  { name: 'a section twice', files: { '.browserslistrc': '[a]\nie 10\n[b a]\nie 11' }, input: 'in.css' },
  { name: 'a wrong query', files: { '.browserslistrc': 'explorer 10\nchrom 20' }, input: 'in.css' },
];
const bin = path.join(path.dirname(require.resolve('tailwindcss/package.json')), 'lib', 'cli.js');
for (const p of projects) {
  const root = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), 'browserslist-fixtures-')));
  if (p.input && !p.files[p.input]) p.files[p.input] = css;
  for (const [name, text] of Object.entries({ ...p.files, 'tailwind.config.js': 'module.exports = { content: [] }' })) {
    fs.mkdirSync(path.dirname(path.join(root, name)), { recursive: true });
    fs.writeFileSync(path.join(root, name), text);
  }
  const r = spawnSync(process.execPath, [bin, '-i', p.input || '-', '-o', 'out.css'], { cwd: root, encoding: 'utf8', input: p.stdin, env: { ...process.env, ...p.env } });
  const out = path.join(root, 'out.css');
  if (fs.existsSync(out)) p.css = fs.readFileSync(out, 'utf8');
  else {
    const message = /BrowserslistError\]?: (.*)/.exec(r.stderr);
    if (!message) throw new Error(p.name + ': ' + r.stderr);
    p.error = message[1].replaceAll(root, '');
  }
  fs.rmSync(root, { recursive: true });
}

const list = (l) => '[\n' + l.map((x) => JSON.stringify(x)).join(',\n') + '\n]';
fs.writeFileSync(path.join(__dirname, '..', 'testdata', 'browserslist.json'), `{"now": ${now}, "queries": ${list(asked)}, "projects": ${list(projects)}}\n`);
console.log('queries', asked.length, 'errors', asked.filter((q) => q.error).length, 'projects', projects.length, 'errors', projects.filter((p) => p.error).length);
