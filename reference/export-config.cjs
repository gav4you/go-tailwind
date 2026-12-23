// Exports a fully resolved Tailwind config (theme etc.) as the JSON gotw reads (functions dropped).
// Run: node export-config.cjs tailwind.config.js tailwind.json  -> any project's config (.js, .cjs, .mjs or .ts)
//      node export-config.cjs                                   -> Postiz's, to ../testdata/postiz-resolved-config.json
const path = require('path'), fs = require('fs');
const resolveConfig = require('tailwindcss/resolveConfig');
const [src, dst = 'tailwind.json'] = process.argv.slice(2);
const cwd = path.join(__dirname, 'postiz-src', 'apps', 'frontend');
if (!src) process.chdir(cwd);
const cfg = resolveConfig(src ? require('tailwindcss/loadConfig')(path.resolve(src)) : require(path.join(cwd, 'tailwind.config.cjs')));
const out = JSON.stringify({ darkMode: cfg.darkMode, prefix: cfg.prefix, important: cfg.important, separator: cfg.separator, content: cfg.content, theme: cfg.theme, plugins: (cfg.plugins||[]).length,
  // gotw reads these too; left out for Postiz so its committed export keeps its shape.
  ...(src && { corePlugins: cfg.corePlugins, safelist: cfg.safelist, blocklist: cfg.blocklist, future: cfg.future, experimental: cfg.experimental }),
}, (k, v) => typeof v === 'function' ? undefined : v);
const dest = src ? path.resolve(dst) : path.join(__dirname, '..', 'testdata', 'postiz-resolved-config.json');
fs.mkdirSync(path.dirname(dest), { recursive: true });
fs.writeFileSync(dest, out);
console.log('bytes', out.length);
