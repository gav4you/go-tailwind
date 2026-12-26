// Projects with packages in node_modules, and what `@import` or `@plugin` finds
// in them, to compare which files are found.
//
// A project is a tree as in trees.mjs, { files, links, imports }: an import is
// { id, from, path, error }, where from is the folder of the stylesheet with the
// `@import` and path the file that Tailwind reads. `/ROOT/` in an id, a target
// or an error stands for the folder that the project is in. With `plugins: true`
// it is a `@plugin` instead of an `@import`.
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { gzipSync } from 'node:zlib'
import { compile } from '@tailwindcss/node'
import { VERSION, random } from './lib.mjs'
import { writeTree } from './trees.mjs'

const PACKAGES = ['ui', 'ui', 'theme', '@org/ui', '@org/ui', '@org/theme', 'ui.css', 'a.b']
const FOLDERS = ['', '', '', 'dist', 'dist', 'css', 'css/icons', 'button']
const FILES = [
  'index.css', 'index.css', 'button.css', 'button.css', 'main.css', 'index', 'button', 'x.css.css', 'index.js', 'a#b.css', 'ui.css',
]
const CONDITIONS = ['style', 'style', 'style', 'default', 'default', 'import', 'require', 'node']

/** Projects that show what the random ones miss. */
export const EXAMPLES = [
  // The keys of `exports` are compared by the part before the `*`, then by length
  {
    files: {
      'node_modules/ui/package.json': JSON.stringify({
        exports: { './*': './1/*', './css/*': './2/*', './css/*.css': './3/*.css', './css/icons/': './4/', './css/icons/*': './5/*', './*/a.css': null },
      }),
      ...Object.fromEntries([1, 2, 3, 4, 5].flatMap((n) => ['x', 'x.css', 'icons/x.css', 'a.css'].map((name) => [`node_modules/ui/${n}/${name}`, '']))),
    },
    ids: ['ui/x.css', 'ui/css/x', 'ui/css/x.css', 'ui/css/icons/x.css', 'ui/css/a.css', 'ui/css/', 'ui/css/*', 'ui/$&/a.css'],
  },
  // A package that uses its own name
  {
    files: { 'package.json': '{ "name": "me", "exports": { "./a": "./src/a.css" } }', 'src/a.css': '', 'node_modules/me/b.css': '' },
    ids: ['me/a', 'me/b.css', 'me', 'mee/a'],
  },
  {
    files: { 'package.json': '{ "name": "me", "exports": "./src/a.css" }', 'src/a.css': '', 'src/package.json': '{}', 'node_modules/me/b.css': '' },
    from: 'src',
    ids: ['me', 'me/b.css'],
  },
  // Main stylesheets that lead to other folders
  {
    files: {
      'a/package.json': '{ "style": "../b" }', 'b/package.json': '{ "style": "c/" }', 'b/c/package.json': '{ "style": "." }', 'b/c/index.css': '',
      'd/package.json': '{ "style": "../d" }', 'd/index': '', 'e/package.json': '{ "style": "./missing" }', 'e/index.css': '',
      'f/package.json': '{ "style": "self" }', 'f/index.css': '', 'g/package.json': '{ "style": "/ROOT/b" }', 'g/ROOT/b.css': '',
    },
    links: { 'f/self': '.' },
    ids: ['./a', './a/', './b', './d', './e', './f', './g'],
  },
  // `.` is not a main stylesheet, also when there is one next to the folder
  {
    files: {
      'a/package.json': '{ "style": "." }', 'a.css': '', 'a/index.css': '', 'b/package.json': '{ "style": "./" }', 'b.css': '', 'b/index.css': '',
      'c/package.json': '{ "style": "" }', 'c.css': '', 'c/index.css': '',
    },
    ids: ['./a', './a/', './b/', './c/', './a/.', '/ROOT/missing/../a.css'],
  },
  // A package.json that is not an object
  {
    files: Object.fromEntries(['[]', 'null', '5', '"style"', 'false'].flatMap((json, n) => [[`${n}/package.json`, json], [`${n}/index.css`, '']])),
    ids: ['./0', './1', './2', './3', './4'],
  },
  // Stylesheets in node_modules that are not in a package, and names that leave one
  {
    files: {
      'node_modules/a.css': '', 'node_modules/b': '', 'node_modules/c/index.css': '', 'node_modules/c.css': '', 'node_modules/@org/d.css': '',
      'node_modules/e.css/index.css': '',
    },
    ids: ['a', 'a.css', 'a/', 'b', 'b/', 'c', 'c/', '@org/d', 'e', 'e.css', 'c/../a.css', 'missing/../a.css', 'c/..', '@org/../a.css'],
  },
  {
    files: { 'me/package.json': '{ "name": "me", "exports": "./src/a.css" }', 'me/src/a.css': '', 'me.css': '' },
    from: 'me',
    ids: ['me', 'me/', 'me?x', 'me/src'],
  },
  // Targets with an escape, a backslash or a `*`
  {
    files: {
      'node_modules/ui/package.json': JSON.stringify({
        exports: {
          './1': './%2e%2E/a.css', './2': './%2e/a.css', './3': './NODE_modules/a.css', './4': './n%6Fde_modules/a.css', './5': './x\\..\\a.css',
          './6': '.\\a.css', './7': './a%20b.css', './8': './%zz.css', './9': './b*.css', './10': './x//a.css', './11': './x\\a.css',
        },
      }),
      ...named(Object.fromEntries(['a.css', '%2e%2E/a.css', '%2e/a.css', 'NODE_modules/a.css', 'n%6Fde_modules/a.css', 'x\\..\\a.css', 'a%20b.css', '%zz.css', 'b*.css', 'x/a.css', 'x\\a.css']
        .map((file) => [`node_modules/ui/${file}`, '']))),
    },
    ids: ['1', '2', '3', '4', '5', '6', '7', '8', '9', '10', '11'].map((name) => `ui/${name}`),
  },
  // Keys that start with a `/`, and a folder and a pattern with the same part before the `*`
  { files: { 'node_modules/ui/package.json': '{ "exports": { "/a": "./a.css" } }', 'node_modules/ui/a.css': '' }, ids: ['ui', 'ui/a'] },
  { files: { 'node_modules/ui/package.json': '{ "exports": { "/a": "./a.css", "./b": "./a.css" } }', 'node_modules/ui/a.css': '' }, ids: ['ui/a', 'ui/b'] },
  { files: { 'node_modules/ui/package.json': '{ "exports": { "./b": "./a.css", "/a": "./a.css" } }', 'node_modules/ui/a.css': '' }, ids: ['ui/a', 'ui/b'] },
  {
    files: {
      'node_modules/ui/package.json': '{ "exports": { "./css/": "./1/", "./css*": "./2*", "./icons*": "./2*", "./icons/": "./1/" } }',
      'node_modules/ui/1/x.css': '', 'node_modules/ui/2/x.css': '',
    },
    ids: ['ui/css/x.css', 'ui/icons/x.css'],
  },
  // A `?` or `#` after the name of a package
  {
    files: { 'node_modules/ui/package.json': '{ "exports": { "./*": "./1/*" } }', 'node_modules/ui/1/?x.css': '', 'node_modules/ui/1/#x.css': '' },
    ids: ['ui?x.css', 'ui#x.css', 'ui?x', 'ui'],
  },
  {
    files: {
      'package.json': '{ "imports": { "#a*": "./b/*" } }', 'b.css': '', 'b/c.css': '',
      'node_modules/ui/package.json': '{ "exports": { "./a*": "./b/*", "./c*": "./d/*" } }', 'node_modules/ui/b.css': '', 'node_modules/ui/d.css': '', 'node_modules/ui/d/index.css': '',
    },
    ids: ['ui/a#x', 'ui/a?x', 'ui/c#x', '#a#x', '#a?x', '#ac'],
  },
  { files: { 'node_modules/ui/package.json': '{ "exports": "./a.css" }', 'node_modules/ui/a.css': '' }, ids: ['ui?x', 'ui#x', 'ui'] },
  // Private names for other ones
  {
    files: {
      'package.json': '{ "imports": { "#a": "#b", "#b": "./b.css", "#c": "#d", "#d": "./b.css", "#e?x": "ui#e.css", "#f": "./x//b.css", "#g/": "./x/", "#h": "" } }',
      'b.css': '', 'x/b.css': '', 'node_modules/#b.css': '', 'node_modules/ui#e.css': '',
    },
    ids: ['#a', '#b', '#c', '#e?x', '#f', '#g/b.css', '#g/', '#b?x', '#b#x', '#h', '#i'],
  },
  {
    files: { 'package.json': '{ "imports": { "#a": "#b/c.css", "#d": "", "#e": "/ROOT/x/index.css" } }', 'x/#b/c.css': '', 'x/index.css': '', 'index.css': '' },
    from: 'x',
    ids: ['#a', '#d', '#e', '/', '?a', '.', '..'],
  },
  // Fields with values that they should not have
  {
    files: Object.fromEntries([
      '""', 'false', '0', '"."', '[""]', '["", "./a.css"]', '["./a.css", ""]', '[["./b.css"], "./a.css"]', '{ ".": "" }', '{ ".": ["", "./a.css"] }', '{ ".": {} }', '{ "": "./a.css" }',
      '[{ "import": "./b.css" }, { "style": "./a.css" }]', '[{ "style": { "import": "./b.css" } }, "./a.css"]', '[{ "style": ["../b.css", "./a.css"] }]', '[{ "style": null }, "./a.css"]',
      '["./b.css", "./a.css"]', '["../b.css", "./a.css"]', '["./a.css", "../b.css"]', '["../b.css", "../a.css"]', '[]', '{}',
      '[{ "style": "" }, "./a.css"]', '[{ "style": { "style": "" }, "default": "./a.css" }]', '[{ "style": "../b.css" }, { "style": "" }]', '[{ "style": ["", "./a.css"] }]',
    ].flatMap((json, n) => [[`node_modules/${n}/package.json`, `{ "exports": ${json} }`], [`node_modules/${n}/index.css`, ''], [`node_modules/${n}/a.css`, '']])),
    ids: Array.from({ length: 26 }, (_, n) => `${n}`),
  },
  ...['""', 'false', '[]', '{ "#a": ["", "./a.css"] }', '{ "#a": [""] }', '{ "#a": [["./a.css"]] }', '{ "": "./a.css", "#": "./a.css" }', '{ "#a": [{ "style": "" }, "./a.css"] }'].map((json) => (
    { files: { 'package.json': `{ "imports": ${json} }`, 'a.css': '' }, ids: ['#a'] }
  )),
].map(({ files, links = {}, from = '', ids }) => ({
  files: named(files), folders: [], links, imports: ids.map((id) => ({ id, from })),
}))

/** Gives each stylesheet a content of its own, which tells that it was read. */
function named(files) {
  return Object.fromEntries(Object.entries(files).map(([file, content], n) => [file, content || `n${n}{}`]))
}

// Some mistakes have messages of their own, on Windows also a.css/#b
const STRANGE = process.platform === 'win32' ? /^#$|.[?#].*\/$|.\/[?#]/ : /^#$|.[?#].*\/$/

/** Returns count random projects, the same ones each time. */
export function randomProjects(count, seed) {
  const next = random(seed)
  const chance = (p) => next() < p
  const pick = (list) => list[Math.floor(next() * list.length)]
  const upTo = (max) => Math.floor(next() * (max + 1))
  const some = (max, make) => Array.from({ length: 1 + upTo(max - 1) }, make)

  // Writes a path in a package.json or an `@import` in another way
  function vary(file) {
    if (chance(0.25)) file = file.replace(/\.css$/, '')
    if (chance(0.1)) file = path.posix.dirname(file)
    if (chance(0.04)) file += '/'
    if (chance(0.04)) file = file.replace('/', pick(['//', '/./', '/../', '/node_modules/', '\\']))
    if (chance(0.03)) file += pick(['?inline', '#part', '?a#b', '.css', '/*'])
    return file.replace(/\\$/, '') // or it would escape the quote after it
  }

  function project() {
    const files = {}
    const folders = [''] // those of packages, and what the other files are in
    const add = (folder) => {
      for (let n = 1 + upTo(5); n > 0; n--) files[path.posix.join(folder, pick(FOLDERS), pick(FILES))] = ''
      folders.push(folder)
    }
    if (chance(0.7)) add(pick(['src', 'src/css', 'packages/ui']))
    for (let n = 1 + upTo(5); n > 0; n--) add(path.posix.join(pick(chance(0.6) ? [''] : folders), 'node_modules', pick(PACKAGES)))
    if (chance(0.2)) files[path.posix.join(pick(folders), 'node_modules', pick([pick(PACKAGES), pick(PACKAGES) + '.css', 'button.css']))] = ''
    // A path cannot be both a file and a folder
    for (const file of Object.keys(files)) {
      if (Object.keys(files).some((other) => other.startsWith(file + '/'))) delete files[file]
    }

    const inside = (folder) => {
      const names = Object.keys(files).filter((file) => file.startsWith(folder && folder + '/'))
      return names.length > 0 && chance(0.93) ? pick(names).slice(folder && folder.length + 1) : 'missing.css'
    }
    const target = (folder) => (chance(0.95) ? './' : pick(['', '../', '.', '/'])) + vary(inside(folder))
    const nameOf = (folder) => folder.split('node_modules/').at(-1) || 'me'

    // What a key in `exports` or `imports` is for
    const value = (folder, make, depth = 0) => {
      const kind = next()
      if (kind < 0.6 || depth > 2) return depth === 0 && chance(0.02) ? '' : make(folder)
      if (kind < 0.88) return Object.fromEntries(some(3, () => [pick(CONDITIONS), chance(0.04) ? null : value(folder, make, depth + 1)]))
      return some(3, () => (chance(0.6) ? make(folder) : value(folder, make, depth + 1)))
    }
    // Replaces a part of a key and of its targets by `*`
    const pattern = (key, folder, prefix, make) => {
      const [, start, name, end] = /^(.*?)([^/]*?)(\.css|)$/.exec(key)
      const shape = next()
      const [from, to] =
        shape < 0.4 ? [`${start}*${end}`, (t) => t.replace(name || 'button', '*')]
        : shape < 0.6 ? [`${start}*`, (t) => t.replace(/[^/]*$/, '*')]
        : shape < 0.7 ? ['*', () => './*']
        : shape < 0.85 ? [start || 'dist/', (t) => t.replace(/[^/]*$/, '')]
        : [pick(['*/*', 'dist/*', 'dist*', '*.css']), (t) => t.replace(/[^/]*$/, '*')]
      return [prefix + from, value(folder, (folder) => to(make(folder)))]
    }
    const fields = (folder, prefix, make) =>
      Object.fromEntries(
        some(4, () => {
          const key = vary(inside(folder)).replace(/^dist\//, () => (chance(0.5) ? '' : 'dist/'))
          return chance(0.5) ? pattern(key, folder, prefix, make) : [prefix + key, value(folder, make)]
        }),
      )

    for (const folder of folders) {
      if (chance(0.25)) continue
      const data = {}
      if (chance(0.8)) data.name = nameOf(folder)
      if (chance(0.4)) data.style = chance(0.05) ? pick(['', '.', './', '..', '../', 5, null]) : (chance(0.6) ? './' : '') + vary(inside(folder))
      if (chance(folder === '' ? 0.3 : 0.5)) {
        const kind = next()
        data.exports =
          kind < 0.25 ? value(folder, target)
          : kind < 0.95 ? { ...(chance(0.6) ? { '.': value(folder, target) } : {}), ...fields(folder, './', target) }
          : pick([{ './a': './a.css', style: './a.css' }, { style: './a.css', './a': './a.css' }, { a: './a.css' }, {}, null, [], '', false])
      }
      if (chance(0.3)) {
        const other = () => (chance(0.5) ? target(folder) : nameOf(pick(folders)) + (chance(0.4) ? '' : '/' + vary(pick(FILES))))
        data.imports = chance(0.97) ? fields(folder, '#', other) : pick([{}, null, [], '', false])
      }
      files[path.posix.join(folder, 'package.json')] = JSON.stringify(data)
    }

    const links = {}
    for (let n = chance(0.3) ? 1 + upTo(1) : 0; n > 0; n--) {
      const link = chance(0.7) ? path.posix.join('node_modules', pick(PACKAGES)) : path.posix.join(pick(folders), pick(FILES))
      if (Object.keys(files).some((file) => (file + '/').startsWith(link + '/') || link.startsWith(file + '/'))) continue
      const to = chance(0.8) ? pick(folders) : pick(Object.keys(files))
      links[link] = chance(0.8) ? path.posix.relative(path.posix.dirname(link), to) || '.' : '/ROOT/' + to
    }

    const imports = Array.from({ length: 24 }, () => {
      const from = pick(folders)
      const folder = pick(folders)
      const data = JSON.parse(files[path.posix.join(folder, 'package.json')] ?? '{}')
      // The keys tell what there is to import
      const keys = Object.keys(data.exports ?? {}).filter((key) => key.startsWith('./'))
      const sub = chance(0.6) && keys.length > 0 ? pick(keys).slice(2) : inside(folder)
      const fill = (key) => key.replace(/\*/g, () => pick(['button', 'index', 'button.css', 'index.css', 'dist/button', 'dist/index.css'])).replace(/\/$/, '/button.css')
      const privateKeys = Object.keys(JSON.parse(files[path.posix.join(from, 'package.json')] ?? '{}').imports ?? {})
      const id = pick([
        () => nameOf(folder), () => `${nameOf(folder)}/${vary(fill(sub))}`, () => `${nameOf(folder)}/${vary(fill(sub))}`, () => `${nameOf(folder)}/${fill(sub)}`,
        () => vary('./' + inside(from)), () => vary(path.posix.join(path.posix.relative(from, folder) || '.', inside(folder)).replace(/^(?!\.)/, './')),
        () => (privateKeys.length > 0 ? fill(pick(privateKeys)) : '#button'), () => (privateKeys.length > 0 ? fill(pick(privateKeys)) : '#button'),
        () => pick(['.', '..', './', '../', '@org', '@org/', '#/', 'button.css', 'ui/', '/ROOT/' + pick(Object.keys(files)), '/ROOT/', './a#b', './a#b.css']),
      ])()
      return { id: STRANGE.test(id) ? 'ui' : id, from }
    })
    return { files: named(files), folders: [], links, imports }
  }
  return Array.from({ length: count }, project)
}

/** Makes projects with plugins instead of stylesheets. */
export function withPlugins(projects, seed) {
  const next = random(seed)
  return projects.map(({ files, links, imports, ...project }) => {
    const extension = ['.js', '.js', '.js', '.ts', '.json', '.node'][Math.floor(next() * 6)]
    const rename = (name) => name.replaceAll('.js', '.mjs').replaceAll('.mjson', '.json').replaceAll('.css', extension)
    // `style` is the field for the main stylesheet, and a condition elsewhere
    const packageJSON = (text) => rename(text).replace(/^(\{\s*(?:"name":"[^"]*",)?\s*)"style"/, '$1"main"').replaceAll('"style":', '"node":')
    files = Object.entries(files).map(([name, text]) => (name.endsWith('package.json') ? [name, packageJSON(text)] : [rename(name), text]))
    links = Object.entries(links).map((link) => link.map(rename))
    imports = imports.map(({ id, from }) => ({ id: rename(id), from }))
    return { files: Object.fromEntries(files), ...project, links: Object.fromEntries(links), plugins: true, imports }
  })
}

/** Returns a project with what Tailwind finds for its imports. */
export async function resolveImports(project) {
  const folder = fs.mkdtempSync(path.join(fs.realpathSync.native(os.tmpdir()), 'tw4-imports-'))
  const root = writeTree(folder, project)
  const slashes = (text) => text.replaceAll(path.sep, '/')
  const imports = []
  for (const { id, from } of project.imports) {
    let found
    const result = { id, from }
    if (project.plugins) {
      // It finds a plugin and does not run it
      globalThis.__tw_load = (url) => ((found = fileURLToPath(url)), () => {})
    }
    try {
      await compile(`@${project.plugins ? 'plugin' : 'import'} '${id.replace('/ROOT/', slashes(root) + '/')}';`, {
        base: path.join(root, from),
        onDependency: (file) => project.plugins || (found = file),
      })
    } catch (error) {
      // It finds a package.json too, which is not a stylesheet
      if (!error.message.startsWith('Invalid declaration: ')) {
        // Node adds a path to one message, and cuts it where the length of root says
        result.error = slashes(error.message.replace(/ Received '.*/s, '')).replaceAll(slashes(root), '/ROOT')
      }
    }
    if (!result.error) result.path = slashes(path.relative(root, found))
    imports.push(result)
  }
  fs.rmSync(folder, { recursive: true })
  return { ...project, imports }
}

if (process.argv[1]?.endsWith('imports.mjs')) {
  const [, , count, seed, out] = process.argv
  const projects = []
  for (const project of randomProjects(+count, +seed)) projects.push(await resolveImports(project))
  for (const project of withPlugins(randomProjects(+count, +seed + 1), +seed)) projects.push(await resolveImports(project))
  fs.writeFileSync(out, gzipSync(JSON.stringify({ version: VERSION, projects })))
}
