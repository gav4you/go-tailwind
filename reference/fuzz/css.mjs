// Random stylesheets, for the scripts that compare a minifier. They are made of
// parts of given ones. A part goes where such a part has been, so most of the
// result is CSS that means something.
import { words } from './random.mjs'

const TOKEN = /\/\*[^]*?\*\/|"(?:\\[^]|[^"\\])*"|'(?:\\[^]|[^'\\])*'|url\([^()"']*\)|\s+|[-+]?(?:\d*\.)?\d+(?:e[-+]?\d+)?(?:%|[a-z]+)?|(?:--|[-@#])?(?:\\[^]|[\w\u0080-\uffff-])+\(?|[^]/gi
const CLOSE = { '(': ')', '[': ']', '{': '}' }

/**
 * Reads a stylesheet into a tree. A node is {kind, open, parts, close}: a rule,
 * a declaration, or what stands in brackets. A part is a token or a node. The
 * kind says what the parts belong to: `width`, `calc(`, `@media`, `@media{`.
 * What closes a rule is its block, which is a node too.
 */
function read(css) {
  const tokens = css.match(TOKEN) ?? []
  let at = 0
  /** The parts up to one of the tokens in ends. */
  const parts = (kind, ends) => {
    const list = []
    let dots = ''
    for (; at < tokens.length && !ends.includes(tokens[at]); at++) {
      if (/^(selector|:)/.test(kind) && /^[.:]$/.test(tokens[at])) {
        dots += tokens[at] // `.a` and `::before` are one part
        continue
      }
      const token = dots + tokens[at]
      dots = ''
      const close = CLOSE[token.at(-1)]
      if (close) {
        at++
        const inner = token.length > 1 ? token.toLowerCase() : kind + token
        list.push({ kind: inner, open: token, parts: parts(inner, [close]), close })
      } else list.push(token)
    }
    return list
  }
  const statement = () => {
    const name = tokens[at].toLowerCase()
    let end = at
    while (end < tokens.length && !';{}'.includes(tokens[end])) end++
    const colon = tokens[at + 1]?.trim() ? at + 1 : at + 2
    if (tokens[colon] === ':' && (tokens[end] !== '{' || name.startsWith('--'))) {
      const open = `${tokens[at]}:`
      const kind = name.startsWith('--') ? '--' : name.replace(/^-(webkit|moz|ms|o)-/, '')
      at = colon + 1
      return { kind, open, parts: parts(kind, [';', '}']), close: ';' }
    }
    const kind = name[0] === '@' ? name : 'selector'
    const rule = { kind, open: name[0] === '@' ? tokens[at++] : '', parts: parts(kind, [';', '{', '}']), close: ';' }
    if (tokens[at] === '{') {
      at++
      rule.close = { kind: `${kind}{`, open: '{', parts: block(), close: '}' }
      at++
    }
    return rule
  }
  const block = () => {
    const list = []
    while (at < tokens.length && tokens[at] !== '}') {
      if (tokens[at] === ';' || blank(tokens[at])) at++
      else list.push(statement())
    }
    return list
  }
  const sheet = { kind: '{', open: '', parts: [], close: '' }
  for (; at < tokens.length; at++) sheet.parts.push(...block())
  return sheet
}

/** Reports whether a part is a space or a comment. */
const blank = (part) => typeof part === 'string' && /^(\s|\/\*)/.test(part)
const print = (part) => (part.parts ? part.open + part.parts.map(print).join('') + print(part.close) : part)
/** Returns a node and all that are in it. */
const nodes = (node) => (node.parts ? [node, ...node.parts.flatMap(nodes), ...nodes(node.close)] : [])

/** Returns each declaration, selector and at-rule of a stylesheet as a stylesheet of its own. */
export function alone(css) {
  const list = new Set()
  for (const { kind, parts } of nodes(read(css))) {
    for (const part of parts) {
      if (part.kind?.[0] === '@') list.add(print(part))
      else if (part.kind === 'selector' && !kind.includes('keyframes')) {
        const commas = part.parts.flatMap((p, i) => (p === ',' ? [i] : []))
        const selectors = [...commas, part.parts.length].map((end, i) => part.parts.slice(i && commas[i - 1] + 1, end).map(print).join(''))
        for (const selector of selectors) list.add(`${selector.trim()}{color:red}`)
      } else if (part.kind && kind === 'selector{') list.add(`.a{${print({ ...part, close: '' })}}`)
    }
  }
  return [...list]
}

/** Returns the first word of a property's name. */
const family = ({ kind }) => (kind === '--' ? kind : kind.split('-', 1)[0])

const NUMBER = /^([-+]?[\d.]+)([a-z%]*)$/i
const AGAIN = {
  red: ['#f00', 'rgb(255 0 0)', 'RED'], blue: ['#00f', '#0000ffff'], none: ['NONE', '0'], center: ['50%'], left: ['0%'], 0: ['0px', '0%', '-0', 'calc(0px)'],
}
/** Writes a token in another way, which often means the same. */
function again(r, token) {
  if (AGAIN[token] && r.chance(0.7)) return r.pick(AGAIN[token])
  const [, number, unit] = NUMBER.exec(token) ?? []
  if (!number) return r.pick([token.toUpperCase(), token.toLowerCase(), token + token, `"${token}"`, `var(--x,${token})`])
  return r.pick([`calc(${token})`, `calc(${token} + 1px)`, `calc(${token} * 2)`, `+${token}`, `-${token}`, token.toUpperCase(), `${number}.0${unit}`,
    `0${unit}`, number, `${number}px`, `${number}%`, ...(unit === 's' ? [`${number * 1000}ms`] : []), ...(unit === 'deg' ? [`${number / 360}turn`] : [])])
}

const SIMPLE = words('.a .b .c a * & :is(.a) .a:hover .a::before .a,.b .a:is(.b,.c)')
const OUTER = words('@media @media @supports @layer @container @scope @starting-style')
const NOISE = [...'{}()[];:,/&@!.#%*+-<>=~|$^?\\\'"0é \n', '/**/', '!important', '/*! x */', '<!--', 'var(--x)', '\\31 ', '\0']

/**
 * Returns a function that makes a stylesheet with a random generator, of parts of
 * the stylesheets in sheets.
 */
export function stylesheets(sheets) {
  const PARTS = new Map() // by the kind of the node that they are in
  const DECLARATIONS = new Map() // those of style rules, by the first word of their names
  const AT_RULES = new Map() // by their names
  const SELECTORS = new Map() // those of style rules
  for (const css of sheets) {
    // Each text counts once, however often the stylesheets have it
    const add = (lists, name, part) => lists.set(name, (lists.get(name) ?? new Map()).set(print(part), part))
    for (const { kind, parts } of nodes(read(css))) {
      for (const part of parts) {
        if (!blank(part)) add(PARTS, kind, part)
        if (part.kind?.[0] === '@') add(AT_RULES, part.kind, part)
        else if (part.kind === 'selector' && !kind.includes('keyframes')) add(SELECTORS, 'all', { ...part, close: '' })
        else if (kind === 'selector{') add(DECLARATIONS, family(part), part)
      }
    }
  }
  for (const lists of [PARTS, DECLARATIONS, AT_RULES, SELECTORS]) for (const [name, list] of lists) lists.set(name, [...list.values()])

  const anyOf = (r, lists) => r.pick(lists.get(r.pick([...lists.keys()])))

  /** Returns parts that a place of this kind can have, in an order that they never had. */
  function some(r, kind, depth = 0) {
    const list = PARTS.get(kind)
    if (!list) return []
    const between = kind.endsWith('{') ? [''] : /^(selector|:)/.test(kind) ? ['', '', '', ' ', ',', '>'] : [' ', ' ', ' ', ' ', ',', '/', '']
    return r.list(1, 5, () => {
      const part = r.pick(list)
      return part.parts && depth < 3 && r.chance(0.3) ? { ...part, parts: some(r, part.kind, depth + 1) } : part
    }).flatMap((part) => [r.pick(between), part]).slice(1)
  }

  /** A rule, or some declarations that belong together, with other parts. */
  function invented(r) {
    const other = (node) => print({ ...node, open: `${node.open} `, parts: some(r, node.kind) })
    const declaration = anyOf(r, DECLARATIONS)
    return r.choose([
      [4, () => {
        const list = [declaration, ...r.list(0, 2, () => r.pick(DECLARATIONS.get(family(declaration))))]
        return `.a{${list.map((d) => (r.chance(0.7) ? other(d) : print(d))).join('')}}`
      }],
      [2, () => `${some(r, 'selector').map(print).join('')}{${print(declaration)}}`],
      [3, () => other(r.pick(AT_RULES.get(r.chance(0.5) ? r.pick(['@media', '@supports', '@container', '@property']) : r.pick([...AT_RULES.keys()]))))],
    ])
  }

  /** One of the stylesheets with some changes. */
  function changed(r) {
    const sheet = read(r.pick(sheets))
    for (let n = r.upTo(3); n >= 0; n--) {
      const { kind, parts } = r.pick(nodes(sheet))
      const at = r.upTo(Math.max(0, parts.length - 1))
      const other = () => structuredClone(r.pick(PARTS.get(kind) ?? ['']))
      r.choose([
        [4, () => (parts[at] = other())],
        [4, () => typeof parts[at] === 'string' && (parts[at] = again(r, parts[at]))],
        [3, () => parts.splice(at, 0, other())],
        [2, () => parts.splice(at, 1)],
        [2, () => parts.splice(at, 0, ...parts.slice(at, at + 1))],
        [1, () => parts.push(...parts.splice(at, 1))],
      ])
    }
    return print(sheet)
  }

  /** Rules with few selectors and few declarations, so that they join, repeat and replace each other. */
  function repeating(r) {
    const selectors = r.list(1, 4, () => (r.chance(0.7) ? r.pick(SIMPLE) : print(r.pick(SELECTORS.get('all'))).trim()))
    const related = r.pick([...DECLARATIONS.values()])
    const declarations = r.list(1, 5, () => print(r.chance(0.8) ? r.pick(related) : anyOf(r, DECLARATIONS)))
    const outer = r.pick(AT_RULES.get(r.pick(OUTER)) ?? AT_RULES.get('@media'))
    const rule = (depth) => {
      if (depth < 2 && r.chance(0.15)) return print({ ...outer, close: `{${r.list(1, 3, () => rule(depth + 1)).join('')}}` })
      const block = r.list(1, 3, () => (depth < 2 && r.chance(0.06) ? rule(depth + 1) : r.pick(declarations)))
      return `${r.list(1, r.chance(0.7) ? 1 : 2, () => r.pick(selectors)).join(',')}{${block.join('')}}`
    }
    return r.list(2, 9, () => rule(0)).join('')
  }

  /** Rules in each other, for lists of selectors that some browsers know only in part, and in at-rules that repeat. */
  function nesting(r) {
    const selector = () => (r.chance(0.7) ? r.pick(SIMPLE) : print(r.pick(SELECTORS.get('all'))).trim())
    const declarations = r.list(1, 6, () => print(anyOf(r, DECLARATIONS)))
    const outer = r.list(1, 3, () => r.pick(AT_RULES.get(r.pick(OUTER)) ?? AT_RULES.get('@media')))
    const around = (rules) => print({ ...r.pick(outer), close: `{${rules}}` })
    const rule = (depth) => `${r.list(1, 3, selector).join(',')}{${block(depth)}}`
    const block = (depth) => r.list(1, 3, () => {
      if (depth > 3 || r.chance(0.5)) return r.pick(declarations)
      return r.chance(0.3) ? around(block(depth + 1)) : rule(depth + 1)
    }).join('')
    const rules = r.list(1, 4, () => rule(0))
    return r.list(1, 6, () => (r.chance(0.7) ? around(r.pick(rules)) : r.pick(rules))).join('')
  }

  /** Puts something in that doesn't belong there. */
  function damaged(r, css) {
    const at = r.upTo(css.length)
    return (css.slice(0, at) + r.pick(NOISE) + css.slice(at + r.upTo(1))).toWellFormed() // a file has no halves of characters
  }

  return (r) => {
    const css = r.choose([[1, () => changed(r)], [1, () => invented(r)], [1, () => repeating(r)], [1, () => nesting(r)]])
    return r.chance(0.1) ? damaged(r, css) : css
  }
}
