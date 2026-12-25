// Exports a fully resolved Tailwind config (theme etc.) as the JSON go4wind reads.
// Run: node export-config.cjs tailwind.config.js tailwind.json  -> any project's config (.js, .cjs, .mjs or .ts)
//      node export-config.cjs                                   -> Postiz's, to ../testdata/postiz-resolved-config.json
//
// Two kinds of value have no form in JSON (tailwind/configvalues.go reads them back):
//   a safelist pattern /bg-red-\d+/i becomes {"pattern": "bg-red-\\d+", "flags": "i"}
//   a colour written as a function becomes {"$colorFunction": {...}}, what it returns for
//   each kind of call Tailwind makes (colorFunction below)
// Other functions (plugins, content extractors and transformers) are left out.
const path = require('path'), fs = require('fs');

// The variables Tailwind's opacity utilities pass as opacityVariable.
const OPACITY_VARIABLES = ['bg', 'text', 'border', 'divide', 'placeholder', 'ring'].map((s) => `--tw-${s}-opacity`);

// What fn returns for the opacities of a config: a text for each kind of call,
// with ${opacityValue} and ${opacityVariable} where those were, or a table of
// the theme's own opacities if fn computes with the number. A kind that is
// missing makes go4wind stop with an error when a class needs it.
function colorFunction(fn, opacities) {
  const call = (options) => {
    let result;
    try { result = fn(options); } catch { return undefined; }
    if (result === undefined) return { result: null };
    return ['string', 'number'].includes(typeof result) || result === null ? { result } : undefined;
  };
  const fill = (text, { opacityValue, opacityVariable }) => typeof text !== 'string' ? text
    : text.split('${opacityValue}').join(opacityValue).split('${opacityVariable}').join(opacityVariable);
  // The text for calls like `probe`, if it gives the right result for all of `others`.
  const text = (probe, others) => {
    const answer = call(probe);
    if (!answer) return undefined;
    let { result } = answer;
    if (typeof result === 'string') {
      result = result.split(probe.opacityValue).join('${opacityValue}');
      if (probe.opacityVariable) result = result.split(probe.opacityVariable).join('${opacityVariable}');
    }
    return others.every((o) => { const a = call(o); return a && a.result === fill(result, o); }) ? result : undefined;
  };
  const variable = (name) => ({ opacityVariable: name, opacityValue: `var(${name}, 1)` });
  const value = (opacityValue) => ({ opacityValue });
  const out = {
    plain: call({})?.result,
    variable: text(variable('--go4wind-probe'), OPACITY_VARIABLES.map(variable)),
    number: text(value('0.4713'), [...opacities.filter((o) => o !== 0), '0', '0.07', '1'].map(value)),
    text: text(value('var(--go4wind-probe)'), ['50%', '1e', 'var(--x, 0.5)', 'calc(1 / 3)'].map(value)),
    zero: call(value(0))?.result,
  };
  // Most functions put the opacity in the same text whatever it is.
  const { plain, variable: opacity, zero } = out;
  if (typeof opacity === 'string' && opacity === out.number && opacity === out.text) {
    return { plain, opacity, ...(zero !== fill(opacity, value('0')) && { zero }) };
  }
  if (out.number === undefined) {
    out.values = Object.fromEntries(opacities.map((o) => [String(o), call(value(o))?.result]));
  }
  return out;
}

// The JSON for a config that went through resolveConfig. Postiz's committed
// export has only the first few settings, the ones it uses.
function exportConfig(cfg, all = true) {
  const opacities = Object.values(cfg.theme.opacity ?? {});
  const seen = new Map(); // a colour is in most sections of the theme
  const safelist = (cfg.safelist ?? []).filter((entry) => {
    if (!(entry instanceof RegExp)) return true;
    console.warn(`left out ${entry} from safelist: Tailwind 3 ignores a pattern that isn't in { pattern: ... }`);
  }).map((entry) => entry?.pattern instanceof RegExp
    ? { ...entry, pattern: entry.pattern.source, flags: entry.pattern.flags } : entry);
  const theme = JSON.parse(JSON.stringify(cfg.theme, (k, v) => {
    if (typeof v !== 'function') return v;
    if (!seen.has(v)) seen.set(v, { $colorFunction: colorFunction(v, opacities) });
    return seen.get(v);
  }));
  return JSON.stringify({ darkMode: cfg.darkMode, prefix: cfg.prefix, important: cfg.important, separator: cfg.separator, content: cfg.content, theme, plugins: (cfg.plugins || []).length,
    ...(all && { corePlugins: cfg.corePlugins, safelist, blocklist: cfg.blocklist, future: cfg.future, experimental: cfg.experimental }),
  });
}

module.exports = { exportConfig };

if (require.main === module) {
  const resolveConfig = require('tailwindcss/resolveConfig');
  const [src, dst = 'tailwind.json'] = process.argv.slice(2);
  const cwd = path.join(__dirname, 'postiz-src', 'apps', 'frontend');
  if (!src) process.chdir(cwd);
  const cfg = resolveConfig(src ? require('tailwindcss/loadConfig')(path.resolve(src)) : require(path.join(cwd, 'tailwind.config.cjs')));
  const out = exportConfig(cfg, Boolean(src));
  const dest = src ? path.resolve(dst) : path.join(__dirname, '..', 'testdata', 'postiz-resolved-config.json');
  fs.mkdirSync(path.dirname(dest), { recursive: true });
  fs.writeFileSync(dest, out);
  console.log('bytes', out.length);
}
