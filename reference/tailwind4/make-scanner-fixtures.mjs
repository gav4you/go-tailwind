// Writes the fixtures that hold what the scanner of npm @tailwindcss/oxide finds,
// so that the Go tests need no Node:
//   texts.json.gz      the class names in texts
//   trees.json.gz      the files that sources name in many folders
//   patterns.json.gz   the files that many patterns name in one folder
//
// Run: cd reference/tailwind4 && npm ci && node make-scanner-fixtures.mjs <checkout>
//   <checkout>: a git checkout of tailwindlabs/tailwindcss at tag v4.3.5
import { writeFixture } from './lib.mjs'
import * as patterns from './patterns.mjs'
import * as texts from './texts.mjs'
import * as trees from './trees.mjs'

const checkout = process.argv[2]
if (!checkout) throw new Error('usage: node make-scanner-fixtures.mjs <tailwindcss checkout>')

writeFixture('texts', {
  languages: texts.LANGUAGES,
  strings: texts.upstreamStrings(checkout).map((text) => ({ text, names: texts.LANGUAGES.map((l) => texts.findNames(text, l)) })),
  texts: [...texts.EXAMPLES, ...texts.randomTexts(40000, 1)].map(([extension, text]) => ({
    extension,
    text,
    names: texts.findNames(text, extension),
  })),
})

writeFixture('trees', {
  upstream: trees.upstreamTrees(checkout).map(trees.scanTree),
  trees: [...trees.EXAMPLES, ...trees.randomTrees(2000, 1)].map(trees.scanTree),
})

writeFixture('patterns', {
  files: patterns.FILES,
  cases: await patterns.findFiles([...patterns.EXAMPLES, ...patterns.randomPatterns(4000, 1)]),
})
