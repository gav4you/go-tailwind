// Makes random folders and lists of globs for the content of a config, and records the
// files that Tailwind 3 finds with them (record in ../make-glob-fixtures.cjs). The same
// count and seed give the same.
//
// To compare go4wind on others than those in the fixture:
//   node globs.mjs <count> <seed> /tmp/globs.json.gz
//   GLOB_CASES=/tmp/globs.json.gz go test -run TestGlobFilesRandom ../../tailwind
import fs from 'node:fs'
import { createRequire } from 'node:module'
import path from 'node:path'
import { gzipSync } from 'node:zlib'
import { answer, random, runAll, words } from './random.mjs'

const require = createRequire(import.meta.url)
const { record } = require('../make-glob-fixtures.cjs')

const LISTS = 50 // for each tree

const FOLDERS = [...words('src app lib a b ab foo foobar (app) [slug] [...rest] node_modules dist generated .client .next s @acme ui pages _x a+b $id #a ~x %5B é'), 'a b']
// Windows can have them too, so none ends in a dot
const NAMES = [
  ...words(`Card.tsx Card.ts Card.stories.tsx Card.spec.ts Card.test.tsx App.tsx index.html x.vue x.svelte .hidden.tsx +page.svelte _draft.tsx é.tsx 😀.tsx
    a.b.c !x.tsx @x.tsx home.templ main.go foo .env ts tsx (app).tsx [slug].tsx a.tsx b.tsx aa.tsx ab.tsx Button.d.ts x.min.js x.js $x.ts x,y.ts s.tsx l.tsx
    a+b.tsx {x}.tsx a=b.tsx a&b.tsx 100%.tsx #x.tsx ~x.tsx ^x.tsx a;b.tsx x-1.tsx X.TSX -x.tsx p1.tsx p2.tsx p3.ts p10.tsx p02.tsx p-1.tsx`),
  'a b.tsx',
]
const LINKS = [...FOLDERS, ...words('Card.tsx x.vue é.tsx (app).tsx [slug].tsx')]
const WILD = words(`** ** ** ** * * *.tsx *.ts *.{ts,tsx} *.{js,ts,jsx,tsx} *.{html,vue,svelte} !(*.stories|*.spec).tsx !(*.stories|*.spec|*.test).{ts,tsx} *!(*.stories|*.spec).{ts,tsx}
  !(*.d).ts !(foo) !(foo|app) !(node_modules|dist) !(*.min).js ?(a)b.tsx ?(Card|App).tsx +(a|b).tsx +(a|b) @(src|app) @(src|app|lib) (src|app) (a|b).tsx [a-f]* [!_]*.tsx
  [^_]* [slug] [...rest] [slug].tsx [a-cs] [ab] [ab]+ Card.* *.*.tsx *.stories.* .* .*.tsx *(Card|App).{tsx,ts} Card?(.stories).tsx Card*(.stories|.test).tsx !(a|b)* *foo*
  foo* *oo ?.tsx ??.tsx *.t? C?rd.* {**,.client} {src,app} {src,app/lib} {,a} *.@(ts|tsx) *.(ts|tsx) *.+(ts|x) *+(b|c).tsx @(*.stories|App).tsx !(*) !(*.tsx) **.tsx a**
  *.!(ts|tsx) !(Card).* !(Card.*) *-!(x).ts $*.ts *,*.ts !x.tsx @x.tsx +page.svelte *.vue {*.vue,*.svelte} .{client,next} [.]client [!.]* x.min.!(css) !(*.stories|*.spec).@(ts|tsx)
  !(+(a|b)|foo).tsx @(!(a)|b).tsx (*).tsx *[ab].tsx [A-Z]*.tsx *.{tsx,} {a,b}{a,b}.tsx {a,{b,ab}}.tsx *%* *#* *~* *&* *=*.tsx *;* a+* *-[0-9].tsx [^a-z]*.tsx *.[jt]s *.[jt]s{,x} *.?(m)js
  p{1..3}.* p{3..1}.{ts,tsx} p{01..10}.tsx p{-1..10..2}.tsx {a..c}.tsx {a..c}* {{a..b},x}*.tsx {{x,y}}.tsx !(p{1..2}).tsx`)
/** A range of digits or letters that char is in, or near. */
function range(r, char) {
  const all = words('0123456789 abcdefghijklmnopqrstuvwxyz ABCDEFGHIJKLMNOPQRSTUVWXYZ').find((all) => all.includes(char))
  if (!all) return char
  const near = () => all[Math.min(Math.max(all.indexOf(char) + r.pick([-3, -1, 0, 0, 1, 3]), 0), all.length - 1)]
  return `{${near()}..${near()}${r.chance(0.2) ? r.pick(words('..2 ..-1 ..03')) : ''}}`
}
/** Ways to write a name in a glob that finds it, and others too: before, char and after are its parts. */
const LIKE = [
  () => '*',
  () => '**',
  (name, before) => `${before}*`,
  (name, before, char, after) => `*${char}${after}`,
  (name, before, char, after) => `${before}*${after.slice(1)}`,
  (name, before, char, after) => `${before}?${after}`,
  (name, before, char, after) => `${before}[${char}]${after}`,
  (name, before, char, after) => `${before}[a-z${char}]${after}`,
  (name, before, char, after) => `${before}[!q]${after}`,
  (name, before, char, after) => `${before}*(q|${char})${after}`,
  (name, before, char, after) => `${before}{${char}${after},q}`,
  (name, before, char, after, r) => before + range(r, char) + after,
  (name) => `{${name},app}`,
  (name) => `@(${name}|app)`,
  (name) => `+(${name}|qu)`,
  (name) => `(${name}|app)`,
  (name) => (name.includes('{') ? name : `(${name})`),
  (name) => `?(q)${name}`,
  () => '!(foo|dist)',
  (name) => `!(foo).${name.split('.').at(-1)}`,
  (name) => `*${name.slice(name.indexOf('.'))}`,
  (name) => `${name.split('.')[0]}.*`,
]
const TAILS = words('*.tsx *.{ts,tsx} * ** *.svelte !(*.stories|*.spec).{ts,tsx} **/*.tsx **/*')

/** Reports whether all brackets in a glob are closed. */
function isClosed(glob) {
  const open = []
  for (const char of glob) {
    if (open.at(-1) === ']' && char !== ']') continue
    const end = { '(': ')', '[': ']', '{': '}' }[char]
    if (end) open.push(end)
    else if (')]}'.includes(char) && open.pop() !== char) return false
  }
  return !open.length
}

/** Returns tree number index of a seed: names of files, links by their path, and lists of globs. */
function tree(seed, index) {
  const r = random(seed, index)
  const files = new Set(), links = {}, folders = ['w', 'a']
  const isUsed = (p) => files.has(p) || p in links || folders.includes(p)
  for (const folder of r.list(14, 14, () => [r.pick(folders), r.pick(FOLDERS)].join('/'))) if (!isUsed(folder)) folders.push(folder)
  for (const file of r.list(45, 45, () => [r.pick(folders), r.pick(NAMES)].join('/'))) if (!isUsed(file)) files.add(file)
  files.add('w/x') // an empty folder isn't recorded
  // Links to a folder without links in it that isn't above the link
  const holds = (folder, paths) => [...paths].some((p) => p.startsWith(folder + '/'))
  for (const [to, link] of r.chance(0.6) ? r.list(3, 3, () => [r.pick(folders), `${r.pick(folders)}/${r.pick(LINKS)}`]) : [])
    if (!isUsed(link) && !holds(to, [link, ...Object.keys(links)]) && holds(to, files)) links[link] = path.relative(path.dirname(link), to)
  if (r.chance(0.3)) links[`${r.pick(folders)}/broken.tsx`] = './nope'
  if (r.chance(0.15)) links[`${r.pick(folders)}/loop`] = '.'

  const inW = [...files].filter((file) => file.startsWith('w/'))
  // The path of one of them, with some of its parts written in other ways
  const like = () => {
    const names = r.pick(inW).split('/').slice(1)
    const change = (name) => {
      const { 0: char, index } = r.pick([...name.matchAll(/[\p{L}\p{N}]/gu)])
      return r.pick(LIKE)(name, name.slice(0, index), char, name.slice(index + char.length), r)
    }
    return names.map((name) => (r.chance(0.5) ? name : change(name))).join('/')
  }
  const segment = () => (r.chance(0.35) ? r.pick(r.chance(0.6) ? FOLDERS : NAMES) : r.pick(WILD))
  const glob = () => {
    const [folder, folder2] = [r.pick(FOLDERS), r.pick(FOLDERS)]
    if (r.chance(0.2)) return `./${r.chance(0.5) ? `${folder}/` : ''}**/${r.chance(0.3) ? `${r.pick([folder2, r.pick(WILD)])}/` : ''}${r.pick(r.chance(0.8) ? WILD : NAMES)}`
    let glob = r.chance(0.7) ? like() : [...r.list(1, 4, segment), ...(r.chance(0.5) ? [r.pick(TAILS)] : [])].join('/')
    if (r.chance(0.05)) glob += '/'
    if (r.chance(0.04)) glob = r.pick([`${glob}/{,a}`, `{${glob}/,q}`, `${glob}{/,}`])
    if (r.chance(0.03)) glob = glob.replace('/', '//')
    if (r.chance(0.06)) return `../${r.pick(['w', 'a'])}/${glob}`
    if (r.chance(0.06)) return `/ROOT/${r.pick(['w', 'a'])}/${glob}`
    return (r.chance(0.6) || /^\{+,/.test(glob) ? './' : '') + glob
  }
  const not = () => {
    const [folder, folder2] = [r.pick(FOLDERS), r.pick(FOLDERS)]
    const shapes = [`./${folder}`, `**/${folder}`, `./**/${folder}/**`, `./${folder}/${folder2}`, `**/${r.pick(WILD)}`, `./${like()}`, glob().replace(/^!+/, '')]
    return r.pick(r.chance(0.05) ? [`./${folder}/{,${folder2}}`, `./{${folder}/,${folder2}/}`, `./**/{${folder}/,${folder2}}`] : shapes)
  }
  const list = () => {
    const content = [glob()]
    while (r.chance(0.35)) content.push(glob())
    while (r.chance(0.35)) content.push(`!${not()}`)
    return ['w', ...content]
  }
  // Some differences are left on purpose: with brackets that nothing closes, with (( and with ${a,b}
  const isKnown = (glob) => /\(\(|\$\{/.test(glob) || !isClosed(glob)
  return { files: [...files].sort(), links, cases: r.list(LISTS, LISTS, list).filter((content) => !content.some(isKnown)) }
}

const [, script, count, seed, out] = process.argv
if (count === 'answer') {
  answer((i) => record(tree(+seed, i)))
} else {
  const trees = await runAll(script, [seed], +count)
  const { version } = require('tailwindcss/package.json')
  fs.writeFileSync(out, gzipSync(JSON.stringify({ version, trees }), { level: 9 }))
}
