// Folders with files, links and ignore files, and sources that name files in
// them, to compare which files are found: those in the tests of Tailwind's own
// scanner, and random ones.
//
// A tree is { files, folders, links, current, sources }: files has the content
// of each file and links the target of each link, by path; current is the
// current folder; a source is { base, pattern, negated }. All paths start from
// the folder that the tree is in, and `/ROOT/` in a content, target or pattern
// stands for that folder.
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { gzipSync } from 'node:zlib'
import { Scanner } from '@tailwindcss/oxide'
import { VERSION, random } from './lib.mjs'
import { rustString } from './texts.mjs'

const FOLDERS = [
  'src', 'src', 'src', 'app', 'app', 'lib', 'lib', 'dist', 'dist', 'node_modules', 'node_modules', 'a', 'b', 'build',
  'public', '.hidden', '.next', 'venv', 'x.scss', 'y.png', '[id]', 'a b', 'é', 'etc',
]
const FILES = [
  'index.html', 'index.html', 'a.html', 'a.html', 'b.js', 'b.js', 'c.css', 'd.scss', 'e.png', '.env', '.env.local', 'f.vue',
  'package-lock.json', 'README', 'a.min.js', 'A.html', 'é.html', 'a b.html', '[id].html', 'x.PNG', 'data.json', 'lock',
  'y.lock', '.foo', 'foo.', '.html', 'b.html', 'src', 'dist', 'a.html.png', 'z.snap',
]
const EXTENSIONS = ['html', 'js', 'css', 'scss', 'png', 'vue', 'json', 'lock', 'PNG', 'snap', 'md', '*', 'ht*', '?s']

/** The trees in the tests that scan them only once. */
export function upstreamTrees(checkout) {
  const source = fs.readFileSync(path.join(checkout, 'crates/oxide/tests/scanner.rs'), 'utf8')
  const trees = []
  for (const test of source.split('#[test]').slice(1)) {
    const variables = {}
    for (const [, name, text] of test.matchAll(/(\w+)\.push_str\(("(?:\\.|[^\\"])*")\)/g)) {
      variables[name] = (variables[name] ?? '') + rustString(text)
    }
    for (const { index, 0: start, 1: name } of test.matchAll(/let (\w+) = &(?=\[)/g)) {
      variables[name] = rustList(test.slice(index + start.length), variables)
    }
    for (const { index, 0: start } of test.matchAll(/\} = scan(?:_with_globs)?(?=\()/g)) {
      const [files, sources = ["@source '**/*'"]] = rustList(test.slice(index + start.length), variables)
      trees.push({
        files: { '.git/HEAD': '', ...Object.fromEntries(files) },
        folders: [],
        links: {},
        current: '',
        sources: sources.map((s) => ({ base: '', pattern: s.split("'")[1], negated: s.startsWith('@source not') })),
      })
    }
  }
  return trees
}

/** Reads a list or tuple of strings, variables, lists and tuples. */
function rustList(source, variables) {
  const open = []
  for (const [token] of source.matchAll(/\s+|\/\/.*|&|,|vec!|[[\]()]|"(?:\\[^]|[^\\"])*"|\w+/gy)) {
    if (token === '[' || token === '(') open.push([])
    else if (token === ']' || token === ')') {
      const list = open.pop()
      if (open.length === 0) return list
      open.at(-1).push(list)
    } else if (token[0] === '"') open.at(-1).push(rustString(token))
    else if (token in variables) open.at(-1).push(variables[token])
  }
  throw new Error('the list does not end')
}

/** Trees that show what the random ones miss. */
export const EXAMPLES = [
  // A mistake in Tailwind: a file with the name of a folder in the root of the file system counts as a folder
  { files: { 'src/etc': 'x', 'src/a.html': 'a' }, patterns: ['./src/etc'] },
  // The folder of a source is in one that is ignored, so all files count, .scss too
  { files: { '.gitignore': '/a/b\n', 'a/b/c/d/x.scss': 'x' }, patterns: ['./a/b/c/d'] },
  // Links that lead nowhere do not start a repository
  { files: { '.git/HEAD': '', '.gitignore': 'x.html\n', 'a/x.html': 'x' }, links: { 'a/.git': 'missing', 'a/.jj': 'missing' }, patterns: ['.'] },
  // Whether the ignore files outside of a repository count depends on the first source
  ...[['./a', './b'], ['./b', './a']].map((patterns) => ({
    files: { 'a/.git/HEAD': '', 'a/.gitignore': 'x.html\n', 'a/x.html': 'x', 'b/.gitignore': 'y.html\n', 'b/y.html': 'y' },
    patterns,
  })),
  // Worktrees, whose .git is a file that says where the repository is
  ...[
    ['/ROOT/main/.git/worktrees/w\n', '../..\n'],
    ['gitdir: /ROOT/main/.git/worktrees/w\n', '../..\n'],
    ['gitdir: /ROOT/main/.git/worktrees/w\n', '../../a\n'],
    ['gitdir: /ROOT/main/.git/worktrees/w\n', '\n'],
    ['gitdir: /ROOT/main/.git/worktrees/w\n', ''],
    ['gitdir: /ROOT/main/.git/worktrees/w', undefined],
  ].map(([git, common]) => ({
    files: {
      'work/.git': git, ...(common === undefined ? {} : { 'main/.git/worktrees/w/commondir': common }),
      'main/.git/info/exclude': 'x.html\n', 'main/.git/a/info/exclude': 'y.html\n', 'info/exclude': 'z.html\n',
      'work/x.html': 'x', 'work/y.html': 'y', 'work/z.html': 'z',
    },
    patterns: ['./work'],
  })),
  // A full path counts also when the folder that the source is for does not exist
  ...['/ROOT/src/*.html', '/ROOT/src/../**/*.html', '/ROOT/src/a.html', '/ROOT/src', '/ROOT/x/*.html', 'src/*.html', '../src/*.html'].map((pattern) => ({
    files: { 'src/a.html': 'a', 'src/b.html': 'b' }, base: 'missing', patterns: [pattern],
  })),
  // A space at the end of a line, before a carriage return
  { files: { '.gitignore': 'x.html\\ \r\ny.html\\ \r', 'x.html ': 'x', 'y.html ': 'y' }, patterns: ['.'] },
].map(({ files, links = {}, base = '', patterns }) => ({
  files, folders: [], links, current: '', sources: patterns.map((pattern) => ({ base, pattern, negated: false })),
}))

/** Returns count random trees, the same ones each time. */
export function randomTrees(count, seed) {
  const next = random(seed)
  const chance = (p) => next() < p
  const pick = (list) => list[Math.floor(next() * list.length)]
  const upTo = (max) => Math.floor(next() * (max + 1))

  function tree() {
    const files = {}
    const folders = ['']
    for (let n = 1 + upTo(9); n > 0; n--) {
      const folder = path.posix.join(pick(folders), pick(FOLDERS))
      if (!folders.includes(folder)) folders.push(folder)
    }
    for (let n = 2 + upTo(18); n > 0; n--) {
      const file = path.posix.join(pick(folders), pick(FILES))
      if (!folders.includes(file)) files[file] = ''
    }

    const anyPath = () => pick(chance(0.6) ? Object.keys(files) : folders) || pick(FOLDERS)
    // Replaces parts of a path by what matches them
    const vary = (file) =>
      file
        .split('/')
        .map((part) => {
          if (chance(0.75)) return part
          return pick([
            () => '*', () => '**', () => '?' + part.slice(1), () => part.slice(0, 1) + '*', () => '*' + part.slice(-2),
            () => `[${part[0]}z]` + part.slice(1), () => `[!${pick(['a', 'q'])}]` + part.slice(1), () => `{${part},${pick(FOLDERS)}}`,
            () => part.replace(/\w+$/, '*'),
          ])()
        })
        .join('/')

    const ignoreFile = () => {
      const lines = Array.from({ length: 1 + upTo(4) }, () => {
        let line = pick([
          () => pick(FOLDERS), () => pick(FILES), () => '*.' + pick(EXTENSIONS), () => vary(anyPath()), () => vary(anyPath()),
          () => path.posix.basename(anyPath()), () => pick(['*', '**', '/*', '*/', '/**', '#', '', '.*', '!', '/', '*.*', '**/*'])],
        )()
        if (chance(0.15)) line = '/' + line
        if (chance(0.2)) line += pick(['/', '/', '/*', '/**', ' ', '/**/*'])
        if (chance(0.3)) line = '!' + line
        return line
      })
      return lines.join(chance(0.05) ? '\r\n' : '\n') + (chance(0.8) ? '\n' : '')
    }
    for (let n = upTo(4); n > 0; n--) {
      files[path.posix.join(pick(folders), pick(['.gitignore', '.gitignore', '.gitignore', '.ignore']))] = ignoreFile()
    }

    // Git repositories, some with rules of their own
    for (let n = chance(0.5) ? 1 + upTo(1) : 0; n > 0; n--) {
      const folder = chance(0.6) ? '' : pick(folders)
      if (Object.keys(files).some((file) => (file + '/').startsWith(path.posix.join(folder, '.git/')))) continue
      if (chance(0.85)) {
        files[path.posix.join(folder, pick(['.git/HEAD', '.git/HEAD', '.jj/HEAD']))] = ''
        if (chance(0.3)) files[path.posix.join(folder, '.git/info/exclude')] = ignoreFile()
      } else {
        const common = pick(['../..', '../..', '/ROOT/main/.git', ''])
        files[path.posix.join(folder, '.git')] = pick(['gitdir: ', 'gitdir: ', 'gitdir: ', 'other: ']) + '/ROOT/main/.git/worktrees/w\n'
        files['main/.git/worktrees/w/commondir'] = common + '\n'
        files['main/.git/info/exclude'] = ignoreFile()
      }
    }

    const links = {}
    for (let n = chance(0.3) ? 1 + upTo(2) : 0; n > 0; n--) {
      const link = path.posix.join(pick(folders), pick(['link', 'link.html', 'a.html', 'lib', 'node_modules', 'dist']))
      if (link in files || folders.includes(link)) continue
      const target = (chance(0.9) ? pick(chance(0.6) ? folders : Object.keys(files)) : undefined) ?? 'missing' // there may be no file
      links[link] = chance(0.8) ? path.posix.relative(path.posix.dirname(link), target) || '.' : '/ROOT/' + target
    }

    const source = () => {
      const base = chance(0.6) ? '' : chance(0.95) ? pick([...folders, ...Object.keys(links)]) : pick(['missing', anyPath()])
      let pattern = pick([
        () => '**/*', () => '**/*', () => './' + pick(folders), () => vary(anyPath()), () => vary(anyPath()), () => anyPath(),
        () => pick([...folders, ...Object.keys(links)]) + '/' + pick(['**/*', '*', '**', '*.html', '**/*.html', 'a.html', '*/*', '**/*.' + pick(EXTENSIONS)]),
        () => '**/*.' + pick(EXTENSIONS), () => '**/' + vary(path.posix.basename(anyPath())),
        () => `{${vary(anyPath())},${vary(anyPath())}}`, () => `**/*.{${pick(EXTENSIONS)},${pick(EXTENSIONS)}}`, () => pick(FILES),
        () => '*', () => '',
      ])()
      pattern = pattern.replace(/^\/+/, '') // or it would be about the whole computer
      if (chance(0.7)) pattern = path.posix.relative(base, pattern) || pick(['', '.'])
      if (chance(0.2)) pattern = './' + pattern
      else if (chance(0.05)) pattern = '/ROOT/' + pattern
      if (`${base}/${pattern}`.split('..').length > DEPTH) return source() // it leaves the folder of the tree
      return { base, pattern, negated: chance(0.2) }
    }
    const sources = Array.from({ length: 1 + upTo(3) }, source)
    const current = chance(0.7) ? '' : chance(0.9) ? pick(folders) : '..'

    // Each file has a name of its own, which tells that it was read
    Object.keys(files).forEach((file, n) => {
      if (files[file] === '') files[file] = file.endsWith('.css') ? `a{b:var(--v${n});c:flex}` : `n${n}`
    })
    return { files, folders: folders.slice(1), links, current, sources }
  }
  return Array.from({ length: count }, tree)
}

// A tree is this deep in a folder of its own, for sources that start with `../`.
const DEPTH = 5

/**
 * Tells whether this system can have the names of a tree, and each as a file of its own.
 * Where A.html is a.html too, no source may name one for the other.
 */
function isPossible({ files, folders, links, sources }) {
  if (process.platform === 'linux') return true
  const all = [...Object.keys(files), ...folders, ...Object.keys(links)]
  const paths = new Set(all.flatMap((name) => name.split('/').map((_, i, parts) => parts.slice(0, i + 1).join('/'))))
  const names = [...new Set(all.flatMap((name) => name.split('/')))]
  const inSources = sources.flatMap(({ base, pattern }) => `${base}/${pattern}`.split(/[/{},]/))
  return (
    !all.some((name) => /[. ](\/|$)/.test(name)) &&
    new Set([...paths].map((name) => name.toLowerCase())).size === paths.size &&
    !inSources.some((name) => names.some((other) => other !== name && other.toLowerCase() === name.toLowerCase()))
  )
}

/** Makes a tree in a new folder and returns where it is. */
export function writeTree(folder, tree) {
  const root = path.join(folder, ...'abcdefgh'.slice(0, DEPTH))
  const real = (text) => text.replaceAll('/ROOT/', root.replaceAll(path.sep, '/') + '/')
  const inside = (file) => {
    const full = path.join(root, file)
    fs.mkdirSync(path.dirname(full), { recursive: true })
    return full
  }
  for (const folder of ['', ...tree.folders]) fs.mkdirSync(inside(folder), { recursive: true })
  for (const [file, content] of Object.entries(tree.files)) fs.writeFileSync(inside(file), real(content))
  for (const [link, target] of Object.entries(tree.links)) fs.symlinkSync(real(target), inside(link))
  return root
}

/**
 * Returns a tree with the files and names that Tailwind finds in it, and with the
 * globs for new files, which are a folder and a pattern.
 */
export function scanTree(tree) {
  const folder = fs.mkdtempSync(path.join(fs.realpathSync.native(os.tmpdir()), 'tw4-tree-'))
  const root = writeTree(folder, tree)
  process.chdir(path.join(root, tree.current))
  const scanner = new Scanner({
    sources: tree.sources.map(({ base, pattern, negated }) => ({
      base: path.join(root, base),
      pattern: pattern.replace('/ROOT/', root.replaceAll(path.sep, '/') + '/'),
      negated,
    })),
  })
  const names = scanner.scan()
  // A file behind a link is in the list twice, by the path of the link and by its own
  const inRoot = (file) => path.relative(root, file).replaceAll(path.sep, '/')
  const files = [...new Set(scanner.files.map((file) => inRoot(fs.realpathSync.native(file))))].sort()
  // Of a file with a link, the scanner counts the extension of the name that it finds
  // first. The file system decides which one that is.
  const hasLinks = Object.keys(tree.links).length > 0
  const globs = scanner.globs.map(({ base, pattern }) => [inRoot(base), hasLinks ? pattern.replace(/\*\.\{[^}]*\}/g, '*') : pattern])
  process.chdir(os.tmpdir())
  fs.rmSync(folder, { recursive: true })
  return { ...tree, found: { files, names, globs } }
}

if (process.argv[1]?.endsWith('trees.mjs')) {
  const [, , count, seed, out] = process.argv
  const trees = randomTrees(+count, +seed).filter(isPossible).map(scanTree)
  fs.writeFileSync(out, gzipSync(JSON.stringify({ version: VERSION, upstream: [], trees })))
}
