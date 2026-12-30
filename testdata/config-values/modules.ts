// The ways to import and export, with Node's answer in expected-modules.json.
// The packages are in node_modules here.
import tokens, { spacing } from 'tokens'
import * as allTokens from 'tokens'
import scale from 'tokens/src/scale'
import kit from '@scope/kit'
import { preset } from '@scope/kit/preset'
import wild from '@scope/kit/parts/wild'
import deep from '@scope/kit/parts/deep/one'
import cjs, { b as cjsB } from './cjs'
import * as allCjs from './cjs'
import esModule, { named as esNamed } from './es-module.cjs'
import data from './data.json'
import ownDefault, { alpha } from './own-default.json'
import * as allOfOwnDefault from './own-default.json'
import jsonList from './list-of-two.json'
import dir from './dir'
import { fromTs } from './dir/file.js'
import nodePath, { join, sep } from 'node:path'
import * as allPath from 'path'
import * as twPlugin from 'tailwindcss/plugin'
import env from 'process'
import def, * as everything from './module'
import required = require('./cjs')
import './side-effect'
import * as exported from './exports'
import { cycle } from './cycle-a'
const { spacing: { sm } } = require('tokens')
const { default: viaDefault, one: viaRequire } = require('./module')
const list = [require('./list').default, require('./list'), require('./list').named, require('./function').default(), require('./function')(), require('./function').named]
const attempt = (f: () => unknown) => { try { return f() } catch (e) { return typeof e } }

export const constant = 1
export let later = 'first'
later = 'second'
export function fn() { return 'fn' }
export * from './module'
export * as space from './module'
export { one as uno, default as defaultOfModule } from './module'
export { sm as small, required, viaDefault, viaRequire, list }
export type { Named } from './module'

export default {
  tokens, spacing, scale, kit, preset, wild, deep, cjs, cjsB, esModule, esNamed, data, dir, fromTs, def, cycle: cycle(),
  same: [allTokens.default === tokens, allCjs.b, allCjs.default === cjs, required === cjs, require('./cjs') === cjs, require('./data.json') === data],
  json: [Object.keys(ownDefault), alpha, (allOfOwnDefault as any).alpha, require('./own-default.json').default === ownDefault, { ...ownDefault }.alpha, Object.keys(data),
    jsonList, (jsonList as any).default === jsonList, require('./list-of-two.json').length, attempt(() => require('./number.json'))],
  everything: everything.two,
  exported: { ...exported },
  path: [join('a', '..', 'b', 'c.js'), sep, nodePath.join('./x', '/y/'), allPath.dirname('a/b/c'), allPath.default.posix.join('', ''), nodePath.join(), nodePath.join('/', '..'), nodePath.join('a', '../'),
    nodePath.dirname('c'), nodePath.dirname(''), nodePath.dirname('/'), nodePath.dirname('/a'), nodePath.dirname('/a/b/'), nodePath.dirname('./a/../b'), nodePath.dirname('a/b//')],
  here: [nodePath.dirname(__filename) === __dirname, __filename.length - __dirname.length, nodePath.join(__dirname, 'a') === __dirname + '/a', nodePath.resolve('/a/b', '../c', './d') === nodePath.resolve('/a/c/d'), nodePath.resolve('a/b', '..') === nodePath.join(process.cwd(), 'a')],
  environment: [env.env.NODE_ENV, process.env.NODE_ENV === env.env.NODE_ENV, `${process.env.NODE_ENV}`, env.cwd() === process.cwd()],
  plugin: [typeof twPlugin.withOptions, typeof twPlugin.default, typeof require('tailwindcss/plugin').withOptions, typeof require],
}
