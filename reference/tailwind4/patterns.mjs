// Random patterns for sources and random lines for a .gitignore file, valid or
// not, to compare which files of one folder they name.
import { fork } from 'node:child_process'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { gzipSync } from 'node:zlib'
import { Scanner } from '@tailwindcss/oxide'
import { VERSION, random } from './lib.mjs'

/** The files in the folder. Their names are possible on Windows too. */
export const FILES = [
  'a.html', 'b.html', 'c.js', 'ab.html', 'abc.html', 'a-b.html', 'a.b.html', '1.html', '2.html', '3.js', '10.html', 'é.html',
  '[a].html', '{a,b}.html', 'a b.html', '!a.html', '#a.html', 'a,b.html', '{a.html', '}.html', '].html', '-.html', '^.html',
  'a/a.html', 'a/b.js', 'a/b/a.html', 'a/b/c.js', 'a/b/c/a.html', 'a/b/a/b/c.html', 'ab/a.html', 'ab/ab.js', 'b/a.html',
  'b/ab/c.html', 'b/a/b.html', 'c/c/c/c.html', 'é/a.html', 'é/é/b.html', '[a]/b.html', '{a,b}/c.html', '{a,b}/a/b.html',
  'a b/c.html', '1/2.html', '1/a/3.js', '.a/b.html', 'a.b/c.html', '!a/b.html', '#a/c.html', '{a/b.html', 'a}/b.html',
  'a-c/a.html', '-/a.html', ']/a.html', 'dist/a.html', 'src/a.html', 'src/a/b.html', 'src/b/a/c.js', 'src/dist/b/c.html',
  '.gitignore', '\ufffd.html',
]

/**
 * Cases that the random ones miss, in the same form. A `\\c` in a pattern keeps
 * its braces from being expanded before the pattern is matched with a file.
 */
export const EXAMPLES = [
  ...[
    '',
    // Ranges, some with a number that is too large
    './{1..10}.html', './{1..2..99999999999999999999}.html', './{1..99999999999999999999..9223372036854775807}.html',
    './{99999999999999999999..1..9223372036854775806}.html', './{a..c..99999999999}.html', './{\ud7ff..\ue000}.html',
    './[a-c].html', './**/a?a.html', './**\\', './**/[a-', './-**/**', './-**/**/*.html',
    // Braces, and brackets and backslashes in them
    './{\\c,[a}]}.html', './{[x}],\\c,b}.html', './{a,[b}],\\c}.html', './{\\},\\c,b}.html', './{a,\\},\\c}.html',
    './{\\c,{a,b}}.html', './{a,{b,\\c}}.html', './*{a,\\c}*.html', './**/{,\\c}',
  ].map((pattern) => ({ sources: [{ base: '', pattern, negated: false }] })),
  ...[
    '{a**,x}', '{a\\,**,x}', 'a,**', '{a/**a.html,x}', '{{},a}.html', '{{},a/b}*', '{{},{}}a.html', '[a-a].html', '[a-be].html', '[a-?', '*.html\n!**', '*.html\n!a/**',
  ].map((ignore) => ({ sources: [{ base: '', pattern: '**/*', negated: false }], ignore })),
]

// Windows leaves out a dot or a space at the end of a name in a path
const isPossible = ({ sources }) => process.platform !== 'win32' || !sources.some(({ pattern }) => /[^/\\{,.][. ]+([/\\},]|$)/.test(pattern))

/** Returns count random cases { sources, ignore }, the same ones each time. */
export function randomPatterns(count, seed) {
  const next = random(seed)
  const chance = (p) => next() < p
  const pick = (list) => list[Math.floor(next() * list.length)]
  const words = ['a', 'b', 'c', 'ab', 'a/b', 'x', '1', 'é', '*', 'src', '']
  const special = [...'{}[],!^-\\*?/#. ', '**', '\\{', '\\}', '\\,', '\\\\', '\\a', '{}', '[]', '{a', 'b}', '..']

  // Replaces a character by what matches it, or nearly does
  const character = (c) =>
    pick([
      () => '?', () => `[${c}]`, () => `[${c}x]`, () => `[!${pick('ab1é-')}]`, () => `[^${pick('ab1é-')}]`, () => `[${pick(['a-c', '0-9', 'à-ü', 'c-', '-c', 'a-'])}]`,
      () => `[]${c}]`, () => `[!]${pick('abc')}]`, () => `[\\${c}]`, () => `\\${c}`, () => `{${c},${pick(words)}}`, () => `{${pick(words)},${c}}`,
      () => pick(['{a..c}', '{c..a}', '{a..e..2}', '{1..3}', '{3..1}', '{1..10..3}', '{0..2..0}', '{+1..2}', '{-1..1}', '{01..3}', '{\\a..b}', '{à..é}']),
      () => '*', () => '', () => c + c,
    ])()
  const part = (text) =>
    pick([
      () => '*', () => '**', () => text[0] + '*', () => '*' + text.slice(-2), () => '***', () => `*${text.slice(1)}`,
      () => `{${text},${pick(words)}}`, () => `{${pick(words)},${text}}`, () => `{${pick(words)},{${pick(words)},${text}}}`,
      () => `{**/${text},${pick(words)}}`, () => `{${text}/**,${pick(words)}}`, () => `{${pick(words)},**}`, () => `{${text[0]},${pick(words)}}*`,
    ])()

  function pattern() {
    const parts = pick(FILES).split('/')
    if (chance(0.2)) parts.length = 1 + Math.floor(next() * parts.length)
    let text = parts
      .map((name) => {
        if (chance(0.3)) return part(name)
        return [...name].map((c) => (chance(0.1) ? character(c) : c)).join('')
      })
      .join('/')
    if (chance(0.25)) text = pick(['**/', '**/**/', '*/', '/', './', 'a/', 'x/']) + text
    if (chance(0.15)) text += pick(['/', '/*', '/**', '/**/*', '/**/', '*', '**', '/.'])
    if (chance(0.1)) {
      const at = Math.floor(next() * (text.length + 1))
      text = text.slice(0, at) + pick(special) + text.slice(at + (chance(0.5) ? 1 : 0))
    }
    return text
  }

  // It starts with `./`, because `/` and `{,a}/b` would be about the whole computer
  const source = () => ({ base: '', pattern: './' + pattern(), negated: false })
  const line = () => (chance(0.2) ? '!' : '') + (chance(0.05) ? pick(['\\', '#', ' ']) : '') + pattern() + (chance(0.05) ? pick([' ', '\\ ', '\t', '\r']) : '')

  return Array.from({ length: count }, () => {
    const all = { base: '', pattern: '**/*', negated: false }
    return pick([
      () => ({ sources: [source()] }),
      () => ({ sources: [source()] }),
      () => ({ sources: [all, { ...source(), negated: true }] }),
      () => ({ sources: [source(), { ...source(), negated: true }, source()] }),
      () => ({ sources: [all], ignore: Array.from({ length: 1 + Math.floor(next() * 3) }, line).join('\n') }),
      () => ({ sources: [all], ignore: Array.from({ length: 1 + Math.floor(next() * 3) }, line).join('\n') }),
    ])()
  }).filter(isPossible)
}

/** Returns the files that a case names, by their index. */
function find(folder, { sources, ignore = '' }) {
  fs.writeFileSync(path.join(folder, '.gitignore'), ignore)
  const scanner = new Scanner({ sources: sources.map((s) => ({ ...s, base: folder })) })
  const index = (file) => {
    const name = path.relative(folder, file).replaceAll('\\', '/')
    return FILES.includes(name) ? FILES.indexOf(name) : name
  }
  return scanner.files.map(index).sort((a, b) => a - b)
}

/** Adds what Tailwind finds to each case: `found`, or `error` where it crashes. */
export async function findFiles(cases) {
  const results = new Array(cases.length)
  let next = 0
  async function work() {
    const all = fs.mkdtempSync(path.join(fs.realpathSync.native(os.tmpdir()), 'tw4-patterns-'))
    const folder = path.join(all, 'a/b/c/d/e/f') // for patterns with `..`
    for (const file of FILES) {
      fs.mkdirSync(path.join(folder, path.dirname(file)), { recursive: true })
      fs.writeFileSync(path.join(folder, file), '')
    }
    // Each crash ends a process, and the next one goes on
    while (next < cases.length) {
      await new Promise((resolve) => {
        const child = fork(import.meta.filename, ['find', folder], { stdio: ['ignore', 'ignore', 'ignore', 'ipc'] })
        let at
        const give = () => (next < cases.length ? child.send(cases[(at = next++)]) : child.disconnect())
        child.on('message', (found) => {
          const other = found.find((file) => typeof file === 'string')
          if (other !== undefined) throw new Error(`${other} is not in the list, for ${JSON.stringify(cases[at])}`)
          results[at] = { ...cases[at], found }
          give()
        })
        child.on('exit', () => {
          results[at] ??= { ...cases[at], error: true }
          resolve()
        })
        give()
      })
    }
    fs.rmSync(all, { recursive: true })
  }
  await Promise.all(Array.from({ length: os.availableParallelism() }, work))
  return results
}

if (process.argv[2] === 'find') process.on('message', (c) => process.send(find(process.argv[3], c)))
else if (process.argv[1]?.endsWith('patterns.mjs')) {
  const [, , count, seed, out] = process.argv
  const cases = await findFiles(randomPatterns(+count, +seed))
  fs.writeFileSync(out, gzipSync(JSON.stringify({ version: VERSION, files: FILES, cases })))
}
