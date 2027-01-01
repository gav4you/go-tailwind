// How PostCSS runs plugins, and the package postcss-js, which the reader has in Go. One
// property per case, as in nodes.js.
const postcss = require('postcss')
const js = require('postcss-js')
const parser = require('postcss-selector-parser')
const CSS = '/* note */\n.card, .box {\n  color: red;\n  &:hover { top: 0 !important }\n}\n@media print {\n  .card { --size: 1px }\n}\n'
const caught = (f) => { try { return f() } catch (e) { return ['caught', typeof e === 'string' ? e : e instanceof Error] } }
const noted = (f) => { const log = []; const end = f((...v) => { log.push(v.length > 1 ? v : v[0]) }); return [log, end] }
const plugin = (own) => ({ postcssPlugin: 'test', ...own })
const run = (css, ...plugins) => postcss(plugins).process(css, { from: undefined }).css
const name = (n) => n.selector ?? n.prop ?? n.name ?? n.text ?? n.type
const EVENTS = ['Once', 'Root', 'Rule', 'AtRule', 'Declaration', 'Comment', 'OnceExit'].flatMap((e) => (/^Once/.test(e) ? [e] : [e, e + 'Exit']))
const prefixed = (prefix) => {
  const f = parser((root) => { root.walkClasses((c) => { c.value = prefix + c.value }) })
  return plugin({ Once(root) { root.walkRules((r) => { r.selector = f.processSync(r.selector) }) } })
}
const COMPONENTS = {
  '.btn': { display: 'inline-flex', zIndex: 1, '&:hover, .btn-group > &': { '--focus': '1px', WebkitTransform: 'none' }, '@media (hover: hover)': { '&:focus': { outline: '2px solid' } } },
  ':where(.btn:not(.md\\:x))': { padding: ['1px', 'calc(1px + 2px)'], lineHeight: 1.5 },
}

module.exports = {
  // ---- running plugins ----
  prefix: run(CSS, prefixed('tw-')),
  object: js.sync(prefixed('d-'))(COMPONENTS),
  order: noted((log) => run(CSS, plugin(Object.fromEntries(EVENTS.map((e) => [e, (n) => { log(e + ' ' + name(n)) }]))))),
  again: noted((log) => run('.a { b: 1 }', plugin({ // what changes is visited again
    Rule: (r) => { log(r.selector); if (r.nodes.length < 3) r.append({ prop: 'x' + r.nodes.length, value: 'y' }) },
    Declaration: (d) => { log(d.prop + d.value); if (d.value === 'y') d.value = 'z' },
  }))),
  marks: noted((log) => [ // the text of a declaration is a change that PostCSS sees, and the others are not
    run('.a { b: 1 }', plugin({ Declaration: (d) => { log(d.prop); if (d.done) return; d.done = true; d.cloneBefore({ prop: '-x-' + d.prop }) } })),
    run('.a { b: 1 }', plugin({ Rule: (r) => { log(r.selector); if (r._seen) return; r._seen = true; r.selector += ', .b' } })),
    run('.a { b: 1 }', plugin({ RuleExit: (r) => { log(r.prop); r.prop = 'x' } }), plugin({ DeclarationExit: (d) => { log(d.text); d.text = 'x' } })),
  ]),
  filters: noted((log) => run('@media print { .a { COLOR: red; top: 0 } } @layer x;', plugin({
    AtRule: { media: (r) => log('media', r.params), LAYER: (r) => log('layer'), '*': (r) => log('any', r.name) },
    Declaration: { color: (d) => log(d.prop), '*': (d) => log('any', d.prop) },
  }))),
  kinds: [
    run('a { b: c }', (root) => { root.first.selector = 'd' }),
    run('a { b: c }', Object.assign(() => plugin({ Declaration: (d) => { d.prop = 'x' } }), { postcss: true })),
    run('a { b: c }', { postcss: (root) => { root.first.remove() } }),
    run('a { b: c }', postcss([(root) => { root.append('d {}') }]).use((root) => { root.append('e {}') })),
    postcss((root) => root.append('d {}'), (root) => { root.append('e {}') }).process('a {}').css,
    postcss([(root) => { root.append('d {}') }]).plugins.length,
  ],
  helpers: noted((log) => run('a { b: c }', plugin({
    Rule(r, { Rule, decl, list, result, postcss: all }) {
      log(r instanceof Rule, all === postcss, list.space('a b'), result.root === r.parent, Object.keys(result.opts), result.processor.plugins.length, result.lastPlugin.postcssPlugin)
      if (r.nodes.length < 2) r.append(decl({ prop: 'd', value: 'e' }))
    },
  }))),
  prepared: noted((log) => {
    const all = postcss([plugin({ Rule: () => log('not this'), prepare(result) { let n = 0; log(this.postcssPlugin, result.root.first.selector); return { Rule: () => { n++ }, OnceExit: () => { log(n) } } } })])
    return [all.process('a{} b{}').css, all.process('c{}').css]
  }),
  late: noted((log) => { // plugins run when something asks for the result, and once
    const r = postcss([() => { log('run') }]).process('a {}', { from: undefined })
    log('made')
    return [r.css, r.css, r.sync().css, String(r), `${r.root}`, r.toString(), r.content, r.map, r.messages, Object.keys(r.opts)]
  }),
  warnings: ((r) => [r.warnings().length, r.messages.length, String(r.messages[0]), r.warnings()[1].text, r.messages[2].type, r.messages[1].plugin])(
    postcss([plugin({ Once(root, { result }) { result.warn('first'); result.warn('second', { plugin: 'other' }); result.messages.push({ type: 'dependency', file: '/a.css' }) } })]).process('a {}')),
  results: ((r, more = (root) => { root.append('z {}') }) => [run(r, more), run(r.sync(), more), run(r.root, more), run(r.css, more), r.css])(postcss([(root) => { root.first.selector = 'b' }]).process('a {}')),
  unchanged: ((r) => [r.css, r.root.first.selector, r.messages, r.warnings(), run(r, (root) => { root.append('b {}') }), r.css])(postcss([]).process('a  { b :c }')),
  parsed: postcss([(root) => { root.append('b {}') }]).process('ignored', { parser: (css, opts) => postcss.parse(css.length + ' {}') }).css,
  mistakes: [
    () => run('a {', () => {}), () => run('a {}', () => { throw 'mine' }), () => run('a {}', plugin({ Rule: () => { throw 'yours' } })), () => run('a {}', async () => {}),
    () => run('a {}', plugin({ Rule: async () => {} })), () => run('a {}', plugin({ Ruler: () => {} })), () => run('a {}', null), () => run('a {}', 5), () => run('a {}', {}), () => run(null, () => {}),
    () => { const r = postcss([() => { throw 'once' }]).process('a {}'); return [caught(() => r.css), caught(() => r.root), caught(() => r.messages)] },
  ].map(caught),

  // ---- what plugins do with nodes ----
  proxies: noted((log) => run('.a { b: 1; c: 2 }', plugin({
    Rule(r) {
      log(r === r.parent.first, r.proxyOf === r.parent.first, r.first.parent === r, r.first.parent === r.proxyOf, r.first === r.nodes[0], r.index(r.last), String(r.last))
      r.nodes.push(5)
      r.walkDecls((d) => { log(d === r.nodes[r.index(d)]) })
    },
  }))),
  taken: run('.a { b: 1; c: 2 } .d { e: 3 }', plugin({ Declaration: { b: (d) => { d.remove() }, e: (d) => { d.replaceWith({ prop: 'f', value: '4' }, { prop: 'g', value: '5' }) } } })),
  unwrapped: run('.a { .b { c: d } } @media print { .x { y: z } }', plugin({ AtRule(r) { r.replaceWith(r.nodes) } }), plugin({ Rule(r) { if (r.parent.type === 'rule') r.parent.after(r) } })),
  assigned: run('.a { b: 1; .c { d: 2 } e: 3 }\n.f {\n  g: 4;\n}', plugin({ Rule(r) { if (r.some((n) => n.type !== 'decl')) r.nodes = r.nodes.filter((n) => n.type === 'decl') } }), plugin({ OnceExit(root) { root.append('h { i: 5 }') } })),
  twice: run('.a { b: 1 }', plugin({ Declaration(d) { if (d.next() || d.prev()) return; d.cloneBefore({ value: '2' }); d.cloneAfter({ prop: 'x' }) } }), plugin({ RuleExit(r) { r.first.important = true } })),
  marked: noted((log) => { // a WeakSet knows the node, whoever has it
    const seen = new WeakSet()
    return run('.a { b: 1 }', plugin({ Rule(r) { log(seen.has(r)); if (!seen.has(r)) { seen.add(r); r.selector += '.b' } } }))
  }),

  // ---- postcss-js ----
  written: String(js.parse({
    '.a': { color: 'RED', zIndex: 2, width: 10, opacity: '0.5', flexGrow: 0, '--Size': 3, msTransform: 'none', MozAppearance: 'none', cssFloat: 'left', top: '0 !important', left: null, right: undefined, margin: ['1px', 2], 'font-size': 5 },
    '@font-face': [{ fontFamily: 'A' }, { fontFamily: 'B' }], '@media print': { '.a': { '&:hover': {} } }, '@import "x"': true, '@layer a, b': '', '@layer': {}, ':root': { float: 'right' },
  })),
  read: js.objectify(postcss.parse(`${CSS}@layer a, b; .card { color: blue; color: green!important; -webkit-user-select: none; -ms-flex: 1; line-height: 1.50; z-index: 5px }
    @media print { .x { flex: 1 } } @media  print { .y { opacity: 0.5 } } @font-face { a: b } @font-face { c: d } :export { fontSize: 5; zIndex: 7 } @x; @x;`)),
  there: ['.a { color: red }', 'color: red', ''].map((css) => { const o = js.objectify(postcss.parse(css)); return [o, String(js.parse(o))] }),
  part: js.objectify(postcss.parse(CSS).last.first),
  several: js.sync([plugin({ Declaration: { color: (d) => { d.value = 'blue' } } }), plugin({ Rule(r) { if (r.nodes.length === 0) r.remove() } })])({ '.a': { color: 'red' }, '.b': {}, '.c': { color: ['red', 'green'], '.d': {} } }),

  // ---- what they use besides ----
  copies: ((list) => { list[1].me = list; const c = structuredClone(list); return [c.length, c === list, c[1].me === c, c[0] === list[0], c[0], caught(() => structuredClone([() => 1])), typeof structuredClone] })([[1, 'a', null], {}]),
  weak: ((m, o, f) => { m.set(o, 1).set(f, 2).set(m, 3); return [m.get(o), m.get(f), m.get(m), m.has({}), m.delete(o), m.has(o), caught(() => m.set('a', 1)), caught(() => m.set(undefined, 1))] })(new WeakMap(), {}, () => {}),
}
