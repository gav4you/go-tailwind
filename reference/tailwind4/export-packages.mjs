// Writes the stylesheets of other npm packages that package tailwind4 has besides
// Tailwind's own, unchanged. The themes of shadcn/ui import them:
//   ../../tailwind4/css/tw-animate-css/   for `@import "tw-animate-css"`
//   ../../tailwind4/css/shadcn/           for `@import "shadcn/tailwind.css"`
//
// shadcn is a program with many dependencies, and none of them is needed for the
// stylesheet. So the packages are downloaded, but not installed.
//
// Run: node export-packages.mjs
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { execFileSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'

const PACKAGES = {
  'tw-animate-css@1.5.0': ['dist/tw-animate.css', 'dist/tw-animate-prefix.css'],
  'shadcn@4.24.1': ['dist/tailwind.css'],
}

const target = path.join(path.dirname(fileURLToPath(import.meta.url)), '../../tailwind4/css')
const folder = fs.mkdtempSync(path.join(os.tmpdir(), 'packages-'))
const run = (...args) => execFileSync(args[0], args.slice(1), { cwd: folder, encoding: 'utf8', maxBuffer: 1 << 26 })
for (const [name, files] of Object.entries(PACKAGES)) {
  const archive = run('npm', 'pack', '--silent', name).trim()
  for (const file of files) {
    const to = path.join(target, name.split('@')[0], path.basename(file))
    fs.mkdirSync(path.dirname(to), { recursive: true })
    fs.writeFileSync(to, run('tar', '-xzOf', archive, `package/${file}`))
  }
}
fs.rmSync(folder, { recursive: true })
