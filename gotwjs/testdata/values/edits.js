// Edits of CSS trees, made at random: what is left of each tree, with the built-in
// postcss and with the package (reference/make-config-fixtures.cjs).
const postcss = require('postcss')
let seed
const random = () => { seed = (seed * 1103515245 + 12345) % 2147483648; return seed / 2147483648 }
const int = (n) => Math.floor(random() * n)
const pick = (list) => list[int(list.length)]

const sources = [
  '.a { color: red; top: 0 }', '.a{color:red}\n\n.b{top:0;}', '@media print {\n  .a, .b { left: 1px !important }\n}\n.c > .d { }', '/* x */\n.a:hover { /* y */ order: 1 }',
  '@import "x";\n@supports (a: b) { @media all { .q { z-index: 1; --v:  2; } } }', '.a { .b & { top: 1px }\n\n  &:hover { left: 0 } right: 0 }', '', '.x,.y,\n.z { a: b }', '@font-face { font-family: A }\n  @layer a, b;',
]
const added = [
  () => ({ prop: pick(['color', 'top']), value: pick(['1', 'blue']) }),
  () => postcss.decl({ prop: 'left', value: String(int(9)), important: random() < 0.3 }),
  () => postcss.rule({ selector: pick(['.n', '.n, .m']) }),
  () => new postcss.Rule({ selectors: ['.s', '.t'], nodes: [{ prop: 'o', value: '1' }] }),
  () => postcss.atRule(random() < 0.5 ? { name: 'media', params: 'print', nodes: [] } : { name: 'media', params: 'print' }),
  () => postcss.comment({ text: 'c' + int(9) }),
  () => pick(['color: green', '.t { a: b; c: d }', ' x: y;  z: w ', '.p{}\n.q{}']),
  () => postcss.parse(pick(sources)),
  () => [postcss.decl({ prop: 'l1', value: '1' }), postcss.decl({ prop: 'l2', value: '2', raws: { before: '\n\t', between: ' : ' } })],
]
const one = () => pick(added)()
const inside = (a, b) => { for (let n = b; n; n = n.parent) if (n === a) return true; return false }

function edit(run) {
  seed = 100003 + run * 7919
  for (let i = 0; i < 5; i++) random()
  const log = [], root = postcss.parse(pick(sources))
  let budget = 60
  const all = () => { const list = []; root.walk((n) => { list.push(n) }); return list }
  const loop = (depth, name, box) => {
    if (depth < 2) log.push(String(box[name]((n, i) => { log.push(name + i + n.type); if (random() < 0.4) step(depth + 1); if (random() < 0.05) return false })))
  }
  const step = (depth) => {
    if (budget-- < 0) return
    const list = all(), node = list.length ? pick(list) : null, box = pick([root, ...list.filter((n) => n.nodes)])
    const steps = [
      () => box.append(one()), () => box.prepend(one()),
      () => node && node.before(one()), () => node && node.after(one()), () => node && node.remove(), () => node && node.replaceWith(one()),
      () => node && node.cloneBefore(node.prop ? { prop: 'copy' } : {}), () => node && node.cloneAfter(random() < 0.3 ? { raws: {} } : {}),
      () => box.first && box.insertBefore(int(box.nodes.length), one()), () => box.last && box.insertAfter(box.last, one()),
      () => node && node.parent !== box && !inside(node, box) && box.append(node), () => node && !inside(node, box) && box.prepend(node),
      () => { if (node && node.type === 'rule') node.selectors = node.selectors.map((s) => s + pick(['', ':x', ' .k'])) },
      () => loop(depth, 'each', box), () => loop(depth, pick(['walk', 'walkRules', 'walkDecls', 'walkAtRules', 'walkComments']), root),
      () => { if (node) { const w = postcss.atRule({ name: 'wrap', params: 'x' }); node.replaceWith(w); w.append(node) } },
      () => { if (box.nodes.length) { const nodes = box.nodes, w = postcss.rule({ selector: '.w' }); w.append(nodes); box.append(w) } },
      () => node && log.push([(node.next() || {}).type, (node.prev() || {}).type, node.parent.index(node), node.root() === root].join()),
      () => log.push([box.some((n) => n.type === 'decl'), box.every((n) => n.type === 'rule'), node instanceof postcss.Declaration].join()),
      () => { if (node) { const p = node.parent; p.nodes = p.nodes.filter((n) => n !== node) } },
      () => (random() < 0.2 ? box.removeAll() : random() < 0.3 ? box.cleanRaws(random() < 0.5) : node && node.assign({ raws: node.type === 'comment' ? { before: '\n\n  ', left: ' ', right: '' } : { before: '\n\n  ' } })),
    ]
    steps[int(steps.length)]()
  }
  for (let i = 0; i < 6; i++) step(0)
  return [log.join(' '), root.toString()]
}

for (let run = 0; run < 250; run++) exports['tree' + run] = edit(run)
