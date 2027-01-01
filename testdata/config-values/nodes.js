// What plugins do with the packages postcss, postcss-selector-parser and picocolors, whose
// functions the reader has in Go, and with Tailwind's own function for plugins. One property
// per case, as in values.ts. Random changes of stylesheets and selectors are in
// ../random/programs.json.gz.
const postcss = require('postcss')
const { parse, rule, decl, atRule, comment, list } = require('postcss')
const parser = require('postcss-selector-parser')
const pc = require('picocolors')
const plugin = require('tailwindcss/plugin')
const CSS = '/* note */\n.card, .box {\n  color: red;\n  &:hover { top: 0 !important }\n}\n@media print {\n  .card { --size: 1px }\n}\n'
const noted = (f) => { const log = []; const end = f((v) => { log.push(v); return v }); return [log, end] }
const edited = (css, f) => { const root = parse(css); f(root); return root.toString() }
const caught = (f) => { try { return f() } catch { return 'caught' } }
const selector = (text, f) => parser(f).processSync(text)
const fn = () => {}, config = { theme: { extend: { spacing: { a: '1px' } } } }

module.exports = {
  // ---- stylesheets ----
  read: noted((log) => { parse(CSS).walk((n, i) => { log([i, n.type, n.parent.type, n.selector ?? n.params ?? n.prop ?? n.text]) }) }),
  // As a plugin makes them that has a copy of PostCSS in its bundle.
  bundled: edited(CSS, (root) => {
    class Node { constructor(props) { this.raws = {}; for (const k in props) this[k] = props[k] } }
    class Comment extends Node { constructor(props) { super(props); this.type = 'comment' } }
    class Declaration extends Node { constructor(props) { super(props); this.type = 'decl' } }
    root.nodes[1].append(new Comment({ text: 'error' }))
    root.last.first.prepend(new Declaration({ prop: 'left', value: '1px' }), new Comment({ text: 'a' }))
  }),
  escaped: ['a', 'a/2', '2xl:a.5'].map((name) => { const node = parser.className(); node.value = name; const { raws } = node; node.value = 'b'; return [raws?.value, node.raws?.value, node.toString()] }),
  parts: ((root) => [root.first.type, root.last.name, root.nodes.length, root.nodes[1].selectors, root.nodes[1].first.value, root.last.first.last.variable, root.parent, root.first.nodes])(parse(CSS)),
  importance: ((r) => [r.first.important, r.last.important, r.last.value])(parse('.a { top: 0; left: 0!important }').first),
  filtered: noted((log) => {
    const root = parse(CSS)
    root.walkDecls(/^--/, (d) => { log(d.prop) })
    root.walkDecls('color', (d) => { log(d.value) })
    root.walkRules(/^\.card/, (r) => { log(r.selector) })
    root.walkRules('.card', (r) => { log(r.selectors) })
    root.walkAtRules('media', (r) => { log(r.params) })
    root.walkComments((c) => { log(c.text) })
  }),
  stopped: noted((log) => { parse(CSS).walkRules((r) => log(r.selector) !== '.card, .box') }),
  renamed: edited(CSS, (root) => root.walkRules((r) => { r.selector = r.selector.replace(/\.card/g, '.tw-card') })),
  listed: edited(CSS, (root) => root.walkRules((r) => { r.selectors = r.selectors.map((s) => `.dark ${s}`) })),
  separated: ['.a{}', '.a {}', '.a\n{}', '.a,.b{}', '.a,\n  .b {}'].map((css) => edited(css, (root) => { root.first.selectors = ['.x', '.y'] })),
  removed: edited(CSS, (root) => root.walkDecls((d) => { d.remove() })),
  replaced: edited(CSS, (root) => root.walkDecls('top', (d) => { d.replaceWith({ prop: 'inset', value: '0' }, decl({ prop: 'left', value: '1px' })) })),
  replacedByItself: edited('.a { top: 0; left: 1px }', (root) => root.first.first.replaceWith(root.first.first, 'right: 0', comment({ text: 'two' }), { prop: 'z-index', value: 1 })),
  wrapped: edited(CSS, (root) => { const at = atRule({ name: 'layer', params: 'base' }); at.append(root.nodes); root.append(at) }),
  copied: edited('.a { top: 0 }', (root) => { root.append(root.first.clone({ selector: '.b' })); root.first.cloneBefore({ selector: '.c' }); root.last.after('.d { left: 0 }') }),
  moved: edited('.a { top: 0; left: 1px }\n.b { right: 0 }', (root) => { root.last.prepend(root.first.last); root.first.append(root.last.last) }),
  inserted: edited('.a { top: 0 }', (root) => { const r = root.first; r.insertBefore(0, 'left: 0'); r.insertAfter(r.last, [decl({ prop: 'a', value: 'b' }), comment({ text: 'c' })]) }),
  loops: noted((log) => {
    const root = parse('.a { b: 1; c: 2; d: 3 }').first
    log(root.each((d, i) => { log(d.prop + i); if (i < 2) d.before({ prop: 'x', value: i }); return i < 9 }))
    return [root.toString(), root.every((d) => d.type === 'decl'), root.some((d) => d.prop === 'c'), root.index(root.last), root.last.prev().prop, root.first.next().value, root.last.next()]
  }),
  made: [rule({ selector: '.a' }), rule({ selectors: ['.a', '.b'], nodes: [{ prop: 'top', value: 0 }] }), decl({ prop: 'top', value: '0', important: true }), comment({ text: 'a' }),
    atRule({ name: 'x' }), atRule({ name: 'x', params: 'y', nodes: [] }), postcss.root(), postcss.root().append('.a { top: 0 }', '.b { left: 0 }')].map(String),
  madeOfText: edited('', (root) => { root.append('.a { color: red }\n\n.b { top: 0 }'); root.prepend('@media print { .c { left: 0 } }') }),
  same: ((root) => [root.first === root.nodes[0], root.first.parent === root, root.last.first.root() === root, root.clone() === root])(parse(CSS)),
  lists: [list.comma('a, b(c, d) "e, f"'), list.space('1px  solid rgb(1, 2, 3)'), list.comma(''), list.comma('a,, b ,'), list.comma('a/* , */ (/* ) */, b), c /* ,'), list.space(' a\r\nb\f /* c d */ '), list.space('\r')],
  mistakes: [caught(() => parse('.a {')), caught(() => parse('}')), caught(() => postcss.root().after('.a {}')), caught(() => parse('').first.remove())],
  live: noted((log) => { // the list of a node's nodes changes with the node
    const { first } = parse('.a { b: 1; c: 2; d: 3 }'), { nodes } = first
    nodes[0].remove()
    first.append('e: 4')
    log([nodes.map(String), nodes === first.nodes, nodes.length, [...nodes].length])
    for (const d of nodes) { log(d.prop); if (d.prop === 'c') d.remove() }
    nodes.forEach((d, i) => { log(d.prop + i); d.cloneBefore({ prop: 'x' }) })
    first.removeAll()
    return [nodes.length, first.nodes.length]
  }),
  assigned: [
    edited('.a { b: 1; c: 2 }\n.d { e: 3 }', (root) => { root.first.nodes = root.first.nodes.filter((d) => d.prop !== 'b'); root.nodes = [...root.nodes].reverse() }),
    edited('.a { b: 1; c: 2 }', ({ first }) => { first.nodes = first.nodes.map((d) => (d.prop === 'b' ? comment({ text: d.toString() }) : d)); first.last.before('x: y') }),
    edited(CSS, (root) => { root.nodes = [comment({ text: 'scoped' }), atRule({ name: 'scope', params: '(.box)', nodes: root.nodes })] }),
    noted((log) => { const { first } = parse('.a { b: 1; c: 2 }'), [b] = first.nodes, d = decl({ prop: 'd', value: '4' }); first.nodes = [d]; log([b.parent === first, String(b.next()), d.parent === first]); return String(first) }),
  ],
  // Properties that PostCSS doesn't know, such as marks for what a plugin has seen
  marked: noted((log) => {
    const seen = Symbol('seen'), root = parse('.a { b: 1 }\n@media print { .c { d: 2 } }'), { first, last } = root
    log([first.seen, first[seen], 'seen' in first, first.hasOwnProperty('seen'), typeof first.seen, first.length, root.then])
    first.seen = 1
    first[seen] = 2
    first.go = () => 3
    const copy = first.clone({ other: null })
    log([first.seen, first[seen], 'seen' in first, first.hasOwnProperty('seen'), copy.seen, copy[seen], copy.go(), copy.other, first.other, parse(String(first)).first.seen])
    log([delete first.seen, first.seen, 'seen' in first, delete first.none, copy.seen])
    root.walk((n) => { if (n.type !== 'decl') n.prop = 'p'; if (n.type !== 'rule') n.selector = '.s'; if (n.nodes) n.nodes = n.nodes.flatMap((m) => [m.clone({ prop: '-x-' + m.prop }), m]) })
    log([first.prop, last.selector, last.first.prop, last.first.selector, first.first.assign({ value: '4', seen: true }).seen])
    return String(root)
  }),
  takenOver: ((d, r = rule({ selector: '.a', nodes: [d] })) => { d.value = 'w'; return [String(r), d.parent === r, r.first === d, rule({ selector: '.b', nodes: r.nodes }).first === d] })(decl({ prop: 'b', value: 'c' })),
  instances: [parse(CSS), rule({ selector: 'a' }), atRule({ name: 'x' }), decl({ prop: 'a', value: 'b' }), comment({ text: 'c' }), {}].map((n) =>
    ['Root', 'Rule', 'AtRule', 'Declaration', 'Comment', 'Container', 'Node'].filter((name) => n instanceof postcss[name]).join()),
  constructed: [new postcss.Rule({ selector: '.a', nodes: [new postcss.Declaration({ prop: 'a', value: 1 })] }), new postcss.AtRule({ name: 'x', nodes: [] }), new postcss.Comment({ text: ' a ' }), new postcss.Root()].map((n) => [n.type, String(n)]),
  abilities: [parse(CSS), rule({ selector: 'a' }), atRule({ name: 'x' }), decl({ prop: 'a', value: 'b' }), comment({ text: 'c' })].map((n) => ['append', 'walk', 'some', 'remove', 'clone'].map((name) => typeof n[name]).join()),
  packages: [postcss.default === postcss, postcss.parse === parse, typeof postcss, typeof parser, typeof pc.bold, parser.default === parser],

  // ---- selectors ----
  classes: selector('.a:hover > .b\\/2, #c .d', (root) => { root.walkClasses((c) => { c.value = `tw-${c.value}` }) }),
  escaped: selector('.a', (root) => { root.walkClasses((c) => { c.value = 'md:w-1/2.5' }); root.first.append(parser.className({ value: '1x' }), parser.id({ value: 'a:b' })) }),
  kinds: noted((log) => { parser((root) => { root.walk((n) => { log([n.type, n.type === 'attribute' ? String(n) : n.value]) }) }).processSync('a.b#c > *::before:not(.d) [e=f] &:nth-child(2n + 1)') }),
  walkInWalk: noted((log) => { parser((root) => root.first.each((n, i) => {
    log(`${n}${i}`)
    root.first.each((other) => { if (n.value === 'b' && other.type === 'pseudo') other.remove() })
    if (n.value === 'a') n.remove()
  })).processSync('.a.b:hover.c.d') }),
  toTheEnd: ['.a::before', '.a:hover::after, .b', 'a'].map((s) => selector(s, (root) => root.each((sel) => {
    const at = sel.nodes.findIndex((n) => parser.isPseudoElement(n))
    const state = parser.pseudo({ value: ':focus' })
    if (at < 0) sel.append(state)
    else sel.insertBefore(sel.at(at), state)
  }))),
  inside: ['.a', '.a .b, .c'].map((s) => { const where = parser.pseudo({ value: ':where' }); where.append(...parser().astSync(s).nodes.map((n) => n.clone())); return where.toString() }),
  scoped: selector('.a, .b > .c', (root) => root.each((sel) => { sel.prepend(parser.combinator({ value: ' ' })); sel.prepend(parser.className({ value: 'scope' })) })),
  spaces: [' .a  ,  .b ', '.a\n>\n.b', '.a   .b', '.a>.b'].map((s) => [selector(s, () => {}), parser().astSync(s).nodes.map((n) => n.toString().trim())]),
  changed: ((root) => { const [first, second] = root.nodes; first.last.remove(); second.first.replaceWith(parser.tag({ value: 'div' }), parser.nesting()); return [root.toString(), root.length, first.length, first.first.next()] })(parser().astSync('.a.b, .c .d')),
  transformed: [parser((root) => root.first.first.value).transformSync('.a .b'), parser((root) => root.length).transformSync('a, b, c')],
  guards: parser().astSync('a.b#c>*:d::e').first.map((n) => ['isTag', 'isClassName', 'isIdentifier', 'isCombinator', 'isUniversal', 'isPseudo', 'isPseudoClass', 'isPseudoElement'].filter((is) => parser[is](n)).join()),
  names: [parser.CLASS, parser.PSEUDO, parser.COMBINATOR, parser.ATTRIBUTE, parser.UNIVERSAL],
  wrong: [':is(', '.', '.a:', '.a..b', '(', '.a > '].map((s) => caught(() => parser().astSync(s).toString())),

  // ---- others ----
  colored: [pc.red('note').includes('note'), pc.bold(pc.blue('a') + 1).includes('a')],
  plugin: ((p) => [Object.keys(p), p.handler === fn, p.config === config, plugin(fn).config, plugin(fn, config).config.theme.extend.spacing.a])(plugin(fn, config)),
  pluginWithOptions: ((make) => { const made = make({ size: 2 }); return [typeof make, made.__options, typeof made.handler, made.config, make().config, make.__isOptionsFunction] })(
    plugin.withOptions((o) => () => o, (o) => ({ theme: { size: (o ?? { size: 1 }).size } }))),
  handlers: noted((log) => { const inner = plugin(({ addBase }) => addBase({ a: 1 })); plugin((api) => inner.handler({ ...api, addBase: (styles) => log(styles) })).handler({ other: 1 }) }),
}
