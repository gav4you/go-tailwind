// The folder of Postiz's front end, for the scripts that run its config. It is in
// postiz-src, a sparse clone of postiz-app v2.26.4: apps/frontend and libraries.
//
// Postiz installs tailwindcss-rtl 0.9.0, and node_modules here has the version that
// go4wind has in Go. Node looks in postiz-src/node_modules first, so 0.9.0 goes there.
const fs = require('fs'), path = require('path')

const source = path.join(__dirname, 'postiz-src')
const installed = path.join('node_modules', 'tailwindcss-rtl')
if (fs.existsSync(source) && !fs.existsSync(path.join(source, installed))) {
  fs.cpSync(path.join(__dirname, '..', 'testdata', 'postiz', installed), path.join(source, installed), { recursive: true })
}

module.exports = path.join(source, 'apps', 'frontend')
