// Runs Tailwind's upgrade tool on copies of real projects, those with Tailwind 3 that
// research/bench/run.sh has downloaded:
//
//   research/bench/run.sh /tmp/bench /tmp/results
//   cd reference/tailwind4 && npm ci && node upgrade-real.mjs <checkout> /tmp/bench/3
//     <checkout>: see upgrade-tool.mjs, which also says what else has to be installed
//   GO4WIND_UPGRADE_BENCH=/tmp/bench/3 go test ./go4wind -run TestUpgradeTheirs -timeout 1h
//   research/bench/upgrade.sh /tmp/bench
//
// The second one writes /tmp/bench/3/out/upgrade-tailwind.jsonl with the new files, the
// third one how the projects look then, and the last one compares that with go4wind's.
//
// The tool runs the configs of the projects, and those are programs of people nobody here
// knows. So it has no network and a user that can write to a few folders only, for which
// this needs Linux, and root or sudo. It takes half an hour.
import { spawnSync } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import { build, clean, modules } from './upgrade-tool.mjs'

const [checkout, bench, part] = process.argv.slice(2)
if (!bench) throw new Error('usage: node upgrade-real.mjs <tailwindcss checkout> <folder with the projects>')

if (!part) {
  // Tailwind 4 takes the place of version 3 where the tool would install it
  const tool = await build(checkout, 'real', { entryPoints: [path.resolve(checkout, 'packages/@tailwindcss-upgrade/src/index.ts')] }, [{
    name: 'install',
    setup(build) {
      build.onLoad({ filter: /tailwindcss-upgrade\/src\/utils\/packages\.ts$/ }, () => ({
        loader: 'js',
        contents: `import fs from 'node:fs'
          export const pkg = (base) => ({
            manager: async () => 'npm',
            add: async (packages) => {
              if (!packages.some((name) => name.startsWith('tailwindcss@'))) return
              fs.rmSync(base + '/node_modules', { force: true })
              fs.symlinkSync(${JSON.stringify(modules)}, base + '/node_modules')
            },
            remove: async () => {},
            has: async (name) => {
              try {
                const { dependencies, devDependencies } = JSON.parse(fs.readFileSync(base + '/package.json', 'utf8'))
                return Boolean(dependencies?.[name] ?? devDependencies?.[name])
              } catch {
                return false
              }
            },
          })`,
      }))
    },
  }])
  const out = path.resolve(bench, 'out')
  const home = path.resolve(bench, 'tmp')
  const run = spawnSync(process.getuid() === 0 ? 'unshare' : 'sudo', [
    ...(process.getuid() === 0 ? [] : ['unshare']), '--net', 'setpriv', '--reuid=65534', '--regid=65534', '--clear-groups', '--no-new-privs',
    'env', '--ignore-environment', `PATH=${path.dirname(process.execPath)}:/usr/bin:/bin`, `HOME=${home}`, `TMPDIR=${home}`, 'NO_COLOR=1',
    process.execPath, path.resolve(import.meta.filename), tool, path.resolve(bench), 'inside',
  ], { stdio: 'inherit' })
  clean()
  console.log(`see ${out}/upgrade-tailwind.jsonl`)
  process.exit(run.status)
}

/** The files of a project without its packages, as buffers. */
function read(root, folder = '', files = {}) {
  for (const entry of fs.readdirSync(path.join(root, folder), { withFileTypes: true })) {
    const name = path.join(folder, entry.name)
    if (entry.name === 'node_modules' || entry.name === '.git') continue
    if (entry.isDirectory()) read(root, name, files)
    else if (entry.isFile() && fs.statSync(path.join(root, name)).size < 3e6) files[name] = fs.readFileSync(path.join(root, name))
  }
  return files
}

const output = fs.openSync(path.join(bench, 'out/upgrade-tailwind.jsonl'), 'w')
const jobs = JSON.parse(fs.readFileSync(path.join(bench, 'jobs.json'), 'utf8'))
let done = 0
for (const [i, job] of jobs.entries()) {
  const root = path.join(process.env.TMPDIR, `upgrade-${i}`)
  fs.cpSync(path.join(bench, job.Dir), root, { recursive: true, verbatimSymlinks: true, filter: (file) => path.basename(file) !== '.git' })
  spawnSync('git', ['init', '-q', root])
  fs.rmSync(path.join(root, 'node_modules'), { recursive: true, force: true })
  fs.symlinkSync(path.join(bench, 'node_modules'), path.join(root, 'node_modules'))
  const before = read(root)
  const args = [checkout, '--force', ...(job.Config ? ['--config', job.Config] : []), job.Input]
  const run = spawnSync('node', args, { cwd: root, encoding: 'utf8', timeout: 90000 })
  const after = read(root)
  const files = {}
  for (const name of new Set([...Object.keys(before), ...Object.keys(after)])) {
    if (!after[name]) files[name] = null
    else if (!before[name]?.equals(after[name])) files[name] = after[name].toString()
  }
  const status = run.status ?? -1
  if (status === 0) done++
  fs.writeSync(output, `${JSON.stringify({ Name: job.Name, Status: status, Log: `${run.stdout}${run.stderr}`.slice(-3000), Files: files })}\n`)
  fs.rmSync(root, { recursive: true, force: true })
}
console.log(`${done} of ${jobs.length} projects went through Tailwind's upgrade tool`)
