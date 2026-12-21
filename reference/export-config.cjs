// Exports the fully resolved Tailwind config (theme etc.) of Postiz as JSON (functions dropped).
// Run: node export-config.cjs  -> ../testdata/postiz-resolved-config.json
const path = require('path'), fs = require('fs');
const resolveConfig = require('tailwindcss/resolveConfig');
const cwd = path.join(__dirname, 'postiz-src', 'apps', 'frontend');
process.chdir(cwd);
const cfg = resolveConfig(require(path.join(cwd, 'tailwind.config.cjs')));
const out = JSON.stringify({ darkMode: cfg.darkMode, prefix: cfg.prefix, important: cfg.important, separator: cfg.separator, content: cfg.content, theme: cfg.theme, plugins: (cfg.plugins||[]).length }, (k, v) => typeof v === 'function' ? undefined : v);
const dest = path.join(__dirname, '..', 'testdata');
fs.mkdirSync(dest, { recursive: true });
fs.writeFileSync(path.join(dest, 'postiz-resolved-config.json'), out);
console.log('bytes', out.length);
