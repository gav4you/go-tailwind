// A front end with stylesheets for Tailwind 4, and someone who works on it: files are saved,
// added, renamed and removed, and the stylesheet gets mistakes. All of it is random.
// dev-server.mjs has it open in Vite's dev server, and in watched-builds.mjs a build watches it.
import fs from 'node:fs'
import { createRequire } from 'node:module'
import os from 'node:os'
import path from 'node:path'
import { setTimeout as sleep } from 'node:timers/promises'
import { pathToFileURL } from 'node:url'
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

/**
 * Vue and its plugin for a version of Vite, if `npm ci` in reference/vite has installed them: the module of the
 * plugin, a second one with a memory of its own, and the file with Vue for a page.
 */
export async function findVue({ version }) {
  const require = createRequire(new URL('../vite/package.json', import.meta.url))
  let file
  try {
    file = path.join(path.dirname(require.resolve('vue/package.json')), 'dist/vue.runtime.esm-bundler.js')
  } catch {
    return
  }
  const url = pathToFileURL(require.resolve(version.startsWith('5.') ? 'plugin-vue5' : '@vitejs/plugin-vue')).href
  const [{ default: plugin }, { default: another }] = await Promise.all([import(url), import(`${url}?another`)])
  return { plugin, another, file: file.replaceAll('\\', '/') }
}

export class FrontEnd {
  constructor(seed, number) {
    Object.assign(this, { number, r: random(seed, number), log: [], files: new Map(), components: new Map(), accepting: new Map() })
  }

  /** Creates it in a new folder, with more files and with a page that has the stylesheet in one of some ways. */
  async create(kinds, more, hasVue) {
    const { r } = this
    this.folder = fs.realpathSync.native(fs.mkdtempSync(path.join(os.tmpdir(), 'front-end-')))
    this.root = path.join(this.folder, 'web')
    this.isOutside = r.chance(0.5)
    this.hasVue = Boolean(hasVue && r.chance(0.35))
    // Some components have the main stylesheet: its text, or the name of the file
    this.kind = this.hasVue && r.chance(0.4) ? r.pick(['in App.vue', 'imported by App.vue', 'src of App.vue']) : r.pick(kinds)
    this.host = this.kind.endsWith('App.vue') ? 'main.js' : r.pick(['main.js', 'one.js', 'lazy.js']) // which script has App.vue
    this.owner = r.pick(['', '', '', 'main.js', 'one.js']) // which script has the CSS module
    this.sheets = ['app.css', ...(r.chance(0.3) ? ['other.css'] : []), ...(this.owner ? ['tile.module.css'] : [])]
    this.texts = ['app.css in one.js', 'other.css in main.js', 'other.css in one.js'].filter((name) => r.chance(0.15) && kinds.includes('text') && this.sheets.includes(sheetOf(name)))
    if (this.kind === 'text') this.texts.push('app.css in main.js')
    const files = ['.gitignore', ...more, 'web/src/main.js', 'web/src/one.js', 'web/src/lazy.js']
    for (const name of [...PARTS, ...SCRIPTS]) if (r.chance(0.4)) files.push(`web/src/${name}`)
    if (this.hasVue) files.push(...(r.chance(0.5) ? ['web/src/Part.vue'] : []), 'web/src/App.vue')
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
    const is = this.r.chance(p) && !this.isCareful && !this.isSafe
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

  /** What a stylesheet that isn't the main one applies. */
  apply() {
    return `${this.r.pick(['p', 'm', 'w'])}-${this.r.upTo(99)}${this.mistake(0.08) ? ' nothing-1' : ''}`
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
        return `@reference "./app.css";\n.other { @apply ${this.apply()}; color: var(--color-brand); }\n`
      case 'tile.module.css':
        return `@reference "./app.css";\n.tile { @apply ${this.apply()}; }\n`
      case 'plugin.js': {
        if (this.mistake(0.1)) return 'module.exports = nothing()\n'
        const size = this.files.has('web/src/values.js') ? `require('./values.js').size` : `'${r.upTo(99)}px'`
        return `module.exports = ({ addUtilities }) => addUtilities({ '.plug': { padding: ${size} } })\n`
      }
      case 'config.js':
        return this.mistake(0.1) ? 'module.exports = nothing()\n' : `module.exports = { theme: { extend: { colors: { config: '#${this.color()}' } } } }\n`
      case 'values.js':
        return `exports.size = '${r.upTo(99)}px'\n`
      case 'App.vue':
      case 'Part.vue':
        return this.component(base)
      case 'main.js': {
        const lines = ["import './one.js'", "window.lazy = () => import('./lazy.js')"]
        if (this.kind === 'script') lines.unshift("import './app.css'")
        lines.unshift(...this.textsIn('main.js'))
        if (this.sheets.includes('other.css')) lines.push("import './other.css'")
        if (this.owner === 'main.js') lines.push("import tile from './tile.module.css'")
        lines.push(...this.appIn('main.js'))
        if (this.accepts('main.js')) lines.push('import.meta.hot?.accept()')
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
      lines.push(...this.appIn(base))
      lines.push(`;(window.parts ??= {})['${base}'] = '<i class="${classes}"></i>'`)
      if (this.accepts(base)) lines.push('if (import.meta.hot) import.meta.hot.accept()')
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

  /** Whether a script takes updates for itself. */
  accepts(script) {
    if (!this.accepting.has(script)) this.accepting.set(script, this.r.chance(0.5))
    return this.accepting.get(script)
  }

  /** The lines of a script for the component that it shows. */
  appIn(script) {
    if (!this.hasVue || script !== this.host) return []
    return ["import { createApp } from 'vue'", "import App from './App.vue'", "createApp(App).mount(document.createElement('div'))"]
  }

  /** The text of a component of Vue with styles of its own. Now and then only one part of it is new. */
  component(name) {
    const { r } = this
    const isApp = name === 'App.vue'
    const last = this.components.get(name)
    const it = { ...(last ?? { isScoped: r.chance(0.5), n: r.upTo(2), hasPart: isApp && this.files.has('web/src/Part.vue') }) }
    const what = last?.styles ? r.pick(['template', 'styles', 'all']) : 'all'
    if (what !== 'styles') it.classes = this.classes()
    if (what !== 'template') {
      const { isScoped } = it // if that changes, Vue's plugin gives the next change of the styles to the old ones
      const color = r.chance(0.5) ? ' color: var(--color-brand);' : ''
      const one = () => {
        const more = r.chance(0.3) && !isScoped ? ` hover:m-${r.upTo(9)}` : '' // Vue writes nested rules in another way if they are scoped
        const mistake = this.host !== 'lazy.js' && this.mistake(0.05) ? ' nothing-1' : ''
        return `<style${isScoped ? ' scoped' : ''}>\n@reference "./app.css";\n.${name.slice(0, -4).toLowerCase()} { @apply ${r.pick(['p', 'm', 'w'])}-${r.upTo(99)}${more}${mistake};${color} }\n</style>\n`
      }
      it.styles = Array.from({ length: it.n }, one)
      if (isApp && this.kind === 'in App.vue') it.styles.unshift(`<style>\n${this.stylesheet()}</style>\n`)
      if (isApp && this.kind === 'imported by App.vue') it.styles.unshift(`<style>\n@import "./app.css";\n</style>\n`)
      if (isApp && this.kind === 'src of App.vue') it.styles.unshift(`<style src="./app.css"></style>\n`)
    }
    this.components.set(name, it)
    const script = it.hasPart ? "<script setup>\nimport Part from './Part.vue'\n</script>\n" : ''
    return `${script}<template>\n<p class="${it.classes}">x</p>${it.hasPart ? '<Part />' : ''}\n</template>\n${it.styles.join('')}`
  }

  /** The style blocks of the components that the page can have: a name, the text and the file. */
  blocks() {
    if (!this.hasVue) return []
    const names = ['App.vue', ...(this.files.get('web/src/App.vue').includes('<Part />') ? ['Part.vue'] : [])]
    return names.flatMap((name) => {
      const styles = [...this.files.get(`web/src/${name}`).matchAll(/<style([^>]*)>(.*?)<\/style>/gs)]
      return styles.map(([, attributes, css], i) => {
        if (attributes.includes('src=')) return { name: 'app.css', css: this.files.get('web/src/app.css') ?? '', file: 'web/src/app.css' }
        return { name: i ? `${name} ${i}` : name, css, file: `web/src/${name}` }
      })
    })
  }

  /** The file with the main stylesheet. */
  get main() {
    return this.kind === 'in App.vue' ? 'web/src/App.vue' : 'web/src/app.css'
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

  /** Waits until all is right. */
  async settle() {}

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
    const isNeeded = (name) => /\/(one|lazy)\.js$|\/(App|Part)\.vue$/.test(name)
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
        const save = () => this.save(r.pick(r.chance(0.4) ? [this.main, ...[...this.components.keys()].map((name) => `web/src/${name}`)] : this.others()))
        for (const _ of r.list(3, 8, () => 0)) await r.pick([save, save, add, remove])()
      }],
      [12, () => this.save(this.main)],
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
        const text = this.files.get(this.main)
        const mistake = r.pick(['.x { @apply nothing-1; }\n', '.x { color: red;\n'])
        return this.save(this.main, this.main.endsWith('.vue') ? text.replace('</style>', `${mistake}</style>`) : text + mistake)
      }],
      [1, () => this.save('web/src/main.js')],
      [2, () => {
        const name = r.pick([...this.components.keys()])
        const it = this.components.get(name)
        if (it?.hasPart) it.hasPart = false
        else if (it?.n) Object.assign(it, { n: it.n - 1, isLess: true, styles: undefined })
        else return
        return this.save(`web/src/${name}`)
      }],
      [2, async () => {
        // If something that a page needs has a mistake at this moment, it can't load what is new, and Vite never tries that again
        await this.settle()
        if (this.isMistaken) return
        const name = r.pick(['main.js', 'one.js', 'lazy.js', ...this.components.keys(), ...this.components.keys()])
        const it = this.components.get(name)
        if (!it) this.accepting.set(name, !this.accepting.get(name))
        else if (name === 'App.vue' && !it.hasPart && this.files.has('web/src/Part.vue')) it.hasPart = true
        else if (!it.isLess && it.n < 3) Object.assign(it, { n: it.n + 1, styles: undefined }) // Vue's plugin tells no page of styles that come back
        this.isSafe = true
        await this.save(`web/src/${name}`)
        this.isSafe = false
        await this.settle()
      }],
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
