// The files Tailwind 3 itself finds for content globs, as the oracle for
// tailwind/glob.go (TestGlobFiles). Each tree below is made in the OS temp dir
// and searched the way Tailwind does it: parseCandidateFiles (src/lib/content.js),
// then fast-glob. Writes ../testdata/glob.json: a list of
//   { name, files, links, cases: [{ dir, content, files }] }
// where links maps a link to its target and a case's files are the real paths
// found, relative to the tree, sorted, each once.
// Run: cd reference && node make-glob-fixtures.cjs
// fuzz/globs.mjs records random trees and globs with the same function.
const fs = require('fs'), os = require('os'), path = require('path');
const { parseCandidateFiles } = require('tailwindcss/lib/lib/content');
const fg = require('fast-glob');
if (require('tailwindcss/package.json').version !== require('./package.json').dependencies.tailwindcss) throw new Error('run npm ci first');

function makeTree(root, { files, links }) {
  const at = (p) => { p = path.join(root, p); fs.mkdirSync(path.dirname(p), { recursive: true }); return p; };
  for (const f of files) fs.writeFileSync(at(f), '');
  for (const [l, to] of Object.entries(links)) fs.symlinkSync(to, at(l));
}

// find returns the files for a list of globs, which starts in dir. /ROOT is the folder of the tree.
function find(root, dir, globs) {
  process.chdir(path.join(root, dir));
  const files = globs.map((glob) => glob.replace(/^(!?)\/ROOT\//, `$1${root.replaceAll(path.sep, '/')}/`));
  const patterns = parseCandidateFiles({ tailwindConfig: {} }, { content: { files } }).map((p) => p.pattern);
  const real = (f) => path.relative(root, fs.realpathSync.native(f)).replaceAll(path.sep, '/');
  return [...new Set(fg.sync(patterns, { absolute: true }).map(real))].sort();
}

function record(tree) {
  const root = fs.realpathSync.native(fs.mkdtempSync(path.join(os.tmpdir(), 'glob-fixtures-')));
  makeTree(root, tree);
  tree.cases = tree.cases.flatMap(([dir, ...content]) => {
    try {
      return [{ dir, content, files: find(root, dir, content) }];
    } catch (e) {
      if (e.code !== 'ENOTDIR') throw e;
      return []; // a random glob that starts in a file
    }
  });
  process.chdir(__dirname);
  fs.rmSync(root, { recursive: true });
  return tree;
}

// A Go project with a front end in web/ (parts of several frameworks at once)
// and a package that the front end shares.
const project = {
  name: 'project',
  files: [
    'go.mod', 'main.go', 'views/home.templ', 'views/home_templ.go', 'views/layout.gohtml', 'views/mail.html.tmpl', 'views/list.tpl',
    'docs/index.html', 'vendor/example.com/ui/button.templ',
    'web/index.html', 'web/app.vue', 'web/error.vue', 'web/package.json', 'web/tailwind.config.js',
    'web/src/App.tsx', 'web/src/App.test.tsx', 'web/src/main.jsx', 'web/src/_draft.tsx', 'web/src/.hidden.tsx', 'web/src/.cache/x.tsx',
    'web/src/lib/Card.vue', 'web/src/lib/Tabs.svelte', 'web/src/lib/Card.ts', 'web/src/lib/Card.spec.ts', 'web/src/lib/Card.stories.tsx',
    'web/src/generated/icons.tsx', 'web/src/generated/deep/more.tsx', 'web/src/mynode_modules/a.tsx',
    'web/src/routes/(app)/+page.svelte', 'web/src/routes/(app)/[slug]/+page.svelte', 'web/src/routes/[slug]/+page.svelte',
    'web/src/routes/[...rest]/+page.svelte', 'web/src/routes/s/+page.svelte',
    'web/app/root.tsx', 'web/app/routes/_index.tsx', 'web/app/routes/post.$id.tsx', 'web/app/.client/chart.tsx', 'web/app/.server/db.tsx',
    'web/app/feature/.client/deep/x.tsx',
    'web/content/post.md', 'web/content/post.mdx', 'web/pages/index.astro', 'web/pages/a b/space.tsx', 'web/pages/café.tsx', 'web/pages/😀.tsx',
    'web/.storybook/preview.tsx', 'web/.storybook/x.stories.tsx', 'web/.next/server/app.js',
    'web/dist/index.html', 'web/dist/assets/index-1a2b.js', 'web/build/index.js', 'web/out/index.html', 'web/coverage/index.html',
    'web/public/index.html', 'web/public/worker.min.mjs',
    'web/node_modules/flowbite/lib/a.js', 'web/node_modules/flowbite/plugin.js', 'web/node_modules/@tremor/react/dist/b.js',
    'web/node_modules/flatted/golang/pkg/flatted/flatted.go', 'web/node_modules/.vite/deps/c.js', 'web/node_modules/dep/node_modules/inner/d.js',
    'packages/ui/src/Button.tsx', 'packages/ui/src/Button.stories.tsx', 'packages/ui/dist/index.js', 'packages/ui/node_modules/dep/e.tsx',
  ],
  links: {},
  cases: [
    // What the frameworks' guides and templates write
    ['web', './index.html', './src/**/*.{js,ts,jsx,tsx}'], // Vite
    ['web', './index.html', './src/**/*.{vue,js,ts,jsx,tsx}'],
    ['web', './app/**/*.{js,ts,jsx,tsx,mdx}', './pages/**/*.{js,ts,jsx,tsx,mdx}', './components/**/*.{js,ts,jsx,tsx,mdx}', './src/**/*.{js,ts,jsx,tsx,mdx}'], // Next
    ['web', './components/**/*.{js,vue,ts}', './layouts/**/*.vue', './pages/**/*.vue', './plugins/**/*.{js,ts}', './app.vue', './error.vue'], // Nuxt
    ['web', './src/**/*.{html,js,svelte,ts}'], // SvelteKit
    ['web', './src/**/*.{astro,html,js,jsx,md,mdx,svelte,ts,tsx,vue}'], // Astro
    ['web', './app/**/*.{js,jsx,ts,tsx}'], // Remix
    ['web', './app/**/{**,.client,.server}/**/*.{js,jsx,ts,tsx}'],
    ['web', '{src,pages,components,app}/**/*!(*.stories|*.spec).{ts,tsx,html}'], // Nx
    ['web', '../packages/ui/src/**/*.{js,ts,jsx,tsx}'], // Turborepo
    ['web', '../packages/ui/**/*.{js,ts,jsx,tsx}', '!../packages/ui/node_modules'],
    ['web', './node_modules/flowbite/**/*.js'],
    ['web', './node_modules/@tremor/**/*.{js,ts,jsx,tsx}'],
    ['web', './.storybook/**/*.tsx'],
    // A Go project, alone and with the front end
    ['.', './**/*.templ', './**/*.go'],
    ['.', './**/*.templ', './**/*.go', '!./**/node_modules'],
    ['.', './**/*.templ', './**/*.go', '!**/node_modules/**', '!vendor'],
    ['.', './**/*.{templ,go,gohtml,tmpl}', './web/src/**/*.{tsx,jsx,vue,svelte}'],
    // what go4wind.Options{Frontend: {"web"}} scans, without and with globs in web/'s config
    ['.', './**/*.{templ,go,gohtml,gotmpl,tmpl,tpl,html}', '!./**/node_modules', 'web/**/*.{html,js,jsx,mjs,cjs,ts,tsx,mts,cts,vue,svelte,astro,md,mdx}',
      '!web/{public,static}/**/*.{js,mjs,cjs}', '!web/**/node_modules', '!web/{dist,build,out,coverage}'],
    ['.', 'web/index.html', 'web/src/**/*.{js,ts,jsx,tsx}', 'web/node_modules/flowbite/**/*.js', './**/*.{templ,go,gohtml,gotmpl,tmpl,tpl,html}', '!./**/node_modules',
      '!web/**/node_modules', '!web/{dist,build,out,coverage}'],
    ['web', './index.html', './src/**/*.{js,ts,jsx,tsx}', '../**/*.{templ,go,gohtml,tmpl,html}', '!../**/node_modules', '!./dist'],
    // Leaving folders out
    ['web', './src/**/*.tsx', '!./src/generated'],
    ['web', './src/**/*.tsx', '!./src/generated/'],
    ['web', './src/**/*.tsx', '!./src/generated/*'],
    ['web', './src/**/*.tsx', '!./src/generated/**'],
    ['web', './src/**/*.tsx', '!**/generated'],
    ['web', './src/**/*.tsx', '!**/generated/**'],
    ['web', './src/**/*.tsx', '!./src/gen*'],
    ['web', './src/**/*.tsx', '!./src/App.tsx', '!**/*.stories.tsx'],
    ['web', './src/**/*.tsx', '!./src/{generated/,.cache/}'],
    ['web', './src/**/*.tsx', '!./src/{,generated}/', './src/App.tsx'],
    ['web', './src/**/*.tsx', '!./**/{generated/,.cache/}'],
    ['web', './src/**/*.svelte', '!./src/routes/(app)'],
    ['web', './src/**/*.svelte', '!./src/routes/(app)/**'],
    ['web', './**/*.js'],
    ['web', './**/*.js', '!./node_modules'],
    ['web', './**/*.js', './node_modules/flowbite/**/*.js', '!./node_modules'],
    ['web', './**/*.js', './node_modules/flowbite/**/*.js', '!./**/node_modules'],
    ['web', './**/*.js', './node_modules/flowbite/**/*.js', '!./**/node_modules/**'],
    ['web', './.storybook/**/*.tsx', '!./**/*.stories.tsx'],
    ['.', './**/*.js', '!./web/{dist,build,node_modules}'],
    ['.', './**/*.js', '!./web/{dist,build,node_modules}/**'],
    ['web', '!(node_modules|dist)/**/*.js'],
    ['web', './!(node_modules|dist)/**/*.{js,tsx}'],
    // Tests and stories
    ['web', './src/**/!(*.stories|*.spec|*.test).{ts,tsx}'],
    ['web', './src/**/*.@(ts|tsx)'],
    ['web', './src/**/*.(ts|tsx)'],
    ['web', './src/**/+(App|main).{tsx,jsx}'],
    ['web', './src/**/?(Card|App).{tsx,ts}'],
    ['web', './src/**/*(Card|App).{tsx,ts}'],
    ['web', './src/**/Card*(.stories|.spec).{tsx,ts}'],
    ['web', './@(src/lib|pages)/**/*.{tsx,ts}'],
    ['web', './src/**/[!_]*.tsx'],
    ['web', './src/**/[^_]*.tsx'],
    // Names with characters that globs use, or that start with a dot
    ['web', './src/routes/**/*.svelte'],
    ['web', './src/routes/(app)/**/*.svelte'],
    ['web', './src/**/(app)/*.svelte'],
    ['web', './src/*/(app)/*.svelte'], // finds nothing, although the folder exists: (app) stands for app
    ['web', './src/*/(s)/*.svelte'], // nor in the folder s
    ['web', './src/*/(s)/*.svelte', './src/routes/*.svelte'],
    ['web', './src/*/(s)/*.svelte', './src/*/*/*.vue'], // which this pattern opens
    ['web', './src/*/(s)/*.svelte', './src/l*/**/*.vue'], // or this one
    ['web', './src/routes/[slug]/**/*.svelte'],
    ['web', './src/routes/[...rest]/*.svelte'],
    ['web', './app/routes/*.$id.tsx'],
    ['web', './**/.storybook/*.tsx'],
    ['web', './pages/a b/*.tsx'],
    ['web', './pages/caf?.tsx', './pages/?.tsx'],
    ['web', './**/café.tsx'],
    ['web', './**/[à-ü]*.tsx', './**/*é.tsx'],
    ['web', './pages/😀.tsx'],
    // Shapes
    ['web', 'src/App.tsx'],
    ['web', './src'],
    ['web', './src/'],
    ['web', 'src/*'],
    ['web', 'src/*.tsx'],
    ['web', 'src/**'],
    ['web', 'src/*/**'],
    ['web', 'src/**/*'],
    ['web', 'src/**/**/*.tsx'],
    ['web', 'src/**.tsx'],
    ['web', './src/**/*.{tsx}'],
    ['web', './src/{,lib}/*.tsx'],
    ['web', './src/**/{,lib}'],
    ['web', './src/{App.tsx/,*.jsx/,lib/}'], // the slash means nothing after a name without wildcards
    ['web', './{src,app}/**/*.tsx'],
    ['web', './src/{App,lib/Card}.{ts,tsx}'],
    ['web', './src/lib/Card.{vue,t?}'],
    ['web', './src/lib/*.{sve*,vue}'],
    ['web', './src/*/**/!(*.stories)*'],
    ['web', './src/*/**/!(lib)/**'],
    ['web', './src/**/*.tsx', '!./src/*/**/!(*.stories)*'],
    ['web', './src/?pp/**/*.tsx', './src/lib/Card.?s'],
    ['.', './web/src/**/*.tsx', './web/src/**/*.tsx', './web/src/App.tsx'],
  ],
};

// The same with workspace packages, which package managers link into
// node_modules.
const workspace = {
  name: 'workspace',
  files: [
    'views/home.templ', 'web/src/App.tsx',
    'web/node_modules/.pnpm/flowbite@2.5.2/node_modules/flowbite/lib/a.js',
    'packages/ui/src/Button.tsx', 'packages/ui/src/Button.stories.tsx', 'packages/ui/dist/index.js', 'packages/ui/node_modules/dep/e.tsx',
  ],
  links: {
    'web/node_modules/flowbite': '.pnpm/flowbite@2.5.2/node_modules/flowbite',
    'web/node_modules/@acme/ui': '../../../packages/ui',
    'web/src/ui': '../../packages/ui/src',
    'web/src/Linked.tsx': '../../packages/ui/src/Button.tsx',
    'web/src/broken.tsx': './missing.tsx',
    'packages/ui/src/loop': '.',
  },
  cases: [
    ['web', './src/**/*.{js,ts,jsx,tsx}'],
    ['web', './src/**/*.{js,ts,jsx,tsx}', '!./src/ui'],
    ['web', './src/**/*'],
    ['web', './src/*'],
    ['web', './node_modules/flowbite/**/*.js'],
    ['web', './node_modules/flowbite/**/*.js', '!./node_modules/.pnpm'],
    ['web', './node_modules/@acme/ui/**/*.{js,tsx}'],
    ['web', './node_modules/@acme/ui/src/**/*.tsx'],
    ['web', './node_modules/@acme/*/src/**/*.tsx'],
    ['web', './node_modules/@acme/**/*.tsx'],
    ['web', './node_modules/@acme/ui/src/**/*.tsx', '!**/node_modules/**'],
    ['web', './node_modules/@acme/ui/src/**/*.tsx', '!./**/*.stories.tsx'],
    ['.', './**/*.templ', './**/*.tsx', '!./**/node_modules'],
    ['.', './**/*.templ', './**/*.tsx', './web/node_modules/@acme/ui/dist/*.js', '!./**/node_modules'],
  ],
};

// Pages with numbers and letters, for ranges
const numbered = {
  name: 'numbered',
  files: ['p1.html', 'p2.html', 'p3.html', 'p10.html', 'p01.html', 'p-1.html', 'pa.html', 'pb.html', 'pc.html', 'qB.html', 'p1..3.html', 'v1/x.html', 'v2/y/z.html'],
  links: {},
  cases: [
    ['.', './p{1..3}.html'],
    ['.', './p{10..2}.html'],
    ['.', './p{01..10}.html'],
    ['.', './p{-1..10..2}.html'],
    ['.', './p{a..c}.html'],
    ['.', './q{A..C}.html'], // pB.html would be pb.html on Windows
    ['.', './p{c..a..2}.html'],
    ['.', './v{1..3}/**/*.html', './p*.html', '!./p{1..2}.html'],
    ['.', './p{{1..2},a}.html'],
    ['.', './p{1..3,a}.html'], // no range with a comma beside it
    ['.', './p[{1..3}].html'], // nor in brackets
  ],
};

module.exports = { record };
if (require.main === module) {
  const trees = [project, workspace, numbered].map(record);
  fs.writeFileSync(path.join(__dirname, '..', 'testdata', 'glob.json'), JSON.stringify(trees, null, 1) + '\n');
  const all = trees.flatMap((t) => t.cases);
  console.log(trees.length, 'trees,', all.length, 'cases,', all.filter((c) => c.files.length).length, 'of them find files');
}
