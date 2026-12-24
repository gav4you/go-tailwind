// Records what the command of tailwindcss 3 does with many command lines, in
// ../testdata/commands/tailwind3.json. TestCommands in cmd/gotw gives the same
// ones to gotw.
//
// Run: npm ci && node make-command-fixtures.cjs
const path = require('path')
const { record } = require('./commands.cjs')

record(3, require.resolve('tailwindcss/lib/cli.js'), path.join(__dirname, 'node_modules'))
