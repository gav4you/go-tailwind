// Goes through front ends that a build watches, while someone works on them: `vite build --watch`,
// and webpack and Rspack with go4wind's loader, or with its plugin for PostCSS. Files are saved,
// added, renamed and removed, and the stylesheet gets a mistake. After each step the files that
// the build writes must be the same as those of a new build. The steps are random.
//
//   node reference/tailwind4/watched-builds.mjs <minutes> <seed> [number of the walk]
//
// TOOL names one of the tools below, or they take turns. VITE is the folder of another version of
// Vite, such as those that `npm ci` in reference/vite installs. `npm ci` in reference/webpack
// installs webpack and Rspack. With NPM=1 the builds have Tailwind's own plugins, not go4wind's.
// These keep classes that are gone, so then only what is missing counts in a stylesheet.
import { execFileSync } from 'node:child_process'
import fs from 'node:fs'
import { createRequire } from 'node:module'
import os from 'node:os'
import path from 'node:path'
import { setTimeout as sleep } from 'node:timers/promises'
import { pathToFileURL } from 'node:url'
import { FrontEnd, findFrameworks, walkAll } from './front-ends.mjs'
import { buildProgram, remove } from './node-builds.mjs'

const [minutes = 1, seed = 1, only] = process.argv.slice(2).map(Number)
const { NPM } = process.env
const program = buildProgram('-vite-plugin', 'go4wind.mjs')
const written = (option, name) => {
  const file = path.join(path.dirname(program), name)
  if (option) execFileSync(program, [option, '-o', file], { stdio: 'inherit' })
  return file
}

/** How long it can take until the build has a change. The plugin for Vite looks for new files at least every ten seconds. */
const LONGEST = NPM ? 5000 : 20000

// ---- the tools ----

/** `vite build --watch`. */
async function viteTool() {
  const vite = await import(process.env.VITE ? pathToFileURL(path.join(process.env.VITE, 'dist/node/index.js')) : 'vite')
  const { default: tailwindcss } = await import(NPM ? '@tailwindcss/vite' : pathToFileURL(written('', 'go4wind.mjs')))
  const frameworks = await findFrameworks(vite)
  const config = ({ root, kind, isLast }, build, plugin) => ({
    root,
    configFile: false,
    envFile: false,
    logLevel: 'silent',
    css: { postcss: {}, modules: { generateScopedName: '[local]' } },
    plugins: [isLast && plugin?.(), tailwindcss({ command: program }), !isLast && plugin?.()],
    build: {
      minify: false,
      rollupOptions: {
        input: path.join(root, kind === 'link' ? 'index.html' : 'src/main.js'),
        external: /^(vue|svelte)(\/|$)/,
        output: { entryFileNames: '[name].js', chunkFileNames: '[name].js', assetFileNames: '[name][extname]' },
      },
      ...build,
    },
  })
  return {
    name: `Vite ${vite.version}`,
    kinds: NPM ? ['script', 'link'] : ['script', 'script', 'text', 'link'],
    frameworks,
    async build(walk) {
      const { output } = await vite.build(config(walk, { write: false }, frameworks[walk.framework]?.another)) // it must not know what the first one has read
      return Object.fromEntries(output.map(({ fileName, code, source }) => [fileName, code ?? source.toString()]))
    },
    async watch(walk) {
      const watcher = await vite.build(config(walk, { watch: {} }, frameworks[walk.framework]?.plugin))
      watcher.on('event', ({ code, error }) => {
        if (code === 'START') walk.starts()
        if (code === 'ERROR') walk.fails(error.message)
        if (code === 'END') walk.ends()
      })
      return () => watcher.close()
    },
  }
}

/** webpack or Rspack. */
function webpackTool(name, isPostCSS) {
  const require = createRequire(new URL('../webpack/package.json', import.meta.url))
  const pack = require(name)
  const Extract = name === 'webpack' ? require('mini-css-extract-plugin') : pack.CssExtractRspackPlugin
  const options = { command: program }
  const start = ({ root }, out) =>
    pack({
      mode: 'development',
      devtool: false,
      context: root,
      entry: './src/main.js',
      output: { path: out, filename: '[name].js', chunkFilename: '[name].js' },
      infrastructureLogging: { level: 'none' },
      plugins: [new Extract({ filename: '[name].css' })],
      module: {
        rules: [
          {
            test: /\.css$/,
            use: [
              Extract.loader,
              { loader: require.resolve('css-loader'), options: { importLoaders: 1, modules: { auto: true, localIdentName: '[local]' } } },
              isPostCSS
                ? { loader: require.resolve('postcss-loader'), options: { postcssOptions: { config: false, plugins: [[plugin, { ...options, base: root }]] } } }
                : { loader, options: { ...options, base: root } },
            ],
          },
        ],
      },
    })
  const npm = createRequire(import.meta.url)
  const plugin = isPostCSS && (NPM ? npm.resolve('@tailwindcss/postcss') : written('-postcss-plugin', 'go4wind.cjs'))
  const loader = !isPostCSS && (NPM ? npm.resolve('@tailwindcss/webpack') : written('-webpack-loader', 'go4wind-loader.cjs'))
  const messageOf = (stats) => stats.toJson({ all: false, errors: true }).errors.map(({ message }) => message).join('\n')
  return {
    name: `${pack.rspackVersion ? `Rspack ${pack.rspackVersion}` : `webpack ${pack.version}`}${isPostCSS ? ' with PostCSS' : ''}`,
    kinds: ['script'],
    isWebpack: true,
    isRspack: Boolean(pack.rspackVersion),
    isPostCSS,
    async build(walk) {
      const out = `${walk.folder}-new`
      const compiler = start(walk, out)
      const stats = await new Promise((resolve, reject) => compiler.run((error, stats) => (error ? reject(error) : resolve(stats))))
      await new Promise((resolve) => compiler.close(resolve))
      const files = !stats.hasErrors() && { 'main.css': fs.readFileSync(path.join(out, 'main.css'), 'utf8') }
      remove(out)
      if (!files) throw new Error(messageOf(stats))
      return files
    },
    async watch(walk) {
      const compiler = start(walk, path.join(walk.root, 'dist'))
      compiler.hooks.watchRun.tap('test', () => {
        if (isPostCSS) compiler.inputFileSystem.purge() // what the loader does in `watch`, and a plugin for PostCSS can't
        walk.starts()
      })
      const watching = compiler.watch({ aggregateTimeout: 20 }, (error, stats) => {
        if (error || stats.hasErrors()) walk.fails(error?.message ?? messageOf(stats))
        walk.ends()
      })
      return () => new Promise((resolve) => watching.close(() => compiler.close(resolve)))
    },
  }
}

/** esbuild's watch mode. */
async function esbuildTool() {
  const esbuild = await import('esbuild')
  const { withOptions } = await import(pathToFileURL(written('-bun-plugin', 'go4wind-tailwind.mjs')))
  const options = ({ root }, more) => ({
    absWorkingDir: root,
    entryPoints: ['src/main.js'],
    outdir: 'dist',
    bundle: true,
    splitting: true,
    format: 'esm',
    chunkNames: '[name]',
    logLevel: 'silent',
    ...more,
    plugins: [withOptions({ command: program }), ...(more.plugins ?? [])],
  })
  return {
    name: `esbuild ${esbuild.version}`,
    kinds: ['script'],
    async build(walk) {
      const { outputFiles } = await esbuild.build(options(walk, { write: false }))
      return Object.fromEntries(outputFiles.map(({ path: file, text }) => [path.basename(file), text]))
    },
    async watch(walk) {
      const test = {
        name: 'test',
        setup(build) {
          build.onStart(() => walk.starts())
          build.onEnd(({ errors }) => {
            if (errors.length) walk.fails(errors.map(({ text }) => text).join('\n'))
            walk.ends()
          })
        },
      }
      const context = await esbuild.context(options(walk, { plugins: [test] }))
      await context.watch()
      return () => context.dispose()
    },
  }
}

const TOOLS = {
  vite: viteTool,
  webpack: () => webpackTool('webpack'),
  'webpack-postcss': () => webpackTool('webpack', true),
  rspack: () => webpackTool('@rspack/core'),
  'rspack-postcss': () => webpackTool('@rspack/core', true),
  esbuild: esbuildTool,
}

// ---- a walk ----

/** The text of a file, or nothing if it is not there. On Windows it can also be that it is just being written. */
function read(file) {
  try {
    return fs.readFileSync(file, 'utf8')
  } catch {
    return ''
  }
}

class Walk extends FrontEnd {
  constructor(tool, number) {
    super(seed, number)
    Object.assign(this, { tool, steps: 0, slowest: 0, isBuilding: true })
  }

  // The tool calls these three
  starts() {
    this.note('    a build starts')
    Object.assign(this, { isBuilding: true, error: undefined })
  }
  fails(error) {
    this.error = error
  }
  ends() {
    this.note(`    a build ends${this.error ? `: ${this.error.slice(0, 200)}` : ''}`)
    Object.assign(this, { isBuilding: false, endedAt: Date.now() })
  }

  /** The text of a file. */
  text(name) {
    if (path.posix.basename(name) !== 'index.html') return super.text(name)
    return `<!doctype html><html><head><link rel="stylesheet" href="/src/app.css"><script type="module" src="/src/main.js"></script></head><body class="${this.classes()}"></body></html>\n`
  }

  /**
   * webpack and Rspack don't hear of another .gitignore. And like Tailwind's own, the loader and the plugin don't name the
   * folder of the project, because the build can write there. So a new file or folder right in it waits for the next build.
   * Rspack 2.3.7 has watchpack 2.6.4 in it, which doesn't see what is new in a folder below a named one while a build runs.
   */
  async refresh(name) {
    if (this.tool.isWebpack && (name === '.gitignore' || /^web\/(?!src\/)/.test(name))) await this.saveAgain()
    if (this.tool.isRspack && (this.isBuilding || Date.now() - this.endedAt < 100)) this.isUnseen = true
  }

  saveAgain() {
    return this.save('web/src/app.css', this.files.get('web/src/app.css'))
  }

  async run() {
    const { r } = this
    this.isLast = r.chance(0.5) // the plugin that is tested
    await this.create(this.tool.kinds, ['web/index.html'], this.tool.frameworks ?? {})
    if (NPM) {
      const [from, to] = [path.join(import.meta.dirname, 'node_modules/tailwindcss'), path.join(this.root, 'node_modules/tailwindcss')]
      fs.mkdirSync(path.dirname(to))
      fs.symlinkSync(fs.realpathSync(from), to, 'junction')
    }
    const close = await this.tool.watch(this)
    try {
      await this.settle()
      for (const _ of r.list(5, 20, () => 0)) {
        this.steps++
        await r.choose([...this.edits(), [2, () => this.save('web/index.html')]])
        if (r.chance(0.6)) await this.settle()
      }
      await this.settle()
    } finally {
      await close()
      remove(this.folder)
    }
  }

  /** Waits until the build has written what a new build gives. */
  async settle() {
    const start = Date.now()
    const want = await this.tool.build(this).catch(({ message }) => ({ mistake: message }))
    this.isMistaken = Boolean(want.mistake)
    let isHelped = false
    for (let why; (why = this.isWrong(want)); await sleep(10)) {
      if (Date.now() - start > LONGEST) throw new Error(`${this.tool.name}: ${why}`)
      // After a mistake, postcss-loader only follows the stylesheet and the file that has it, with every plugin
      const isDeaf = this.isUnseen || (this.tool.isPostCSS && this.error)
      if (isDeaf && !this.isBuilding && !isHelped && Date.now() - start > 500) {
        isHelped = true
        await this.saveAgain()
      }
    }
    this.isUnseen = false
    const time = Date.now() - start
    this.slowest = Math.max(this.slowest, time)
    this.note(`  after ${time} ms: ${want.mistake ? `a mistake: ${want.mistake.slice(0, 200)}` : 'the right files'}`)
    if (this.tool.isRspack) await sleep(30) // it misses a file that is new in the build and gone right after it
  }

  isWrong(want) {
    if (this.isBuilding) return 'it still builds'
    if (want.mistake) return this.error ? '' : `it has no mistake, but should say ${want.mistake}`
    if (this.error) return `it has a mistake: ${this.error}`
    for (const [name, text] of Object.entries(want)) {
      const is = read(path.join(this.root, 'dist', name))
      if (is === text) continue
      const names = (css) => new Set(css.match(/^ *[.@][^{\n]*/gm)?.map((s) => s.trim()))
      const [has, wants] = [names(is), names(text)]
      const [missing, extra] = [[...wants].filter((s) => !has.has(s)), [...has].filter((s) => !wants.has(s))]
      if (NPM && name.endsWith('.css') && !missing.length) continue
      return `another ${name}; missing: ${missing.join(' ').slice(0, 300)}; extra: ${extra.join(' ').slice(0, 300)}`
    }
    return ''
  }
}

// ---- all walks ----

const tools = await Promise.all((process.env.TOOL ? [process.env.TOOL] : Object.keys(TOOLS)).map((name) => TOOLS[name]()))
const { walks, wrong, sum, slowest } = await walkAll((number) => new Walk(tools[number % tools.length], number), { minutes, seed, only })
console.log(`${tools.map(({ name }) => name).join(', ')}${NPM ? " with Tailwind's own plugins" : ''}, ${walks} walks: ${sum('steps')} compared, ${wrong} wrong, the slowest took ${slowest} ms`)
process.exit(wrong ? 1 : 0)
