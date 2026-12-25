// Exports the data the Go autoprefixer pass needs, from the autoprefixer that
// produced the official reference: the copy bundled in tailwindcss 3's
// peers/index.js (the CLI loads it when no local autoprefixer is installed;
// Postiz's lockfile has none). Browsers: browserslist with no config found
// (Postiz has none) = its defaults query, resolved against the bundled
// caniuse-lite data, so the list does not depend on today's date. For projects
// that have a config, the versions of each browser go along, with their release
// dates (null: not released yet) and shares of use in percent.
//
// Every run of go4wind reads this file, so it is short: the browsers that need a
// prefix are written as "chrome 4..20 2009, chrome 21..28", where .. stands for the
// versions between two, and each list of them is there once, for all properties
// that have the same.
// Run: node export-autoprefixer.cjs  -> ../tailwind/autoprefixer_data.json
const fs = require('fs'), path = require('path'), crypto = require('crypto'), Module = require('module');
const file = require.resolve('tailwindcss/peers/index.js');
const text = fs.readFileSync(file, 'utf8');
// Compile a copy of the bundle with one extra export line (nothing on disk changes).
const m = new Module(file, module);
m.filename = file;
m.paths = Module._nodeModulePaths(path.dirname(file));
m._compile(text + '\nmodule.exports.__ap = { Browsers: require_browsers3(), data: require_prefixes2(), agents: require_agents2().agents, browserslist: require_browserslist(), feature: require_feature(), featureQueries: require_css_featurequeries() };\n', file);
const { Browsers, data, agents, browserslist, feature, featureQueries } = m.exports.__ap;
const from = path.join(__dirname, 'input.css');
if (browserslist.loadConfig({ path: from })) throw new Error('a browserslist config was found; the export assumes none');
const selected = new Browsers(agents, undefined, { from }, {}).selected;
const agentList = Object.keys(agents).map((name) => {
  const { prefix, prefix_exceptions: exceptions, versions, release_date: dates, usage_global: usage } = agents[name];
  const known = versions.filter((v) => v), whole = (v) => /^\d+$/.test(v);
  // What tailwind/browserslist.go relies on: the last three places are for versions to come, and
  // JavaScript goes through the shares of use with whole numbers first, otherwise in this order.
  if (versions.some((v, i) => v && (dates[v] === null) !== (i >= versions.length - 3)) ||
    String(Object.keys(usage)) !== String([...known.filter(whole), ...known.filter((v) => !whole(v))])) throw new Error(name + ': unexpected order of versions');
  return [name, prefix, exceptions || null, known.map((v) => [v, dates[v], usage[v]])];
});
const place = new Map(agentList.flatMap(([name, , , versions]) => versions.map(([v], i) => [name + ' ' + v, i])));
function spans(browsers) {
  const found = [];
  for (const browser of browsers) {
    const [name, version, note] = browser.split(' '), last = found[found.length - 1], at = place.get(name + ' ' + version);
    if (at === undefined) throw new Error(browser + ': not among the browsers');
    if (last && last.name === name && last.note === note && last.at + 1 === at) Object.assign(last, { at, to: '..' + version });
    else found.push({ name, note, at, from: version, to: '' });
  }
  return found.map(({ name, note, from, to }) => name + ' ' + from + to + (note ? ' ' + note : '')).join(', ');
}
const prefixes = {}, lists = [];
for (const name of Object.keys(data)) {
  const d = data[name], list = spans(d.browsers);
  if (!lists.includes(list)) lists.push(list);
  const o = { browsers: lists.indexOf(list) };
  if (d.props) o.props = d.props;
  if (d.selector) o.selector = true;
  if (d.mistakes) o.mistakes = d.mistakes;
  prefixes[name] = o;
}
const fq = feature(featureQueries), supported = [];
for (const b in fq.stats) for (const v in fq.stats[b]) if (/y/.test(fq.stats[b][v])) supported.push(b + ' ' + v);
const out = {
  source: 'tailwindcss ' + require('tailwindcss/package.json').version + ' peers/index.js sha256:' + crypto.createHash('sha256').update(text).digest('hex') +
    ' (bundles autoprefixer ^10.4.20, browserslist ^4.24.0, caniuse-lite as of its publish)',
  query: 'browserslist defaults (no config): ' + browserslist.defaults.join(', '),
  options: {},
  selected, dead: browserslist('dead'), firefoxESR: browserslist('Firefox ESR'), agents: agentList, browsers: lists, prefixes, featureQueriesSupported: spans(supported),
};
fs.writeFileSync(path.join(__dirname, '..', 'tailwind', 'autoprefixer_data.json'), JSON.stringify(out) + '\n');
console.log('selected', selected.length, 'names', Object.keys(prefixes).length, 'bytes', JSON.stringify(out).length);
