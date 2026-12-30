// A registry for npm, pnpm, Yarn and Bun that has the packages of go4wind as if they were
// published, and gets all others from npm's own. With it, an install is tried as people will
// have it, without publishing anything.
//
//   go run ./tools/npm -version 1.2.0 -systems host -o /tmp/npm
//   node reference/npm/registry.mjs /tmp/npm npm install go4wind
//
// It runs the command that comes after the folder, with this registry, and ends with it. Yarn 4
// remembers the addresses of packages, so give it the same port each time with REGISTRY_PORT.
import { spawn } from 'node:child_process'
import { createHash } from 'node:crypto'
import fs from 'node:fs'
import http from 'node:http'
import path from 'node:path'
import { gunzipSync } from 'node:zlib'

const NPM = 'https://registry.npmjs.org'

/** Reads the package.json in a .tgz file, where it is the first one. */
function aboutOf(file) {
  const tar = gunzipSync(file)
  const size = parseInt(tar.toString('latin1', 124, 135), 8)
  return JSON.parse(tar.toString('utf8', 512, 512 + size))
}

/** Starts the registry and returns its address and a function that ends it. */
export async function startRegistry(folder) {
  const packages = new Map() // by name
  const files = new Map() // by the path of their address
  for (const line of fs.readFileSync(path.join(folder, 'order.txt'), 'utf8').trim().split('\n')) {
    const [name, tag] = line.split(' ')
    const file = fs.readFileSync(path.join(folder, name))
    const about = aboutOf(file)
    files.set(`/-files/${name}`, file)
    if (!packages.has(about.name)) packages.set(about.name, { name: about.name, 'dist-tags': {}, versions: {} })
    const all = packages.get(about.name)
    all['dist-tags'][tag] = about.version
    const integrity = 'sha512-' + createHash('sha512').update(file).digest('base64')
    all.versions[about.version] = { ...about, dist: { tarball: name, integrity, shasum: createHash('sha1').update(file).digest('hex') } }
  }
  // Yarn asks for the programs for all systems, also where only the one for this is there
  for (const { versions } of [...packages.values()]) {
    for (const about of Object.values(versions)) {
      for (const [name, version] of Object.entries(about.optionalDependencies ?? {})) {
        const [os, cpu] = name.replace('@go4wind/', '').split('-')
        if (!packages.has(name)) packages.set(name, { name, 'dist-tags': { latest: version }, versions: { [version]: { name, version, os: [os], cpu: [cpu], dist: { tarball: 'none', integrity: about.dist.integrity, shasum: about.dist.shasum } } } })
      }
    }
  }

  const server = http.createServer((request, response) => {
    const name = decodeURIComponent(request.url.slice(1))
    if (files.has(request.url)) return response.end(files.get(request.url))
    if (!packages.has(name)) {
      const isOurs = name.startsWith('go4wind') || name.startsWith('@go4wind/')
      response.writeHead(isOurs ? 404 : 302, { location: NPM + request.url })
      return response.end('{}')
    }
    const all = structuredClone(packages.get(name))
    for (const { dist } of Object.values(all.versions)) dist.tarball = `${address}/-files/${dist.tarball}`
    // pnpm asks for the dates with its setting resolution-mode, and looks for no other package that
    // is newer than those of the project. These are old, so that they don't change what it finds
    all.time = Object.fromEntries(['created', 'modified', ...Object.keys(all.versions)].map((name) => [name, '2020-01-01T00:00:00.000Z']))
    response.setHeader('content-type', 'application/json')
    response.end(JSON.stringify(all))
  })
  await new Promise((resolve) => server.listen(Number(process.env.REGISTRY_PORT ?? 0), '127.0.0.1', resolve))
  const address = `http://127.0.0.1:${server.address().port}`
  return { address, close: () => server.close(() => {}) || server.closeAllConnections() }
}

/** The settings with which the package managers use a registry. */
export const settingsFor = (address) => ({
  npm_config_registry: address + '/',
  pnpm_config_registry: address + '/', // from version 11 on
  YARN_NPM_REGISTRY_SERVER: address,
  YARN_UNSAFE_HTTP_WHITELIST: '127.0.0.1',
})

if (process.argv[1] === import.meta.filename) {
  const [folder, command, ...args] = process.argv.slice(2)
  const { address, close } = await startRegistry(folder)
  if (!command) {
    console.log(address)
  } else {
    const child = spawn(command, args, { stdio: 'inherit', env: { ...process.env, ...settingsFor(address) } })
    child.on('exit', (code) => {
      process.exitCode = code ?? 1
      close()
    })
  }
}
