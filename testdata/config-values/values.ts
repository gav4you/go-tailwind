#!/usr/bin/env node
/* What config files are written with, one property per case. Node's answer is
   in expected-values.json (reference/make-config-fixtures.cjs); TestConfigValues
   expects the same from the Go reader. */
'use strict'
import type { Config } from 'tailwindcss'
import type Whatever from './missing'
import { type Named, one, two as second, default as other } from './module'
import def, * as everything from './module'
export type { Named } from './missing'

// ---- types, all of them read over ----
type Json = string | number | boolean | null | Json[] | { [key: string]: Json }
type Shade = `${'light' | 'dark'}-${50 | 100}`
type Fn<T = unknown, U extends keyof T = keyof T> = (first: T, ...rest: U[]) => asserts first is T
type Pick2<T> = { readonly [K in keyof T as `x-${K & string}`]?: T[K] extends (infer R)[] ? R : never }
type Ctor = abstract new (...args: any[]) => object
type Tuple = [a: string, b?: number, ...rest: boolean[]]
interface Theme<T extends object = {}> extends Record<string, unknown> { (x: number): string; new (x: string): Theme; readonly name?: string; method<T>(x: T): void }
declare const missing: Theme
declare function ambient(x: string): void
declare global { interface Window { x: 1 } }
declare module 'nothing' { export const x: number }
let unset: string | undefined
let definite!: number
var hoisted = later(1)
function later(n: number): number
function later(n: string): string
function later(n: any) { return n + 1 }
const type = 'type', declare = 'declare', get = 'get', set = 'set', async = 'async', of = 'of', from = 'from', as = 'as'
abstract class Palette<T extends string = string> implements Iterable<T> {
  static readonly kinds: string[] = ['light', 'dark']
  private steps: number[] = [50, 500]
  protected readonly last = this.steps.length - 1
  declare unset?: string;
  [key: string]: any
  abstract shade(n: number): T
  get first(): T { return this.shade(this.steps[0]) }
  set first(n: any) { this.steps = [n, ...this.steps] }
  all(): Record<string, T>
  all(prefix: string): Record<string, T>
  public all(prefix = ''): Record<string, T> { return Object.fromEntries(this.steps.map((n) => [prefix + n, this.shade(n)])) }
  [Symbol.iterator](): Iterator<T> { return this.steps.map((n) => this.shade(n))[Symbol.iterator]() }
}
class Blue extends Palette<'blue'> {
  constructor(public_?: number) { super(); if (public_) this.first = public_ }
  override shade(n: number) { return `blue-${n}` as any }
}
class Filled { a; b?: number; constructor(a: any) { this.a = a ?? {}; this.b = [a].length; (this as any).c = 3 } }
class Late {
  options: any
  size = 3
  kept;
  constructor(size?: number) { if (size) this.size = size; this.options = { size } }
  get() { return (this.kept ??= [this.size]).length + this.size }
}
class Later extends Late { extra; constructor() { super(7); this.extra = 'e' + this.size } }
function Mixed(this: any, v: number) { this.v = v }
Mixed.prototype.add = function (this: any, n: number) { return new (Mixed as any)(this.v + n) }
const mixin = <C extends Ctor>(Base: C) => { abstract class Mixin extends Base { mixed() { return Base === (Blue as any) } } return Mixin as any }
const { a, b: { c = 'dflt', ...cRest } = {} as any, ['x' + 1]: computed, ...others } = { a: 1, b: { d: 4, e: 5 }, x1: 'X', f: 6, g: 7 } as any
const [first, , third = 'third', [nested] = ['n'], ...tail] = [1, 2, undefined, undefined, 5, 6] as any[]
const [emoji, letter] = '😀b'
const sum = (x: number, y: number = x * 2, ...more: number[]): number => x + y + more.length
const generic = <T,>(x: T): T => x
const arrowType = (x: number): ((y: number) => number) => (y) => x - y
const fact = (n: number): number => (n < 2 ? 1 : n * fact(n - 1))
const pick = ({ k, d = k + '!' }: { k: string; d?: string }, [p, q]: string[] = ['P', 'Q']) => k + d + p + q
const grade = function (n: number) {
  if (n > 8) return 'high'
  else if (n > 5) { return 'mid' }
  var out = 'low'
  if (n < 0) { var out = 'minus'; let scoped = 1; { const scoped = 2 } }
  return out
}
const counter = (() => { let n = 0; return () => (n += 1) })()
const noValue = () => {
  debugger
  return
  'never'
}
const asi = 1
const asi2 = asi
  + 1
;[1, 2]
;(() => {})()
const o: any = { list: [1, [2, 3]], deep: { key: 'v', 'dash-key': 'w', 0: 'zero' }, fn() { return 'called' }, nil: null, class: 'c' }
o.added = 1; o['more' + 1] = 2; o.list[0] = 'first'; o.sum = 5; o.sum += 2; o.sum *= 3; o.sum -= 1; o.sum /= 4; o.sum %= 3; o.sum **= 3
o.nil ??= 'filled'; o.key1 ||= 'or'; o.added &&= 'and'; o.key1 ||= 'not this'
delete o.more1
o.self = o.deep
o.self.shared = true
const grown: string[] = ['zero'], few: number[] = []
const grow = (...more: string[]) => grown.push(...more)
if (o.deep) { few.push(1); grow('one', 'two') }
const lengths = [grow(), few.push(2, 3), grow('three')]
export const named = 'an export'

export default {
  numbers: [0, 7, 1_000.5, .5, 5., 1e3, 1.5E-7, 1e21, 0xFF, 0b101, 0o17, 123456789012345680000, 0.1 + 0.2, 1 / 3, 1e-7, 100, 4.35 * 100, 5e-324, 2 ** 53],
  numbersAsText: [`${0.1 + 0.2}`, `${1e21}`, `${1e-7}`, `${-0}`, `${1 / 0}`, `${-1 / 0}`, `${0 / 0}`, `${123456789012345680000}`, `${1.10}`, '' + 1e300, `${0xff}`],
  strings: ['', "it's", 'say "hi"', 'tab\tnl\nq\'\"\\', '\x41\u00e9\u{1F600}\uD83D\uDE00\0', 'a\
b', '\/\d\a', 'é ß 日本 😀', "\u2028"],
  templates: [``, `a${1}b${'c'}d`, `outer ${`inner ${1 + 1}`} end`, `\`\${x}\${`, `line 1
  line 2`, `${[1, [2, 3]]}`, `${{}}`, `${null} ${undefined} ${true}`, `$ {a} $$ ${'}'}`, `${(() => { return '}' })()}`],
  regexps: [/a\/[/\]]+"'`/gi.source, /[(]/u.flags, 4 / 2 / 1, `${/x/ ? 'yes' : 'no'}`],
  words: { type, declare, get, set, async, of, from, as, let: 1, new: 2, function: 3, 'default': 4, class: o.class, in: 5, static: 6 },
  keys: { b: 1, 2: 'two', a: 2, 1: 'one', '03': 3, ['c' + 1]: 4, 1.5: 'x', 0x10: 'hex', 'with space': 5, [`t${1}`]: 6, [2]: 'again', $: 7, _: 8, ñ: 9 },
  spreads: { ...{ x: 1, y: 2 }, y: 3, ...null, ...undefined, ...false, ...'ab', ...[7, 8], z: [...[1, 2], ...'xy', ...[]] },
  holes: [, 1, , 2, ,],
  nullish: [null ?? 'd', undefined ?? 'd', 0 ?? 'd', '' || 'd', 0 || null || 'last', 1 && 'and', 0 && 'no', false ?? 1],
  optional: [o?.deep?.key, `${o?.none?.deeper.still(1)[2]}`, `${o.nope?.()}`, o.fn?.(), o?.['deep']?.['dash-key'], `${unset?.length}`, true?.5:1],
  arithmetic: [1 + 2 * 3 % 4 - 5 / 2, 2 ** 3 ** 2, (-2) ** 2, 1.2 ** -2 * 1.25, 1.31 ** -7, 10 ** -4, 7 % -3, -7 % 3, 5.5 % 2, 10 - 2 - 3, 100 / 10 / 5, +'12', -'3', +true, +null, 3 + +'4', 1 - -1, - -5, '3' * '4' as any],
  joining: ['a' + 1 + 2, 1 + 2 + 'a', 'x' + null, 'x' + undefined, 'x' + true, 'x' + [1, 2], 'x' + {}, [] + 'y', 1 + null, true + true] as any[],
  comparing: [1 < 2, 'a' < 'b', 'B' < 'a', '10' < '9', '10' < 9, 2 >= 2, null >= 0, NaN <= NaN, 1 === 1, '1' === 1 as any, 1 !== 2, 'a' == 'a', null == undefined, null === undefined, 0 == null, NaN === NaN],
  logic: [!0, !!'0', !'', !{}, !![], true ? false ? 1 : 2 : 3, false ? 1 : true ? 2 : 3, (1, 2), !!NaN, !(1 > 2) && 3],
  types: [typeof 1, typeof 'a', typeof null, typeof undefined, typeof nothingAtAll, typeof {}, typeof [], typeof (() => 1), typeof o.fn, typeof true, typeof void 0],
  functions: [sum(1), sum(1, 2), sum(1, 2, 3, 4), sum(1, undefined, 9), generic<string>('g'), generic<Array<Array<number>>>([[1]]), arrowType(5)(3), fact(10), pick({ k: 'k' }), pick({ k: 'k', d: '' }, ['1', '2']),
    grade(9), grade(6), grade(1), grade(-1), counter(), counter(), `${noValue()}`, ((x) => ({ x }))(1), (function named(n: number): number { return n > 2 ? n : named(n + 1) })(0), hoisted],
  destructuring: { a, c, cRest, computed, others, first, third, nested, tail, emoji, letter },
  assigning: o,
  growing: [grown, few, lengths, grown.concat(...[few] as any)],
  asi: asi2,
  imports: [one, second, other, def, everything.one, everything.default, `${(everything as any).nope}`],
  typescript: [o.deep!.key!, <string>'cast', ('x' as unknown) as string, [1, 2] as const, { k: 'v' } satisfies Record<string, string>, 'last' as const, o!['deep'].key, (1 as number) < (2 as number)],
  has: ['a' in { a: 1 }, 'b' in { a: 1 }],
  assign: Object.assign({ a: 1 }, null, { b: 2 }, undefined, { a: 3 }),
  lengths: ['abc'.length, '😀'.length, [1, 2, 3].length, 'abc'[1], [4, 5][1], `${[1][5]}`, 'abc'['length']],
  lists: [[1, 2].concat(3, [4, [5]] as any), ['a', null, undefined, ['b', 'c'], 1].join('-'), ['x', 'y'].join(), [].join('-')],
  converting: [String(12), String(null), Number('0x1f'), Number(' 12 '), Number(''), `${Number('1x')}`, parseFloat('1.5rem'), parseFloat('.5e1x'), `${parseFloat(' -Infinity!')}`, parseInt('12px', 10), parseInt('-7.9'), `${parseInt('px')}`],
  comments: [/* a */ 1, // b
    2 /* c
    */, 3],
  classes: [new Blue().first, new Blue().all(), new Blue(7).all('x-'), [...new Blue(1)], Blue.kinds, new Blue() instanceof Palette, Object.keys(new Blue()), new (Mixed as any)(1).add(2).v, new (mixin(Blue))(3).mixed(), typeof Palette, Blue.length],
  emptyFields: [{ ...new Filled(1) }, Object.keys(new Filled(null)), new Late().get(), new Late(5).options, new Later().get(), new Later().extra, 'size' in new Late(), 'options' in new Late(), 'other' in new Later()],
  trailing: { list: [1, 2,], call: sum(1, 2,), },
} as unknown as Config /* satisfies nothing */
