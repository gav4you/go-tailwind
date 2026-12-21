// PM decision 10c: a wider differential corpus for the Go lightningcss port,
// beyond what Postiz reaches. The oracle is npm lightningcss 1.33.0 with
// Turbopack's options (as make-lightningcss-fixtures.cjs).
//   node reference/make-sheets.cjs <clone of tailwindcss at v3.4.17>
// writes testdata/sheets/:
//   <name>.css.gz, <name>.next.css.gz  each whole sheet and the oracle's output
//   rules.json.gz   {sheet: [[input, output], ...]}: every rule of every sheet
//                   alone, inside the @media/@supports/... chain it sits in
//   twtests.json.gz [[input, output], ...]: the distinct css`...` literals of
//                   Tailwind's tests/*.test.js (no ${} interpolation)
//   SOURCES.json    package, version, tarball sha256, file, file sha256, licence
//   licenses/       each package's own LICENSE file, from its tarball
// Real-world sheets come from npm tarballs pinned by version and sha256
// (`npm pack`, network); Tailwind's fixtures from the clone's tests/.
const fs = require('fs');
const os = require('os');
const path = require('path');
const zlib = require('zlib');
const crypto = require('crypto');
const { execFileSync } = require('child_process');
const postcss = require('postcss');
const { transform, browserslistToTargets, Features } = require('lightningcss');
const browserslist = require('browserslist');

const targets = browserslistToTargets(browserslist('chrome 111, edge 111, firefox 111, safari 16.4'));
const run = (css) => {
  try {
    return transform({
      filename: 'input.css', code: Buffer.from(css.replace(/^\uFEFF/, '')), minify: true, errorRecovery: true,
      targets, include: Features.MediaRangeSyntax | Features.Nesting,
    }).code.toString();
  } catch (e) {
    return 'ERROR: ' + (e.message || String(e));
  }
};
const sha256 = (b) => crypto.createHash('sha256').update(b).digest('hex');
const gz = (s) => zlib.gzipSync(Buffer.from(s), { level: 9 });

const packages = [
  { pkg: 'bootstrap', version: '5.3.9', sha: '06bdf78289c3c12ea99d40df84eedf6278c724c73eebf38f11f3a65b44ec8c94',
    license: 'MIT', licenseFile: 'LICENSE', files: { bootstrap: 'dist/css/bootstrap.css' } },
  { pkg: '@picocss/pico', version: '2.1.1', sha: '4affbb56f49df6d5325610b06762156f1dcdbc6ef57cea5c136d7e8a00a8cd24',
    license: 'MIT', licenseFile: 'LICENSE.md', files: { pico: 'css/pico.css' } },
  { pkg: 'open-props', version: '1.7.23', sha: 'b251723ca5b16660b4c97980b17b39d7c8cb6c8df6c39a6deaf439362027437f',
    license: 'MIT', licenseFile: 'LICENSE', files: { 'open-props': 'open-props.min.css', 'open-props-normalize': 'normalize.min.css' } },
  { pkg: 'bulma', version: '1.0.4', sha: '4a3669880f72a69d13c34eafc294073ca106927e3ca8c534f56828a837b99105',
    license: 'MIT', licenseFile: 'LICENSE', files: { bulma: 'css/bulma.css' } },
];

const twClone = process.argv[2];
if (!twClone) {
  console.error('usage: node make-sheets.cjs <clone of tailwindcss at v3.4.17>');
  process.exit(2);
}
const twVersion = JSON.parse(fs.readFileSync(path.join(twClone, 'package.json'), 'utf8')).version;
if (twVersion !== '3.4.17') throw new Error('tailwindcss clone is ' + twVersion + ', want 3.4.17');

const out = path.join(__dirname, '..', 'testdata', 'sheets');
fs.mkdirSync(path.join(out, 'licenses'), { recursive: true });
const work = fs.mkdtempSync(path.join(os.tmpdir(), 'go-tailwind-sheets-'));
const sources = [];
const sheets = {};

for (const p of packages) {
  const tgz = execFileSync('npm', ['pack', `${p.pkg}@${p.version}`, '--silent', '--pack-destination', work],
    { encoding: 'utf8', shell: process.platform === 'win32' }).trim().split('\n').pop();
  const tgzPath = path.join(work, tgz);
  const got = sha256(fs.readFileSync(tgzPath));
  if (got !== p.sha) throw new Error(`${p.pkg}@${p.version}: tarball sha256 ${got}, want ${p.sha}`);
  const dir = path.join(work, tgz.replace(/\.tgz$/, ''));
  fs.mkdirSync(dir);
  // Relative paths: GNU tar would read C: as a remote host.
  execFileSync('tar', ['-xzf', tgz, '-C', path.basename(dir)], { cwd: work });
  const lic = path.join(dir, 'package', p.licenseFile);
  fs.copyFileSync(lic, path.join(out, 'licenses', p.pkg.replace(/^@/, '').replace('/', '-') + '-' + p.version + '-LICENSE'));
  for (const [name, file] of Object.entries(p.files)) {
    const css = fs.readFileSync(path.join(dir, 'package', file), 'utf8');
    sheets[name] = css;
    sources.push({ name, package: p.pkg, version: p.version, tarballSha256: p.sha, file,
      fileSha256: sha256(Buffer.from(css)), license: p.license });
  }
}
for (const f of fs.readdirSync(path.join(twClone, 'tests')).filter((f) => f.endsWith('.test.css')).sort()) {
  const css = fs.readFileSync(path.join(twClone, 'tests', f), 'utf8');
  const name = 'tailwind-' + f.replace(/\.test\.css$/, '');
  sheets[name] = css;
  sources.push({ name, package: 'tailwindcss (git v3.4.17)', version: '3.4.17', file: 'tests/' + f,
    fileSha256: sha256(Buffer.from(css)), license: 'MIT' });
}
fs.copyFileSync(path.join(twClone, 'LICENSE'), path.join(out, 'licenses', 'tailwindcss-3.4.17-LICENSE'));

// Every rule alone, inside its chain of grouping at-rules.
const splitRules = (css) => {
  const list = [];
  const walk = (nodes, wrap) => {
    for (const n of nodes) {
      if (n.type === 'comment') continue;
      if (n.type === 'atrule' && n.nodes && /^(media|supports|container|layer|-moz-document|scope|starting-style)$/i.test(n.name) && n.nodes.some((c) => c.type === 'rule' || c.type === 'atrule')) {
        const head = '@' + n.name + (n.params ? ' ' + n.params : '');
        walk(n.nodes, (s) => wrap(head + '{' + s + '}'));
        continue;
      }
      list.push(wrap(n.toString()));
    }
  };
  walk(postcss.parse(css).nodes, (s) => s);
  return list;
};

const rules = {};
for (const [name, css] of Object.entries(sheets)) {
  fs.writeFileSync(path.join(out, name + '.css.gz'), gz(css));
  fs.writeFileSync(path.join(out, name + '.next.css.gz'), gz(run(css)));
  const seen = new Set();
  rules[name] = [];
  for (const r of splitRules(css)) {
    if (seen.has(r)) continue;
    seen.add(r);
    rules[name].push([r, run(r)]);
  }
  console.log(name, css.length, 'bytes,', rules[name].length, 'rules');
}
fs.writeFileSync(path.join(out, 'rules.json.gz'), gz(JSON.stringify(rules)));

// The css`...` literals of Tailwind's own tests (inputs and expected outputs).
const lits = new Set();
for (const f of fs.readdirSync(path.join(twClone, 'tests')).filter((f) => f.endsWith('.test.js')).sort()) {
  const src = fs.readFileSync(path.join(twClone, 'tests', f), 'utf8');
  for (const m of src.matchAll(/\bcss`([^`]*)`/g)) {
    if (!m[1].includes('${') && m[1].trim()) lits.add(m[1]);
  }
}
const twtests = [...lits].map((c) => [c, run(c)]);
fs.writeFileSync(path.join(out, 'twtests.json.gz'), gz(JSON.stringify(twtests)));
console.log('tailwind tests', twtests.length, 'css literals');

fs.writeFileSync(path.join(out, 'SOURCES.json'), JSON.stringify(sources, null, 1) + '\n');
fs.rmSync(work, { recursive: true, force: true });
