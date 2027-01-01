// The loader of go4wind for webpack, Rspack and Turbopack, which takes the place of
// @tailwindcss/webpack and @tailwindcss/turbopack.
// https://github.com/gav4you/go4wind#in-a-node-build
//
//   // webpack.config.js, next to this file
//   module.exports = {
//     module: {
//       rules: [{ test: /\.css$/, use: ['style-loader', 'css-loader', './go4wind-loader.cjs'] }],
//     },
//   }
//
// It also has the plugin for Rsbuild that takes the place of @rsbuild/plugin-tailwindcss:
//
//   // rsbuild.config.js, next to this file
//   import { pluginTailwindcss } from './go4wind-loader.cjs'
//
//   export default {
//     plugins: [pluginTailwindcss()],
//   }
//
// The CSS is built by go4wind, a program written in Go. This file only takes the
// stylesheets there and back. `go4wind -webpack-loader` prints it.
//
// Options, for both:
//   command   the program, or a list of the program and its arguments (default: the one
//             that wrote this file)
//   base      the folder of the project, if it isn't the working directory
//   optimize  whether to optimize and minify the CSS, or { minify: false } to only
//             optimize it (default: when webpack's mode or NODE_ENV is 'production', and
//             in Rsbuild for a production build, minified if its option output.minify
//             says so)

/* eslint-disable */
// @ts-nocheck
'use strict'

const { spawn } = require('child_process')
const { dirname, resolve } = require('path')

module.exports = function (css) {
  const done = this.async()
  build(this, css).then(({ css, map }) => done(null, css, map), done)
}

module.exports.pluginTailwindcss = (options = {}) => ({
  name: 'go4wind',
  setup(api) {
    api.modifyBundlerChain({ order: 'pre', handler: addLoader })

    function addLoader({ module: { rules } }, { CHAIN_ID: { RULE, USE }, environment, isProd }) {
      const { minify } = environment.config.output
      const optimize = options.optimize ?? (isProd && { minify: Boolean(minify?.css ?? minify ?? true) })
      for (const rule of rules.get(RULE.CSS)?.oneOfs.values() ?? []) {
        if (!rule.uses.has(USE.CSS) || rule.uses.has(USE.IGNORE_CSS)) continue
        // So many loaders also get the files that a CSS module has names from
        rule.use(USE.CSS).tap((css) => ({ ...css, importLoaders: (css.importLoaders ?? 0) + 1 }))
        rule.use('go4wind').loader(__filename).options({ base: api.context.rootPath, ...options, optimize })
      }
    }
  },
})

async function build(loader, css) {
  const options = loader.getOptions() ?? {}
  const optimize = options.optimize ?? (loader.mode === 'production' || process.env.NODE_ENV === 'production')
  const { resource, resourcePath } = loader
  const dir = resolve(options.base ?? '.')
  const answer = await ask(options.command ?? go4wind, {
    css,
    from: resource,
    dir,
    optimize: Boolean(optimize),
    minify: Boolean(typeof optimize === 'object' ? optimize.minify : optimize),
    webpack: { file: resourcePath, sourceMap: Boolean(loader.sourceMap) },
  })

  for (const file of answer.files) loader.addDependency(file)
  const folders = new Set(answer.globs.map(({ dir }) => dir))
  // If a file is missing after a mistake, it can come in these folders. The one of the project is
  // left out, because the build can write there, and would start again each time
  const others = answer.error ? [resourcePath, ...answer.files].map((file) => dirname(resolve(file))) : []
  for (const folder of others) if (folder !== dir) folders.add(folder)
  watch(loader, folders)
  // When one of these comes, it can have classes. Turbopack stops with an error if it is not in its root
  const missing = process.env.TURBOPACK ? [] : answer.missing ?? []
  for (const path of missing) loader.addMissingDependency(path)
  for (const warning of answer.warnings) loader.emitWarning(new Error(warning))
  if (answer.error) {
    const { reason, file, line, column } = answer.error
    const place = line ? `${file === resource ? resourcePath : file}:${line}:${column}: ` : ''
    throw Object.assign(new Error(place + reason), { hideStack: true }) // which has only this file in it
  }
  if (answer.unchanged) return { css }
  return { css: answer.css, map: answer.map && JSON.parse(answer.map) }
}

/**
 * Has webpack watch folders for a stylesheet. It remembers for a minute which files are in a folder,
 * also if it doesn't watch that one any more, as after a mistake. When it watches the folder again
 * and one of these files is gone, it watches nothing at all for the stylesheet. So it has to forget them.
 */
function watch(loader, folders) {
  const { fs, resource } = loader
  if (fs?.purge) {
    if (!watched.has(fs)) watched.set(fs, new Map())
    const before = watched.get(fs).get(resource)
    for (const folder of folders) if (!before?.has(folder)) fs.purge(folder)
    watched.get(fs).set(resource, folders)
  }
  for (const folder of folders) loader.addContextDependency(folder)
}

const watched = new WeakMap() // for the files as each webpack sees them, the folders of each stylesheet

