// Test data for package go4windmerge: which of two classes npm's tailwind-merge
// keeps, for Tailwind 3 (its version 2) and Tailwind 4 (its version 3).
// Run: node make-merge-fixtures.cjs
//   reads ../testdata/merge/tailwind3.txt and tailwind4.txt, which have at least
//   one class for each thing that Tailwind's utilities can set, with values of
//   every kind, and writes tailwind3.json.gz and tailwind4.json.gz next to them:
//     {version, classes, replaced}
//   replaced has a line for each class, and that has a "1" for each class that
//   replaces it when it comes later, and a "0" for each of the others.
const fs = require('fs'), path = require('path'), zlib = require('zlib');
const dir = path.join(__dirname, '../testdata/merge');
for (const [name, npm] of [['tailwind3', 'tailwind-merge-2'], ['tailwind4', 'tailwind-merge']]) {
  const { twMerge } = require(npm);
  const classes = fs.readFileSync(path.join(dir, name + '.txt'), 'utf8').trim().split('\n');
  const replaced = classes.map((first) => classes.map((later) => {
    const left = twMerge(first + ' ' + later);
    if (left !== later && left !== first + ' ' + later) throw new Error(`${first} ${later} became ${left}`);
    return first !== later && left === later ? '1' : '0';
  }).join(''));
  const version = JSON.parse(fs.readFileSync(path.join(path.dirname(require.resolve(npm)), '../package.json'), 'utf8')).version;
  fs.writeFileSync(path.join(dir, name + '.json.gz'), zlib.gzipSync(JSON.stringify({ version, classes, replaced }), { level: 9 }));
  console.log(name, 'tailwind-merge', version, classes.length, 'classes');
}
