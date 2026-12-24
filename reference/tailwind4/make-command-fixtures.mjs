// Records what the command of @tailwindcss/cli 4 does with many command lines, in
// ../../testdata/commands/tailwind4.json. TestCommands in cmd/gotw gives the same
// ones to gotw.
//
// Run: npm ci && node make-command-fixtures.mjs
import path from 'node:path'
import commands from '../commands.cjs'
import { root as tailwindcss } from './lib.mjs'

const modules = path.dirname(tailwindcss)
commands.record(4, path.join(modules, '@tailwindcss/cli/dist/index.mjs'), modules)
