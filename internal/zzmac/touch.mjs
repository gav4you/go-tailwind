// Which changes of a file's times make Bun's development server build a stylesheet again?
// Usage: node touch.mjs BUN
import { spawn } from 'node:child_process'
import { once } from 'node:events'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { setTimeout as sleep } from 'node:timers/promises'

const folder = fs.realpathSync.native(fs.mkdtempSync(path.join(os.tmpdir(), 'touch-')))
const css = path.join(folder, 'src', 'app.css')
fs.mkdirSync(path.dirname(css))
const files = {
  'src/app.css': '@import "tailwindcss";\n',
  'index.html': '<!doctype html><link rel="stylesheet" href="./src/app.css"><p>',
  'bunfig.toml': '[serve.static]\nplugins = ["./probe-tailwind.js"]\n',
  'probe-tailwind.js': `import fs from 'node:fs'
export default { name: 'probe-tailwind', setup(build) {
  build.onLoad({ filter: /\\.css$/ }, ({ path }) => { console.log('loaded'); return { contents: '.a { color: red }', loader: 'css' } })
} }`,
  'server.js': `import page from './index.html'\nconsole.log(String(Bun.serve({ port: 0, development: true, routes: { '/': page } }).url))`,
}
for (const [name, text] of Object.entries(files)) fs.writeFileSync(path.join(folder, name), text)
const server = spawn(process.argv[2], ['server.js'], { cwd: folder, stdio: ['ignore', 'pipe', 'inherit'] })
let out = ''
server.stdout.on('data', (text) => (out += text))
while (!out.includes('http')) await sleep(50)
const url = out.match(/http\S+/)[0]
const load = async (name) => (await fetch(new URL(name, url))).text()
const html = await load('/')
await load(html.match(/href="([^"]+\.css)"/)[1])
const count = () => out.split('loaded').length - 1
const ways = {
  'nothing': () => {},
  'both times as they were': () => { const { atime, mtime } = fs.statSync(css); fs.utimesSync(css, atime, mtime) },
  'the time of access': () => fs.utimesSync(css, new Date(), fs.statSync(css).mtime),
  'the same again': () => fs.utimesSync(css, new Date(), fs.statSync(css).mtime),
  'half a millisecond': () => { const { atimeMs, mtimeMs } = fs.statSync(css); fs.utimesSync(css, atimeMs / 1000, (Math.floor(mtimeMs) + (mtimeMs % 1 ? 0 : 0.5)) / 1000) },
  'half a millisecond, again': () => { const { atimeMs, mtimeMs } = fs.statSync(css); fs.utimesSync(css, atimeMs / 1000, (Math.floor(mtimeMs) + (mtimeMs % 1 ? 0 : 0.5)) / 1000) },
  'half a millisecond, a third time': () => { const { atimeMs, mtimeMs } = fs.statSync(css); fs.utimesSync(css, atimeMs / 1000, (Math.floor(mtimeMs) + (mtimeMs % 1 ? 0 : 0.5)) / 1000) },
  'now': () => fs.utimesSync(css, new Date(), new Date()),
  'the same text, in place': () => fs.writeFileSync(css, files['src/app.css'], { flag: 'r+' }),
}
console.log(process.platform, 'loaded', count(), 'times at first')
for (const [name, change] of Object.entries(ways)) {
  await sleep(500)
  const before = count(), { mtimeMs } = fs.statSync(css)
  change()
  await sleep(1500)
  console.log(`${name}: ${count() - before} builds, the time of the last change went from ${mtimeMs} to ${fs.statSync(css).mtimeMs}`)
}
server.kill()
await once(server, 'exit')
fs.rmSync(folder, { recursive: true, maxRetries: 10, retryDelay: 100 })
