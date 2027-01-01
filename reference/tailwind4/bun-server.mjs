// Goes through front ends that Bun's development server has open, while someone works on them, as
// dev-server.mjs does with Vite's. After each step the pages in a real browser must have the same
// styles as from a new build with go4wind. The steps are random.
//
//   node reference/tailwind4/bun-server.mjs <minutes> <seed> [number of the walk]
//
// BUN names the program. Without it, this takes the one that `npm ci` in reference/bun has
// installed, or `bun`. BROWSER names Chrome or another browser that is made from Chromium.
import { execFile, execFileSync, spawn } from 'node:child_process'
import { once } from 'node:events'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { createInterface } from 'node:readline'
import { setTimeout as sleep } from 'node:timers/promises'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { rulesOf, startBrowser } from './browser.mjs'
import { FrontEnd, walkAll } from './front-ends.mjs'
import { buildProgram, remove } from './node-builds.mjs'

const [minutes = 1, seed = 1, only] = process.argv.slice(2).map(Number)
const [system, arch] = [process.platform.replace('win32', 'windows'), process.arch.replace('arm64', 'aarch64')]
const installed = fileURLToPath(new URL(`../bun/node_modules/@oven/bun-${system}-${arch}/bin/bun${system === 'windows' ? '.exe' : ''}`, import.meta.url))
const bun = process.env.BUN || (fs.existsSync(installed) ? installed : 'bun')
const version = execFileSync(bun, ['--version'], { encoding: 'utf8' }).trim()
const program = buildProgram('-bun-plugin', 'go4wind-tailwind.mjs')
const plugin = pathToFileURL(path.join(path.dirname(program), 'go4wind-tailwind.mjs')).href

// ---- what Bun makes of a stylesheet ----

/** The server writes each stylesheet in its own way, which is not that of a build. This program of its own has others written so. */
const PRINTER = `import fs from 'node:fs'
for await (const line of console) {
  if (!line) break // the end
  const { id, css } = JSON.parse(line)
  const file = import.meta.dir + '/' + id
  fs.writeFileSync(file + '.css', css)
  fs.writeFileSync(file + '.html', '<!doctype html><link rel="stylesheet" href="./' + id + '.css">')
  const { default: page } = await import(file + '.html')
  const server = Bun.serve({ port: 0, hostname: '127.0.0.1', development: true, routes: { '/': page } })
  const load = async (url) => (await fetch(new URL(url, server.url))).text()
  const html = await load('/')
  const [, link] = html.match(/<link rel="stylesheet"[^>]* href="([^"]+)"/) ?? []
  console.log(JSON.stringify(link ? { id, css: await load(link) } : { id, error: html }))
  await server.stop(true)
  for (const end of ['.css', '.html']) fs.rmSync(file + end)
}
process.exit()
`

function startPrinter() {
  const folder = fs.mkdtempSync(path.join(os.tmpdir(), 'printer-'))
  fs.writeFileSync(path.join(folder, 'printer.js'), PRINTER)
  const waiting = new Map()
  let child, id = 0
  const start = () => {
    child = spawn(bun, ['printer.js'], { cwd: folder, stdio: ['pipe', 'pipe', 'ignore'] })
    createInterface(child.stdout).on('line', (line) => {
      const { id, css, error } = JSON.parse(line)
      if (error) throw new Error(`Bun can't read a stylesheet: ${error}`)
      waiting.get(id)(css)
      waiting.delete(id)
    })
    child.on('exit', (code) => {
      if (code) throw new Error(`the program that writes the stylesheets ended with ${code}`)
    })
  }
  const print = (css) =>
    new Promise((resolve) => {
      if (id % 50 === 0) {
        child?.stdin.end() // Bun goes on to watch the files of a server that has stopped, and can do that for some 100 at most
        start()
      }
      waiting.set(++id, resolve)
      child.stdin.write(JSON.stringify({ id, css }) + '\n')
    })
  const close = async () => {
    child.stdin.end()
    await once(child, 'exit')
    remove(folder)
  }
  return { print, close }
}

// ---- a page ----

/**
 * What a page has: the rules of its stylesheets, and Bun's message about a mistake. Bun adds letters to the classes of a CSS
 * module. The rules of a stylesheet that didn't load, because the server stopped, nobody may read.
 */
const RULES = `(sheet) => {
  try {
    return [...sheet.cssRules].map((r) => r.cssText).join('\\n').replace(/\\.tile_[\\w-]+/g, '.tile')
  } catch {}
}`
const LOOK = `({
  from: performance.timeOrigin,
  to: window.connectedAt,
  sheets: [...document.styleSheets, ...document.adoptedStyleSheets].filter((s) => !s.disabled).map(${RULES}).filter(Boolean).sort(),
  title: document.title,
  message: [...document.querySelectorAll('bun-hmr')].map((e) => (e.style.display === 'none' ? '' : e.shadowRoot.textContent)).join(''),
  html: document.documentElement?.outerHTML,
})`

const FAILED = 'Bun - Build Failed' // the title of the page that comes in place of another one
const LOADING = 'the page is still loading'
const LOST = 'the page has lost its styles with the mistake'
const QUIET = 'the page shows no mistake'

/** Bun tells a page nothing before the page is connected. This module says when it is. */
const CONNECT = `import.meta.hot.on('bun:ws:connect', () => (window.connectedAt = Date.now()))
import.meta.hot.accept()
`

// ---- a walk ----

class Walk extends FrontEnd {
  constructor(browser, printer, number) {
    super(seed, number)
    Object.assign(this, { browser, printer, steps: 0, pages: [], changes: [], restarts: [], saidAt: 0, opened: 0, slowest: 0, repaired: 0, missed: 0, unbundled: 0 })
  }

  /** The text of a file. */
  text(name) {
    switch (path.posix.basename(name)) {
      case 'bunfig.toml':
        return '[serve.static]\nplugins = ["./go4wind-tailwind.js"]\n'
      case 'go4wind-tailwind.js':
        return `import { withOptions } from ${JSON.stringify(plugin)}\nexport default withOptions({ command: ${JSON.stringify(program)} })\n`
      case 'connect.js':
        return CONNECT
      case 'server.js':
        return `import page from './index.html'
import second from './second.html'
const port = Number(process.env.PORT)
console.log(String(Bun.serve({ port, hostname: '127.0.0.1', development: true, routes: { '/': page, '/second': second } }).url))
`
      case 'index.html':
      case 'second.html': {
        const link = this.kind === 'link' ? '<link rel="stylesheet" href="./src/app.css">' : ''
        return `<!doctype html><html><head>${link}<script type="module" src="./connect.js"></script><script type="module" src="./src/main.js"></script></head><body class="${this.classes()}"></body></html>\n`
      }
    }
    return super.text(name)
  }

  async beforeSave() {
    this.changes.push(Date.now())
  }

  forget() {
    super.forget()
    this.changes.push(Date.now())
  }

  others() {
    return super.others().filter((name) => !/\/(server|go4wind-tailwind)\.js$/.test(name))
  }

  async run() {
    const { r } = this
    await this.create(['script', 'script', 'link'], ['web/bunfig.toml', 'web/go4wind-tailwind.js', 'web/server.js', 'web/connect.js', 'web/index.html', 'web/second.html'], {})
    try {
      await this.start()
      await this.open()
      await this.settle()
      for (const _ of r.list(5, 20, () => 0)) {
        this.steps++
        await this.step()
        if (r.chance(0.7)) await this.settle()
      }
      await this.settle()
      await sleep(1000)
      this.note('nothing')
      await this.settle()
    } finally {
      for (const page of this.pages) await page.close()
      await this.stop()
      remove(this.folder)
    }
  }

  async start() {
    const port = this.address ? new URL(this.address).port : '0'
    this.server = spawn(bun, ['server.js'], { cwd: this.root, stdio: ['ignore', 'pipe', 'pipe'], env: { ...process.env, PORT: port, NO_COLOR: '1' } })
    const [url] = await once(this.server.stdout, 'data')
    this.address = String(url).trim()
    for (const stream of [this.server.stdout, this.server.stderr]) {
      stream.on('data', (text) => {
        this.changes.push((this.saidAt = Date.now()))
        this.note(`    Bun says: ${String(text).trim().slice(0, 300)}`)
      })
    }
  }

  async stop() {
    this.server.kill()
    if (this.server.exitCode === null && this.server.signalCode === null) await once(this.server, 'exit')
  }

  async open() {
    const name = this.r.chance(0.7) ? '' : 'second'
    this.note(`open ${name || 'a'} page`)
    this.pages.push(await this.browser.open(this.address + name + `?${++this.opened}`))
  }

  async load() {
    this.note('load a page again')
    await this.r.pick(this.pages).load()
  }

  async step() {
    const { r } = this
    await r.choose([
      ...this.edits(),
      [2, () => this.save(r.pick(['web/index.html', 'web/second.html']))],
      [6, () => this.load()],
      [3, () => this.pages.length < 3 && this.open()],
      [2, async () => {
        if (this.pages.length < 2) return
        this.note('close a page')
        await this.pages.pop().close()
      }],
      [1, async () => {
        this.note('restart the server')
        this.changes.push(Date.now()) // a page that is loading now gets no more
        this.restarts.push(Date.now())
        await this.stop()
        await this.start()
      }],
    ])
  }

  /** What a new build gives: the rules of the stylesheets, or a mistake. The scripts and pages of a bundle count even if .gitignore or `@source not` leaves them out. */
  async build() {
    const loaded = ['web/index.html', 'web/second.html', 'web/connect.js', 'web/src/main.js', 'web/src/one.js', 'web/src/lazy.js'].map((name) => path.join(this.folder, name))
    const want = { sheets: [] }
    await Promise.all(this.sheets.map(async (name) => {
      const from = path.join(this.root, 'src', name)
      const request = { id: 1, css: this.files.get(`web/src/${name}`), from, dir: this.root, bundler: { loaded } }
      const out = await new Promise((resolve, reject) => {
        const child = execFile(program, ['-stdio'], { cwd: this.root, maxBuffer: 1e9 }, (error, out) => (error ? reject(error) : resolve(out)))
        child.stdin.end(JSON.stringify(request))
      })
      const { css, error } = JSON.parse(out)
      if (error) want.mistake = error.reason
      else want.sheets.push(await this.rules(await this.printer.print(css)))
    }))
    want.sheets = want.sheets.filter(Boolean).sort()
    return want
  }

  /** Returns the rules of a stylesheet as a browser writes them. */
  async rules(css) {
    for (;;) {
      const rules = await this.pages[0].run(rulesOf(css))
      if (rules !== undefined) return rules
      await sleep(5)
    }
  }

  /** Waits until all pages have the right styles. */
  async settle() {
    let start = Date.now()
    const want = await this.build()
    this.isMistaken = Boolean(want.mistake)
    for (const [i, page] of this.pages.entries()) {
      for (let loads = 0; ;) {
        const is = (await page.run(LOOK).catch(() => {})) ?? {}
        // When two pages are asked for at the same moment, Bun before 1.5.0 can leave out a script that both have. That is
        // so with any plugin, also with one that does nothing, and loading the page again doesn't help
        if (is.message?.includes('Failed to load bundled module') && Number(version.split('.')[1]) < 5) return this.startOver()
        const why = this.isWrong(is, want, page.had)
        if (!why) {
          if (!want.mistake) page.had = want.sheets.length
          break
        }
        // A page that comes later and loads the same script as another one, Bun 1.4.3 to 1.4.5 tells nothing about a mistake
        // that it knows already. That is so without a plugin too
        if (why === QUIET && /^1\.4\.[345]$/.test(version) && Date.now() - start > 1000 && this.saidAt < is.from) break
        // On a busy computer the server can take seconds before it begins with a page
        if (Date.now() - start < (why === LOADING ? 60000 : 10000)) {
          await sleep(20)
          // Before Bun 1.5.0, the page that comes in place of one with a mistake stays after the repair
          const isLeft = !want.mistake && is.title === FAILED && !isMessage(is.message)
          // What happens while a page is loading, Bun tells only the others. And a page that has come back to a server
          // that has started again doesn't do so once more, if that one ends before the page has loaded
          const canMiss = why !== LOST && Date.now() - start > 3000 &&
            (this.changes.some((time) => time > is.from - 100 && time < (is.to ?? is.from + 400) + 100) || this.restarts.filter((time) => time > is.from).length > 1)
          if ((isLeft || canMiss) && loads++ < 2) {
            this.note(`  page ${i + 1} is loaded again${isLeft ? ' after the repair' : `: ${why}, and something happened while it was loading`}`)
            this[isLeft ? 'repaired' : 'missed']++
            await page.load()
            start = Date.now()
          }
          continue
        }
        const lines = (sheets) => new Set((sheets ?? []).join('\n').split('\n').map((s) => s.trim()))
        const [has, has2] = [lines(is.sheets), lines(want.sheets)]
        const missing = [...has2].filter((s) => !has.has(s)), extra = [...has].filter((s) => !has2.has(s))
        throw new Error(`page ${i + 1}: ${why}; missing: ${missing.join(' ').slice(0, 300)}; extra: ${extra.join(' ').slice(0, 300)}; ${JSON.stringify({ kind: this.kind, title: is.title, message: is.message, sheets: is.sheets?.length, html: is.html }).slice(0, 900)}; want: ${want.mistake?.replace(/\n/g, ' ') ?? want.sheets.length}`)
      }
    }
    const time = Date.now() - start
    if (!want.mistake) this.changes = [] // a page that missed something shows it later if it has a mistake now
    if (this.steps) this.slowest = Math.max(this.slowest, time)
    this.note(`  after ${time} ms: ${want.mistake ? 'a mistake' : 'the right styles'}`)
  }

  /** Closes all pages, starts the server again and opens one page. */
  async startOver() {
    this.note('  a page lacks a script, so all are closed and the server starts again')
    this.unbundled++
    for (const page of this.pages.splice(0)) await page.close()
    await this.stop()
    await this.start()
    this.pages.push(await this.browser.open(`${this.address}?${++this.opened}`))
    await this.settle()
  }

  isWrong({ to, sheets, title, message }, want, had) {
    if (!to && title !== FAILED) return LOADING
    if (want.mistake && !isMessage(message)) return QUIET
    if (want.mistake) return had && title !== FAILED && !sheets.length && !/^1\.4\.[45]$/.test(version) ? LOST : '' // see isForgetful in bun.js
    if (title === FAILED) return 'the page shows that a build failed'
    if (isMessage(message)) return 'the page shows a mistake'
    return sheets.join('\n\n') === want.sheets.join('\n\n') ? '' : 'the page has other styles'
  }
}

/** Whether Bun's message has a mistake of a build in it. Before Bun 1.5.0, some of it stays after the repair. */
const isMessage = (text) => /Build failed.*error: \S/s.test(text ?? '')

// ---- all walks ----

const [browser, printer] = await Promise.all([startBrowser(), startPrinter()])
const { walks, wrong, sum, slowest } = await walkAll((number) => new Walk(browser, printer, number), { minutes, seed, only })
await browser.close()
await printer.close()
console.log(`Bun ${version}, ${walks} walks: ${sum('steps')} compared, ${wrong} wrong, ${sum('repaired')} loaded again after a repair, ${sum('missed')} because something happened while they were loading, ${sum('unbundled')} times Bun left out a script, the slowest took ${slowest} ms`)
process.exit(wrong ? 1 : 0)
