// Which files of Tailwind's packages do the packages on npm load, and does go4wind have them?
// It asks npm for packages that name Tailwind, reads the newest version of each, and runs and
// installs nothing of them. That takes some minutes, so the answers stay in FOLDER/uses.json.
//
//   node reference/npm/survey.mjs FOLDER TAILWIND_4 TAILWIND_3 GO4WIND_4 GO4WIND_3
//
// The last four are folders in which Tailwind's packages are installed (tailwindcss, node,
// oxide, vite, postcss and webpack), and go4wind's in their place.
import { execFileSync } from 'node:child_process'
import fs from 'node:fs'
import { createRequire } from 'node:module'
import path from 'node:path'

const [folder, ...installed] = process.argv.slice(2)
const file = path.join(folder, 'uses.json')
const TEXTS = [
  'keywords:tailwindcss', 'keywords:tailwind', 'tailwindcss', 'tailwind plugin', 'keywords:tailwindcss-plugin', 'tailwind eslint',
  'tailwind prettier', 'tailwind framework cli', 'tailwindcss vite', 'tailwindcss postcss',
]
const IMPORTS = /(?:\bfrom\s*|\bimport\s*\(?\s*|\brequire(?:\.resolve)?\s*\(\s*|resolve\w*\(\s*|createRequire\([^)]*\)\s*\(\s*)["'`]((?:tailwindcss|@tailwindcss\/[\w-]+)(?:\/[\w./-]+)?)["'`]/g
const isTailwind = (name) => name === 'tailwindcss' || name.startsWith('@tailwindcss/')

async function get(url) {
  for (let i = 0; i < 4; i++) {
    const response = await fetch(url).catch(() => undefined)
    if (response?.ok) return response
    if (response?.status === 404) return undefined
    await new Promise((resolve) => setTimeout(resolve, 500 * (i + 1)))
  }
}

async function look([name, weekly]) {
  const about = await (await get(`https://registry.npmjs.org/${name.replace('/', '%2f')}/latest`))?.json()
  if (!about || about.dist.unpackedSize > 60e6) return
  const named = { ...about.dependencies, ...about.peerDependencies, ...about.optionalDependencies, ...about.devDependencies }
  if (!Object.keys(named).some(isTailwind)) return
  const dir = path.join(folder, name.replace('/', '__'))
  fs.mkdirSync(dir, { recursive: true })
  try {
    fs.writeFileSync(`${dir}.tgz`, Buffer.from(await (await get(about.dist.tarball)).arrayBuffer()))
    execFileSync('tar', ['-xzf', `${dir}.tgz`, '-C', dir, '--no-same-owner'], { stdio: 'ignore' })
    const uses = new Set()
    for (const entry of fs.readdirSync(dir, { recursive: true, withFileTypes: true })) {
      const file = path.join(entry.parentPath, entry.name)
      if (!entry.isFile() || file.includes('/node_modules/') || !/\.(?:[cm]?[jt]s|[jt]sx|vue)$/.test(file) || fs.statSync(file).size > 12e6) continue
      const type = /\.d\.[cm]?ts$/.test(file) ? 'type:' : ''
      for (const [, id] of fs.readFileSync(file, 'utf8').matchAll(IMPORTS)) uses.add(type + id)
    }
    return { name, version: about.version, weekly, uses: [...uses].sort() }
  } finally {
    fs.rmSync(dir, { recursive: true, force: true })
    fs.rmSync(`${dir}.tgz`, { force: true })
  }
}

if (!fs.existsSync(file)) {
  const names = new Map()
  for (const text of TEXTS) {
    for (const from of [0, 250, 500]) {
      const found = await (await get(`https://registry.npmjs.org/-/v1/search?text=${encodeURIComponent(text)}&size=250&from=${from}&popularity=1.0&quality=0.0&maintenance=0.0`))?.json()
      for (const { package: { name }, downloads } of found?.objects ?? []) names.set(name, downloads?.weekly ?? 0)
    }
  }
  const [work, all] = [[...names], []]
  await Promise.all(Array.from({ length: 12 }, async () => {
    while (work.length) all.push(await look(work.pop()).catch(() => undefined))
  }))
  fs.writeFileSync(file, JSON.stringify(all.filter(Boolean), null, 1))
}

// Whether a package has a file. For TypeScript it can also be only one with types
function has(dir, id) {
  const isType = id.startsWith('type:')
  const name = id.replace('type:', '')
  const { resolve } = createRequire(path.resolve(dir, 'any.js'))
  try {
    return Boolean(resolve(name))
  } catch (error) {
    if (error.code === 'ERR_PACKAGE_PATH_NOT_EXPORTED' && !name.includes('/', 1 + name.indexOf('/'))) return true // only for import
    const at = path.join(dir, 'node_modules', name)
    return isType && ['.d.ts', '.d.mts', '/index.d.ts'].some((end) => fs.existsSync(at + end))
  }
}

const OWN = /^(?:type:)?@tailwindcss\/(?!vite|postcss|webpack|turbopack|node|oxide|cli)/ // plugins such as typography, which stay
const [theirs, ours] = [installed.slice(0, 2), installed.slice(2)]
const some = (dirs, id) => dirs.some((dir) => has(dir, id))
const read = JSON.parse(fs.readFileSync(file, 'utf8')).filter(({ uses, name }) => uses && !isTailwind(name))
const users = read.map((one) => ({ ...one, uses: one.uses.filter((id) => !id.startsWith('word:') && !OWN.test(id)) })).filter(({ uses }) => uses.length)
const lacking = users.map((one) => ({ ...one, lacks: one.uses.filter((id) => !some(ours, id)) })).filter(({ lacks }) => lacks.length)
const missing = lacking.filter(({ lacks }) => lacks.some((id) => some(theirs, id)))
console.log(`${read.length} packages, ${users.length} load a file of Tailwind, ${users.length - lacking.length} find all of them with go4wind`)
console.log(`${lacking.length - missing.length} of the others look for files that Tailwind doesn't have either. These lack one:`)
for (const { name, weekly, lacks } of missing.sort((a, b) => b.weekly - a.weekly)) console.log(`  ${name}, ${weekly} a week: ${lacks.filter((id) => some(theirs, id)).join(', ')}`)
