#!/usr/bin/env node
// The command go4wind: starts the program with the same arguments.
'use strict'

const { spawn } = require('child_process')
const { accessSync, constants } = require('fs')
const { go4wind, notFound } = require('./program.cjs')

const args = process.argv.slice(2)
// A config or plugin that is a program runs in Node, in this one's version
const env = { GO4WIND_NODE: process.execPath, ...process.env, GO4WIND_NPM: require('./package.json').version }

// From Node 22.15 on, the program can take the place of Node, except on Windows
if (process.execve && process.platform !== 'win32' && canRun(go4wind)) process.execve(go4wind, [go4wind, ...args], env)

const child = spawn(go4wind, args, { stdio: 'inherit', env })
child.on('error', (error) => {
  console.error(error.code === 'ENOENT' ? notFound(go4wind) : error.message)
  process.exitCode = 1
})
const signals = ['SIGINT', 'SIGTERM', 'SIGHUP']
for (const signal of signals) process.on(signal, () => child.kill(signal))
child.on('exit', (code, signal) => {
  if (!signal) process.exit(code)
  for (const name of signals) process.removeAllListeners(name)
  process.kill(process.pid, signal)
})

// canRun tells whether the program is there, because execve would end with a crash.
function canRun(file) {
  try {
    accessSync(file, constants.X_OK)
    return file.startsWith('/')
  } catch {
    return false
  }
}
