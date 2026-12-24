// Texts in which to look for class names, each with the extension of the file
// it could be from: the strings in the source of Tailwind's own scanner and its
// tests, and random texts made of what the scanner looks at.
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { gzipSync } from 'node:zlib'
import { Scanner } from '@tailwindcss/oxide'
import { VERSION, random } from './lib.mjs'

/** One extension for each way in which Tailwind reads a text. */
export const LANGUAGES = [
  'html', 'clj', 'ex', 'razor', 'haml', 'json', 'md', 'pug', 'rb', 'slim', 'svelte', 'rs', 'tt', 'twig', 'vue', 'css',
]

/** The extensions that are read like one of those. All others are read like html. */
const LIKE = {
  html: ['html', 'html', 'php', 'HAML', ''],
  clj: ['clj', 'cljs', 'cljc'],
  ex: ['heex', 'eex', 'ex', 'exs'],
  razor: ['cshtml', 'razor'],
  json: ['json', 'jsonl', 'ndjson'],
  md: ['md', 'mdx'],
  rb: ['rb', 'erb'],
  slim: ['slim', 'slang'],
  tt: ['tt', 'tt2', 'tx'],
}

/** The strings in the Rust source of the scanner and its tests. */
export function upstreamStrings(checkout) {
  const root = path.join(checkout, 'crates/oxide')
  const strings = new Set()
  for (const file of fs.readdirSync(root, { recursive: true }).sort()) {
    const full = path.join(root, file)
    if (!fs.statSync(full).isFile()) continue
    const source = fs.readFileSync(full, 'utf8')
    if (file.endsWith('.rs')) rustStrings(source).forEach((s) => strings.add(s))
    else if (/fixtures/.test(file)) strings.add(source)
  }
  return [...strings]
}

function rustStrings(source) {
  const strings = []
  const token =
    /\/\/.*|\/\*[^]*?\*\/|'(?:\\u\{\w+\}|\\x\w\w|\\.|[^\\'])'|(?<!\w)b?r(#*)"([^]*?)"\1|("(?:\\[^]|[^\\"])*")/g
  for (const [, , raw, quoted] of source.matchAll(token)) {
    if (raw !== undefined) strings.push(raw)
    if (quoted !== undefined) strings.push(rustString(quoted))
  }
  return strings
}

/** Returns the text that a Rust string stands for. */
export function rustString(quoted) {
  const escapes = { n: '\n', t: '\t', r: '\r', 0: '\0' }
  return quoted
    .slice(1, -1)
    .replace(/\\(?:x(\w\w)|u\{(\w+)\}|(\n)\s*|([^]))/g, (_, byte, code, newline, c) =>
      byte || code ? String.fromCodePoint(parseInt(byte ?? code, 16)) : newline ? '' : (escapes[c] ?? c),
    )
}

/** Texts that show what those strings and the random texts miss, as [extension, text]. */
export const EXAMPLES = [
  // At most 32 brackets can be open
  ...['p-[', '[a:', 'p-(--a,'].flatMap((start) => {
    const end = start.endsWith(',') ? ')' : ']'
    const nested = (count) => start + '('.repeat(count) + ')'.repeat(count) + end
    return [nested(32), nested(33), start + '('.repeat(33)].map((text) => ['html', text])
  }),
  // The type of a value stands before a variable
  ['html', 'p-(a:b-c:'],
  // A list of words can be in any punctuation, from the first to the last
  ...['haml', 'slim', 'rb'].flatMap((language) => ['%w!p-1.p-2!', '%w~p-1.p-2~'].map((text) => [language, text])),
  // A quote that does not end is text, and so are the others in its line
  ['pug', "a(').b.c'"],
  ['pug', "a(' \")\" .b.c"],
  // Which lines belong to a comment or a line of Ruby
  ['haml', '\n--\n \n\\\n-#a'],
  ['haml', '\n  - a- \n \\\n-a#a'],
  ['haml', '\n= ,\n \\\n-#a'],
  ['haml', '=,\n   \n- \n\\\n- #a'],
]

const NAMES = [
  'flex', 'p-4', 'p-2.5', 'a', 'z', 'bg-red-500', 'text-2xs', 'from-15%', 'foo_bar', 'foo__bar', 'foo_', 'a-0-z',
  'fooBar', 'fooZ', 'x9', '-mx-2', '@container', 'items--center', 'p-9', 'aZ', 'zA', '--', '-', '_', '@', 'É', 'Az',
  'px-1.5.2', 'a.5', '5', '1.5', 'x-1.a', 'tw__flex', '%', 'a%', '0', '@2', '@a',
]
const VARIANTS = [
  'hover', 'x', '*', '**', '2xl', '@md', 'group-hover', 'a_b', 'a-', 'a_', '2.5xl', 'Z', 'aZ', 'z*', '@', '0', '9',
  'data', 'min', 'a.b', 'group', '@min', 'not-a', 'a--b',
]
const WORDS = [
  'red', 'a', 'z', '1px', '#0088cc', 'a,b', 'a_b', "'a'", '"b c"', "'a:b'", "'\\''", '`x', '(a)', '(a b)', '[b]', '{c}',
  '(]', '[)', '\\[', '\\ ', '\\', '\\\\', 'calc(1px+2px)', 'url(https://a.b)', '${x}', '$x', '$', '!', 'a!', ':', 'a:b',
  '/', '//', '&:hover', '&', '\n', '<', '--b', 'é', '\0', ',', ';', '((((((((((', '))))))))))', "'a", "'\\ '",
]
const VARIABLES = [
  '--a', '--my-color', '--z9', '--A_Z', '--é', '--a\\#b', '--a\\', '--a\\ b', '--', '-a', '--.a', '--a-', '---', '--0',
  '--a\\\0', '--\\#',
]
const AROUND = [
  ...' \t\n\r\f"\'`\0.}>]{=\\<,;:()[&|+*/!?~^$#%@-_aZ0é', '  ', '\n\n', '\u00a0', '\u2028', '\v', '', '',
]

/** What makes a difference in each language. */
const PARTS = {
  html: ['class="', '" ', '<div ', '>', '</', ' = ', '["', "['", "'],", '[', ']', '{ ', ': true }', 'Some Class', '//'],
  clj: [':', '"', ';;', ';', "'(", "'[", "'", ':class', ':className', ':div.flex.p-1.5', '\\"', ')', ']', '#', '{:a "'],
  ex: ['~w[', '~W(', '~s{', '~c(', '~C[', '~S(', '~w', '~', '~p[', '\\', '\\]', '\\)', ']', ')', '}', '[', '(', '{', '"'],
  razor: ['@@', '@', '@("@")', '@("@', '")', '@@@'],
  haml: [
    '\n-# ', '\n- ', '\n= ', '\n~ ', '\n/ ', '\n  -# ', '\n  = ', '\n    - ', '\n  ~ ', '\n  / ', ',\n', ',\n  ', ',\n    ',
    '\n\n', '\n  \n', '\n', '\n  ', '\n    ', '%w[', '%w(', '%W{', '%w<', '%w|', '%w ', 'a%w[', ')%w[', '%div', '.', '{',
    '}', '#', '=', '-', '/', '\\', '\\\n', '\n%a.', '.2xl:p-1', '# x', '"', "'", '[', ']', '(', ')',
  ],
  json: ['"', '\\"', '\\', '[', ']', '{', '}', ',', ':', '"[', ']"'],
  md: ['{', '}', '{.', '.', '(', ')', '[', ']', '<', '>', '`', '}}', '{{'],
  pug: [
    '(', ')', 'a(', 'a.b(', '\na(', '\n| ', '\n// ', '\n- ', '\n  .', '\n#', '\n+m(', '\n  ', ': ', ':  ', ':', ':\t',
    '"', "'", '`', '\\', '\\"', '="', "='", '=`', '[', ']', '{', '}', '-(', '/(', '.', '.2xl:p-1', '\t', 'li: a(', '\n',
    ')\n', '")', '"\n', '`\n',
  ],
  rb: [
    '%w[', '%w(', '%W{', '%w<', '%w|', '%w ', '%p[', '%w"', "%w'", '%w#', '%w\\', '%w%', '%w1', 'a%w[', '1%w[', ')%w(',
    '_%w[', ']%w[', '}%w[', '# x', '#{', '%#', '"', "'", '\\', '\\ ', '\\]', '\\\\', '[', ']', '(', ')', '{', '}', '<',
    '>', '|', '\n', 'erb_template <<~ERB\n', 'slim_template <<-SLIM\n', 'haml_template<<HAML\n', 'pug_template <<~A\n',
    'md_template <<B\n', '\u2028x_template\u00a0<<A\n', '_template <<A\n', '\nERB', '\n  SLIM', '\nHAML\n', '\n\nA\n',
    '\nB', '\u2028\nB', 'A', '\nAB\n',
  ],
  slim: [
    '%w[', '%w(', '%W{', '%w<', '%w|', '%w ', '%w\\', 'a%w[', ')%w[', '[', ']', '(', ')', 'a[', 'Z[', '9[', 'a(', '-[',
    '-(', '/(', '{', '}', '.', '.2xl:p-1', '\\', '\\ ', '\\]', '1.5', '\n',
  ],
  svelte: [' class:', '\tclass:', '\nclass:', 'class:', 'class: ', ' class:flex={', '  class:'],
  rs: [
    'html!', 'html! {', ' class:', '\tclass:', '\nclass:', '"', '\\"', '\\', '.', '[', ']', '-[', 'p.flex[', '.2xl:p-1',
    '1.5', '{', '}', '"\\\\"',
  ],
  tt: ['[%', '%]', '[%%]', '%', '[', ']', '[%]'],
  twig: ['addClass(', 'removeClass(', 'addClass', 'removeClass', '(', ')', "')", "('", '["', '"]', '((', '))'],
  css: [
    'var(', 'var(', 'var(', 'var( ', 'VAR(', '-var(', 'var((', 'var', '(', ')', ',', ':', ';', '{', '}', '\n', '/*', '*/', '"',
    '--a', '--b', '--a:', 'env(', 'theme(', '.a{', '@theme{', '\\',
  ],
  vue: [
    '<template lang="pug">', "<template lang='haml'>", '<template lang="rb">', '<template lang="">', '<template>',
    '<template lang="pug\'>', '</template>', '</template>', '.', '(', ')', '%w[', '{', '}', '.a.b(', ' <template lang="pug"',
  ],
}

/** Returns count random texts as [extension, text], the same ones each time. */
export function randomTexts(count, seed) {
  const next = random(seed)
  const chance = (p) => next() < p
  const pick = (list) => list[Math.floor(next() * list.length)]
  const repeat = (max, make) => Array.from({ length: Math.floor(next() * (max + 1)) }, make).join('')

  const value = () => `[${pick(WORDS)}${repeat(2, () => pick(WORDS))}]`
  const variable = () =>
    `(${chance(0.3) ? pick(['length:', 'color:', 'a-b:', 'A:', ':', 'a']) : ''}${pick(VARIABLES)}${
      chance(0.4) ? ',' + pick(WORDS) + repeat(2, () => pick(WORDS)) : ''
    })`
  const modifier = () => '/' + pick([() => pick(['20', 'a', 'a-b_c.d', '1/2', '-', '.5', 'Z9', 'z0']), value, variable])()
  const suffix = () => pick([() => '', () => '-' + value(), () => '-' + variable(), () => value(), () => '-'])()
  const variant = () =>
    `${chance(0.2) ? value() : pick(VARIANTS) + suffix()}${chance(0.2) ? modifier() : ''}${chance(0.95) ? ':' : ''}`
  const property = () =>
    `[${chance(0.3) ? pick(VARIABLES) : pick(['color', 'a-b', 'mask-type', '', 'a--b', 'Color', '-a', 'z'])}:${pick(WORDS)}${repeat(2, () => pick(WORDS))}]`
  const utility = () =>
    `${chance(0.1) ? '!' : ''}${chance(0.25) ? property() : pick(NAMES) + suffix()}${chance(0.2) ? modifier() : ''}${chance(0.1) ? '!' : ''}`
  const className = () => repeat(chance(0.4) ? 3 : 0, variant) + utility()

  // Changes a few characters.
  const edit = (text) => {
    const characters = [...text]
    for (let n = Math.floor(next() * 3); n >= 0; n--) {
      const at = Math.floor(next() * (characters.length + 1))
      if (chance(0.4)) characters.splice(at, 1)
      else if (chance(0.5)) characters.splice(at, 0, pick(AROUND))
      else characters.splice(at, 1, pick([...pick(WORDS), ...pick(AROUND), ...'[]():-/']))
    }
    return characters.join('')
  }

  const texts = []
  for (let i = 0; i < count; i++) {
    const language = pick(LANGUAGES)
    const parts = PARTS[language]
    const length = 1 + Math.floor(next() * (language === 'html' ? 5 : 14))
    const share = 0.3 + next() * 0.4
    let text = ''
    for (let j = 0; j < length; j++) {
      if (chance(share)) text += pick(parts)
      else if (chance(0.3)) text += pick(AROUND)
      else text += chance(0.3) ? edit(className()) : chance(0.5) ? className() : pick(NAMES)
      if (chance(0.3)) text += chance(0.8) ? ' ' : pick(AROUND)
    }
    texts.push([pick(LIKE[language] ?? [language]), text])
  }
  return texts
}

/** Returns what Tailwind takes for a class name or a variable in a text. */
export function findNames(text, extension) {
  if (extension !== 'css') return new Scanner({}).scanFiles([{ content: text, extension }])
  // It reads a stylesheet in another way, but only from a file
  const folder = fs.mkdtempSync(path.join(os.tmpdir(), 'tw4-text-'))
  fs.writeFileSync(path.join(folder, 'a.css'), text)
  const names = new Scanner({ sources: [{ base: folder, pattern: 'a.css', negated: false }] }).scan()
  fs.rmSync(folder, { recursive: true })
  return names
}

if (process.argv[1]?.endsWith('texts.mjs')) {
  const [, , count, seed, out] = process.argv
  const texts = randomTexts(+count, +seed).map(([extension, text]) => ({ extension, text, names: findNames(text, extension) }))
  fs.writeFileSync(out, gzipSync(JSON.stringify({ version: VERSION, strings: [], texts })))
}
