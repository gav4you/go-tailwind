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
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { setTimeout as sleep } from 'node:timers/promises'
import { pathToFileURL } from 'node:url'
import { random } from '../fuzz/random.mjs'
import { buildProgram, talk } from './node-builds.mjs'

const [minutes = 1, seed = 1, only] = process.argv.slice(2).map(Number)
const vite = await import(process.env.VITE ? pathToFileURL(path.join(process.env.VITE, 'dist/node/index.js')) : 'vite')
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
  const close = () => {
    child.removeAllListeners('exit')
    child.kill()
  }
  return { open, close }
}

/** What a page has: the text of a stylesheet that a script imports, and the rules of one that the page links to. */
const LOOK = `({
  styles: Object.fromEntries([
    ...[...document.querySelectorAll('style[data-vite-dev-id]')].map((s) => [s.dataset.viteDevId.replace(/.*\\//, ''), s.textContent.trim()]),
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
  return [...sheet.cssRules].map((r) => r.cssText).join('\\n')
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

// ---- a walk ----

/** What the stylesheet can import, and use otherwise. A text with the word nothing has a mistake. */
const PARTS = ['parts/base.css', 'parts/new.css', 'b.css']
const SCRIPTS = ['plugin.js', 'config.js', 'values.js']

const NAMES = ['b.html', 'c.html', 'c.vue', 'd.vue', 'b.js', 'd.js', 'e.templ', 'c.templ', 'f.md', 'a b.html', '[id].vue', 'é.html', '(g)/g.vue', '$r.js']

/** The stylesheet that a script has as a text: of 'app.css in one.js' it is app.css. */
const sheetOf = (name) => name.split(' ')[0]

/** The part of Vite's config that the walks need, by number of the walk. */
const tests = (globalThis.go4windTests = {})

class Walk {
  constructor(browser, number) {
    Object.assign(this, { browser, number, r: random(seed, number), log: [], steps: 0, pages: [], files: new Map(), savedAt: new Map(), unseen: new Map(), saves: [], loads: [], opened: 0, missed: 0, dropped: 0, slowest: 0 })
  }

  /** Whether to make a mistake. With several pages, Vite tells only one of them when they load. */
  mistake(p) {
    const is = this.r.chance(p) && this.pages.length < 2
    this.isMistaken ||= is
    return is
  }

  /** Whether to use a file that can be missing, or have a mistake. */
  uses(name) {
    const text = this.files.get(`web/src/${name}`)
    return text && !text.includes('nothing') ? this.r.chance(0.5) : this.mistake(text ? 0.3 : 0.05)
  }

  note(text) {
    this.log.push(`${String(Date.now() % 1e6).padStart(6)}  ${text.trim().replace(/\n/g, ' ')}`)
  }

  classes() {
    const { r } = this
    const one = () =>
      r.choose([
        [6, () => `${r.pick(['p', 'm', 'w', 'h', 'gap', 'top', '-mt'])}-${r.upTo(99)}`],
        [1, () => `${r.pick(['hover', 'md', 'dark', 'focus:hover'])}:p-${r.upTo(9)}`],
        [1, () => `text-[${r.upTo(99)}px]`],
        [1, () => r.pick(['btn', 'bg-brand', 'text-brand', 'card', 'plug', 'bg-config'])],
        [1, () => r.pick(['flex', 'grid', 'underline', 'hidden', 'bg-red-500/50'])],
      ])
    return r.list(1, 4, one).join(' ')
  }

  color() {
    return (0x100000 + this.r.upTo(0xefffff)).toString(16)
  }

  /** The text of a file. */
  text(name) {
    const { r } = this
    const base = path.posix.basename(name)
    switch (base) {
      case 'app.css':
        return this.stylesheet()
      case 'other.css':
        return `@reference "./app.css";\n.other { @apply ${r.pick(['p', 'm', 'w'])}-${r.upTo(99)}; color: var(--color-brand); }\n`
      case 'tile.module.css':
        return `@reference "./app.css";\n.tile { @apply ${r.pick(['p', 'm', 'w'])}-${r.upTo(99)}; }\n`
      case 'plugin.js': {
        if (this.mistake(0.1)) return 'module.exports = nothing()\n'
        const size = this.files.has('web/src/values.js') ? `require('./values.js').size` : `'${r.upTo(99)}px'`
        return `module.exports = ({ addUtilities }) => addUtilities({ '.plug': { padding: ${size} } })\n`
      }
      case 'config.js':
        return this.mistake(0.1) ? 'module.exports = nothing()\n' : `module.exports = { theme: { extend: { colors: { config: '#${this.color()}' } } } }\n`
      case 'values.js':
        return `exports.size = '${r.upTo(99)}px'\n`
      case 'index.html':
      case 'second.html': {
        const link = this.kind === 'link' ? '<link rel="stylesheet" href="/src/app.css">' : ''
        return `<!doctype html><html><head><script type="module" src="/connect.js"></script>${link}<script type="module" src="/src/main.js"></script></head><body class="${this.classes()}"></body></html>\n`
      }
      case 'main.js': {
        const lines = ["import './one.js'", "window.lazy = () => import('./lazy.js')"]
        if (this.kind === 'script') lines.unshift("import './app.css'")
        lines.unshift(...this.textsIn('main.js'))
        if (this.sheets.includes('other.css')) lines.push("import './other.css'")
        if (this.owner === 'main.js') lines.push("import tile from './tile.module.css'")
        if (r.chance(0.5)) lines.push('import.meta.hot?.accept()')
        return lines.join('\n') + '\n'
      }
      case '.gitignore':
        return `node_modules\ndist\n*.log\n${r.pick(['', 'sub/', 'web/src/sub', '*.md', 'deep/'])}\n`
      case 'vite.config.js':
        return `import tailwindcss from './go4wind.mjs'\nexport default {\n  css: { postcss: {}, modules: { generateScopedName: '[local]' } },\n  plugins: [tailwindcss({ command: ${JSON.stringify(program)} }), go4windTests[${this.number}]],\n}\n// ${r.upTo(999)}\n`
    }
    const classes = this.classes()
    if (base.endsWith('.css')) return `.${r.pick(['one', 'two'])} { @apply ${this.mistake(0.15) ? 'nothing' : r.pick(['p', 'm'])}-${r.upTo(9)}; }\n`
    if (base.endsWith('.js')) return `${base === this.owner ? "import tile from './tile.module.css'\n" : ''}${this.textsIn(base).join('\n')}\n;(window.parts ??= {})['${base}'] = '<i class="${classes}"></i>'\n${r.chance(0.5) ? 'if (import.meta.hot) import.meta.hot.accept()\n' : ''}`
    if (base.endsWith('.templ')) return `package views\n\ntempl Page() {\n\t<p class="${classes}"></p>\n}\n`
    return `<p class="${classes}"></p>\n`
  }

  /** The lines of a script for the stylesheets that it has as a text. */
  textsIn(script) {
    const names = this.texts.filter((name) => name.endsWith(` in ${script}`))
    return names.map((name, i) => `import css${i} from './${sheetOf(name)}?inline'; (window.texts ??= {})['${name}'] = css${i}.trim()`)
  }

  stylesheet() {
    const { r } = this
    const source = r.choose([
      [8, () => ''],
      [1, () => ' source(none)'],
      [1, () => (fs.existsSync(path.join(this.folder, 'web/src/sub')) || this.mistake(0.2) ? ' source("./sub")' : '')],
    ])
    const lines = [r.chance(0.7) ? `@import "tailwindcss/theme";\n@import "tailwindcss/utilities"${source};` : `@import "tailwindcss"${source};`]
    for (const name of PARTS) if (this.uses(name)) lines[0] += `\n@import "./${name}";`
    if (this.uses('plugin.js')) lines.push('@plugin "./plugin.js";')
    if (this.uses('config.js')) lines.push('@config "./config.js";')
    if (this.isOutside && r.chance(0.8)) lines.push(`@source "../../views";`)
    if (r.chance(0.1)) lines.push(`@source "./${r.pick(['sub', 'gone', 'sub/**/*.vue'])}";`)
    if (r.chance(0.2)) lines.push(`@source not "./${r.pick(['one.js', 'lazy.js', 'a.html', 'sub'])}";`)
    if (r.chance(0.5)) lines.push(`@theme { --color-brand: #${this.color()}; }`)
    if (r.chance(0.3)) lines.push(`@utility btn { padding: ${r.upTo(99)}px; }`)
    if (r.chance(0.3)) lines.push(`.card { @apply p-${r.upTo(9)} underline; }`)
    if (r.chance(0.2)) lines.push(`@source inline("m-${r.upTo(99)}");`)
    return lines.join('\n') + '\n'
  }

  /** Saves a file, or adds it. */
  async save(name, text = this.text(name)) {
    // Vite does not notice a file that is saved again within 50 ms after it noticed the last time. And
    // that can take 100 ms, when a new file got the name of the old one
    await sleep(Math.max(0, (this.savedAt.get(name) ?? 0) + 170 - Date.now()))
    this.savedAt.set(name, Date.now())
    this.saves.push(Date.now())
    const file = path.join(this.folder, name)
    if (this.root) this.note(`${this.files.has(name) ? 'save' : 'add'} ${name}: ${text || 'empty'}`)
    this.files.set(name, text)
    if (this.server && this.isWatched(name)) this.unseen.set(name, Date.now())
    fs.mkdirSync(path.dirname(file), { recursive: true })
    if (this.r.chance(0.2) && fs.existsSync(file)) {
      // Many editors write a new file and give it the name of the old one
      fs.writeFileSync(file + '~', text)
      fs.renameSync(file + '~', file)
    } else {
      fs.writeFileSync(file, text)
    }
  }

  /** Whether Vite's watcher has a file, or will have it when it is there. */
  isWatched(name) {
    const { dir, base } = path.parse(path.join(this.folder, name))
    return name.startsWith('web/') || this.server.watcher.getWatched()[dir]?.includes(base)
  }

  remove(name) {
    this.note(`remove ${name}`)
    this.saves.push(Date.now())
    this.files.delete(name)
    this.unseen.delete(name)
    fs.rmSync(path.join(this.folder, name))
  }

  /** Renames a file or a folder. */
  rename(from, to) {
    this.note(`rename ${from} to ${to}`)
    this.saves.push(Date.now())
    fs.rmSync(path.join(this.folder, to), { recursive: true, force: true })
    fs.mkdirSync(path.dirname(path.join(this.folder, to)), { recursive: true })
    fs.renameSync(path.join(this.folder, from), path.join(this.folder, to))
    const isIn = (name, folder) => name === folder || name.startsWith(`${folder}/`)
    for (const name of [...this.files.keys()]) if (isIn(name, to)) this.files.delete(name)
    for (const [name, text] of [...this.files]) {
      if (!isIn(name, from)) continue
      this.files.delete(name)
      this.unseen.delete(name)
      this.files.set(to + name.slice(from.length), text)
    }
  }

  async run() {
    const { r } = this
    this.folder = fs.realpathSync.native(fs.mkdtempSync(path.join(os.tmpdir(), 'dev-')))
    this.isOutside = r.chance(0.5)
    this.kind = r.pick(['script', 'script', 'script', 'link', 'text'])
    this.owner = r.pick(['', '', '', 'main.js', 'one.js']) // which script has the CSS module
    this.sheets = ['app.css', ...(r.chance(0.3) ? ['other.css'] : []), ...(this.owner ? ['tile.module.css'] : [])]
    this.texts = ['app.css in one.js', 'other.css in main.js', 'other.css in one.js'].filter((name) => r.chance(0.15) && this.sheets.includes(sheetOf(name)))
    if (this.kind === 'text') this.texts.push('app.css in main.js')
    tests[this.number] = { name: 'test', configureServer: (server) => this.watch(server) }
    await this.save('web/go4wind.mjs', plugin)
    await this.save('web/connect.js', CONNECT)
    const files = ['.gitignore', 'web/vite.config.js', 'web/index.html', 'web/second.html', 'web/src/main.js', 'web/src/one.js', 'web/src/lazy.js']
    for (const name of [...PARTS, ...SCRIPTS]) if (r.chance(0.4)) files.push(`web/src/${name}`)
    if (r.chance(0.5)) files.push('web/src/a.html')
    if (this.isOutside && r.chance(0.8)) files.push('views/home.templ')
    for (const name of [...files, ...this.sheets.map((name) => `web/src/${name}`)]) await this.save(name)
    fs.mkdirSync(path.join(this.folder, '.git'))
    this.root = path.join(this.folder, 'web')
    this.server = await vite.createServer({
      root: this.root,
      configFile: path.join(this.root, 'vite.config.js'),
      envFile: false,
      logLevel: 'silent',
      server: { host: '127.0.0.1', port: 0 },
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
      fs.rmSync(this.folder, { recursive: true, force: true })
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
    await this.r.pick(this.pages).load()
  }

  /** The files that only have classes. */
  others() {
    return [...this.files.keys()].filter((name) => /\.(html|templ|js|vue|md)$/.test(name) && !/\/(main|connect|plugin|config|values|vite\.config)\.js$|\/(index|second)\.html$/.test(name))
  }

  async step() {
    const { r } = this
    const folders = ['web/src', 'web/src', 'web/src/sub', 'web/src/sub/deep', 'web', 'web/pages']
    if (this.isOutside) folders.push('views', 'views/parts')
    const isNeeded = (name) => /\/(one|lazy)\.js$/.test(name)
    // Vite does not look in views, so a new file there shows with the next page
    const add = async () => {
      const name = `${r.pick(folders)}/${r.pick(NAMES)}`
      const isNew = !this.files.has(name)
      await this.save(name, r.chance(0.2) ? '' : undefined)
      if (isNew && name.startsWith('views')) await this.load()
    }
    const remove = () => {
      const name = r.pick(this.others())
      if (!isNeeded(name)) this.remove(name)
    }
    await r.choose([
      [30, () => this.save(r.pick(this.others()))],
      [12, add],
      [5, remove],
      [4, async () => {
        const name = r.pick(this.others())
        const other = name.replace(/[^/]+\.(\w+)$/, `${r.pick(['b', 'c', 'x', 'y'])}.$1`)
        if (isNeeded(name) || other === name) return
        this.rename(name, other)
        if (name.startsWith('views')) await this.load()
      }],
      [2, async () => {
        const from = r.pick(folders.slice(2))
        const to = `${r.pick(['web/src', 'web', ...(this.isOutside ? ['views'] : [])])}/${r.pick(['sub', 'moved'])}`
        if (from === 'web' || from === 'views' || `${to}/`.startsWith(`${from}/`) || from.startsWith(`${to}/`) || !fs.existsSync(path.join(this.folder, from))) return
        this.rename(from, to)
        if (`${from} ${to}`.includes('views')) await this.load()
      }],
      [3, async () => {
        this.note('another branch')
        for (const _ of r.list(3, 8, () => 0)) await r.pick([() => this.save(r.pick(this.others())), add, remove])()
      }],
      [12, () => this.save('web/src/app.css')],
      [4, () => this.sheets[1] && this.save(`web/src/${r.pick(this.sheets.slice(1))}`)],
      [9, () => this.save(`web/src/${r.pick([...PARTS, ...SCRIPTS])}`)],
      [2, () => {
        const name = r.pick([...PARTS, ...SCRIPTS].map((name) => `web/src/${name}`).filter((name) => this.files.has(name)))
        if (!name || this.pages.length > 1) return
        this.isMistaken = true
        this.remove(name)
      }],
      [5, () => {
        if (this.pages.length > 1) return
        this.isMistaken = true
        return this.save('web/src/app.css', this.files.get('web/src/app.css') + r.pick(['.x { @apply nothing-1; }\n', '.x { color: red;\n']))
      }],
      [2, () => this.save(r.pick(['web/index.html', 'web/second.html']))],
      [1, () => this.save('web/src/main.js')],
      [2, async () => {
        await this.save('.gitignore')
        await this.load()
      }],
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
      [6, async () => {
        const ms = r.upTo(400)
        this.note(`wait ${ms} ms`)
        await sleep(ms)
      }],
    ])
  }

  /** What a new build gives. */
  async build() {
    const want = { styles: {}, texts: {} }
    await Promise.all(
      this.sheets.map(async (name) => {
        const args = ['-input', `src/${name}`]
        const [error, css, messages] = await new Promise((resolve) => execFile(program, args, { cwd: this.root, maxBuffer: 1e9 }, (...all) => resolve(all)))
        if (error) want.mistake = messages.trim()
        else want.styles[name] = want.texts[name] = css.trim()
      }),
    )
    return want
  }

  /** Waits until all pages have the right styles. */
  async settle(isAgain = false) {
    let start = Date.now()
    const want = await this.build()
    this.isMistaken = Boolean(want.mistake)
    if (this.kind === 'link' && !want.mistake) want.styles['app.css'] = await this.rules(want.styles['app.css'])
    for (const [i, page] of this.pages.entries()) {
      for (;;) {
        const is = (await page.run(LOOK).catch(() => {})) ?? {}
        const why = this.isWrong(is, want)
        if (!why) break
        // What happens while a page is loading, Vite tells only the others. And a page that loads while Vite starts again gets an error
        const canMiss = this.saves.some((time) => this.loads.some(({ from, to }) => from < time + 300 && time < to)) || start - this.restartedAt < 2000
        if (Date.now() - start < (!this.steps ? 60000 : canMiss || this.unseen.size ? 3000 : 10000)) {
          await sleep(15)
          continue
        }
        if (canMiss) {
          this.note(`  ${why}: something happened while it was loading`)
          this.missed++
          this.saves = []
          this.restartedAt = undefined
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

  isWrong({ styles, mistake, isConnected }, want) {
    if (!isConnected) return 'the page is still loading'
    if (want.mistake) return mistake ? '' : 'the page shows no mistake'
    if (mistake) return 'the page shows a mistake'
    for (const name of [...this.sheets.slice(this.kind === 'text' ? 1 : 0), ...this.texts]) {
      if (styles[name] == null) return `the page has no ${name}`
      if (styles[name] !== (want.styles[name] ?? want.texts[sheetOf(name)])) return `the page has another ${name}`
    }
    return ''
  }
}

// ---- all walks ----

const browser = await startBrowser()
const end = Date.now() + minutes * 60000
let next = 0, steps = 0, wrong = 0, missed = 0, dropped = 0, slowest = 0
async function work() {
  while (only === undefined ? Date.now() < end : next === 0) {
    const walk = new Walk(browser, only ?? next)
    next++
    try {
      await walk.run()
      if (only !== undefined) console.log(walk.log.join('\n'))
    } catch (e) {
      wrong++
      console.log(`walk ${walk.number} of seed ${seed}: ${e.message}\n${walk.log.join('\n')}\n`)
    }
    steps += walk.steps
    missed += walk.missed
    dropped += walk.dropped
    slowest = Math.max(slowest, walk.slowest)
    talk.length = 0
  }
}
await Promise.all(Array.from({ length: only === undefined ? os.availableParallelism() : 1 }, work))
browser.close()
console.log(`Vite ${vite.version}, ${next} walks: ${steps} compared, ${wrong} wrong, ${missed} loaded again, ${dropped} saved again, the slowest took ${slowest} ms`)
process.exit(wrong ? 1 : 0)
