// Oracle for the Go extractor port.
// 1. testdata/extractor-cases.json: Tailwind 3's defaultExtractor run on
//    the hand-written lines in extractor-lines.txt (committed: our own text).
// 2. out/postiz-files.txt: the content files fast-glob resolves for the Postiz
//    config, relative to postiz-src (kept in the ignored out/ dir).
// 3. testdata/extractor-random.json: random lines of class names, brackets,
//    quotes and other characters that steer the patterns, some of them long and
//    of the same parts again and again, with a hash of the extractor's output
//    for each, for a few separators and prefixes.
// 4. testdata/jsregex-random.json: random regular expressions, and what Node
//    matches with them in random strings, for the engine the port runs on.
// Run: node dump-extractor.cjs [how many random lines and regexes]
const fs = require('fs'), path = require('path'), crypto = require('crypto');
const { defaultExtractor } = require('tailwindcss/lib/lib/defaultExtractor');
const fg = require('fast-glob');
const ex = defaultExtractor({ tailwindConfig: { separator: ':', prefix: '' } });
const lines = fs.readFileSync(path.join(__dirname, 'extractor-lines.txt'), 'utf8').split('\n').filter(Boolean);
const cases = lines.map((line) => ({ line, out: ex(line).filter((s) => s !== '!*') }));
fs.writeFileSync(path.join(__dirname, '..', 'testdata', 'extractor-cases.json'), JSON.stringify(cases, null, 1) + '\n');
console.log('cases', cases.length);
const fe = path.join(__dirname, 'postiz-src', 'apps', 'frontend');
if (fs.existsSync(fe)) {
  const cfg = require(path.join(fe, 'tailwind.config.cjs'));
  const pats = cfg.content.map((p) => path.resolve(fe, p).replace(/\\/g, '/'));
  const files = fg.sync(pats, { absolute: true }).map((f) => path.relative(path.join(__dirname, 'postiz-src'), f).replace(/\\/g, '/')).sort();
  fs.mkdirSync(path.join(__dirname, 'out'), { recursive: true });
  fs.writeFileSync(path.join(__dirname, 'out', 'postiz-files.txt'), files.join('\n') + '\n');
  console.log('files', files.length, pats);
}

let seed = 1;
const random = (n) => { // mulberry32
  seed = (seed + 0x6d2b79f5) | 0;
  let t = Math.imul(seed ^ (seed >>> 15), 1 | seed);
  t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
  return ((t ^ (t >>> 14)) >>> 0) % n;
};
const pick = (from) => from[random(from.length)];
const chars = [...'[[]](){}\'\'""``:::///---__..@!\\<>=,#%$*&~^+?;|abzA019é \t\u00a0\u3000', '😀', ' ', ' ', 'tw-'];
const parts = (`hover: md: group-hover/x: [&>*]: [&_p]: @[1px]/x: @[a]: data-[a=b]: aria-[c]:/ group-[.x]: peer-[.y]/z:
  supports-[display:grid]: hover_ [&_p]_ tw- -tw- !tw- p-1 -m-2 p-[1px] p-[calc(1px+2px)] bg-[url('x.png')] bg-[url("x")] bg-[\`y\`]
  text-[color:red] [color:red] [--x:1] [a:b[c]d] text-sm/6 bg-red/50 bg-red/[0.5] w-1/2 grid-cols-[1fr_2fr] font-['Foo_Bar']
  content-['a[b]'] before:content-[''] @apply @container inset-0.5 p-1.5 .5 1.5 a.b.c class="p-1" className={\`x fn('a','b') [a,b]
  ({['p-1']:x}) <div /> :class \\[x\\] md\\:p-1 !p-1 !* *:p-1 **:p-1 a--b a-b-[c]-d x-[y]-[z] x-[[y]] x-[y[z]w]`).split(/\s+/);
const many = Number(process.argv[2] || 1000);
const randomLines = Array.from({ length: many }, (_, i) => {
  let line = '';
  for (let n = 1 + random(20); n > 0; n--) {
    line += random(3) < i % 3 ? pick(chars) : pick(parts) + (random(3) ? '' : pick(chars)) + (random(4) ? '' : ' ');
  }
  return line.trim();
});

const quantifiers = ['*', '+', '?', '{2}', '{0,2}', '{1,}', '*?', '+?', '??', '{1,2}?'];
let groups;
const term = (depth) => {
  const kind = random(depth > 0 ? 14 : 7);
  if (kind === 5) return pick(['^', '$', '\\b', '\\B']);
  if (kind === 6) return '\\#'; // a group number, once it is known how many there are
  if (kind === 7) return `(?=${alternatives(depth - 1)})`;
  if (kind === 8) return `(?!${alternatives(depth - 1)})`;
  let atom = pick(['a', 'b', 'c', '.', '[ab]', '[^a]', '\\w', '\\s']);
  if (kind > 11) atom = `(?:${alternatives(depth - 1)})`;
  else if (kind > 8) groups++, (atom = `(${alternatives(depth - 1)})`);
  return atom + (random(2) ? pick(quantifiers) : '');
};
const sequence = (depth) => Array.from({ length: 1 + random(3) }, () => term(depth)).join('');
const alternatives = (depth) => Array.from({ length: 1 + (random(3) === 0) }, () => sequence(depth)).join('|');
const regexes = Array.from({ length: many }, () => {
  groups = 0;
  const source = alternatives(3).replace(/\\#/g, () => (groups ? '\\' + (1 + random(Math.min(groups, 9))) : 'a'));
  const inputs = Array.from({ length: 4 }, () => Array.from({ length: random(10) }, () => pick([...'aaabbc '])).join(''));
  return { source, inputs, out: inputs.map((input) => input.match(new RegExp(source, 'g')) || []) };
});
fs.writeFileSync(path.join(__dirname, '..', 'testdata', 'jsregex-random.json'), '[\n' + regexes.map((r) => JSON.stringify(r)).join(',\n') + '\n]\n');
console.log('random regexes', regexes.length);

for (let i = 0; i < many / 4; i++) {
  const some = Array.from({ length: 1 + random(4) }, () => pick(random(2) ? chars : parts));
  let line = '';
  while (line.length < 300) line += random(12) ? pick(some) : pick(parts);
  randomLines.push(line.trim());
}
const hash = (out) => crypto.createHash('sha256').update(out.join('\n')).digest('hex').slice(0, 12);
const configs = [[':', ''], ['_', 'tw-'], ['.', '']].map(([separator, prefix]) => {
  const extract = defaultExtractor({ tailwindConfig: { separator, prefix } });
  return { separator, prefix, out: randomLines.map((line) => hash(extract(line))) };
});
fs.writeFileSync(path.join(__dirname, '..', 'testdata', 'extractor-random.json'), JSON.stringify({ lines: randomLines, configs }, null, 1) + '\n');
console.log('random lines', randomLines.length);
