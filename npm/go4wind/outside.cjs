// Loads a file of this package from where npm has put it. A bundler, as that of Next.js, makes
// this file part of a server's code, but it can't take the program along, nor what a worker
// runs. So it must not see what is loaded here.
'use strict'

const module_ = require('module')
const fs = require('fs')
const path = require('path')

const createRequire = module_['createRequire']
const isPackage = (folder) => fs.existsSync(path.join(folder, 'calls.cjs'))
let load // loads what is next to this file

module.exports = (file) => {
  load ??= createRequire(path.join(isPackage(__dirname) ? __dirname : find(process.cwd()), 'any.js'))
  return load(file)
}

// find returns the folder of this package, as it is installed for the project in a folder.
function find(project) {
  const packageFrom = (folder, ...names) => {
    try {
      for (const name of names) folder = path.dirname(createRequire(path.join(folder, 'any.js')).resolve(`${name}/package.json`))
      return isPackage(folder) && folder
    } catch {}
  }
  // Some package managers put it only where the packages find it that need it
  let found = packageFrom(project, 'go4wind') || packageFrom(project, 'tailwindcss', 'go4wind')
  for (let folder = project; !found; folder = path.dirname(folder)) {
    const hidden = path.join(folder, 'node_modules/.pnpm/node_modules/go4wind')
    if (isPackage(hidden)) found = hidden
    else if (folder === path.dirname(folder)) break
  }
  if (found) return found
  throw new Error(`go4wind: the package go4wind is not installed for ${project}. A program that uses it while it
runs, as a server does, needs it in the "dependencies" of its package.json`)
}
