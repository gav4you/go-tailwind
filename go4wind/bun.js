// The Bun plugin of go4wind, which takes the place of bun-plugin-tailwind in Bun's bundler.
// It works in esbuild too.
// https://github.com/gav4you/go4wind#in-a-node-build
//
//   // build.ts
//   import tailwind from './go4wind-tailwind.js'
//
//   await Bun.build({ entrypoints: ['index.html'], outdir: 'dist', plugins: [tailwind] })
//
// For Bun's development server, './go4wind-tailwind.js' goes in the list of plugins in
// bunfig.toml. That server only builds a stylesheet again after each save if the word
// tailwind is in the name of a plugin.
//
// The CSS is built by go4wind, a program written in Go. This file only takes the
// stylesheets there and back. `go4wind -bun-plugin` prints it. In a project with
// TypeScript, call it go4wind-tailwind.ts.
//
// Options, as in `plugins: [withOptions({ base: '..' })]`, with
// `import { withOptions } from './go4wind-tailwind.js'`:
//   command   the program, or a list of the program and its arguments (default: the one
//             that wrote this file)
//   base      the folder of the project (default: `root` of Bun, `absWorkingDir` of
//             esbuild, or the working directory)
//   optimize  whether to optimize and minify the CSS, or { minify: false } to only
//             optimize it (default: only in esbuild, if that minifies. Bun does it itself)

/* eslint-disable */
// @ts-nocheck
import { spawn } from 'node:child_process'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'

export const withOptions = (options = {}) => ({
  name: 'go4wind-tailwind',
  setup(build) {
    // In the first line, TypeScript would allow only values of the same types as these
    const { command = go4wind, base, optimize } = options
    const { config, initialOptions } = build
    const isBun = 'onBeforeParse' in build
    const isServer = isBun && !initialOptions.entryPoints.length && process.env.NODE_ENV !== 'production'
    const dir = path.resolve(base ?? initialOptions.absWorkingDir ?? config?.root ?? '.')
    const optimized = optimize ?? (!isBun && initialOptions.minify && { minify: false })
    const loaded = new Set() // the other files of the bundle, which only Bun tells
    const sheets = new Map() // what Bun's development server has of each stylesheet
    const said = new Set() // the warnings
    const built = new Set() // the stylesheets that it has had without a mistake
    const mistakes = []
    let signal, nextLook
    let lookTime = 5 // about how long one look for other CSS takes

    // Files with class names, and those of languages that other plugins load. No pictures or
    // fonts: Bun before 1.4.4 crashes when a plugin is asked for one and leaves it to Bun
    const names = isBun ? /\.(css|[cm]?[jt]sx?|html|json|toml|txt|vue|svelte|astro|mdx)$/ : /\.css$/

    // This name and that of the result are in pieces because they are class names too. Tailwind
    // would find them here, and make CSS for them in every project with this file
    build.onLoad({ ['fil' + 'ter']: names, namespace: 'file' }, async ({ path: file, loader, defer }) => {
      if (!file.endsWith('.css')) return void loaded.add(file)
      if (file === signal) return
      let css = await fs.promises.readFile(file, 'utf8')
      for (let i = 0; isServer && !css && i < 10; i++) {
        await new Promise((resolve) => setTimeout(resolve, 10)) // someone can be saving it right now
        css = await fs.promises.readFile(file, 'utf8')
      }
      await defer?.() // until everything else is loaded
      const request = () => ask(command, {
        css,
        from: file,
        dir,
        optimize: Boolean(optimized),
        minify: Boolean(typeof optimized === 'object' ? optimized.minify : optimized),
        bundler: { sourceMap: !isBun && Boolean(initialOptions.sourcemap), loaded: [...loaded] },
      })
      const answer = await request()
      if (answer.version !== 4) throw new Error('go4wind: the program is older than this file, which needs version 1.2 or newer')
      // It has nothing of Tailwind. A development server gets it all the same, because Bun would
      // read the file once more, and there can be another text in it now
      if (answer.unchanged) return isServer && loader === 'css' ? { ['con' + 'tents']: css, loader } : undefined
      if (!isBun) return forEsbuild(answer, dir)

      if (isServer) {
        if (!isWindows) signal ??= createSignal(dir)
        sheets.set(file, { css, answer, request, told: 0 })
        lookLater(500)
      }
      for (const warning of answer.warnings) if (!said.has(warning)) console.warn(`go4wind: warning: ${warning}`)
      for (const warning of answer.warnings) said.add(warning)
      const names = signal ? [signal] : []
      if (!answer.error) built.add(file)
      else if (!isServer || (built.has(file) && !isForgetful)) throw mistake(answer.error)
      else names.push(`go4wind-mistake-${mistakes.push(mistake(answer.error)) - 1}`)
      return { ['con' + 'tents']: names.map((name) => `@import ${JSON.stringify(name)};\n`).join('') + answer.css, loader }
    })

    // When the first build of a stylesheet stops, Bun's development server does not know what that
    // imports, and never sees the repair. That is why such a stylesheet imports a name, and this
    // throws the mistake. Later ones can stop: then a page keeps the styles that it has
    if (isServer) build.onResolve({ ['fil' + 'ter']: /^go4wind-mistake-/ }, ({ path: name }) => {
      throw mistakes[name.split('-').pop()]
    })

    // Bun's development server builds a stylesheet again only when a file changes that a page
    // loads. So this looks for other CSS itself, which can come from a stylesheet that is
    // imported in it or from the template of a Go program. On Windows and on a Mac, Bun also
    // misses a save of the stylesheet itself if that comes right after another save. Then this
    // changes a file that the CSS imports, and Bun asks again for the stylesheets that are still
    // in use. On Windows, Bun watches no file outside of the project, but there it also notices
    // when only the times of the stylesheet are set
    function lookLater(ms) {
      clearTimeout(nextLook)
      const look = setTimeout(async () => {
        const start = Date.now()
        const isNews = await Promise.all([...sheets].map(async ([file, { css: text, answer, request }]) => {
          const saved = await fs.promises.readFile(file, 'utf8').catch(() => '')
          if (saved && saved !== text) return true // an empty one is being saved right now
          const { css, error } = await request().catch(() => answer)
          return css !== answer.css || error?.reason !== answer.error?.reason
        }))
        lookTime = Math.min(Math.max(5, Date.now() - start), 1.5 * lookTime) // one can take long because the computer is busy
        if (isNews.includes(true)) await new Promise((resolve) => setTimeout(resolve, 200)) // Bun can have noticed it as well
        if (nextLook !== look) return
        if (isNews.includes(true) && signal) change(signal)
        for (const [i, [file, sheet]] of [...sheets].entries()) {
          if (!isNews[i]) continue
          // Bun can miss this too. If it doesn't ask for the stylesheet then either, no page has that any more
          if (++sheet.told === 3) sheets.delete(file)
          if (isWindows) touch(file)
        }
        if (sheets.size) lookLater(Math.min(100 * lookTime, 10000))
      }, ms)
      look.unref()
      nextLook = look
    }
  },
})

export default withOptions()

const isWindows = process.platform === 'win32'

// These versions forget that a page links to a stylesheet when that stops while the page is loaded
const isForgetful = /^1\.4\.[45]$/.test(process.versions.bun)

// touch sets the times of a file and leaves that of its last change as it is
function touch(file) {
  try {
    fs.utimesSync(file, new Date(), fs.statSync(file).mtimeMs / 1000)
  } catch {} // it is gone
}

const mistake = ({ file, line, column, reason }) => new Error((line ? `${path.relative('', file)}:${line}:${column}: ` : '') + reason)

function forEsbuild({ css, map, files, globs, warnings, error }, folder) {
  const comment = map && `\n/*# sourceMappingURL=data:application/json;base64,${Buffer.from(map).toString('base64')} */\n`
  return {
    ['con' + 'tents']: css + (comment ?? ''),
    loader: 'default',
    errors: error && [{ text: error.reason, location: locationOf(error, folder) }],
    warnings: warnings.map((text) => ({ text })),
    watchFiles: files,
    watchDirs: globs.map(({ dir }) => dir),
  }
}

// locationOf returns the place of a mistake for esbuild, which counts bytes, and from 0
function locationOf({ file, line, column }, folder) {
  if (!line) return null
  let lineText = ''
  try {
    lineText = fs.readFileSync(file, 'utf8').split(/\r?\n/)[line - 1] ?? '' // it can be saved meanwhile
  } catch {} // it can be in a zip file of Yarn
  return { file: path.relative(folder, file), line, column: Buffer.byteLength(lineText.slice(0, column - 1)), lineText }
}

