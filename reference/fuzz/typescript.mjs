// Makes configs in TypeScript with types in all the places where they can be: after names,
// in casts and calls, and around classes, enums and namespaces. What the code computes is the
// spacing of the config, as one text, so a type that was read in a wrong way shows.
import { words } from './random.mjs'

const SIMPLE = words(`string number boolean any unknown never void null undefined object symbol bigint 'a' "b" 1 -1 true Config Foo A.B React.ReactNode this String T`)
// Words that mean something to TypeScript, but can be names
const NAMES = words('type as satisfies is of declare namespace module abstract readonly async get set static infer keyof unique asserts from out accessor override global object string any')

/** Returns the text of a config. Some have a mistake that a compiler finds. */
export function typescript(r) {
  const { pick, chance, upTo, choose } = r
  let count = 0
  const name = (letter) => letter + ++count
  const several = (min, max, make, between = ', ') => r.list(min, max, make).join(between)
  // What can stand between any two words
  const gap = () => (chance(0.04) ? pick(['\n  ', ' /* : = > */ ', '  ', ' // ` { ( <\n']) : '')

  // ---- types ----

  function type(depth = 2) {
    if (depth <= 0) return pick(SIMPLE)
    const d = depth - 1
    const t = () => type(d)
    return gap() + choose([
      [6, () => pick(SIMPLE)],
      [2, () => `${pick(words('Array Set Promise Partial A.B'))}<${gap()}${t()}>`],
      [2, () => `${pick(words('Record Map Pick Extract'))}<${t()}, ${t()}>`],
      [2, () => `${element(d)}[]`],
      [1, () => `readonly ${element(d)}[]`],
      [1, () => `${pick(words('Config T Foo'))}[${pick(["'a'", '"b"', 'number', 'keyof T', "'a' | 'b'"])}]`],
      [1, () => `${pick(['', 'readonly '])}[${pick([`${t()}, ${t()}`, `a: ${t()}, b?: ${t()}`, `...${element(d)}[]`, `x: ${t()}, ...rest: ${element(d)}[]`, '', `${t()}?`])}]`],
      [2, () => several(2, 3, () => operand(d), ` ${pick(['|', '&'])}${gap()} `)],
      [1, () => `${pick(['|', '&'])} ${several(1, 3, () => operand(d), '\n  | ')}`],
      [2, () => members(d)],
      [3, () => signature(d)],
      [0.7, () => `${operand(d)} extends ${pick([operand(d), '(infer U)[]', '{ a: infer U }', '(...args: infer A) => infer R', 'Array<infer U extends string>'])} ? ${t()} : ${t()}`],
      [0.7, () => '`' + pick(['a', '', '#', '}', '\\`']) + '${' + t() + '}' + pick(['px', '', '-${number}', '{']) + '`'],
      [1, () => `typeof ${pick(['all', 'all.a', "import('tailwindcss')", 'Foo.bar.baz'])}${pick(['', '', '[number]', "['a']"])}`],
      [1, () => `keyof ${pick(['T', 'typeof all', 'Config', 'any'])}`],
      [0.7, () => `import('tailwindcss')${pick(['', '.Config', ".Config['theme']", `.Foo<${t()}>`])}`],
      [1, () => `(${t()})`],
      [0.2, () => 'unique symbol'],
    ])
  }
  // One that can stand next to a "|", and one in front of "[]"
  const operand = (d) => choose([[4, () => pick(SIMPLE)], [1, () => `(${type(d)})`], [1, () => members(d)], [1, () => `Array<${type(d)}>`]])
  const element = (d) => choose([[4, () => pick(words('string number any Config T Foo'))], [1, () => `(${type(d)})`], [1, () => members(d)], [1, () => `Array<${type(d)}>`]])
  const signature = (d) => `${pick(['', '', '', 'new ', 'abstract new ', '<T>', '<T extends object, U = T>', 'new <T>'])}(${typedNames(d, true)}) => ${type(d)}`
  const members = (d) => {
    const member = () => choose([
      [4, () => `${pick(['', '', 'readonly '])}${pick(['a', 'b', "'c-d'", '1', 'type', 'get', 'readonly', '[Symbol.iterator]'])}${pick(['', '', '?'])}: ${type(d)}`],
      [1, () => `[${pick(['key', 'k'])}: string]: ${type(d)}`],
      [1, () => `m${pick(['', '?', '<T>'])}(${typedNames(d, true)}): ${type(d)}`],
      [0.5, () => `${pick(['', 'readonly ', '-readonly ', '+readonly '])}[K in ${pick(['keyof T', "'a' | 'b'"])}${pick(['', ' as `x${K}`'])}]${pick(['', '?', '-?'])}: ${type(d)}`],
      [0.5, () => `${pick(['', 'new '])}(${typedNames(d, true)}): ${type(d)}`],
      [0.3, () => `get v(): ${type(d)}`],
    ])
    return `{ ${several(0, 3, () => member() + pick(['; ', ', ', '\n    ']), '')} }`
  }
  /** The parameters of a function type, or of a function without its code. */
  const typedNames = (d, isType) => choose([
    [2, () => ''],
    [4, () => several(1, 2, (i) => `${pick(['a', 'b', 'x', 'type'])}${i}${pick(['', '', '?'])}: ${type(d)}`)],
    [1, () => `...args: ${element(d)}[]`],
    [1, () => `this: ${type(d)}${pick(['', `, a: ${type(d)}`])}`],
    [isType && 0.7, () => `{ a, b: c }: ${type(d)}`],
    [isType && 0.5, () => `[a, b]: ${type(d)}`],
  ])
  const generics = (ofType) => choose([
    [3, () => '<T>'], [1, () => '<T,>'], [1, () => '<T, U>'], [1, () => `<T extends ${type(1)}>`], [1, () => `<T = ${type(1)}>`],
    [!ofType && 0.7, () => `<const T extends readonly ${element(1)}[]>`], [0.7, () => `<T extends Record<string, Array<${type(0)}>>>`], [0.5, () => '<T, U extends keyof T = keyof T>'],
  ])
  const maybe = (make, p = 0.4) => (chance(p) ? make() : '')
  const annotation = (p = 0.8) => maybe(() => `${gap()}: ${type()}`, p)
  // In front of "=>", a type in round brackets could also be the parameters of another function
  const returns = (p) => annotation(p).replace(/^[^]*\)\s*$/, '')
  const given = () => maybe(() => `<${several(1, 2, () => type(1))}>`)
  // sucrase takes a function type at the start of a cast for a function
  const cast = () => type(1).replace(/^[^]*=>[^]*$/, 'Config')

  // ---- values ----

  // Texts of expressions, by what they give: a number, a text, a list or an object
  const known = { n: ['1', '2.5'], s: ["'a'", "'b c'"], l: ['[1, 2, 3]'], o: ["{ a: 1, b: 'x' }"] }
  const kind = () => pick(['n', 'n', 's', 's', 'l', 'o'])

  function value(k, depth = 2) {
    const text = pick(known[k])
    const plain = k === 'o' ? `(${text})` : text
    if (depth <= 0) return plain
    const d = depth - 1
    const again = () => value(k, d)
    return choose([
      [3, () => plain],
      [4, () => `(${again()} as ${type(1)})`],
      [2, () => `(${again()} satisfies ${type(1)})`],
      [1, () => `(${again()} as const)`],
      [1, () => `(${again()} as unknown as ${type(1)})`],
      [1, () => `(<${cast()}>${again()})`],
      [2, () => `(${again()})!`],
      [2, () => `id${given()}(${again()})`],
      [1, () => `(id${given()})(${again()})`],
      [1, () => `[id<${type(1)}>, id][${pick([0, 1])}](${again()})`],
      [1, () => `(${again()} as ${type(1)}, ${again()})`],
      [1, () => `(yes ? ${again()} as ${type(1)} : ${again()})`],
      [1, () => `(yes as boolean ? ${again()} : ${again()} as ${type(1)})`],
      [1, () => `((${name('p')}${pick(['', '?'])}: ${type(1)})${returns(0.5)} => ${again()})(1)`],
      [1, () => `(${generics()}(${name('p')}: ${type(1)})${returns(0.5)} => (${again()}))${given()}(1)`],
      ...{
        n: [
          [2, () => `(${value('n', d)} ${pick(words('+ - * < > <= >= === ?? || && | & << >>'))} ${value('n', d)})`],
          [0.5, () => `(${value('n', d)} as ${pick(['number', 'any'])} ${pick(words('< > + && ||'))} ${value('n', d)})`],
          [1, () => `${value('l', d)}[${value('n', 0)}]`],
          [1, () => `${value('l', d)}!.length`],
        ],
        s: [
          [1, () => '`${' + value('s', d) + '}-${' + value('n', d) + ' as ' + type(1) + '}`'],
          [1, () => `${value('s', d)}${pick(['?.', '!.', '.'])}trim()`],
          [1, () => `tag${given()}\`a\${${value('n', d)}}b\``],
        ],
        l: [
          [1, () => `${value('l', d)}.map${given()}((x${annotation(0.5)}${maybe(() => `, i: ${type(1)}`, 0.3)})${returns(0.3)} => x as ${type(1)})`],
          [1, () => `[...(${value('l', d)} as ${type(1)}), ${value('n', d)} as ${type(1)}]`],
          [1, () => `${value('l', d)}.filter((x)${pick([`: x is ${type(0)}`, ': boolean', ''])} => x !== 2)`],
          [0.7, () => `Array.from(new ${pick(['Set', 'Map'])}<${several(1, 2, () => type(1))}>${pick(['()', '([])'])})`],
        ],
        o: [
          [2, () => `({ ...${value('o', d)}, c: ${value('s', d)} as ${type(1)}, ${pick(NAMES)}: ${value('n', d)}! })`],
          [1, () => `({ a: 1 } as ${type(1)})`],
        ],
      }[k],
    ])
  }

  // ---- statements: each is a list of lines ----

  const keep = (x) => `all.k${++count} = ${x}`
  const exported = () => maybe(() => 'export ', 0.1)
  const body = (k) => `{${gap()} return ${value(k, 1)}${pick(['', ';', ` as ${type(1)}`])} }`

  const taken = new Set(['static']) // no name in an ES module
  const variable = () => choose([
    [4, () => {
      const x = name('x'), k = kind()
      const line = `${exported()}${pick(['const', 'let', 'var'])} ${x}${annotation()} = ${value(k)}`
      known[k].push(x)
      return [line]
    }],
    [1, () => {
      const x = name('x')
      return [`let ${x}${pick(['', '!'])}: ${type()}`, `${x} = ${value(kind())}`, keep(x)]
    }],
    [1, () => {
      const x = name('x'), y = name('y')
      return [pick([`const { a: ${x}, ...${y} }${annotation()} = ${value('o')}`, `const [${x}, ...${y}]${annotation()} = ${value('l')}`]), keep(`[${x}, ${y}]`)]
    }],
    [1, () => {
      const x = pick(NAMES.filter((x) => !taken.has(x)))
      taken.add(x)
      return [`const ${x}${annotation()} = ${value('n')}`, keep(`[${x}, ${x} as ${type(1)}, ${x}!, { ${x} }, ${x} < 3, ${x} > 1 ? ${x} : 0]`)]
    }],
  ])

  const fn = () => {
    const f = name('f'), a = name('a'), b = name('b'), k = kind()
    const list = pick([
      `${a}: ${type()}, ${b}${pick(['', '?'])}: ${type(1)}`, `${a}?: ${type()}`, `${a}${annotation()} = ${value('n', 1)}`, '',
      `{ a: ${a}, b: ${b} = 2 }${annotation()} = {}`, `[${a}]${annotation()} = [1]`, `...${a}: ${element(1)}[]`,
    ])
    const own = maybe(() => `this: ${type(1)}${list && ', '}`, 0.15) // the type of this is no parameter
    const statement = choose([
      [3, () => {
        const first = exported()
        return [...r.list(0, 2, () => `${first}function ${f}${pick(['', '<T>'])}(${typedNames(1)})${annotation()}`), `${first}function ${f}${maybe(() => generics())}(${own}${list})${annotation()} ${body(k)}`]
      }],
      [3, () => [`const ${f}${annotation(0.3)} = ${pick(['', '', generics()])}(${list})${returns()} => ${pick([value(k, 1), body(k), `(${value(k, 1)} as ${type(1)})`])}`]],
      [1, () => [`const ${f} = function${maybe(() => generics())}(${own}${list})${annotation()} ${body(k)}`]],
      [1, () => [`const { ${f} } = { ${f}${maybe(() => generics())}(${own}${list})${annotation()} ${body(k)}, get g()${annotation()} ${body('n')} }`]],
    ])
    return [...statement, keep(`${f}${given()}(${pick(['', '[1]', 'undefined!', `undefined as ${type(1)}`])})`)]
  }

  const classes = () => {
    const c = name('C'), k = kind()
    const access = () => pick(['', '', 'private ', 'public ', 'protected ', 'readonly ', 'private readonly ', 'public static '])
    const member = () => choose([
      [3, () => `${access()}${name('v')}${annotation()} = ${value(kind(), 1)}`],
      [1, () => `declare ${name('v')}: ${type(1)}`],
      [1, () => `;[key: string]: ${type(1)}`],
      [2, () => {
        const m = name('m')
        return `${maybe(() => `${m}(${typedNames(1)})${annotation()}\n    `, 0.3)}${pick(['', 'public ', 'static ', 'override '])}${m}${pick(['', '<T>'])}(${name('a')}?: ${type(1)})${annotation()} ${body(k)}`
      }],
      [1, () => `get ${name('v')}()${annotation()} ${body('n')}`],
      [0.7, () => `${pick(NAMES)} = ${value('n', 1)}`],
      [0.5, () => `${pick(NAMES)}()${annotation(0.5)} ${body('n')}`],
    ])
    const all = r.list(0, 4, member)
    if (chance(0.2)) all.push(`constructor(${pick(['private ', 'public readonly ', 'readonly ', ''])}p${annotation()} = ${value('n', 1)}, public q?: ${type(1)}) ${pick(['{}', '{ (this as any).z = 1 }'])}`)
    const isAbstract = chance(0.2)
    if (isAbstract) all.push(`abstract ${pick([`u: ${type(1)}`, `u(${typedNames(1)}): ${type(1)}`])}`)
    const lines = [`${exported()}${isAbstract ? 'abstract ' : ''}class ${c}${pick(['', '<T>', '<T, U = T>', '<in out T>'])}${pick(['', '', ' implements Foo', ' implements Foo<string>, A.B'])} {\n    ${all.join(pick(['\n    ', ';\n    ']))}\n  }`]
    // In order, because compilers put the parameters that are properties first or last
    const parts = (made, c) => keep(`[Object.entries(${made}).sort(), Object.keys(${c})]`)
    if (isAbstract) lines.push(`class D${c} extends ${c}${maybe(() => `<${type(1)}>`, 0.3)} { u = 1 as any }`, parts(`new D${c}()`, `D${c}`))
    else lines.push(parts(`new ${c}${given()}${pick(['()', '()', ''])}`, c))
    return lines
  }

  const enumeration = () => {
    const e = name('E')
    const list = r.list(0, 4, (i) => pick(['A', "'b-c'", 'D', 'type']).replace(/\w/, `$&${i}`) + pick(['', '', ` = ${upTo(9)}`, " = 'x'", ' = 1 << 2', " = 'abc'.length", ' = -1', ' = 0.5']))
    // What follows one that is no number needs a value
    for (let i = 1; i < list.length; i++) if (/'x'|length/.test(list[i - 1]) && !list[i].includes(' = ')) list[i] += ` = ${i}`
    return [`${exported()}${pick(['', '', 'const '])}enum ${e} { ${list.join(', ')}${list.length ? pick(['', ',']) : ''} }`, keep(e)]
  }

  const namespace = () => {
    const n = name('N'), x = name('x')
    const inside = [`export const ${x}${annotation()} = ${value('n', 1)}`, `const hidden = ${x}`, `export function f()${annotation()} { return hidden }`, pick(['', `export type T = ${type()}`, 'export interface I { a: 1 }'])]
    return [`${exported()}${pick(['namespace', 'module'])} ${n} {\n    ${inside.join('\n    ')}\n  }`, keep(`[${n}.${x}, ${n}.f()]`)]
  }

  const onlyTypes = () => [choose([
    [3, () => `${exported()}type ${name('T')}${maybe(() => generics(true), 0.3)} = ${type(3)}`],
    [2, () => `${exported()}interface ${name('I')}${maybe(() => generics(true), 0.3)}${pick(['', ' extends Foo', ' extends A.B<string>, Foo'])} ${members(2)}`],
    [1, () => `${exported()}declare ${pick(['const', 'let', 'var'])} ${name('d')}: ${type()}`],
    [1, () => `declare function ${name('d')}(${typedNames(1)}): ${type()}`],
    [0.5, () => `declare class ${name('d')} { a: ${type(1)}; m(): ${type(1)} }`],
    [0.5, () => `declare module 'foo${++count}' { export const x: ${type(1)} }`],
    [0.5, () => `declare global { interface Window { x: ${type(1)} } }`],
    [0.5, () => `declare namespace ${name('d')} { const x: ${type(1)} }`],
    [0.5, () => `declare enum ${name('d')} { A, B }`],
  ])]

  const flow = () => {
    const x = name('x'), y = name('y')
    return choose([
      [2, () => [`for (const ${x} of ${value('l', 1)} as ${type(1)}) {\n    ${keep(x)}\n  }`]],
      [1, () => [`for (const [${x}, ${y}] of Object.entries${given()}(${value('o', 1)}) as [string, ${type(1)}][]) ${keep(`${x} + ${y}`)}`]],
      [1, () => [`for (let ${x}: ${type(1)} = 0; ${x} < (2 as number); ${x}++) ${keep(x)}`]],
      [1, () => [`try { throw ${value('s', 1)} } catch (e: ${pick(['unknown', 'any'])}) { ${keep(`(e as ${type(1)})`)} }`]],
      [1, () => [`let ${x} = ${value('o', 1)} as any`, `(${x} as ${type(1)}).a = 5`, `${x}!.b = 6`, `${x}!['c'] = 7`, `(${x}.d as ${type(1)}) = 8`, keep(x)]],
    ])
  }

  const code = r.list(1, 6, () => choose([[4, variable], [3, fn], [1.5, classes], [0.3, enumeration], [0.2, namespace], [3, onlyTypes], [1.5, flow], [4, () => [keep(value(kind()))]]])).flat()
  const end = pick(['\n', '\n', ';\n'])
  const Config = pick(['Config', 'Config', 'any'])
  const result = `{ theme: { spacing: { a: JSON.stringify(JSON.stringify(all)) } } }`
  return [
    pick(["import type { Config } from 'tailwindcss'", "import { type Config } from 'tailwindcss'", "import { Config } from 'tailwindcss'", "import type { Config } from 'tailwindcss';\nimport plugin, { type Foo } from 'tailwindcss/plugin'", '']),
    'const all: Record<string, any> = {}',
    'const id = <T,>(x: T): T => x, yes: boolean = true',
    "const tag = (s: TemplateStringsArray, ...v: any[]) => s.join('|') + v.join()",
    code.map((line) => (/^[(`[<]/.test(line) ? ';' : '') + line + end).join('') + pick([
      `export default ${result} satisfies ${Config}`,
      `export default ${result} as ${Config}`,
      `export default <${Config}>${result}`,
      `const config: ${Config} = ${result}\nexport default config`,
      `const config = ${result} satisfies ${Config};\n\nexport default config as ${type(1)}`,
    ]),
  ].join('\n') + '\n'
}
