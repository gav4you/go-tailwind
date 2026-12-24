// What the scripts share that record the packages that npm tailwindcss has bundled
// in one file, for its command.
import fs from 'node:fs'
import Module, { createRequire } from 'node:module'
import path from 'node:path'
import { gunzipSync, gzipSync } from 'node:zlib'
import { answer, runAll } from './random.mjs'

const require = createRequire(new URL('../package.json', import.meta.url))

/** Loads a new copy of them, after change has changed their code. */
export function peers(change = (code) => code) {
  const file = require.resolve('tailwindcss/peers/index.js')
  const module = new Module(file)
  module.filename = file
  module.paths = Module._nodeModulePaths(path.dirname(file))
  module._compile(change(fs.readFileSync(file, 'utf8')), file)
  return module.exports
}

/** The paragraphs of a file next to the scripts, without the titles. */
export function paragraphs(file) {
  const text = fs.readFileSync(new URL(file, import.meta.url), 'utf8')
  return text.split(/\n{2,}/).filter((s) => !/^# /.test(s)).map((s) => s.trimEnd())
}

/**
 * Does what the arguments of the script say. examples returns the cases with the
 * examples, random makes random case number i for a seed, and again records one
 * from a file. A case is null when there is nothing to compare.
 */
export async function record({ examples, random, again }) {
  const [, script, first, ...rest] = process.argv
  const { version } = require('tailwindcss/package.json')
  const write = (file, cases) => {
    cases = cases.filter((c) => c)
    fs.writeFileSync(file, gzipSync(JSON.stringify({ version, cases }), { level: 9 }))
    console.log(cases.length, 'random cases')
  }
  if (first === 'answer') return answer((i) => random(+rest[0], i))
  if (rest.length === 2) return write(rest[1], await runAll(script, [rest[0]], +first))
  const cases = await examples()
  fs.writeFileSync(first, JSON.stringify({ version, cases }, null, 1) + '\n')
  console.log(cases.length, 'examples')
  for (const file of rest) write(file, await Promise.all(JSON.parse(gunzipSync(fs.readFileSync(file))).cases.map(again)))
}
