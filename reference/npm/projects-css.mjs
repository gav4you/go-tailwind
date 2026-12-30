// Measures Tailwind's own part of a build in the real projects of project-list.mjs: the
// stylesheet of an app alone, without the rest of its bundler. It builds each with Tailwind's
// plugin for PostCSS and with go4wind's, then once more after a new class in one file, or a new
// rule in the stylesheet, as in development, and compares both results. projects.mjs has to have installed the packages of
// the project before, with either kind, because plugins and other stylesheets come from them.
//
//   RUNS=5 node reference/npm/projects-css.mjs /tmp/npm /tmp/projects /tmp/results/css [names]
import { spawn, spawnSync } from 'node:child_process'
import fs from 'node:fs'
import { createRequire } from 'node:module'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { projects } from './project-list.mjs'
import { settingsFor, startRegistry } from './registry.mjs'

const MIDDLE = '\n/* after an edit */\n'
const [packages, folder, work, ...names] = process.argv.slice(2)
if (packages === '--one') await one(...process.argv.slice(3))
else await all()

/** Builds one stylesheet in a process of its own, twice, and prints the times. */
async function one(home, major, file, config, edit, out, isOnlyNew) {
  const from = createRequire(path.join(home, 'package.json'))
  const start = performance.now()
  const postcss = from('postcss')
  let plugin = from(major === '4' ? '@tailwindcss/postcss' : 'tailwindcss')
  plugin = plugin.default ?? plugin
  const processor = postcss([major === '4' ? plugin() : plugin({ config })])
  const build = async () => (await processor.process(fs.readFileSync(file, 'utf8'), { from: file, to: file, map: false })).css
  const before = fs.readFileSync(edit)
  const change = () => fs.appendFileSync(edit, edit === file ? '\n.new { margin: 123.5px }\n' : '\n// mt-[123.5px]\n')
  if (isOnlyNew) {
    try {
      change()
      fs.writeFileSync(out, await build())
    } finally {
      fs.writeFileSync(edit, before)
    }
    process.exit(0)
  }
  const first = await build()
  const middle = performance.now()
  let second, end, again
  try {
    change()
    again = performance.now()
    second = await build()
    end = performance.now()
  } finally {
    fs.writeFileSync(edit, before)
  }
  fs.writeFileSync(out, first + MIDDLE + second)
  if (!second.includes('123.5px')) throw new Error(`${edit} is not a file with classes for ${file}`)
  console.log(JSON.stringify({ first: middle - start, edit: end - again, bytes: first.length }))
  process.exit(0)
}

async function all() {
  const { address, close } = await startRegistry(packages)
  const homes = {}
  for (const kind of ['tailwind', 'go4wind']) {
    for (const [major, version] of [[4, '4.3.5'], [3, '3.4.19']]) {
      const home = (homes[kind + major] = path.join(work, `${kind}-${major}`))
      const name = major === 4 ? '@tailwindcss/postcss' : 'tailwindcss'
      const what = kind === 'go4wind' ? `npm:@go4wind/${name.replace('@tailwindcss/', '')}@${version}` : version
      fs.rmSync(home, { recursive: true, force: true }) // the packages can be other ones by now
      fs.mkdirSync(home, { recursive: true })
      fs.writeFileSync(path.join(home, 'package.json'), JSON.stringify({ private: true, dependencies: { [name]: what, postcss: '8.5.35' } }))
      const hosts = '127.0.0.1,localhost'
      const env = { ...process.env, ...settingsFor(address), NO_PROXY: hosts, no_proxy: hosts, npm_config_noproxy: hosts }
      const npm = spawn('npm', ['install', '--ignore-scripts', '--no-audit', '--no-fund', '--loglevel=error'], { cwd: home, env, stdio: ['ignore', 'ignore', 'inherit'] })
      if (await new Promise((resolve) => npm.on('close', resolve))) throw new Error(`npm can't install ${name}`)
    }
  }
  close()

  let isSame = true
  for (const [name, project] of Object.entries(projects)) {
    if (names.length && !names.includes(name)) continue
    for (const { name: app, dir, file, config = '', edit, major = project.major ?? 4 } of project.css ?? []) {
      const base = path.join(folder, project.folder, dir)
      const results = { tailwind: [], go4wind: [] }
      const css = {}
      for (let i = 0; i < Number(process.env.RUNS ?? 1); i++) {
        for (const kind of ['tailwind', 'go4wind']) {
          const out = path.join(work, `${name}-${app}-${kind}.css`)
          const node = project.node ? path.join(project.node, 'node') : process.execPath
          const args = [fileURLToPath(import.meta.url), '--one', homes[kind + major], major, path.join(base, file), config && path.join(base, config), path.join(base, edit ?? file), out]
          const { stdout, stderr, status } = spawnSync(node, args.map(String), { cwd: base, encoding: 'utf8', env: { ...process.env, NODE_ENV: 'development' } })
          if (status !== 0) throw new Error(`${name}, ${app} with ${kind}: ${stderr.slice(-2000)}`)
          results[kind].push(JSON.parse(stdout.trim().split('\n').at(-1)))
          css[kind] = fs.readFileSync(out, 'utf8')
        }
      }
      const middle = (kind, what) => results[kind].map((one) => one[what]).toSorted((a, b) => a - b)[results[kind].length >> 1].toFixed(0)
      let same = css.tailwind === css.go4wind
      let note = ''
      const [theirs, ours] = ['tailwind', 'go4wind'].map((kind) => css[kind].split(MIDDLE))
      if (!same && theirs[0] === ours[0]) {
        // Tailwind 3 puts a class that is new since the start behind others for the same property.
        // go4wind always gives what a new build gives, so ask Tailwind for one
        const out = path.join(work, `${name}-${app}-new.css`)
        const node = project.node ? path.join(project.node, 'node') : process.execPath
        spawnSync(node, [fileURLToPath(import.meta.url), '--one', homes[`tailwind${major}`], major, path.join(base, file), config && path.join(base, config), path.join(base, edit ?? file), out, 'new'].map(String), { cwd: base, env: { ...process.env, NODE_ENV: 'development' } })
        same = fs.readFileSync(out, 'utf8') === ours[1]
        note = same ? ' (after the edit as a new build with Tailwind, which itself has another order there)' : ''
      }
      isSame &&= same
      console.log(`${same ? 'same  ' : 'OTHER '} ${name}, ${app}: ${results.tailwind[0].bytes} characters; ${middle('tailwind', 'first')} to ${middle('go4wind', 'first')} ms, after an edit ${middle('tailwind', 'edit')} to ${middle('go4wind', 'edit')} ms${note}`)
    }
  }
  process.exitCode = isSame ? 0 : 1
}
