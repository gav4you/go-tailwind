// Writes what Node's path.posix returns, for the test of internal/jsmodule:
//
//   node make-path-cases.cjs > ../internal/jsmodule/testdata/path.json
const path = require('path').posix
const one = ['', '.', '/', '//', 'a', 'a/', '/a', '/a/', 'a//b', 'a/b/', '/a/b.c', '.bashrc', 'a.', '..', '...', 'a..b', 'x/.y.z', 'a.b.c', './a/../b', '../a', '/../a', 'a/./b/', '.a.', 'a/..', '//a', '..a', 'a/.b/']
const out = { normalize: {}, dirname: {}, basename: {}, extname: {}, isAbsolute: {}, join: [], relative: [], basename2: [] }
for (const p of one) for (const f of ['normalize', 'dirname', 'basename', 'extname', 'isAbsolute']) out[f][p] = path[f](p)
for (const a of one) for (const b of ['', 'x', '../x', '/x', './x/', '**/*.js']) out.join.push([a, b, path.join(a, b)])
for (const a of ['/a/b/c', '/a', '/', '/a/b/c/', '/x/y']) for (const b of ['/a/b/c', '/a/b', '/', '/a/b/c/d/e', '/z']) out.relative.push([a, b, path.relative(a, b)])
for (const a of ['', 'a', './a/b/', '../a']) for (const b of ['', 'a/c', '../a/b', 'x']) if (!a.startsWith('..') || b.startsWith('..')) out.relative.push([a, b, path.relative(a, b)])
for (const [a, b] of [['x/a.js', '.js'], ['a.js', 'a.js'], ['a.js', 's'], ['.js', '.js'], ['a.js/', '.js']]) out.basename2.push([a, b, path.basename(a, b)])
process.stdout.write(JSON.stringify(out, null, 1) + '\n')
