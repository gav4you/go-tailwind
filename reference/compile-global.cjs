// Builds the @apply reference: Postiz's apps/frontend/src/app/global.scss
// compiled with sass 1.97.3 (style "expanded"; @uppy styles from the
// lockfile versions in node_modules), then run through the Tailwind 3.4.17
// CLI with the Postiz config, like generate.cjs. All outputs contain Postiz
// (AGPL) CSS, so they stay in the ignored out/ directory (global.css alone is
// also committed as testdata/ref/global.css, PM decision 7; see THIRD-PARTY.md):
//   out/global.css               sass output (input to Tailwind and to gotw)
//   out/global-tw.css            Tailwind CLI, autoprefixer on
//   out/global-tw-noprefix.css   Tailwind CLI, --no-autoprefixer
const fs = require('fs'), path = require('path');
const { spawnSync } = require('child_process');
const sass = require('sass');
const fe = path.join(__dirname, 'postiz-src', 'apps', 'frontend');
const out = path.join(__dirname, 'out');
fs.mkdirSync(out, { recursive: true });
const res = sass.compile(path.join(fe, 'src', 'app', 'global.scss'), {
  style: 'expanded',
  loadPaths: [path.join(__dirname, 'node_modules')],
});
fs.writeFileSync(path.join(out, 'global.css'), res.css + '\n');
const bin = path.join(__dirname, 'node_modules', 'tailwindcss', 'lib', 'cli.js');
const run = (file, extra) => spawnSync(process.execPath, [bin, '-c', 'tailwind.config.cjs', '-i', path.join(out, 'global.css'), '-o', path.join(out, file), ...extra], { cwd: fe, stdio: 'inherit' }).status;
process.exit(run('global-tw.css', []) || run('global-tw-noprefix.css', ['--no-autoprefixer']));
