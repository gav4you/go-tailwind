// Builds the CSS parser fixtures with postcss 8.5.26.
// Run: node make-parser-fixtures.cjs
//   reads  ../testdata/parser/cases.json    [css]
//   writes ../testdata/parser/expected.json [root | "error"], with the raws
//          of every node, "at" as its line:column, and "printed" for a root
//          that postcss prints differently
const fs = require('fs'), path = require('path'), postcss = require('postcss');
const td = path.join(__dirname, '..', 'testdata', 'parser');
const dump = n => {
  const r = n.raws, block = n.nodes && { semicolon: r.semicolon, after: r.after, nodes: n.nodes.map(dump) };
  if (n.type === 'root') return block;
  const { line, column } = n.source.start, node = { at: `${line}:${column}`, before: r.before };
  switch (n.type) {
    case 'comment': return { ...node, comment: r.left + n.text + r.right };
    case 'decl': return { ...node, prop: n.prop, between: r.between, value: n.value, raw: r.value?.raw, important: n.important && (r.important ?? ' !important') };
    case 'rule': return { ...node, selector: n.selector, raw: r.selector?.raw, between: r.between, ownSemicolon: r.ownSemicolon, ...block };
    case 'atrule': return { ...node, name: n.name, afterName: r.afterName, params: n.params, raw: r.params?.raw, between: r.between, ...block };
  }
};
const expected = JSON.parse(fs.readFileSync(path.join(td, 'cases.json'), 'utf8')).map(css => {
  try {
    const root = postcss.parse(css);
    const printed = root.toString();
    return { ...dump(root), printed: printed === css ? undefined : printed };
  } catch (e) {
    if (e.name !== 'CssSyntaxError') throw e;
    return e.message;
  }
});
fs.writeFileSync(path.join(td, 'expected.json'), '[\n' + expected.map(e => JSON.stringify(e)).join(',\n') + '\n]\n');
console.log(expected.length, 'cases,', expected.filter(e => typeof e === 'string').length, 'errors');
