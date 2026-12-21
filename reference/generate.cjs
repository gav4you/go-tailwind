// Generates real Tailwind 3.4.17 output for the Postiz config. Run: node generate.cjs
// Needs reference/postiz-src (sparse clone of postiz-app v2.26.4: apps/frontend + libraries).
const { spawnSync } = require('child_process');
const path = require('path');
const fs = require('fs');
const root = __dirname;
const cwd = path.join(root, 'postiz-src', 'apps', 'frontend');
const out = path.join(root, 'out');
fs.mkdirSync(out, { recursive: true });
const bin = path.join(root, 'node_modules', 'tailwindcss', 'lib', 'cli.js');
const r = spawnSync(process.execPath, [bin, '-c', 'tailwind.config.cjs', '-i', path.join(root, 'input.css'), '-o', path.join(out, 'postiz.css')], { cwd, stdio: 'inherit' });
process.exit(r.status);
