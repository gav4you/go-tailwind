// Makes random command lines, and records what Tailwind's own commands do with them: those of
// tailwindcss 3 and of @tailwindcss/cli 4, each with half of the lines. The same count and seed give
// the same ones.
//
// To compare go4wind on others than those in testdata:
//   node commands.mjs <count> <seed> /tmp/commands.json.gz
//   COMMAND_CASES=/tmp/commands.json.gz go test -run TestRandomCommands ../../cmd/go4wind
import fs from 'node:fs'
import { createRequire } from 'node:module'
import path from 'node:path'
import { gzipSync } from 'node:zlib'
import { answer, random, runAll, words } from './random.mjs'

const require = createRequire(import.meta.url)
const { files, run } = require('../commands.cjs')

/** The command of a version, and the folder where it finds Tailwind's stylesheets. */
function commandOf(folder, command) {
  const modules = fs.realpathSync(new URL(folder, import.meta.url))
  return [path.join(modules, command), modules]
}
const COMMANDS = {
  3: commandOf('../node_modules', 'tailwindcss/lib/cli.js'),
  4: commandOf('../tailwind4/node_modules', '@tailwindcss/cli/dist/index.mjs'),
}

const INPUTS = words('in.css in.css in.css in.css ./in.css web/in.css web/in.css imports.css missing.css web .//in.css web/../in.css')
const OUTPUTS = words('out.css out.css out.css out.css ./out.css css/new/out.css web/out.css out out.txt web')
const CONTENT = words('./other.html other.html ./other.html,./page.html ./*.html *.html ./**/*.html **/*.html ./{other,page}.html web/page.html ./web web missing.html ./*.html,!./other.html other.html,page.html')
const CONFIGS = words('other.config.js other.config.js ./other.config.js tailwind.config.js missing.js web in.css')
const MAPS = words('out.css.map maps/out.css.map ./x.map web - out.map')
const WORDS = words('build build page.html x true always 1')
const UNKNOWN = words('--clean --jit -v -x --verbose --verbose=yes --x --no-x -q')

/**
 * A random command line for one version, and the file that is its standard input. What go4wind does in another
 * way on purpose is left out:
 * - with version 3, -o - is a file, --minify=false makes the output small, --no-minify means nothing, and so do
 *   options without a value after a --, and a - there. A file in front means nothing, and without -i, a word that
 *   means nothing is the input file
 * - with version 4, all options after a -- mean nothing, a word after one without a value switches that off,
 *   --no-input takes the input away, and of an option with two names the long one counts, wherever it is
 * - with both, an unknown letter next to a known one, as in -mx, and a value that is missing
 */
function commandLine(r, version) {
  const own = version === 4
  const hasInput = own || r.chance(0.97)
  const input = () => (r.chance(0.12) ? '-' : r.pick(INPUTS))
  const output = () => (own && r.chance(0.1) ? '-' : r.pick(OUTPUTS))
  /** An option with a value, in the ways to write it. */
  const valued = (short, long, value) => r.choose([
    [short ? 8 : 0, () => [short, value]],
    [short ? 0.5 : 0, () => [short.replace('-', '-m'), value]],
    [6, () => [long, value]],
    [5, () => [`${long}=${value}`]],
    [own && short ? 0.3 : 0, () => [`${short}=${value}`]],
  ])
  const plain = (short, long) => r.choose([
    [short ? 5 : 0, () => [short]],
    [6, () => [long]],
    [own ? 1 : 0, () => [`${long}=${r.pick(['true', 'false'])}`]],
    [own ? 0.6 : 0, () => [long, r.pick(['true', 'false'])]],
    [own ? 0.8 : 0, () => [long.replace('--', '--no-')]],
  ])
  const parts = []
  if (hasInput) parts.push(valued('-i', '--input', input()))
  if (r.chance(0.85)) parts.push(valued('-o', '--output', output()))
  parts.push(...r.list(0, 3, () => r.choose([
    [6, () => plain('-m', '--minify')],
    [own ? 3 : hasInput ? 0.3 : 0, () => plain('', '--optimize')],
    [own ? 4 : 0, () => (r.chance(0.5) ? plain('', '--map') : valued('', '--map', r.pick(MAPS)))],
    [own ? 4 : 0, () => valued('', '--cwd', r.pick(words('web web . ./web css missing in.css')))],
    [own ? 0.4 : 4, () => valued('', '--content', r.pick(CONTENT))],
    [own ? 0 : 0.5, () => valued('', '--purge', r.pick(CONTENT))],
    [own ? 0.4 : 4, () => valued('-c', '--config', r.pick(CONFIGS))],
    [own ? 0.3 : 2, () => ['--no-autoprefixer']],
    [hasInput ? 1 : 0, () => plain('', '--silent')],
    [1, () => (r.chance(0.5) || !hasInput ? plain('-p', '--poll') : valued('-p', '--poll', r.pick(words('100 1.5'))))],
    [hasInput ? 1.5 : 0, () => [r.pick(WORDS)]],
    [hasInput ? 1 : 0, () => [r.pick(UNKNOWN)]],
    [0.4, () => [r.pick(words('-mm -mp -pm'))]],
  ])))
  // In any order
  for (let i = parts.length - 1; i > 0; i--) if (r.chance(0.5)) [parts[i], parts[i - 1]] = [parts[i - 1], parts[i]]
  if (r.chance(0.08)) parts.unshift(['build'])
  const last = parts.at(-1)
  if (!own && r.chance(0.1) && /^(-[ioc]|--(input|output|content|purge|config))(=|$)/.test(last?.[0]) && last[1] !== '-') parts.splice(-1, 0, ['--'])
  const isShort = own && parts.some(([word]) => /^-[a-z]?m/.test(word))
  const isAlone = (part) => part?.length === 1 && /^-[^=]*$/.test(part[0])
  const left = []
  for (const part of parts) {
    if (isShort && /^--(no-)?minify/.test(part[0])) continue
    if (WORDS.includes(part[0]) && (own ? isAlone(left.at(-1)) : !left.length && part[0] === 'page.html')) continue
    left.push(part)
  }
  return { words: left.flat(), stdin: r.pick(['in.css', 'in.css', 'web/in.css', 'imports.css']) }
}

const [, script, count, seed, out] = process.argv
if (count === 'answer') {
  answer((i) => {
    const version = i % 2 ? 4 : 3
    const { words, stdin } = commandLine(random(+seed, i), version)
    return { version, words, stdin, ...run(version, ...COMMANDS[version], words, stdin) }
  })
} else {
  const commands = await runAll(script, [seed], +count)
  fs.writeFileSync(out, gzipSync(JSON.stringify({ projects: { 3: files(3), 4: files(4) }, commands }), { level: 9 }))
}
