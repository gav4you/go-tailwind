// What is installed in a folder, and how to bring the packages of go4wind there up to date.
import { execFileSync } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'

/** Returns the packages in a node_modules folder, by the folder that each is in. */
export function installed(dir) {
  const found = new Map()
  if (fs.existsSync(path.join(dir, '.pnp.cjs'))) { // from Yarn, which has no such folder
    const text = fs.readFileSync(path.join(dir, '.pnp.cjs'), 'utf8')
    for (const [, name, version] of text.matchAll(/"packageLocation": ".*?node_modules\/(\S+?)\/",?\s*"packageDependencies": \[\s*\["[^"]+", "npm:([^"]+)"/g)) found.set(`${name}@${version}`, `${name}@${version}`)
  }
  const look = (modules) => {
    for (const entry of fs.existsSync(modules) ? fs.readdirSync(modules, { withFileTypes: true }) : []) {
      const inside = path.join(modules, entry.name)
      if (entry.name === '.pnpm') fs.readdirSync(inside).forEach((name) => look(path.join(inside, name, 'node_modules')))
      if (!entry.isDirectory() || entry.name.startsWith('.')) continue
      if (entry.name.startsWith('@')) {
        look(inside)
      } else if (fs.existsSync(path.join(inside, 'package.json'))) {
        const { name, version } = JSON.parse(fs.readFileSync(path.join(inside, 'package.json'), 'utf8'))
        found.set(inside, `${name}@${version}`)
        look(path.join(inside, 'node_modules'))
      }
    }
  }
  look(path.join(dir, 'node_modules'))
  return found
}

/** Puts the packages of go4wind that are in the folder packages now in the place of those installed. */
export function update(dir, packages) {
  const files = new Map()
  for (const line of fs.readFileSync(path.join(packages, 'order.txt'), 'utf8').trim().split('\n')) {
    const file = path.join(packages, line.split(' ')[0])
    const { name, version } = JSON.parse(execFileSync('tar', ['-xzOf', file, 'package/package.json'], { encoding: 'utf8' }))
    files.set(`${name}@${version}`, file)
  }
  for (const [inside, about] of installed(dir)) {
    if (!/^@?go4wind/.test(about)) continue
    if (!files.has(about)) throw new Error(`${packages} has no ${about}`)
    for (const entry of fs.readdirSync(inside)) if (entry !== 'node_modules') fs.rmSync(path.join(inside, entry), { recursive: true })
    execFileSync('tar', ['-xzf', files.get(about), '-C', inside, '--strip-components=1'])
  }
}
