// Dumps what real Tailwind 3.4.17 extracted from the Postiz content:
//   ../testdata/candidates-hit.txt   candidates that produced CSS (classCache keys)
//   ../testdata/candidates-miss.txt  candidates that produced nothing (notClassCache)
// The union is the full extracted candidate set. Run: node dump-candidates.cjs
const path = require('path'), fs = require('fs');
const postcss = require('postcss');
const tailwind = require('tailwindcss');
const shared = require('tailwindcss/lib/lib/sharedState');
const cwd = path.join(__dirname, 'postiz-src', 'apps', 'frontend');
process.chdir(cwd);
const input = fs.readFileSync(path.join(__dirname, 'input.css'), 'utf8');
postcss([tailwind(path.join(cwd, 'tailwind.config.cjs'))]).process(input, { from: path.join(__dirname, 'input.css') }).then(() => {
  const dest = path.join(__dirname, '..', 'testdata');
  for (const ctx of shared.contextSourcesMap.keys()) {
    const hit = [...ctx.classCache.keys()].filter((k) => typeof k === 'string').sort();
    const miss = [...ctx.notClassCache].filter((k) => typeof k === 'string').sort();
    fs.writeFileSync(path.join(dest, 'candidates-hit.txt'), hit.join('\n') + '\n');
    fs.writeFileSync(path.join(dest, 'candidates-miss.txt'), miss.join('\n') + '\n');
    console.log('hit', hit.length, 'miss', miss.length);
  }
});
