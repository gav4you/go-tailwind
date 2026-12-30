// Goes through front ends that Vite's dev server has open, while someone works on them: files
// are saved, added, renamed and removed, the stylesheet gets a mistake, pages are opened and
// loaded again. After each step the pages in a real browser must have the same styles as
// from a new build with the command go4wind. The steps are random.
//
//   node reference/tailwind4/dev-server.mjs <minutes> <seed> [number of the walk]
//
// BROWSER names Chrome or another browser that is made from Chromium, if it is in an unusual
// place, and VITE the folder of another version of Vite, such as those that `npm ci` in
// reference/vite installs: reference/vite/node_modules/vite5
import { execFile, spawn } from 'node:child_process'
import { once } from 'node:events'
import fs from 'node:fs'
import net from 'node:net'
import os from 'node:os'
import path from 'node:path'
import { setTimeout as sleep } from 'node:timers/promises'
import { pathToFileURL } from 'node:url'
import { FrontEnd, findFrameworks, sheetOf, walkAll } from './front-ends.mjs'
import { buildProgram, remove } from './node-builds.mjs'

const [minutes = 1, seed = 1, only] = process.argv.slice(2).map(Number)
const vite = await import(process.env.VITE ? pathToFileURL(path.join(process.env.VITE, 'dist/node/index.js')) : 'vite')
const frameworks = await findFrameworks(vite)
const program = buildProgram('-vite-plugin', 'go4wind.mjs')
const plugin = fs.readFileSync(path.join(path.dirname(program), 'go4wind.mjs'))

// ---- the browser ----

const BROWSERS = {
  darwin: '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
  win32: 'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',
}

/** Starts a browser, and returns a function that opens a page in it. */
async function startBrowser() {
  const folder = fs.mkdtempSync(path.join(os.tmpdir(), 'browser-'))
  const args = ['--headless=new', '--no-first-run', '--disable-gpu', '--remote-debugging-port=0', `--user-data-dir=${folder}`, 'about:blank']
  if (process.getuid?.() === 0) args.push('--no-sandbox')
  const child = spawn(process.env.BROWSER || BROWSERS[process.platform] || 'google-chrome', args, { stdio: ['ignore', 'ignore', 'pipe'] })
  const address = await new Promise((resolve, reject) => {
    let text = ''
    child.stderr.on('data', (more) => {
      const found = (text += more).match(/ws:\/\/\S+/)
      if (found) resolve(found[0])
    })
    child.on('error', reject)
    child.on('exit', () => reject(new Error(`the browser ended: ${text}`)))
  })
  const socket = new WebSocket(address)
  await new Promise((resolve) => (socket.onopen = resolve))
  const waiting = new Map()
  let last = 0
  socket.onmessage = ({ data }) => {
    const { id, result, error } = JSON.parse(data)
    const { resolve, reject } = waiting.get(id) ?? {}
    waiting.delete(id)
    if (error) reject?.(new Error(error.message))
    else resolve?.(result)
  }
  const send = (method, params = {}, sessionId) =>
    new Promise((resolve, reject) => {
      waiting.set(++last, { resolve, reject })
      socket.send(JSON.stringify({ id: last, method, params, sessionId }))
    })
  const open = async (url) => {
    const { targetId } = await send('Target.createTarget', { url, newWindow: true })
    const { sessionId } = await send('Target.attachToTarget', { targetId, flatten: true })
    return {
      async load() {
        // Chrome refuses it while another page comes
        while (!(await send('Page.reload', {}, sessionId).then(() => true, () => sleep(5)))) {}
      },
      close: () => send('Target.closeTarget', { targetId }),
      /** Runs an expression in the page. That gives nothing while another page comes. */
      async run(expression) {
        const { result, exceptionDetails } = await send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true }, sessionId).catch(() => ({}))
        if (exceptionDetails) throw new Error(exceptionDetails.exception?.description ?? exceptionDetails.text)
        return result?.value
      },
    }
  }
  const close = async () => {
    child.removeAllListeners('exit')
    child.kill()
    await once(child, 'exit')
    remove(folder)
  }
  return { open, close }
}

/**
 * What a page has: the text of a stylesheet that a script imports, and the rules of one that the page links to. Also the rules
 * of a style block, because Vue writes it in its own way. If it is scoped, Vue adds an attribute to each selector, and Svelte a class.
 */
const LOOK = `({
  styles: Object.fromEntries([
    ...[...document.querySelectorAll('style[data-vite-dev-id]')].map((s) => {
      const [name, query] = s.dataset.viteDevId.replace(/.*\\//, '').split('?')
      if (!query?.includes('type=style')) return [name, s.textContent.trim()]
      const index = Number(query.match(/index=(\\d+)/)?.[1] ?? 0)
      return [name + (index ? ' ' + index : ''), [...s.sheet.cssRules].map((r) => r.cssText).join('\\n').replace(/\\[data-v-\\w+\\]|\\.svelte-\\w+/g, '')]
    }),
    ...[...document.querySelectorAll('link[rel=stylesheet]')].map((l) => [l.href.replace(/.*\\/|\\?.*/g, ''), l.sheet && [...l.sheet.cssRules].map((r) => r.cssText).join('\\n')]),
    ...Object.entries(window.texts ?? {}),
  ]),
  mistake: document.querySelector('vite-error-overlay')?.shadowRoot.querySelector('.message-body')?.textContent,
  isConnected: window.isConnected,
  parts: window.parts,
})`

const rulesOf = (css) => `(() => {
  const sheet = new CSSStyleSheet()
  sheet.replaceSync(${JSON.stringify(css)})
  return [...sheet.cssRules].map((r) => r.cssText).join('\\n').replace(/\\.svelte-\\w+/g, '')
})()`

/**
 * Vite tells a page nothing before the page is connected, and the page passes over updates for what it has not loaded yet.
 * This module says when both are over. The address has the page's number.
 */
const CONNECT = `import.meta.hot.on('pong', () => (window.isConnected = true))
import.meta.hot.send('ping')
import.meta.hot.accept()
addEventListener('load', () => import.meta.hot.send('loaded', location.search))
`

/** A port that is free. Vite would count up from 5173, and then another walk could take the port of a server that starts again. */
async function freePort() {
  const server = net.createServer().listen(0, '127.0.0.1')
  await once(server, 'listening')
  const { port } = server.address()
  server.close()
  await once(server, 'close')
  return port
}

// ---- a walk ----

/** The part of Vite's config that the walks need, by number of the walk. */
const tests = (globalThis.go4windTests = {})

class Walk extends FrontEnd {
  constructor(browser, number) {
    super(seed, number)
    Object.assign(this, { browser, steps: 0, pages: [], savedAt: new Map(), unseen: new Map(), saves: [], loads: [], opened: 0, toldAt: 0, failedAt: 0, loadedAt: 0, changedAt: 0, missed: 0, dropped: 0, slowest: 0 })
  }

  /** The text of a file. */
  text(name) {
    switch (path.posix.basename(name)) {
      case 'go4wind.mjs':
        return plugin
      case 'connect.js':
        return CONNECT
      case 'index.html':
      case 'second.html': {
        const link = this.kind === 'link' ? '<link rel="stylesheet" href="/src/app.css">' : ''
        return `<!doctype html><html><head><script type="module" src="/connect.js"></script>${link}<script type="module" src="/src/main.js"></script></head><body class="${this.classes()}"></body></html>\n`
      }
      case 'vite.config.js': {
        const plugins = [`tailwindcss({ command: ${JSON.stringify(program)} })`, `go4windTests[${this.number}]()`]
        if (this.isLast) plugins.reverse()
        return `import tailwindcss from './go4wind.mjs'\nexport default {\n  css: { postcss: {}, modules: { generateScopedName: '[local]' } },\n  plugins: [${plugins.join(', ')}],\n}\n// ${this.r.upTo(999)}\n`
      }
    }
    return super.text(name)
  }

  /** With several pages, Vite tells only one of them of a mistake when they load. */
  get isCareful() {
    return this.pages.length > 1
  }

  async beforeSave(name) {
    // Vite does not notice a file that is saved again within 50 ms after it noticed the last time. And
    // that can take 100 ms, when a new file got the name of the old one
    const ms = (this.savedAt.get(name) ?? 0) + 170 - Date.now()
    if (ms > 0) await sleep(ms) // without any, files are saved as fast as Git does that
    this.savedAt.set(name, Date.now())
    this.changes()
    if (this.server && this.isWatched(name)) this.unseen.set(name, Date.now())
  }

  /** Whether Vite's watcher has a file, or will have it when it is there. */
  isWatched(name) {
    const { dir, base } = path.parse(path.join(this.folder, name))
    return name.startsWith('web/') || this.server.watcher.getWatched()[dir]?.includes(base)
  }

  changes() {
    this.changedAt = Date.now()
    this.saves.push(this.changedAt)
    this.isLate = false
  }

  /** Is called after files were removed or renamed. */
  forget() {
    super.forget()
    this.changes()
    for (const name of [...this.unseen.keys()]) if (!this.files.has(name)) this.unseen.delete(name)
  }

  /** Vite does not look in views, so a new file there shows with the next page. And so does another .gitignore. */
  async refresh(name) {
    if (name === '.gitignore' || name.startsWith('views')) await this.load()
  }

  async run() {
    const { r } = this
    tests[this.number] = () => [
      frameworks[this.framework]?.plugin(),
      { name: 'test', enforce: 'pre', resolveId: (id) => frameworks[this.framework]?.files[id], configureServer: (server) => this.watch(server) },
    ]
    this.isLast = r.chance(0.5) // the plugin that is tested
    await this.create(['script', 'script', 'script', 'link', 'text'], ['web/go4wind.mjs', 'web/connect.js', 'web/vite.config.js', 'web/index.html', 'web/second.html'], frameworks)
    this.server = await vite.createServer({
      root: this.root,
      configFile: path.join(this.root, 'vite.config.js'),
      envFile: false,
      logLevel: 'silent',
      server: { host: '127.0.0.1', port: await freePort(), fs: { strict: false } }, // Vue and Svelte are in another folder
      optimizeDeps: { noDiscovery: true },
    })
    try {
      await this.server.listen()
      this.address = this.server.resolvedUrls.local[0]
      await this.open()
      await this.settle()
      for (const _ of r.list(5, 30, () => 0)) {
        this.steps++
        await this.step()
        if (r.chance(0.7)) await this.settle()
      }
      await this.settle()
      await sleep(400)
      this.note('nothing')
      await this.settle()
    } finally {
      for (const page of this.pages) await page.close()
      await this.server.close()
      delete tests[this.number]
      remove(this.folder)
    }
  }

  /** Notes when a page is loading, what Vite sees of the files, and what it tells the pages. */
  watch({ middlewares, watcher, ws }) {
    watcher.on('all', (event, file) => {
      const name = path.relative(this.folder, file).replaceAll('\\', '/')
      this.unseen.delete(name)
      this.note(`    Vite sees: ${event} ${name}`)
    })
    const { send } = ws
    ws.send = (...args) => {
      const { type, path, updates, err } = args[0] ?? {}
      if (type === 'update' || type === 'full-reload') this.toldAt = Date.now()
      if (type === 'error') {
        this.isLate = this.toldAt >= this.saves.at(-1)
        this.failedAt = Date.now()
      }
      if (type) this.note(`    Vite says: ${type} ${path ?? updates?.map((u) => `${u.path}${u.path === u.acceptedPath ? '' : ` for ${u.acceptedPath}`}`).join(', ') ?? err?.message.slice(0, 80) ?? ''}`)
      return send.apply(ws, args)
    }
    middlewares.use(({ url }, _, next) => {
      if (/^\/(second\.html)?\?/.test(url)) this.loads.push({ page: url.replace(/.*(?=\?)/, ''), from: Date.now(), to: Infinity })
      next()
    })
    ws.on('ping', (_, client) => client.send('pong'))
    ws.on('loaded', (page) => {
      for (const load of this.loads) if (load.page === page) load.to = Math.min(load.to, Date.now())
    })
  }

  async open() {
    this.note('open a page')
    const name = `?${++this.opened}`
    this.pages.push({ name, ...(await this.browser.open(this.address + (this.r.chance(0.7) ? '' : 'second.html') + name)) })
  }

  async load() {
    this.note('load a page again')
    this.loadedAt = Date.now()
    await this.r.pick(this.pages).load()
  }

  async step() {
    const { r } = this
    await r.choose([
      ...this.edits(),
      [2, () => this.save(r.pick(['web/index.html', 'web/second.html']))],
      [1, () => {
        this.restartedAt = Date.now()
        return this.save('web/vite.config.js')
      }],
      [6, async () => {
        this.note('load the lazy part')
        await r.pick(this.pages).run('window.lazy?.().then(() => true, () => false)') // it fails while Vite starts again
      }],
      [6, () => this.load()],
      [3, async () => {
        if (this.pages.length < 3 && !this.isMistaken) await this.open()
      }],
      [2, async () => {
        if (this.pages.length < 2) return
        this.note('close a page')
        const page = this.pages.pop()
        await page.close()
        this.loads = this.loads.filter((load) => load.page !== page.name)
      }],
      [1, async () => {
        this.note('restart the server')
        this.restartedAt = Date.now()
        await this.server.restart()
      }],
    ])
  }

  /** What a new build gives. The rules are those of style blocks. */
  async build() {
    const want = { styles: {}, texts: {}, rules: {} }
    const run = (args, input) =>
      new Promise((resolve) => {
        const child = execFile(program, args, { cwd: this.root, maxBuffer: 1e9 }, (error, out, messages) => resolve({ error, out, messages }))
        child.stdin.end(input)
      })
    const isUsed = (name) => name !== 'app.css' || !this.kind.endsWith('App') || this.texts.some((text) => sheetOf(text) === name)
    await Promise.all([
      ...this.sheets.filter(isUsed).map(async (name) => {
        const { error, out, messages } = await run(['-input', `src/${name}`])
        if (error) want.mistake = messages.trim()
        else want.styles[name] = want.texts[name] = out.trim()
      }),
      ...this.blocks().map(async ({ name, css, file, mistake }) => {
        if (mistake) return (want.compiler = { mistake, name: `web/src/${name}` })
        const from = path.join(this.folder, file)
        const { out } = await run(['-stdio'], JSON.stringify({ id: 1, css, from, dir: this.root, webpack: { file: from } }))
        const answer = JSON.parse(out)
        if (answer.error) want.mistake = answer.error.reason
        else want.rules[name] = answer.unchanged ? css : answer.css
      }),
    ])
    want.mistake ??= want.compiler?.mistake
    return want
  }

  /** Waits until all pages have the right styles. */
  async settle(isAgain = false) {
    let start = Date.now()
    const want = await this.build()
    this.isMistaken = Boolean(want.mistake)
    if (this.kind === 'link' && !want.mistake) want.styles['app.css'] = await this.rules(want.styles['app.css'])
    for (const name in want.mistake ? {} : want.rules) want.styles[name] = await this.rules(want.rules[name])
    for (const [i, page] of this.pages.entries()) {
      let again = 0
      for (;;) {
        const is = (await page.run(LOOK).catch(() => {})) ?? {}
        const why = this.isWrong(is, want)
        if (!why) break
        // What happens while a page is loading, Vite tells only the others. And a page that loads while Vite starts again gets an error.
        // When files are saved at the same moment, the message of a mistake can come after the update for its correction, and stays
        const canMiss = this.saves.some((time) => this.loads.some(({ from, to }) => from < time + 300 && time < to)) || start - this.restartedAt < 2000 || (this.isLate && !want.mistake)
        if (Date.now() - start < (!this.steps ? 60000 : canMiss || this.unseen.size ? 3000 : 10000)) {
          await sleep(15)
          continue
        }
        // And of a mistake that is there when a page loads, Vite can tell the page from before, which is already gone
        const isLost = this.loadedAt > this.changedAt && why === 'the page shows no mistake' && again++ < 3
        if (canMiss || isLost) {
          this.note(`  ${why}: something happened while it was loading, or a message came late`)
          this.missed++
          this.saves = []
          this.restartedAt = undefined
          this.isLate = false
          this.toldAt = 0
          this.loadedAt = Date.now()
          for (const page of this.pages) await page.load()
          start = Date.now()
          continue
        }
        // Now and then Vite's watcher does not notice that a file was saved. Then nothing can help but to save it again
        if (this.unseen.size) {
          this.note(`  ${why}: Vite has not seen ${[...this.unseen.keys()].join(', ')}`)
          this.dropped++
          for (const name of [...this.unseen.keys()]) await this.save(name, this.files.get(name))
          start = Date.now()
          continue
        }
        const names = (styles) => new Set(Object.values(styles ?? {}).join('\n').match(/^ *[.@][^{\n]*/gm)?.map((s) => s.trim()))
        const [has, has2] = [names(is.styles), names(want.styles)]
        const missing = [...has2].filter((s) => !has.has(s)), extra = [...has].filter((s) => !has2.has(s))
        throw new Error(`page ${i + 1}: ${why}; missing: ${missing.join(' ').slice(0, 300)}; extra: ${extra.join(' ').slice(0, 300)}; ${JSON.stringify({ kind: this.kind, ...is, styles: Object.keys(is.styles ?? {}) }).slice(0, 600)}; want: ${want.mistake?.replace(/\n/g, ' ') ?? ''}`)
      }
    }
    const time = Date.now() - start
    // A page with a mistake loads itself again at the next change, and Vite does not tell it what happens meanwhile
    if (want.mistake && !isAgain) {
      await sleep(200)
      return this.settle(true)
    }
    if (this.steps) this.slowest = Math.max(this.slowest, time)
    // A page that missed something shows it later if it has a mistake now
    if (!want.mistake) {
      this.saves = []
      this.loads = this.loads.filter(({ to }) => to === Infinity)
    }
    this.note(`  after ${time} ms: ${want.mistake ? 'a mistake' : 'the right styles'}`)
  }

  /** Returns the rules of a stylesheet as a browser writes them. */
  async rules(css) {
    for (;;) {
      const rules = await this.pages[0].run(rulesOf(css))
      if (rules !== undefined) return rules
      await sleep(5)
    }
  }

  isWrong({ styles, mistake, isConnected, parts }, want) {
    if (!isConnected) return 'the page is still loading'
    if (want.mistake) {
      // Every update takes the message off the page. For a mistake that Svelte's compiler finds, nothing brings it back
      const { name } = want.mistake === want.compiler?.mistake ? want.compiler : {}
      return mistake || (name && this.failedAt >= this.savedAt.get(name) && this.toldAt >= this.failedAt) ? '' : 'the page shows no mistake'
    }
    if (mistake) return 'the page shows a mistake'
    // The page has a component that lazy.js imports as soon as someone needs that
    const blocks = this.host !== 'lazy.js' || parts?.['lazy.js'] ? Object.keys(want.rules) : []
    for (const name of [...this.sheets.slice(this.kind === 'text' || this.kind.endsWith('App') ? 1 : 0), ...this.texts, ...blocks]) {
      if (styles[name] == null) return `the page has no ${name}`
      if (styles[name] !== (want.styles[name] ?? want.texts[sheetOf(name)])) return `the page has another ${name}`
    }
    return ''
  }
}

// ---- all walks ----

const browser = await startBrowser()
const { walks, wrong, sum, slowest } = await walkAll((number) => new Walk(browser, number), { minutes, seed, only })
await browser.close()
console.log(`Vite ${vite.version}, ${walks} walks: ${sum('steps')} compared, ${wrong} wrong, ${sum('missed')} loaded again, ${sum('dropped')} saved again, the slowest took ${slowest} ms`)
process.exit(wrong ? 1 : 0)
