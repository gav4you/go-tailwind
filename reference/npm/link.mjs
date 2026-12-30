// Runs the configs and plugins of all recorded builds in Node, with what go4wind reads by itself
// too (internal/nodejs/recorded_test.go), and requires the CSS that Tailwind made of them. For
// that it installs the packages which they name, with go4wind's in place of Tailwind's.
//
//   go run ./tools/npm -version 1.2.0 -systems host -o /tmp/npm
//   node reference/npm/link.mjs /tmp/npm /tmp/link [the names of tests, as for go test -run]
//
// It wants Node 24, with which the builds were recorded. Before that, an import has no name
// `module.exports` for a CommonJS module, so 39 of them come out differently, with Tailwind too.
import { spawn } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import { settingsFor, startRegistry } from './registry.mjs'

if (Number(process.versions.node.split('.')[0]) < 24) throw new Error(`the builds were recorded with Node 24, not ${process.version}`)
const [packages, folder, tests = 'Test'] = process.argv.slice(2)
const BOTH = {
  '@tailwindcss/aspect-ratio': '^0.4.2', '@tailwindcss/container-queries': '^0.1.1', '@tailwindcss/forms': '^0.5.11',
  '@tailwindcss/line-clamp': '^0.4.4', '@tailwindcss/typography': '^0.5.20', lodash: '^4.18.1', 'lodash.kebabcase': '^4.1.1',
  'lodash.merge': '^4.6.2', 'mini-svg-data-uri': '^1.4.4', picocolors: '^1.1.1', postcss: '^8.5.35', 'postcss-js': '^5.1.1',
  'postcss-selector-parser': '^6.1.6', 'tailwindcss-animate': '^1.0.7', 'tailwindcss-view-transitions': '^0.1.1',
}
const VERSIONS = {
  3: { ...BOTH, daisyui: '^4.12.24', flowbite: '2.5.2', 'postcss-nested': '6.2.0', 'tailwind-scrollbar': '3.1.0', 'tailwindcss-rtl': '^0.9.0', tailwindcss: 'npm:@go4wind/tailwindcss@3.4.19' },
  4: { ...BOTH, daisyui: '^5.8.3', flowbite: '^5.0.0', 'tailwind-scrollbar': '^4.0.2', tailwindcss: 'npm:@go4wind/tailwindcss@4.3.5' },
}

const { address, close } = await startRegistry(packages)
const hosts = '127.0.0.1,localhost'
const env = { ...process.env, ...settingsFor(address), NO_PROXY: hosts, no_proxy: hosts, npm_config_noproxy: hosts, GO4WIND_NODE: process.execPath }
const run = (command, args, cwd) =>
  new Promise((resolve, reject) => {
    const child = spawn(command, args, { cwd, env, stdio: ['ignore', 'inherit', 'inherit'] })
    child.on('error', reject)
    child.on('close', (code) => (code ? reject(new Error(`${command} ends with ${code}`)) : resolve()))
  })
try {
  for (const [version, dependencies] of Object.entries(VERSIONS)) {
    const dir = path.resolve(folder, version)
    fs.mkdirSync(dir, { recursive: true })
    fs.writeFileSync(path.join(dir, 'package.json'), JSON.stringify({ private: true, dependencies }, null, 2))
    fs.rmSync(path.join(dir, 'package-lock.json'), { force: true })
    for (const name of ['tailwindcss', 'go4wind', '@go4wind']) fs.rmSync(path.join(dir, 'node_modules', name), { recursive: true, force: true }) // which can be older ones with the same version
    await run('npm', ['install', '--ignore-scripts', '--no-audit', '--no-fund', '--prefer-online', '--legacy-peer-deps', '--loglevel=error'], dir)
    env[`GO4WIND_TEST_MODULES${version}`] = dir
  }
  await run('go', ['test', './internal/nodejs', '-run', tests, '-count=1'], path.join(import.meta.dirname, '../..'))
} catch (error) {
  console.error(error.message)
  process.exitCode = 1
}
close()
