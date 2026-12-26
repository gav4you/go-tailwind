/* Types where a reader has to look twice, one property per case. What Tailwind's own loader
   makes of it is in expected-types.json (reference/make-config-fixtures.cjs);
   TestConfigValues expects the same from the Go reader. */
import type { Config } from 'tailwindcss'

const a = 1, b = 2, c = 3
const id = <T,>(x: T): T => x
const tag = <T,>(texts: TemplateStringsArray, ...values: T[]): string => texts.raw.join('|') + values.join()
const all: { [K in 'a' | 'b' as `x-${K}`]?: `${number}${'px' | 'rem'}` } & Record<string, any> = { list: [1, 2, 3], id, tag }

// ---- type arguments that start with a function type ----
class Base<T = unknown> { kind = 'base'; of?: T; constructor(of?: T) { this.of = of } }
class Taken extends Base<<T>(x: T) => T> { get v() { return this.kind + typeof this.of } }
const first: Array<<T extends string>(x: T) => T> = [id]
type Second = Set<<const T>(...x: T[]) => asserts x is T[]>

// ---- type arguments without a call ----
const text = id<string>
const both = { one: id<number>, more: [id<string>, id<Array<Array<string>>>], last: all.id<1> }
const next = id<Record<string, Array<number>>>
let after = 1

// ---- what is in round brackets: parameters or a type ----
type Brackets = (string)[] | (typeof all)['list'] | ({ a: 1 } | [b: 2])[] | ((x: string) => void)[] | (new () => object)[]
type Patterns = (({ a, b: c }: any) => void) | (([a, ...b]: any) => void) | ((this: Window, a?, b?) => (c) => void)
const called = (fn: (x: (y: number) => string) => any, more?: ({ a }: { a: 1 }) => ({ b }: { b: 2 }) => void) => fn((y) => `${y}${typeof more}`)

// ---- types in templates ----
type Texts<A> = A extends `${infer B extends string}-${infer C}` ? `${C}${B}` : `${`x${string}`}${{ a: `${1}` }['a']}`
type Odd = `}${`{`}\`` | `a-${'b' | "c"}-${(typeof all)['list'][]extends any ? 1 : 2}`

export default {
  extending: [new Taken(id).v, new Taken().v, first[0]('f'), after],
  alone: [text('t'), both.one(2), both.more[1](['m']), both.last(1), next({ a: [1] })],
  tagged: [tag<string>`a${'b'}c`, all.tag<number | string>`${1}\n${2}`, tag<Array<Array<1>>>``.length],
  created: [new Base<string>().kind, (new Base<Array<string>>).kind, new Map<string, Array<number>>().size],
  behind: [id<1> ? 'yes' : 'no', id<1> && 'and', (id<string>)('b'), `${typeof id<string>}`, id<1> === id],
  comparing: [a < b, a < b && b > c, [a < b, c > a], a < b === true, (a < b) > (c < b), [a < b, b > a], a < b || b > -c, 4 >> 1 > a, a << b > c],
  casts: [(b as number) < 6, (b as any as number) < c, a < (b as number), (c as number) >> 1, (a satisfies number) + 1],
  brackets: [(a as (number)) + 1, ([a] as (number)[]).length, ({ a } as ({ a: 1 }) | null).a, (called as (...x: any[]) => any)((f: any) => f(3)), ((x: (string | number)) => x)('x')],
  templates: [a as unknown as `${string}px`, 'v' as `${'v' | 'w'}`, (all.list as `${number}`[])[1], ('z' as Texts<`a-${1}`> | Odd)],
} as unknown as Config
