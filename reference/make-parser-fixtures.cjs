// Builds the CSS parser fixtures with postcss 8.5.26 and postcss-selector-parser
// 6.1.6.
// Run: node make-parser-fixtures.cjs
//   reads  ../testdata/parser/cases.json    [css]
//   writes ../testdata/parser/expected.json [root | "error"], with the raws
//          of every node, "at" as its line:column, "end" as the byte behind it,
//          and "printed" for a root that postcss prints differently
//   renews ../testdata/parser/selectors.json {selector: {classes, printed} | {error}},
//          for the selectors that it has; "printed" as above
const fs = require('fs'), path = require('path'), postcss = require('postcss');
const td = path.join(__dirname, '..', 'testdata', 'parser');
// With a free ";" behind a rule postcss 8.5.26 counts the spaces before it twice
const end = ({ raws, source }) => source.end &&
  Buffer.byteLength(source.input.css.slice(0, source.end.offset - (raws.ownSemicolon ? raws.ownSemicolon.length - 1 : 0)));
const dump = n => {
  const r = n.raws, block = n.nodes && { semicolon: r.semicolon, after: r.after, nodes: n.nodes.map(dump) };
  if (n.type === 'root') return block;
  const { line, column } = n.source.start, node = { at: `${line}:${column}`, end: end(n), before: r.before };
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

const parser = require('postcss-selector-parser'), file = path.join(td, 'selectors.json');
const selectors = Object.keys(JSON.parse(fs.readFileSync(file, 'utf8'))).map(selector => {
  const classes = [];
  try {
    const printed = parser(root => { root.walkClasses(c => { classes.push(c.value); }); }).astSync(selector).toString();
    return [selector, { classes, printed: printed === selector ? undefined : printed }];
  } catch (e) {
    return [selector, { error: e.message }];
  }
});
fs.writeFileSync(file, '{\n' + selectors.map(s => s.map(v => JSON.stringify(v)).join(': ')).join(',\n') + '\n}\n');
console.log(selectors.length, 'selectors,', selectors.filter(([, result]) => result.error).length, 'errors');
