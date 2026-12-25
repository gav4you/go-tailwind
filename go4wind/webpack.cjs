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
// The CSS is built by go4wind, a program written in Go. This file only takes the
// stylesheets there and back. `go4wind -webpack-loader` prints it.
//
// Options:
//   command   the program, or a list of the program and its arguments (default: the one
//             that wrote this file)
//   base      the folder of the project, if it isn't the working directory
//   optimize  whether to optimize and minify the CSS, or { minify: false } to only
//             optimize it (default: when NODE_ENV is 'production')

/* eslint-disable */
// @ts-nocheck
'use strict'

const { spawn } = require('child_process')
const { resolve } = require('path')

module.exports = function (css) {
  const done = this.async()
  build(this, css).then(({ css, map }) => done(null, css, map), done)
}

async function build(loader, css) {
  const options = loader.getOptions() ?? {}
  const optimize = options.optimize ?? process.env.NODE_ENV === 'production'
  const { resource, resourcePath } = loader
  const answer = await ask(options.command ?? go4wind, {
    css,
    from: resource,
    dir: resolve(options.base ?? '.'),
    optimize: Boolean(optimize),
    minify: Boolean(typeof optimize === 'object' ? optimize.minify : optimize),
    webpack: { file: resourcePath, sourceMap: Boolean(loader.sourceMap) },
  })

  for (const file of answer.files) loader.addDependency(file)
  for (const { dir } of answer.globs) loader.addContextDependency(dir)
  for (const warning of answer.warnings) loader.emitWarning(new Error(warning))
  if (answer.error) {
    const { reason, file, line, column } = answer.error
    const place = line ? `${file === resource ? resourcePath : file}:${line}:${column}: ` : ''
    throw Object.assign(new Error(place + reason), { hideStack: true }) // which has only this file in it
  }
  if (answer.unchanged) return { css }
  return { css: answer.css, map: answer.map && JSON.parse(answer.map) }
}

