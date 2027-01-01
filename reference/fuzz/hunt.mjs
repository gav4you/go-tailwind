// Compares the Go engines with the real tools on random input until the time
// is over, with new input in each round. GitHub runs this every night, see
// .github/workflows/nightly.yml.
//
//   node hunt.mjs <what> <minutes> <seed> <folder>
//
// <what> is one or more of the names below, with commas between them. The
// folder gets result.json, which report.mjs reads, and for each round with a
// difference what the test printed and the recording. On Linux it needs glibc 2.41
// or newer (Ubuntu 25.04, Debian 13): with an older one the real minifier has another
// last digit in 1 of 1,000 calculated colours. On Windows and macOS there is no limit
// for the memory.
import { spawnSync } from 'node:child_process'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { gunzipSync } from 'node:zlib'

const here = path.dirname(fileURLToPath(import.meta.url))
const root = path.join(here, '../..')

// A comparison is a script that records what the real tool gives for count
// random cases, and the Go test that reads the recording named by a variable. With two
// packages, both have a test of that name, or each has its own in the list. Those with
// builders have scripts in place of the test, which build the recorded cases in Node with
// go4wind's plugins and the real ones. With a seed, the Go test makes the cases itself, from
// the seed in that variable, and has a browser judge them, or compares two ways to write the
// same page. Those with walks have a program that goes through front ends for a minute, while
// they change. The others are Go fuzz tests, which mostly look for crashes. minimize is how
// much Go does to make each new input shorter: by default it spends up to a minute.
const HUNTS = {
  projects: { title: 'Tailwind 3: projects', script: 'tailwind3.mjs', count: 2000, cases: 'cases', pkg: ['go4wind', 'go4windjs'], test: ['(TestRandomProjects|TestQuestions)', '(TestRandomProjects|TestRandomMigrate)'], variable: 'TAILWIND3_CASES' },
  extractor: { title: 'Tailwind 3: class names in texts', script: 'extractor.mjs', count: 60000, cases: 'texts', pkg: 'tailwind', test: 'TestExtractorRandom', variable: 'EXTRACTOR_CASES' },
  globs: { title: 'Tailwind 3: file patterns', script: 'globs.mjs', count: 2000, cases: 'trees', pkg: 'tailwind', test: 'TestGlobFilesRandom', variable: 'GLOB_CASES' },
  imports: { title: 'Tailwind 3: stylesheets that import others', script: 'imports.mjs', count: 4000, cases: 'projects', pkg: 'tailwind', test: 'TestImportRandom', variable: 'IMPORT_CASES' },
  loading3: { title: 'Tailwind 3: imports of plugins and configs', script: 'loading3.mjs', count: 1500, cases: 'projects', pkg: ['tailwind', 'go4windjs'], test: ['TestLoadingRandom', '(TestLoadingRandom|TestLoadingMigrate)'], variable: 'TAILWIND3_LOADING' },
  minified: { title: 'Tailwind 3: minified stylesheets', script: 'cssnano.mjs', count: 30000, cases: 'cases', pkg: 'tailwind', test: 'TestRandomMinify', variable: 'CSSNANO_CASES' },
  images: { title: 'Tailwind 3: images in minified stylesheets', script: 'images.mjs', count: 10000, cases: 'cases', pkg: 'internal/svgo', test: 'TestRandomImages', variable: 'IMAGE_CASES' },
  prefixes: { title: 'Tailwind 3: prefixes for the browsers of a project', script: 'autoprefixer.mjs', count: 20000, cases: 'cases', pkg: 'tailwind', test: 'TestRandomPrefixes', variable: 'AUTOPREFIXER_CASES' },
  postcss: { title: 'Tailwind 3: what the versions of PostCSS read and write', script: 'postcss.mjs', count: 20000, cases: 'cases', pkg: 'tailwind', test: 'TestPostCSSRandom', variable: 'POSTCSS_CASES' },
  classes: { title: 'Tailwind 4: class names', script: 'tailwind4.mjs', count: 3000, cases: 'cases', pkg: ['tailwind4', 'go4wind'], test: ['TestStylesheets', 'TestQuestions'], variable: 'TAILWIND4_STYLESHEETS' },
  stylesheets: { title: 'Tailwind 4: stylesheets', script: '../tailwind4/stylesheets.mjs', count: 6000, cases: 'cases', pkg: ['tailwind4', 'go4wind'], test: ['TestStylesheets', 'TestQuestions'], variable: 'TAILWIND4_STYLESHEETS' },
  daisyui: { title: 'Tailwind 4: options and themes of daisyUI', script: '../tailwind4/daisyui-options.mjs', count: 1500, cases: 'cases', pkg: 'tailwind4', test: 'TestStylesheets', variable: 'TAILWIND4_STYLESHEETS' },
  optimize: { title: 'Tailwind 4: minified', script: '../tailwind4/optimize.mjs', count: 3000, cases: 'cases', pkg: 'internal/lightningcss', test: 'TestOptimize', variable: 'TAILWIND4_OPTIMIZE' },
  css: { title: 'Minifier: any CSS, for old browsers too', script: '../tailwind4/any-css.mjs', count: 30000, cases: 'cases', pkg: 'internal/lightningcss', test: 'TestOptimize', variable: 'TAILWIND4_OPTIMIZE' },
  texts: { title: 'Tailwind 4: scanned texts', script: '../tailwind4/texts.mjs', count: 60000, cases: 'texts', pkg: 'tailwind4/scanner', test: 'TestTexts', variable: 'TAILWIND4_TEXTS' },
  trees: { title: 'Tailwind 4: scanned folders', script: '../tailwind4/trees.mjs', count: 3000, cases: 'trees', pkg: 'tailwind4/scanner', test: 'TestTrees', variable: 'TAILWIND4_TREES' },
  patterns: { title: 'Tailwind 4: file patterns', script: '../tailwind4/patterns.mjs', count: 5000, cases: 'cases', pkg: 'tailwind4/scanner', test: 'TestPatterns', variable: 'TAILWIND4_PATTERNS' },
  imports4: { title: 'Tailwind 4: what @import and @plugin find', script: '../tailwind4/imports.mjs', count: 1000, cases: 'projects', pkg: 'tailwind4', test: 'TestFindFiles', variable: 'TAILWIND4_IMPORTS' },
  configs: { title: 'Tailwind 4: configs and plugins', script: '../tailwind4/configs.mjs', count: 3000, cases: 'cases', pkg: ['tailwind4', 'go4windjs'], test: 'TestConfigs', variable: 'TAILWIND4_CONFIGS' },
  loading: { title: 'Tailwind 4: imports of plugins and configs', script: '../tailwind4/loading.mjs', count: 1500, cases: 'projects', pkg: 'go4windjs', test: 'TestLoading', variable: 'TAILWIND4_LOADING' },
  reading: { title: 'Tailwind 4: imports of plugins and configs, without an engine', script: '../tailwind4/loading.mjs', count: 1500, cases: 'projects', pkg: 'tailwind4', test: 'TestLoading', variable: 'TAILWIND4_LOADING' },
  plugin3: { title: 'Tailwind 3: the plugin for PostCSS', script: 'tailwind3.mjs', count: 2000, cases: 'cases', builders: ['make-postcss-plugin-fixtures.cjs'], variable: 'TAILWIND3_CASES' },
  plugins4: { title: 'Tailwind 4: the plugins for PostCSS, Vite, webpack, Bun and esbuild', script: '../tailwind4/stylesheets.mjs', count: 6000, cases: 'cases', builders: ['tailwind4/make-postcss-fixtures.mjs', 'tailwind4/make-vite-fixtures.mjs', 'tailwind4/make-webpack-fixtures.mjs', 'tailwind4/make-bun-fixtures.mjs'], variable: 'TAILWIND4_STYLESHEETS' },
  order3: { title: 'Tailwind 3: the order of class names', script: '../make-order-fixtures.cjs', count: 2000, cases: 'cases', pkg: 'tailwind', test: 'TestClassOrder', variable: 'GO4WIND_CLASS_ORDER' },
  order4: { title: 'Tailwind 4: the order of class names', script: '../tailwind4/class-order.mjs', count: 5000, cases: 'cases', pkg: 'tailwind4', test: 'TestClassOrder', variable: 'GO4WIND_CLASS_ORDER' },
  sorted: { title: 'go4wind sort: files', script: '../make-prettier-fixtures.mjs', count: 150, cases: 'files', pkg: 'go4wind', test: 'TestSortPrettier', variable: 'GO4WIND_SORTED' },
  commands: { title: 'Command lines', script: 'commands.mjs', count: 1000, cases: 'commands', pkg: 'cmd/go4wind', test: 'TestRandomCommands', variable: 'COMMAND_CASES' },
  programs: { title: 'Configs: programs', script: 'programs.mjs', count: 20000, cases: 'cases', pkg: ['tailwind', 'go4windjs'], test: 'TestConfigPrograms', variable: 'CONFIG_PROGRAMS' },
  browser: { title: 'go4wind check: what a browser says', pkg: 'go4wind', test: 'TestInBrowser', seed: 'BROWSER_SEED' },
  components: { title: 'go4wind check: pages cut into components', pkg: 'go4wind', test: 'TestCheckComponents', seed: 'COMPONENTS_SEED' },
  live: { title: 'Live reload: pages of an app that changes', pkg: 'go4windhttp', test: 'TestLiveInBrowser', seed: 'LIVE_SEED' },
  vite: { title: "Vite's dev server: pages of a front end that changes", walks: 'reference/tailwind4/dev-server.mjs' },
  watching: { title: 'Builds that watch a front end that changes', walks: 'reference/tailwind4/watched-builds.mjs', tools: ['webpack', 'webpack-postcss', 'rspack', 'rspack-postcss'] },
  bun: { title: "Bun's development server: pages of a front end that changes", walks: 'reference/tailwind4/bun-server.mjs', needs: 'reference/bun' },
  build: { title: 'Crashes: Tailwind 3', pkg: 'tailwind', test: 'FuzzBuild' },
  config: { title: 'Crashes: tailwind.config.js', pkg: 'tailwind', test: 'FuzzReadConfig' },
  minify: { title: 'Crashes: minifier', pkg: 'internal/lightningcss', test: 'FuzzRun' },
  check: { title: 'Crashes: go4wind check, a file', pkg: 'internal/classfind', test: 'FuzzFind' },
  pages: { title: 'Crashes: go4wind check, components', pkg: 'internal/templpages', test: 'FuzzPages' },
  judge: { title: 'Crashes: go4wind check, a class', pkg: 'internal/classcheck', test: 'FuzzJudge' },
  tokens: { title: 'go4wind theme: files of design programs', pkg: 'internal/designtokens', test: 'FuzzTokens', minimize: '0x' },
  has: { title: 'Crashes: go4wind check, Tailwind 3', pkg: 'tailwind', test: 'FuzzHasClass' },
  merge: { title: 'Merging classes', pkg: 'go4windmerge', test: 'FuzzMerge' },
  compile: { title: 'Crashes: Tailwind 4', pkg: 'tailwind4', test: 'FuzzCompile' },
  extract: { title: 'Crashes: Tailwind 4 scanner', pkg: 'tailwind4/scanner', test: 'FuzzExtract' },
  pattern: { title: 'Crashes: Tailwind 4 file patterns', pkg: 'tailwind4/scanner', test: 'FuzzPattern' },
  slow: { title: 'Texts that take too long', pkg: 'go4wind', test: 'FuzzSlowTexts', minimize: '0x' },
  edits: { title: 'Files that change while go4wind runs', pkg: 'go4wind', test: 'FuzzEdits', minimize: '0x' },
  init: { title: 'Setting projects up: go4wind init', pkg: 'internal/cli', test: 'FuzzInit', minimize: '0x' },
  editor: { title: 'What an editor shows: go4wind lsp', pkg: 'go4wind', test: 'FuzzEditor', minimize: '0x' },
  assistant: { title: 'What an AI assistant hears: go4wind mcp', pkg: 'go4wind', test: 'FuzzAssistant', minimize: '0x' },
}
const ENOUGH = 3 // rounds with a difference: more would mostly show the same again

const [, , what, minutes, seed, folder] = process.argv
const end = Date.now() + minutes * 60e3
const results = what.split(',').map((name) => ({ name, title: HUNTS[name].title, compared: 0, differences: [] }))
const temp = fs.mkdtempSync(path.join(os.tmpdir(), 'hunt-'))
process.on('exit', () => fs.rmSync(temp, { recursive: true, force: true, maxRetries: 5 }))
fs.mkdirSync(folder, { recursive: true })

/**
 * Runs a program and returns {ok, output}. memory is the most that it may use,
 * as a part of what the machine has: without a limit, input that needs ever
 * more would take the machine down, and the results with it. 0 is for no limit.
 */
function run(program, args, { memory = 1, env, cwd = root } = {}) {
  const limit = Math.floor(os.totalmem() * 0.8 * memory)
  if (process.platform === 'linux' && limit) [program, args] = ['prlimit', [`--as=${limit}`, program, ...args]]
  const { status, error, stdout, stderr } = spawnSync(program, args,
    { cwd, env: { ...process.env, ...env }, encoding: 'utf8', maxBuffer: 1 << 30 })
  if (error) throw error
  return { ok: status === 0, output: stdout + stderr }
}

/** Runs a program that has to work. */
function must(program, args, options) {
  const { ok, output } = run(program, args, options)
  if (!ok) throw new Error(`${program} ${args.join(' ')}\n${output}`)
}

const binaries = {}
/** Returns the test program of a package, which is built once. */
function binary(pkg) {
  if (!binaries[pkg]) {
    binaries[pkg] = path.join(temp, pkg.replaceAll('/', '-') + '.test.exe') // Windows wants the .exe
    must('go', ['test', '-c', '-o', binaries[pkg], '.'], { cwd: path.join(root, pkg) }) // go4windjs is a module of its own
  }
  return binaries[pkg]
}

/** One round of a comparison. */
function compare(result, seed) {
  const { script, count, cases, pkg, test, builders, variable } = HUNTS[result.name]
  const recording = path.resolve(folder, `${result.name}-${seed}.json.gz`)
  const recorder = path.relative(root, path.join(here, script)).replaceAll(path.sep, '/')
  const attempt = () => {
    // Node reads TypeScript with WebAssembly, for which it takes more addresses than
    // the limit allows, unless it has the first option. The second is for the few
    // random programs that fill 2 GB in the one second that they get: by default
    // Node gives up there on a machine with 16 GB
    must('node', ['--disable-wasm-trap-handler', '--max-old-space-size=8000', recorder, count, seed, recording])
    for (const [i, name] of (builders ?? [pkg].flat()).entries()) {
      const own = Array.isArray(test) ? test[i] : test
      const { ok, output } = builders
        ? run('node', [path.join('reference', name)], { env: { [variable]: recording, NODE_OPTIONS: '--disable-wasm-trap-handler' } })
        : run(binary(name), ['-test.run', `^${own}$`, '-test.timeout', '15m'], { cwd: path.join(root, name), env: { [variable]: recording } })
      if (!ok) return { name, own, output }
    }
  }
  let failed = attempt()
  const recorded = JSON.parse(gunzipSync(fs.readFileSync(recording)))[cases]
  result.compared += recorded.reduce((sum, c) => sum + (c.lists?.length ?? 1), 0) // a config can have many lists of class names
  // The real tools make mistakes too: in one of 128 processes, lightningcss
  // takes a rule for a repetition of another and drops it. So look twice.
  if (failed) failed = attempt()
  if (!failed) return fs.rmSync(recording)
  const { name, own, output } = failed
  fs.writeFileSync(path.join(folder, `${result.name}-${seed}.txt`), output)
  const counted = builders
    ? Array.from(output.matchAll(/^\d+ stylesheets, (\d+) not the same/gm), (m) => +m[1]).reduce((a, b) => a + b, 0)
    : output.match(new RegExp(`^ +--- FAIL: ${own}/`, 'gm'))?.length
  const different = counted || 1
  const again = builders ? `node reference/${name}` : `go -C ${name} test -run '${own}'`
  const repeat = `node ${recorder} ${count} ${seed} /tmp/cases.json.gz && ${variable}=/tmp/cases.json.gz ${again}`
  result.differences.push({ different, repeat, output: output.slice(0, 5000) })
}

/** One round of a test that makes its own cases. */
function judge(result, seed) {
  const { pkg, test, seed: variable } = HUNTS[result.name]
  const { ok, output } = run(binary(pkg), ['-test.run', `^${test}$`, '-test.v', '-test.timeout', '15m'],
    { cwd: path.join(root, pkg), env: { [variable]: seed }, memory: 0 }) // a browser takes far more addresses than memory
  const count = (what) => Array.from(output.matchAll(new RegExp(`(\\d+) ${what}`, 'g')), (m) => +m[1]).reduce((a, b) => a + b, 0)
  result.compared += count('compared, ')
  if (ok && !count('compared, ')) throw new Error(`${test} in ${pkg} has compared nothing\n${output.slice(-2000)}`)
  if (ok) return
  const lines = output.replace(/^=== .*\n/gm, '')
  const driver = process.env.WEBDRIVER ? `WEBDRIVER=${process.env.WEBDRIVER} ` : ''
  fs.writeFileSync(path.join(folder, `${result.name}-${seed}.txt`), lines)
  result.differences.push({ different: count('wrong, ') || 1, repeat: `${driver}${variable}=${seed} go test -run ${test} ./${pkg}`, output: lines.slice(0, 5000) })
}

const walked = {}
/** One round of walks. What `npm ci` has installed takes turns: the versions of Vite, and for builds that watch the other tools. */
function walk(result, seed) {
  const { walks, needs: own, tools = [] } = HUNTS[result.name]
  const installed = (name) => (fs.existsSync(path.join(root, name, 'node_modules')) ? fs.readdirSync(path.join(root, name, 'node_modules')) : [])
  const vite = tools.length ? { TOOL: 'vite' } : {}
  const turns = [{ needs: own, env: vite }]
  for (const name of own ? [] : installed('reference/vite')) {
    if (/^vite\d+$/.test(name)) turns.push({ needs: 'reference/vite', env: { ...vite, VITE: `reference/vite/node_modules/${name}` } })
  }
  if (installed('reference/webpack').length) for (const TOOL of tools) turns.push({ needs: 'reference/webpack', env: { TOOL } })
  walked[result.name] = (walked[result.name] ?? -1) + 1
  const { needs, env } = turns[walked[result.name] % turns.length]

  const { ok, output } = run('node', [walks, 1, seed], { env, memory: 0 })
  const [, compared, wrong] = output.match(/(\d+) compared, (\d+) wrong/) ?? []
  const variables = Object.entries(env).map(([name, value]) => `${name}=${value} `).join('')
  const repeat = `${needs ? `npm ci --prefix ${needs} && ` : ''}${variables}node ${walks} 1 ${seed}`
  if (!compared) throw new Error(`${repeat}\n${output}`)
  result.compared += +compared
  if (ok) return
  fs.writeFileSync(path.join(folder, `${result.name}-${seed}.txt`), output)
  // The log of a walk can be long, and what happened last matters most
  const [first] = output.split('\n\n')
  result.differences.push({ different: +wrong, repeat, output: first.length > 5000 ? `${first.slice(0, 1000)}\n…\n${first.slice(-4000)}` : first })
}

/** Has Go look for input that crashes a program, for some milliseconds. */
function fuzz(result, time) {
  const { pkg, test, minimize = '1000x' } = HUNTS[result.name]
  const seconds = Math.max(1, Math.ceil(time / 1000)) // in a short run none can be left, and Go refuses 0s
  const { ok, output } = run('go', ['test', '-run', '^$', '-fuzz', `^${test}$`, '-fuzztime', `${seconds}s`,
    '-fuzzminimizetime', minimize, './' + pkg], { memory: 1 / 3 })
  result.compared = Math.max(0, ...Array.from(output.matchAll(/execs: (\d+)/g), (m) => +m[1]))
  const input = /Failing input written to (\S+)/.exec(output)?.[1]
  if (ok && !result.compared && seconds >= 60) {
    console.error(`${test} in ${pkg} has tried nothing in ${seconds} seconds\n${output.slice(-2000)}`)
    process.exitCode = 1
  }
  if (ok || (!input && /^ +context deadline exceeded$/m.test(output))) return // Go says that at times when the time is over
  fs.writeFileSync(path.join(folder, `${result.name}.txt`), output)
  const found = output.slice(Math.max(0, output.indexOf('--- FAIL'))).slice(0, 5000)
  // Go writes no file for one that the test begins with, and -fuzz can begin with more of them
  if (!input) return result.differences.push({ different: 1, repeat: `go test -run '^$' -fuzz '^${test}$' -fuzztime 1x ./${pkg}`, output: found })
  const text = fs.readFileSync(path.join(root, pkg, input), 'utf8')
  result.differences.push({ different: 1, repeat: `go test -run ${test}/${path.basename(input)} ./${pkg}`, output: `${pkg}/${input}:\n${text}\n${found}` })
}

const comparisons = results.filter(({ name }) => HUNTS[name].script || HUNTS[name].seed || HUNTS[name].walks)
const fuzzers = results.filter((result) => !comparisons.includes(result))
fuzzers.forEach((result, i) => fuzz(result, (end - Date.now()) / (fuzzers.length - i + comparisons.length)))

for (let round = 0, longest = 0, failed = 0; failed < ENOUGH && Date.now() + longest < end; round++) {
  const open = comparisons.filter(({ differences }) => differences.length < ENOUGH)
  if (!open.length) break
  const start = Date.now()
  const result = open[round % open.length], { seed: own, walks } = HUNTS[result.name]
  const once = own ? judge : walks ? walk : compare
  try {
    once(result, +seed + round)
  } catch (error) {
    // The other rounds count, and the job is red in the end
    console.error(error.message)
    process.exitCode = 1
    failed++
  }
  longest = Math.max(longest, Date.now() - start)
}

fs.writeFileSync(path.join(folder, 'result.json'), JSON.stringify(results, null, 2))
for (const { title, compared, differences } of results) {
  console.log(`${title}: ${compared}, ${differences.reduce((sum, d) => sum + d.different, 0)} different`)
  for (const { repeat, output } of differences) console.log(`\n${repeat}\n${output}`)
}
