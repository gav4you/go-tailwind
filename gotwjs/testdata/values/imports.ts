// What imports give, with the names in their order: each property is compared
// with what Tailwind's loader makes of it (reference/make-config-fixtures.cjs).
import * as named from './modules/named'
import md, { xl, sm, rest } from './modules/named'
import * as more from './modules/more'
import * as object from './modules/object'
import objectDefault, { zed } from './modules/object'
import * as plain from './modules/plain.cjs'
import plainDefault, { a } from './modules/plain.cjs'
import * as fn from './modules/function.cjs'
import fnDefault, { z } from './modules/function.cjs'
import * as url from './modules/url.mjs'
import * as data from './modules/data.json'
import dataDefault, { b } from './modules/data.json'
import { seen } from './modules/circle-a'
import * as colors from 'tailwindcss/colors'
import * as fs from 'fs'

const keys = Object.keys
const required = require('./modules/named')

export default {
  named: [keys(named), typeof md, xl, sm, rest],
  more: [keys(more), { ...more }],
  object: [keys(object), objectDefault, zed, { ...object }],
  plain: [keys(plain), plainDefault, a, (plainDefault as any).method()],
  function: [keys(fn), typeof fnDefault, z],
  url: { ...url },
  data: [keys(data), dataDefault, b],
  circle: seen,
  colors: [keys(colors).slice(0, 5), keys(colors).slice(-2)],
  fs: typeof fs.readFileSync,
  required: [typeof required, keys(required)],
  dynamic: typeof import('./modules/more').then,
}
