// Builds the Postiz *pipeline* reference (PM decision 1, clarified): what
// Postiz's own PostCSS stage produces, as opposed to the Tailwind CLI.
// Postiz (v2.26.4) builds the frontend with `next build` on Next 16.4.6,
// which runs sass on global.scss, then PostCSS with apps/frontend's
// postcss.config.mjs (plugins: { tailwindcss: {} }; a custom config replaces
// all of Next's default plugins, so no autoprefixer/preset-env), then
// Turbopack's lightningcss. This script reproduces the PostCSS stage with the
// versions Postiz's pnpm-lock pins (postcss 8.5.26, tailwind-scrollbar 3.1.0,
// tailwindcss-rtl 0.9.0), and with the tailwindcss that is installed here:
// 3.4.19 writes the same as the 3.4.17 of the lockfile. No CLI postcss-import, no
// CLI formatNodes, no autoprefixer.
//   input:  out/global.css (compile-global.cjs; = testdata/ref/global.css)
//   output: out/postiz-pipeline.css (copy to testdata/ref/, PM decision 1)
const fs = require('fs'), path = require('path');
const { pathToFileURL } = require('url');
const postcss = require('postcss');
const fe = path.join(__dirname, 'postiz-src', 'apps', 'frontend');
(async () => {
  if (require('postcss/package.json').version !== '8.5.26') throw new Error('postcss must be 8.5.26 (Postiz lockfile: tailwindcss 3.4.17 and the root project)');
  const cfg = (await import(pathToFileURL(path.join(fe, 'postcss.config.mjs')).href)).default;
  // Like Next's getPostCssPlugins/loadPlugin: object form, plugins by name;
  // an empty options object means require(plugin) as is.
  const plugins = Object.entries(cfg.plugins).map(([name, opts]) => {
    const mod = require(require.resolve(name, { paths: [__dirname] }));
    return opts && Object.keys(opts).length ? mod(opts) : mod;
  });
  process.chdir(fe); // Tailwind finds tailwind.config.cjs and resolves content globs from cwd
  const from = path.join(fe, 'src', 'app', 'global.scss');
  const css = fs.readFileSync(path.join(__dirname, 'out', 'global.css'), 'utf8');
  const res = await postcss(plugins).process(css, { from, to: from, map: false });
  fs.writeFileSync(path.join(__dirname, 'out', 'postiz-pipeline.css'), res.css);
  console.log('plugins:', Object.keys(cfg.plugins).join(', '), '| bytes:', res.css.length);
})().catch(e => { console.error(e); process.exit(1); });
