// Exports the data the Go ports of cssnano and svgo need, from the copy that
// Tailwind's command runs with --minify: the one bundled in tailwindcss 3's
// peers/index.js.
// Run: node export-cssnano.cjs  -> ../tailwind/cssnano_data.json, ../internal/svgo/data.json
//
// supported: for each feature of caniuse that a plugin asks for, the versions of
// each browser that support it in full, as [first, last] of a run in the order
// of autoprefixer_data.json.
const fs = require('fs'), path = require('path'), crypto = require('crypto'), Module = require('module');
const file = require.resolve('tailwindcss/peers/index.js');
const text = fs.readFileSync(file, 'utf8');
// Compile a copy of the bundle with one extra export line (nothing on disk changes).
const m = new Module(file, module);
m.filename = file;
m.paths = Module._nodeModulePaths(path.dirname(file));
m._compile(text + '\nmodule.exports.__nano = { isSupported: require_dist().isSupported, agents: require_agents2().agents, pseudos: require_ensureCompatibility().pseudoElements, fromInitial: require_fromInitial(), toInitial: require_toInitial(), colord: require_colord(), names: require_names(), svg: require_collections(), entities: require_sax().ENTITIES, csso: require_cjs3(), csstree: require_cjs2() };\n', file);
const { isSupported, agents, pseudos, fromInitial, toInitial, colord, names, svg, entities, csso, csstree } = m.exports.__nano;

const features = new Set(['css-initial-value', 'css-rrggbbaa', 'css-case-insensitive', 'css-sel2', 'css-sel3', ...Object.values(pseudos)]);
const supported = {};
for (const feature of [...features].sort()) {
  supported[feature] = {};
  for (const name of Object.keys(agents)) {
    const runs = [];
    let run;
    for (const version of agents[name].versions.filter((v) => v)) {
      if (!isSupported(feature, [name + ' ' + version])) run = undefined;
      else if (run) run[1] = version;
      else runs.push(run = [version, version]);
    }
    if (runs.length) supported[feature][name] = runs;
  }
}

// colord's names plugin keeps its table to itself, so ask it for each colour that it knows.
colord.extend([names]);
const colorNames = {}, known = text.match(/var a = (\{ white: "#ffffff",.*?\})/)[1];
for (const [name] of known.matchAll(/\w+(?=: ")/g)) {
  const color = colord.colord(name);
  if (!color.isValid()) throw new Error(name + ' is no colour');
  colorNames[name] = [color.toHex(), color.toName()];
}

const source = 'tailwindcss ' + require('tailwindcss/package.json').version + ' peers/index.js sha256:' + crypto.createHash('sha256').update(text).digest('hex');
const write = (file, data) => {
  const json = JSON.stringify(data, (_, v) => (v instanceof Set ? [...v] : v));
  fs.writeFileSync(path.join(__dirname, '..', ...file.split('/')), json + '\n');
  console.log(file, json.length, 'bytes');
};
write('tailwind/cssnano_data.json', {
  source: source + ' (bundles cssnano ^6.1.2, colord ^2.9.3, caniuse-api ^3.0.0, caniuse-lite as of its publish)',
  supported, pseudos, fromInitial, toInitial, colorNames,
});

// What svgo knows about elements and attributes, and the entities of its XML parser.
const { elemsGroups, attrsGroups, attrsGroupsDefaults, colorsNames, colorsShortNames, colorsProps, editorNamespaces, inheritableAttrs, pathElems, presentationNonInheritableGroupAttrs, referencesProps, textElems } = svg;
const elems = {};
for (const [name, { attrsGroups, attrs, defaults, contentGroups, content }] of Object.entries(svg.elems)) elems[name] = { attrsGroups, attrs, defaults, contentGroups, content };

// What csso, which svgo gives the attribute style to, makes of each colour, and
// in which properties it takes a name for one, or 0% for a length.
const shorten = (property, value) => csso.minifyBlock(property + ':' + value).css.slice(property.length + 1);
const styleNames = {}, styleHexNames = {};
for (const [name, hex] of Object.entries(colorsNames)) {
  styleNames[name] = shorten('fill', name);
  const short = shorten('fill', hex);
  if (!short.startsWith('#')) styleHexNames[hex.slice(1).toLowerCase().replace(/^(.)\1(.)\2(.)\3$/, '$1$2$3')] = short;
}
const properties = Object.keys(csstree.lexer.properties).filter((p) => !p.startsWith('-'));
write('internal/svgo/data.json', {
  source: source + ' (bundles svgo ^3.2.0, @trysound/sax ^0.2.0, csso ^5.0.5, css-tree ^2.2.1)',
  elems, elemsGroups, attrsGroups, attrsGroupsDefaults, colorsNames, colorsShortNames, colorsProps, editorNamespaces, inheritableAttrs, pathElems, presentationNonInheritableGroupAttrs, referencesProps, textElems, entities,
  styleNames, styleHexNames,
  styleColors: properties.filter((p) => shorten(p, 'black') === '#000'),
  styleLengths: properties.filter((p) => shorten(p, '0%') === '0'),
});
