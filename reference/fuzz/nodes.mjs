// Makes programs that change stylesheets with postcss, and selectors with
// postcss-selector-parser, as plugins do in the functions of variants. Others run
// plugins of PostCSS on stylesheets, and with postcss-js on objects.
import { lines, words } from './random.mjs'

/** What the programs of this kind also start with. */
export const NODES = `
const styleText = (n) => [n.selector, n.name, n.params, n.prop, n.value, n.important, n.text].filter((x) => x !== undefined).join('|')
const selectorText = (n) => (n.type === 'attribute' || n.value === undefined ? '' : n.value)
const changed = (text) => {
  const tree = (n, depth = 0) => depth > 9 ? '...' : n.type + '<' + text(n) + '>' + (n.nodes ? '(' + n.nodes.map((c) => tree(c, depth + 1)).join(' ') + ')' : '')
  const note = (v) => Array.isArray(v) ? '[' + v.map(note).join(' ') + ']' : v && v.type ? tree(v) : String(v)
  return (root, change) => {
    const log = []
    let steps = 0
    const result = change(root, (v) => log.push(note(v)), () => steps++ < 25)
    return [result, note(result), ...log].join(' | ')
  }
}
const CLASSES = ['Rule', 'AtRule', 'Declaration', 'Comment', 'Root', 'Container', 'Node']
const METHODS = ['append', 'each', 'walkDecls', 'some', 'index', 'removeAll', 'remove', 'before', 'clone', 'next']
`

const quote = (text) => JSON.stringify(text).replace(/[<>\u2028\u2029]/g, (c) => '\\u' + c.charCodeAt(0).toString(16).padStart(4, '0'))

// ---- stylesheets ----

const PROPERTIES = words('color margin --x --scrollbar-a padding-top -webkit-user-select $v background')
const VALUES = ['red', '1px 2px', 'var(--a, 1px)', '#fff', "url('a.png')", '"x"', 'calc(1px + 2%)', 'a, b']
const SELECTORS = ['.a', '.b:hover', 'a, b', '.c > .d', '&:focus', 'x,\ny', '.md\\:a', '*', ':is(.a, .b) c', '.a.b']
const AT_RULES = [['media', '(min-width: 1px)'], ['supports', '(display: grid)'], ['layer', 'base'], ['apply', 'a b'], ['media', 'print'],
  ['font-face', ''], ['tailwind', 'base'], ['container', 'x (width > 1px)']]
const COMMENTS = ['/* c */', '/*c*/', '/**/', '/* a\n b */', '/*! x */']
const WRONG_STYLES = ['.a {', '}', '.a { color }', '/* x', '.a { color: red; b', '@media { ', '"x', '', ' ', ';', 'a: b', '.a{}}']
const LISTS = ['a, b(c, d) "e, f"', 'a  b\tc', '', ' a ,', 'x "y z" (1 2)', "a\\, b 'c", '(a']

/** What a program can do with the node n of a stylesheet, at the position i. ADD is something new. */
const STYLE_STEPS = lines(`
  if (n.type === 'decl') n.prop += '-x'
  if (n.type === 'decl') n.value = n.value + ' y'
  if (n.type === 'decl') n.important = !n.important
  if (n.type === 'decl') n.important = true
  if (n.type === 'rule') n.selector = n.selector + ':x'
  if (n.type === 'rule') n.selector = n.selectors.map((s) => s + ' > *').join(', ')
  if (n.type === 'rule') n.selectors = n.selectors.map((s) => '.z ' + s)
  if (n.type === 'rule') n.selectors = ['.a', '.b']
  if (n.type === 'rule') n.selectors = n.selectors.slice(0, 1)
  if (n.type === 'atrule') n.name = 'y'
  if (n.type === 'atrule') n.params = 'y'
  n.remove()
  n.replaceWith(ADD)
  n.replaceWith(ADD, ADD)
  n.replaceWith(n, ADD, ADD)
  n.replaceWith(ADD, n)
  n.replaceWith()
  n.before(ADD)
  n.after(ADD)
  n.parent.insertBefore(n, ADD)
  n.parent.insertAfter(n, n.clone())
  n.parent.insertBefore(0, ADD)
  n.parent.insertAfter(n.parent.index(n), ADD)
  n.parent.append(n)
  n.parent.append(n.clone())
  n.parent.removeChild(n)
  n.parent.removeChild(0)
  if (n.parent.parent) n.parent.parent.append(n)
  if (n.nodes) n.append(ADD)
  if (n.nodes) n.append(ADD, ADD)
  if (n.nodes) n.prepend(ADD, ADD)
  if (n.nodes) n.removeAll()
  if (n.type === 'decl') n.cloneBefore({ value: 'k' })
  if (n.type === 'rule') n.cloneAfter({ selector: '.k' })
  n.cloneAfter()
  log(n.next())
  log(n.prev())
  log(n.parent)
  log(n.root())
  log([n.variable, n.selectors, n.important])
  log([n.first, n.last, n.nodes])
  log([i, n.parent.index(n), n.parent.nodes.length])
  log(String(n) + n.toString())
  log(CLASSES.map((c) => n instanceof postcss[c]))
  log(METHODS.map((name) => typeof n[name]))
  if (i > 1) return false
  return true
  return 5
`)
/** Plugins put marks on nodes, such as one for what they have seen. go4wind reads those that are not in raws. */
const MARK_STEPS = lines(`
  if (n.seen) return; n.seen = true; log(n.seen)
  n.seen = (n.seen || 0) + 1; log([n.seen, n.clone().seen])
  n[Symbol.for('seen')] = i; log([n[Symbol.for('seen')], n.clone()[Symbol.for('seen')]])
  log([n.clone({ seen: i }).seen, n.seen, n[Symbol.for('seen')], n.other])
  log(['seen' in n, 'x' in n, n.hasOwnProperty('seen')])
  n.selector = '.s'; n.value = 'v'; log([n.selector, n.value])
  n.prop = 'p'; n.text = 't'; log([n.prop, n.text, n.clone().prop, n.selector])
  log(n.clone({ prop: 'p', seen: 'x' })); n.important = i > 0; log(n.important)
  delete n.seen; log([n.seen, 'seen' in n])
  n.walked = i; log(n.walked)
  n.raws.seen = (n.raws.seen || 0) + 1; log([n.raws.seen, n.clone().raws.seen])
  log(['seen' in n.raws, Object.keys(n).includes('seen'), Object.keys(n.raws).includes('seen')])
  n.assign({ seen: 'x', prop: 'p' }); log([n.seen, n.prop])
  if (n.parent) { const p = n.parent; n.parent = undefined; log([n.next(), n.root() === n]); n.parent = p; log(n.next()) }
`)
/** What it can do with the list of nodes that n has, which changes with n. NEW is a new node, and STEP one of the steps above. */
const LIST_STEPS = lines(`
  { const l = n.nodes; STEP; log([l, l === n.nodes, l && l.length]) }
  if (n.parent) { const p = n.parent, l = p.nodes; STEP; log([l, l === p.nodes, l.length]) }
  if (n.nodes) n.nodes.forEach((n, i) => { if (n.parent) STEP })
  if (n.nodes) for (const m of n.nodes) { if (!more()) break; const n = m; if (n.parent) STEP }
  if (n.nodes) for (let i = 0; i < n.nodes.length && more(); i++) if (n.nodes[i].type === 'decl') n.nodes[i].remove()
  if (n.nodes) n.nodes = n.nodes.filter((m) => m.type !== 'decl')
  if (n.nodes) n.nodes = n.nodes.map((m) => (m.type === 'decl' ? NEW : m))
  if (n.nodes) n.nodes = n.nodes.slice(1)
  if (n.nodes) n.nodes = [...n.nodes].reverse()
  if (n.nodes) n.nodes = [...n.nodes, NEW]
  if (n.nodes) n.nodes = n.nodes.flatMap((m) => [NEW, m])
  if (n.nodes) { n.nodes = []; STEP }
  if (n.nodes) { const l = [NEW]; n.nodes = l; l[0].after(ADD); log([l, n, l[0].parent]) }
  if (n.nodes) { const [first] = n.nodes; n.nodes = [NEW]; log([n, first && first.parent, first && first.next()]) }
  log(n.clone({ nodes: [NEW] }))
`)
/** What it can do with the whole one, root. */
const STYLESHEET_STEPS = lines(`
  { const n = root, i = 0; LIST }
  { const n = root, i = 0; LIST }
  { const m = NEW, rule = postcss.rule({ selector: '.u', nodes: [m, NEW] }); log([rule, m.parent]); root.append(rule); log(m.root()) }
  { const rule = postcss.rule({ selector: '.u', nodes: root.nodes }); log([rule, root]); root.append(rule) }
  { const m = postcss.atRule({ name: 'media', params: 'print' }); m.append(root.nodes); root.append(m) }
  root.append(ADD)
  root.prepend(ADD)
  if (root.first) root.first.remove()
  if (root.first) root.first.after(root.last)
  if (root.first) root.first.before(root.last.clone())
  if (root.first) root.first.replaceWith(root.last)
  root = root.clone()
  for (const n of root.nodes) log(n.type + n)
  log([root.first, root.last, root.nodes[1], root.type, root.parent, root.selector, root.index(root.last)])
  log([root.every((n) => n.type === 'rule'), root.some((n) => n.type === 'atrule')])
`)

/** Makes random stylesheets, and random steps that change one. */
function sheets(r) {
  const { pick, chance } = r
  const space = () => pick(['\n', '\n  ', ' ', '', '\n\n', '\n    '])
  const declaration = () => pick(PROPERTIES) + pick([': ', ':', ' : ']) + pick(VALUES) + (chance(0.15) ? pick([' !important', '!important']) : '')
  const body = (depth) => r.list(0, 3, () => space() + r.choose([
    [7, () => declaration() + ';'],
    [1, () => pick(COMMENTS)],
    [2, () => (depth < 3 ? node(depth + 1) : declaration() + ';')],
  ])).join('') + (chance(0.3) ? space() + declaration() : '') + space()
  const node = (depth = 0) => r.choose([
    [6, () => `${pick(SELECTORS)}${pick([' ', '', '\n'])}{${body(depth)}}`],
    [3, () => {
      const [name, params] = pick(AT_RULES)
      const start = `@${name}${params ? ' ' + params : ''}`
      return chance(0.2) ? start + ';' : `${start} {${depth < 3 && chance(0.7) ? space() + node(depth + 1) + space() : body(depth)}}`
    }],
    [1, () => pick(COMMENTS)],
  ])
  const sheet = () => (chance(0.04) ? pick(WRONG_STYLES) : r.list(1, 3, () => node()).join(space()) + (chance(0.5) ? space() : ''))

  const nodes = () => (chance(0.3) ? `, nodes: [${chance(0.8) ? pick([`postcss.decl({ prop: 'p', value: 'v' })`, `postcss.rule({ selector: '.r' })`, `{ prop: 'q', value: 'w' }`]) : ''}]` : '')
  const make = (name, of) => (chance(0.25) ? `new postcss.${of}` : `postcss.${name}`)
  const one = () => pick([
    () => `${make('decl', 'Declaration')}({ prop: ${quote(pick(PROPERTIES))}, value: ${pick([quote(pick(VALUES)), '5'])}${chance(0.2) ? ', important: true' : ''} })`,
    () => `${make('rule', 'Rule')}({ selector: ${quote(pick(SELECTORS))}${nodes()} })`,
    () => { const [name, params] = pick(AT_RULES); return `${make('atRule', 'AtRule')}({ name: ${quote(name)}, params: ${quote(params)}${nodes()} })` },
    () => `${make('comment', 'Comment')}({ text: ${quote(pick(['c', 'a b', '']))} })`,
  ])()
  const added = () => pick([
    one,
    one,
    one,
    one,
    () => `postcss.root(${chance(0.7) ? `{ nodes: [postcss.decl({ prop: 'p', value: 'v' })] }` : ''})`,
    () => `postcss.parse(${quote(sheet())})${pick(['', '', '.first', '.nodes'])}`,
    () => quote(pick([sheet(), declaration(), declaration() + ';'])),
    () => pick([`{ prop: 'color', value: 'red' }`, `{ selector: '.a, .b' }`, `{ name: 'media', params: 'print' }`, `{ text: 'x' }`]),
    () => `[postcss.decl({ prop: 'a', value: 'b' }), postcss.comment({ text: 'c' })]`,
  ])()
  const filled = (step) => step.replace(/ADD|NEW|STEP|LIST/g, (what) => ({ ADD: added, NEW: one, STEP: () => filled(pick(STYLE_STEPS)), LIST: () => filled(pick(LIST_STEPS)) })[what]())
  const step = () => filled(pick(chance(0.04) ? MARK_STEPS : chance(0.25) ? LIST_STEPS : STYLE_STEPS))
  const walk = () => {
    const name = pick(words('walkDecls walkDecls walkRules walkRules walkAtRules walkComments walk each'))
    const filters = { walkDecls: ['/^--/', "'color'", '/a/g'], walkRules: ['/a/', "'.a'"], walkAtRules: ["'media'", '/^(media|layer)$/'] }[name]
    return `root.${name}(${filters && chance(0.25) ? pick(filters) + ', ' : ''}(n, i) => { if (!more()) return false; ${r.list(1, 3, step).join('; ')} })`
  }
  const rootStep = () => r.choose([
    [4, walk],
    [1, () => `log(${walk()})`],
    [4, () => filled(pick(STYLESHEET_STEPS))],
    [1, () => `log(postcss.list.${pick(['comma', 'space'])}(${quote(pick(LISTS))}))`],
  ])
  return { sheet, step, rootStep }
}

/** Returns a program that changes a stylesheet. */
export function styles(r) {
  const { sheet, rootStep } = sheets(r)
  return `changed(styleText)(postcss.parse(${quote(sheet())}), (root, log, more) => { ${r.list(1, 3, rootStep).join('; ')}; return root })`
}

// ---- plugins of PostCSS ----

const EVENTS = words('Once OnceExit Root RootExit Rule RuleExit AtRule AtRuleExit Declaration DeclarationExit Comment CommentExit')
const FILTERS = { AtRule: ['media', 'Layer', "'font-face'", "'*'"], Declaration: ['color', "'--x'", 'Margin', "'*'"] }
/** What only a function of a plugin can do. */
const PLUGIN_STEPS = lines(`
  result.warn('w' + result.messages.length)
  log([result.root === root, n === root.first, n === n.proxyOf, n.parent === root])
  if (n.first) log([n.first === n.nodes[0], n.first.parent === n, n.index(n.first), n.some((m) => m === n.last)])
  if (n.nodes) n.nodes.push(5)
  if (n.type === 'decl') n.value = 'v'
  if (n.type === 'rule') n.selector = '.v'
`)
const NAMES = words('color zIndex lineHeight WebkitTransform MozX msFilter --a --aB -webkit-x cssFloat float flex opacity font-size fontSize a1B x-1 z-index tab-size')
const NAMES_OF_RULES = ['.a', '.b', '.a, .b', '&:hover', 'a .b', ':root', '50%', 'from', '@media print', '@layer a, b', '@font-face', '@supports (b)', '@Media  (a) ']
const NAMED = ["'red'", "'1px'", '1', '0', '1.5', '-3', "'5'", "'0.50'", "''", "'x !important'", "'5!IMPORTANT '", 'true', 'false', 'null', 'undefined', '1e21', 'NaN', "['a', 2]", '[]']

/** Returns a program that runs plugins of PostCSS. */
export function plugins(r) {
  const { pick, chance } = r
  const { sheet, step, rootStep } = sheets(r)
  const start = "if (!more()) return; let root = n.root(), i = 0; "
  const handler = (event) => {
    const steps = r.list(1, 2, () => (chance(0.2) ? pick(PLUGIN_STEPS) : /^(Once|Root)/.test(event) ? rootStep() : step()))
    return `(n, { result }) => { ${start}log('${event} ' + styleText(n)); ${steps.join('; ')} }`
  }
  const plugin = () => {
    if (chance(0.15)) return `(n, result) => { ${start}${rootStep()} }`
    const events = r.list(1, 3, () => pick(EVENTS)).map((event) => {
      const filters = FILTERS[event]
      return `${event}: ${filters && chance(0.4) ? `{ ${r.list(1, 2, () => `${pick(filters)}: ${handler(event)}`).join(', ')} }` : handler(event)}`
    })
    return `{ postcssPlugin: 'p', ${chance(0.2) ? `prepare: (result) => ({ ${events.join(', ')} })` : events.join(', ')} }`
  }
  const all = () => `[${r.list(1, 3, plugin).join(', ')}]`
  const object = (depth) => `{ ${r.list(0, 4, () => (depth < 3 && chance(0.5)
    ? `${quote(pick(NAMES_OF_RULES))}: ${object(depth + 1)}`
    : `${quote(pick(NAMES))}: ${pick(NAMED)}`)).join(', ')} }`
  const TOLD = 'log(tries(() => it.css)); log(tries(() => it.messages.map(String)))'
  const [first, last] = chance(0.5) ? [TOLD, ''] : ['', TOLD]
  return `changed(styleText)(postcss.parse(${quote(sheet())}), (root, log, more) => { ${r.choose([
    [5, () => `const it = postcss(${all()}).process(${pick(['root', 'String(root)'])}); ${TOLD}; return tries(() => it.root)`],
    [2, () => `const it = postcss(${all()}).process(root); ${first}; const next = tries(() => postcss(${all()}).process(${pick(['it', 'it.root', 'it.css', 'it.sync()'])})); log(tries(() => next.css)); ${last}; return root`],
    [1, () => `const o = ${object(0)}; root = js.parse(o); log(show(js.objectify(root))); return root`],
    [1, () => `return show(js.objectify(root))`],
    [2, () => `return show(js.sync(${all()})(${pick([() => object(0), () => 'js.objectify(root)'])()}))`],
  ])} })`
}

// ---- variants ----

/** What the function of a variant does in plugins. own() gives the selector the class with the variant in front. */
const VARIANT_STEPS = lines(`
  modifySelectors(({ className }) => \`.\${e(name + separator + className)}:hover\`)
  modifySelectors(({ className }) => \`.on .\${e(name + separator + className)}\`)
  modifySelectors(({ selector }) => own(selector) + ' > *')
  modifySelectors(({ selector }) => \`:is(.x, .y) \${selector}\`)
  container.walkRules((rule) => { rule.selector = own(rule.selector) + ' > * + *' })
  container.walkRules((rule) => { rule.selector = \`.peer:checked ~ \${own(rule.selector)}, .on \${own(rule.selector)}\` })
  container.walkRules((rule) => { rule.selectors = rule.selectors.map((s) => own(s) + ':focus') })
  container.walkRules((rule) => { rule.selector += '::before' })
  container.each((rule) => { rule.selector = \`\${rule.selector}.\${name}\` })
  container.walkDecls((decl) => { decl.important = true })
  container.walkDecls((decl) => { decl.value = \`calc(\${decl.value} * 2)\` })
  container.walkDecls(/color/, (decl) => { decl.cloneBefore({ prop: '--c', value: decl.value }) })
  container.walkDecls((decl) => { if (decl.prop.startsWith('--')) decl.remove() })
  container.walkDecls((decl) => { decl.replaceWith(decl.clone({ prop: '-x-' + decl.prop }), decl) })
  container.walkRules((rule) => { rule.append({ prop: 'outline', value: '0' }) })
  container.walkRules((rule) => { rule.prepend(postcss.decl({ prop: 'content', value: '""' })) })
  container.walkRules((rule) => { rule.append('color: red; /* c */') })
  container.walkRules((rule) => { rule.nodes = rule.nodes.filter((n) => n.type === 'decl' && !n.variable) })
  container.walkRules((rule) => { rule.nodes = [...rule.nodes, postcss.decl({ prop: 'outline', value: '0' })] })
  container.walkRules((rule) => { rule.nodes = rule.nodes.flatMap((n) => [n.clone({ prop: '-x-' + n.prop }), n]) })
  container.walkRules((rule) => { rule.before(rule.clone({ selector: own(rule.selector) + ':focus' })) })
  container.walkRules((rule) => { const at = postcss.atRule({ name: 'media', params: 'print' }); rule.replaceWith(at); at.append(rule) })
  const at = postcss.atRule({ name: 'supports', params: '(display: grid)' }); at.append(container.nodes); container.append(at)
  const at = postcss.atRule({ name: 'media', params: '(min-width: 5px)', nodes: container.nodes }); container.removeAll(); container.append(at)
  const at = new postcss.AtRule({ name: 'supports', params: 'not (a: b)' }); container.each((rule) => { at.append(rule.clone()) }); container.removeAll(); container.append(at)
  const media = postcss.parse('@media print { @supports (a: b) {} }').first; media.first.append(container.nodes); container.append(media)
  container.nodes = [postcss.atRule({ name: 'media', params: 'print', nodes: container.nodes })]
  container.walkAtRules((at) => { at.params += ' and (min-width: 1px)' })
  container.append(postcss.rule({ selector: '.x', nodes: [postcss.decl({ prop: 'top', value: '0' })] }))
  container.removeAll()
`)
const VARIANT_RESULTS = ['', '', '', '', "return '&:active'", "return ['&:active', '@media (min-height: 1px)']", "return '@supports (x: y) { &:active }'", 'return null', 'return container']

/** Returns the function of a variant that changes the container. It needs e and postcss of the plugin API. */
export function variant(r, name) {
  const { rootStep } = sheets(r)
  const steps = r.list(1, 2, () => (r.chance(0.85) ? r.pick(VARIANT_STEPS) : `let root = container, left = 25; const log = () => {}, more = () => left-- > 0, CLASSES = [], METHODS = []; ${rootStep()}`))
  return `({ container, separator, modifySelectors }) => { const name = '${name}', own = (selector) => \`.\${e(name + separator)}\${selector.slice(1)}\`; ${steps.map((step) => `{ ${step} }`).join(' ')} ${r.pick(VARIANT_RESULTS)} }`
}

// ---- selectors ----

const CLASSES = [...words(String.raw`a b-c md\:x w-1\/2 _x -a x\.5 A a1 \[x\] é \#b --x \2d`), String.raw`\31 0`, String.raw`a\ b`]
const PSEUDOS = words(':hover ::before :first-child ::marker :focus-within ::file-selector-button :root ::-webkit-scrollbar :host')
const FUNCTIONS = words(':is :not :where :has :host ::slotted :-moz-any ::part')
const OTHERS = [':nth-child(2n+1)', ':nth-child(2n + 1)', ':nth-child( odd )', ':lang(en)', ':not()', ':nth-child(2 of .a)', ':nth-last-of-type(-n+3)', '::part(foo bar)']
const ATTRIBUTES = ['[dir="rtl"]', '[open]', "[type='text']", '[data-x]', '[href^="http"]', '[aria-expanded=true]', '[class~="lead"]', '[a]', '[a-b="c d"]',
  '[a="b" i]', "[a='b' s]", '[type="A" I]', '[a=b i]', '[a=""]', '[lang|=en]', '[a$="-1"]', '[a_b*=c-1 s]']
const COMBINATORS = [' ', ' ', ' ', ' > ', '>', ' + ', '+', '~', ' ~ ', '  ', ' >', '> ', '\n', ' >> ']
const WRONG_SELECTORS = [...words(`.a, , . # : :: .a: .1a ( ) .a( .a) [ [a :is( :is(.a .a..b !x @media % 50% $x = .a^b :not :not(,) :is(.a,) .a,,.b &-x .a& a& &a ** *a [a]b :a()b`),
  '', '.a >', '> .a', '.a > > .b']
const KINDS = words('isClassName isPseudo isPseudoElement isPseudoClass isTag isCombinator isAttribute isIdentifier isNesting isUniversal isSelector isRoot isNamespace isContainer isNode')

/** What a program can do with the node n of a selector, at the position i. ADD is a new node. */
const NODE_STEPS = lines(`
  n.value = 'x:' + n.value
  n.value = 'y'
  n.value = String(n.value).toUpperCase()
  if (n.type === 'pseudo') n.value = ':where'
  if (n.type === 'class') return false
  n.parent.insertBefore(n, ADD)
  n.parent.insertAfter(n, ADD)
  n.parent.append(n.clone())
  n.parent.prepend(n.clone({ value: 'z' }))
  n.parent.prepend(ADD)
  n.parent.removeChild(n)
  n.parent.removeChild(n.parent.last)
  n.remove()
  n.replaceWith(ADD)
  n.replaceWith(ADD, ADD)
  if (n.nodes) n.removeAll()
  if (n.nodes) n.append(ADD)
  if (n.parent.parent) n.parent.parent.insertAfter(n.parent, n.parent.clone())
  if (n.each) n.each((m, j) => { log(j + m.type) })
  log(n.next())
  log(n.prev())
  log([i, n.parent.index(n), n.parent.length, n])
  log([n.parent.first === n, n.parent.last === n, n.parent.at(1) === n])
  log(String(n) + n.toString())
  if (i > 1) return false
  return true
`)
/** What it can do with the whole one, root. */
const SELECTOR_STEPS = lines(`
  root.first.append(ADD)
  root.first.prepend(ADD)
  root.append(root.first.clone())
  root.append(parser.selector())
  root.first.nodes.push(ADD)
  root.first.nodes.reverse()
  root.first.nodes.splice(0, 1)
  root.first.sort((a, b) => a.type < b.type ? -1 : a.type > b.type ? 1 : 0)
  log([root.first, root.last, root.length, root.at(1), root.type, root.value, root.parent])
  log([root.first.map((n) => n.type).join('+'), root.first.filter((n) => n.type !== 'class').length, root.first.reduce((a, n) => a + n.type[0], '')])
  log([root.first.some((n) => n.type === 'pseudo'), root.first.every((n) => n.type === 'class')])
  for (const n of root.first.nodes) log(n.type + n)
  for (const [i, n] of [...root.first.nodes].reverse().entries()) { log(i + n.type); if (n.type !== 'pseudo') break }
`)

/** Returns a program that changes a selector. */
export function selectors(r) {
  const { pick, chance, upTo } = r
  const pad = (s) => (chance(0.1) ? ' ' : '') + s + (chance(0.1) ? ' ' : '')
  const compound = (depth) => {
    const start = chance(0.35) ? pick(words('a div h1 * & svg x-y')) : ''
    return start + r.list(start ? 0 : 1, 3, () => r.choose([
      [5, () => '.' + pick(CLASSES)],
      [1, () => '#' + pick(['id', 'c\\:d', '_1', 'x-1'])],
      [1, () => pick(ATTRIBUTES)],
      [3, () => pick(PSEUDOS)],
      [2, () => (depth > 2 ? pick(PSEUDOS) : `${pick(FUNCTIONS)}(${pad(list(depth + 1))})`)],
      [0.4, () => pick(OTHERS)],
    ])).join('')
  }
  const complex = (depth) => (depth && chance(0.05) ? pick(['> ', '+ ', '~']) : '') + compound(depth) + r.list(0, upTo(2), () => pick(COMBINATORS) + compound(depth)).join('')
  const list = (depth) => r.list(1, pick([1, 1, 1, 2, 3]), () => complex(depth)).join(pick([', ', ',', ' , ', ',\n']))
  const selector = () => quote(chance(0.05) ? pick(WRONG_SELECTORS) : pad(list(0)))

  const added = () => pick([
    () => `parser.className({ value: ${quote(pick(['new', 'md:n', '1x', 'a b', '-', 'x/y', 'é']))} })`,
    () => `parser.pseudo({ value: ${quote(pick(PSEUDOS))} })`,
    () => `parser.combinator({ value: ${quote(pick([' ', '>', '+', ' > ']))} })`,
    () => `parser.${pick(['tag', 'id'])}({ value: ${quote(pick(['b', 'x:y', 'h1']))} })`,
    () => `parser.${pick(['universal', 'nesting', 'selector', 'root'])}()`,
    () => `parser().astSync(${selector()})${pick(['', '.nodes[0]'])}`,
    () => `parser((root) => root.first.first).transformSync(${selector()})`,
  ])()
  const filled = (step) => step.replace(/ADD/g, added)
  const walk = () => {
    const name = pick(words('walkClasses walkClasses walkPseudos walkTags walkIds walkCombinators walkAttributes walkUniversals walkNesting walk walk each'))
    return `root.${name}((n, i) => { if (!more()) return false; ${r.list(1, 3, () => filled(pick(NODE_STEPS))).join('; ')} })`
  }
  const steps = r.list(0, 3, () => r.choose([
    [5, walk],
    [5, () => filled(pick(SELECTOR_STEPS))],
    [1, () => `root.walk((n) => { log([${r.list(3, 3, () => `parser.${pick(KINDS)}(${pick(['n', 'n', 'n.parent', 'n.next()'])})`).join(', ')}]) })`],
  ])).join('; ')
  const result = pick(['root.first', 'root.length', "'x'", 'root', 'undefined'])
  return r.choose([
    [7, () => `changed(selectorText)(parser().astSync(${selector()}), (root, log, more) => { ${steps}; return root })`],
    [2, () => `changed(selectorText)(${selector()}, (text, log, more) => parser((root) => { ${steps} }).processSync(text))`],
    [1, () => `changed(selectorText)(${selector()}, (text, log, more) => parser((root) => { ${steps}; return ${result} }).transformSync(text))`],
  ])
}
