// A front end with stylesheets for Tailwind 4, and someone who works on it: files are saved,
// added, renamed and removed, and the stylesheet gets mistakes. All of it is random.
// dev-server.mjs has it open in Vite's dev server, and in watched-builds.mjs a build watches it.
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { setTimeout as sleep } from 'node:timers/promises'
import { random } from '../fuzz/random.mjs'

/** What the stylesheet can import, and use otherwise. A text with the word nothing has a mistake. */
const PARTS = ['parts/base.css', 'parts/new.css', 'b.css']
const SCRIPTS = ['plugin.js', 'config.js', 'values.js']

const NAMES = ['b.html', 'c.html', 'c.vue', 'd.vue', 'b.js', 'd.js', 'e.templ', 'c.templ', 'f.md', 'a b.html', '[id].vue', 'é.html', '(g)/g.vue', '$r.js']

/**
 * Changes a file or a folder, and returns whether that worked. On Windows it does not while a program has the file open, or
 * one in the folder. Editors try it again, and say so in the end.
 */
async function attempt(change) {
  for (let i = 1; ; i++) {
    try {
      change()
      return true
    } catch (error) {
      if (process.platform !== 'win32' || !['EPERM', 'EACCES', 'EBUSY', 'ENOTEMPTY'].includes(error.code)) throw error
      if (i === 20) return false
      await sleep(10)
    }
  }
}

/** The stylesheet that a script has as a text: of 'app.css in one.js' it is app.css. */
export const sheetOf = (name) => name.split(' ')[0]

export class FrontEnd {
  constructor(seed, number) {
    Object.assign(this, { number, r: random(seed, number), log: [], files: new Map() })
  }

  /** Creates it in a new folder, with more files and with a page that has the stylesheet in one of some ways. */
  async create(kinds, more) {
    const { r } = this
    this.folder = fs.realpathSync.native(fs.mkdtempSync(path.join(os.tmpdir(), 'front-end-')))
    this.root = path.join(this.folder, 'web')
    this.isOutside = r.chance(0.5)
    this.kind = r.pick(kinds)
    this.owner = r.pick(['', '', '', 'main.js', 'one.js']) // which script has the CSS module
    this.sheets = ['app.css', ...(r.chance(0.3) ? ['other.css'] : []), ...(this.owner ? ['tile.module.css'] : [])]
    this.texts = ['app.css in one.js', 'other.css in main.js', 'other.css in one.js'].filter((name) => r.chance(0.15) && kinds.includes('text') && this.sheets.includes(sheetOf(name)))
    if (this.kind === 'text') this.texts.push('app.css in main.js')
    const files = ['.gitignore', ...more, 'web/src/main.js', 'web/src/one.js', 'web/src/lazy.js']
    for (const name of [...PARTS, ...SCRIPTS]) if (r.chance(0.4)) files.push(`web/src/${name}`)
    if (r.chance(0.5)) files.push('web/src/a.html')
    if (this.isOutside && r.chance(0.8)) files.push('views/home.templ')
    for (const name of [...files, ...this.sheets.map((name) => `web/src/${name}`)]) await this.save(name)
    fs.mkdirSync(path.join(this.folder, '.git'))
    this.isCreated = true
  }

  note(text) {
    this.log.push(`${String(Date.now() % 1e6).padStart(6)}  ${text.trim().replace(/\n/g, ' ')}`)
  }

  /** Whether nobody makes a mistake now. */
  get isCareful() {
    return false
  }

  /** Whether to make a mistake. */
  mistake(p) {
    const is = this.r.chance(p) && !this.isCareful
    this.isMistaken ||= is
    return is
  }

  /** Whether to use a file that can be missing, or have a mistake. */
  uses(name) {
    const text = this.files.get(`web/src/${name}`)
    return text && !text.includes('nothing') ? this.r.chance(0.5) : this.mistake(text ? 0.3 : 0.05)
  }

  // ---- what is in the files ----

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
    }
    const classes = this.classes()
    if (base.endsWith('.css')) return `.${r.pick(['one', 'two'])} { @apply ${this.mistake(0.15) ? 'nothing' : r.pick(['p', 'm'])}-${r.upTo(9)}; }\n`
    if (base.endsWith('.js')) {
      const lines = this.textsIn(base)
      if (base === this.owner) lines.push("import tile from './tile.module.css'")
      lines.push(`;(window.parts ??= {})['${base}'] = '<i class="${classes}"></i>'`)
      if (r.chance(0.5)) lines.push('if (import.meta.hot) import.meta.hot.accept()')
      return lines.join('\n') + '\n'
    }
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
      [1, () => {
        const folder = this.isOutside && r.chance(0.5) ? '../../views' : './sub'
        return fs.existsSync(path.join(this.folder, 'web/src', folder)) || this.mistake(0.2) ? ` source("${folder}")` : ''
      }],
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

  // ---- what happens to the files ----

  /** Is called right before a file is saved. */
  async beforeSave(name) {}

  /** Is called after a change that a tool can fail to notice: .gitignore, or a file or folder that is new. */
  async refresh(name) {}

  /** Saves a file, or adds it. */
  async save(name, text = this.text(name)) {
    await this.beforeSave(name)
    const file = path.join(this.folder, name)
    const isReplaced = this.r.chance(0.2) && fs.existsSync(file) // many editors write a new file and give it the name of the old one
    if (this.isCreated) this.note(`${isReplaced ? 'replace' : this.files.has(name) ? 'save' : 'add'} ${name}: ${text || 'empty'}`)
    this.files.set(name, text)
    fs.mkdirSync(path.dirname(file), { recursive: true })
    if (isReplaced) {
      fs.writeFileSync(file + '~', text)
      if (await attempt(() => fs.renameSync(file + '~', file))) return
      fs.rmSync(file + '~')
    }
    if (!(await attempt(() => fs.writeFileSync(file, text)))) throw new Error(`can't save ${name}`)
  }

  async remove(name) {
    this.note(`remove ${name}`)
    await attempt(() => fs.rmSync(path.join(this.folder, name)))
    this.forget()
  }

  /** Renames a file or a folder. */
  async rename(from, to) {
    this.note(`rename ${from} to ${to}`)
    const [old, place] = [from, to].map((name) => path.join(this.folder, name))
    await attempt(() => fs.rmSync(place, { recursive: true, force: true }))
    this.forget()
    fs.mkdirSync(path.dirname(place), { recursive: true })
    if (!fs.existsSync(place) && (await attempt(() => fs.renameSync(old, place)))) {
      for (const [name, text] of [...this.files]) {
        if (name === from || name.startsWith(`${from}/`)) this.files.set(to + name.slice(from.length), text)
      }
    }
    this.forget()
  }

  /** Forgets the files that are gone. */
  forget() {
    for (const name of [...this.files.keys()]) if (!fs.existsSync(path.join(this.folder, name))) this.files.delete(name)
  }

  /** The files that only have classes. */
  others() {
    return [...this.files.keys()].filter((name) => /\.(html|templ|js|vue|md)$/.test(name) && !/\/(main|connect|plugin|config|values|vite\.config)\.js$|\/(index|second)\.html$/.test(name))
  }

  /** What can happen to the files, each with a weight. */
  edits() {
    const { r } = this
    const folders = ['web/src', 'web/src', 'web/src/sub', 'web/src/sub/deep', 'web', 'web/pages']
    if (this.isOutside) folders.push('views', 'views/parts')
    const isNeeded = (name) => /\/(one|lazy)\.js$/.test(name)
    const add = async () => {
      const name = `${r.pick(folders)}/${r.pick(NAMES)}`
      const isNew = !this.files.has(name)
      await this.save(name, r.chance(0.2) ? '' : undefined)
      if (isNew) await this.refresh(name)
    }
    const remove = () => {
      const name = r.pick(this.others())
      if (!isNeeded(name)) return this.remove(name)
    }
    return [
      [30, () => this.save(r.pick(this.others()))],
      [12, add],
      [5, remove],
      [4, async () => {
        const name = r.pick(this.others())
        const other = name.replace(/[^/]+\.(\w+)$/, `${r.pick(['b', 'c', 'x', 'y'])}.$1`)
        if (isNeeded(name) || other === name) return
        await this.rename(name, other)
        await this.refresh(other)
      }],
      [2, async () => {
        const from = r.pick(folders.slice(2))
        const to = `${r.pick(['web/src', 'web', ...(this.isOutside ? ['views'] : [])])}/${r.pick(['sub', 'moved'])}`
        if (from === 'web' || from === 'views' || `${to}/`.startsWith(`${from}/`) || from.startsWith(`${to}/`) || !fs.existsSync(path.join(this.folder, from))) return
        await this.rename(from, to)
        await this.refresh(from.startsWith('views') ? from : to)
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
        if (!name || this.isCareful) return
        this.isMistaken = true
        return this.remove(name)
      }],
      [5, () => {
        if (this.isCareful) return
        this.isMistaken = true
        return this.save('web/src/app.css', this.files.get('web/src/app.css') + r.pick(['.x { @apply nothing-1; }\n', '.x { color: red;\n']))
      }],
      [1, () => this.save('web/src/main.js')],
      [2, async () => {
        await this.save('.gitignore')
        await this.refresh('.gitignore')
      }],
      [6, async () => {
        const ms = r.upTo(400)
        this.note(`wait ${ms} ms`)
        await sleep(ms)
      }],
    ]
  }
}
