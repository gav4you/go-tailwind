// The files Tailwind 3.4.17 itself finds for content globs, as the oracle for
// tailwind/glob.go (TestGlobFiles). Each tree below is made in the OS temp dir
// and searched the way Tailwind does it: parseCandidateFiles (src/lib/content.js),
// then fast-glob. Writes ../testdata/glob.json: a list of
//   { name, files, links, cases: [{ dir, content, files }] }
// where links maps a link to its target and a case's files are the real paths
// found, relative to the tree, sorted, each once.
// Run: cd reference && node make-glob-fixtures.cjs
//      node make-glob-fixtures.cjs random SEED TREES CASES out.json
//        -> the same for random trees and globs; to check the Go code against
//           it: GLOB_FIXTURE=$PWD/out.json go test -run TestGlobFiles ../tailwind
const fs = require('fs'), os = require('os'), path = require('path');
const { parseCandidateFiles } = require('tailwindcss/lib/lib/content');
const fg = require('fast-glob');
for (const [name, v] of [['tailwindcss', '3.4.17'], ['fast-glob', '3.3.3'], ['picomatch', '2.3.2']])
  if (require(name + '/package.json').version !== v) throw new Error(`${name} must be ${v}`);

function makeTree(root, { files, links }) {
  const at = (p) => { p = path.join(root, p); fs.mkdirSync(path.dirname(p), { recursive: true }); return p; };
  for (const f of files) fs.writeFileSync(at(f), '');
  for (const [l, to] of Object.entries(links)) fs.symlinkSync(to, at(l));
}

function find(root, dir, files) {
  process.chdir(path.join(root, dir));
  const patterns = parseCandidateFiles({ tailwindConfig: {} }, { content: { files } }).map((p) => p.pattern);
  const real = (f) => path.relative(root, fs.realpathSync(f));
  return [...new Set(fg.sync(patterns, { absolute: true }).map(real))].sort();
}

function record(tree) {
  const root = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), 'glob-fixtures-')));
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
    // what gotw.Options{Frontend: {"web"}} scans, without and with globs in web/'s config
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

// randomTree makes a tree and globs out of the names and wildcards below.
function randomTree(name, cases, rnd) {
  const int = (n) => Math.floor(rnd() * n), pick = (a) => a[int(a.length)], chance = (p) => rnd() < p;
  const folders = ['src', 'app', 'lib', 'a', 'b', 'ab', 'foo', 'foobar', '(app)', '[slug]', '[...rest]', 'node_modules', 'dist', 'generated', '.client', '.next', 's', '@acme', 'ui', 'pages', 'a b', '_x'];
  const names = ['Card.tsx', 'Card.ts', 'Card.stories.tsx', 'Card.spec.ts', 'Card.test.tsx', 'App.tsx', 'index.html', 'x.vue', 'x.svelte', '.hidden.tsx', '+page.svelte', 'a b.tsx', '_draft.tsx', 'é.tsx', '😀.tsx',
    'a.b.c', '!x.tsx', '@x.tsx', 'home.templ', 'main.go', 'foo', 'a.', 'x.', '.env', 'ts', 'tsx', '(app).tsx', '[slug].tsx', 'a.tsx', 'b.tsx', 'aa.tsx', 'ab.tsx', 'Button.d.ts', 'x.min.js', 'x.js', '$x.ts', 'x,y.ts', 's.tsx', 'l.tsx'];
  const wild = ['**', '**', '**', '**', '*', '*', '*.tsx', '*.ts', '*.{ts,tsx}', '*.{js,ts,jsx,tsx}', '*.{html,vue,svelte}', '!(*.stories|*.spec).tsx', '!(*.stories|*.spec|*.test).{ts,tsx}', '*!(*.stories|*.spec).{ts,tsx}',
    '!(*.d).ts', '!(foo)', '!(foo|app)', '!(node_modules|dist)', '!(*.min).js', '?(a)b.tsx', '?(Card|App).tsx', '+(a|b).tsx', '+(a|b)', '@(src|app)', '@(src|app|lib)', '(src|app)', '(app)', '(a|b).tsx', '[a-f]*', '[!_]*.tsx',
    '[^_]*', '[slug]', '[...rest]', '[slug].tsx', '[a-cs]', '[ab]', '[ab]+', 'Card.*', '*.*.tsx', '*.stories.*', '.*', '.*.tsx', '*(Card|App).{tsx,ts}', 'Card?(.stories).tsx', 'Card*(.stories|.test).tsx', '!(a|b)*', '*foo*',
    'foo*', '*oo', '?.tsx', '??.tsx', '*.t?', 'C?rd.*', '{**,.client}', '{src,app}', '{src,app/lib}', '{,a}', '*.@(ts|tsx)', '*.(ts|tsx)', '*.+(ts|x)', '*+(b|c).tsx', '@(*.stories|App).tsx', '!(*)', '!(*.tsx)', '**.tsx', 'a**',
    '*.!(ts|tsx)', '!(Card).*', '!(Card.*)', '*-!(x).ts', '$*.ts', '*,*.ts', '!x.tsx', '@x.tsx', '+page.svelte', '*.vue', '{*.vue,*.svelte}', '.{client,next}', '[.]client', '[!.]*', 'x.min.!(css)', '!(*.stories|*.spec).@(ts|tsx)',
    '!(+(a|b)|foo).tsx', '@(!(a)|b).tsx', '(*).tsx'];
  const tails = ['*.tsx', '*.{ts,tsx}', '*', '**', '*.svelte', '!(*.stories|*.spec).{ts,tsx}', '**/*.tsx', '**/*'];
  const some = (n, f) => Array.from({ length: n }, f);
  const files = new Set(), links = {}, dirs = ['w', 'a'];
  const used = (p) => files.has(p) || p in links || dirs.includes(p);
  some(14, () => { const d = pick(dirs) + '/' + pick(folders); if (!used(d)) dirs.push(d); });
  some(45, () => { const f = pick(dirs) + '/' + pick(names); if (!used(f)) files.add(f); });
  files.add('w/x'); // an empty folder isn't recorded
  if (chance(0.6)) some(3, () => { // to a folder without links in it that isn't above the link
    const to = pick(dirs), l = pick(dirs) + '/' + pick([...folders, ...names]);
    if (!used(l) && !l.startsWith(to + '/') && !Object.keys(links).some((k) => k.startsWith(to + '/')) && [...files].some((f) => f.startsWith(to + '/'))) links[l] = path.relative(path.dirname(l), to);
  });
  if (chance(0.3)) links[pick(dirs) + '/broken.tsx'] = './nope';
  if (chance(0.15)) links[pick(dirs) + '/loop'] = '.';
  const segment = () => (chance(0.35) ? pick(chance(0.6) ? folders : names) : pick(wild));
  const glob = () => {
    if (chance(0.45)) return './' + (chance(0.5) ? pick(folders) + '/' : '') + '**/' + (chance(0.3) ? pick(chance(0.5) ? folders : wild) + '/' : '') + pick(chance(0.8) ? wild : names);
    let p = [...some(1 + int(4), segment), ...(chance(0.5) ? [pick(tails)] : [])].join('/');
    if (chance(0.05)) p += '/';
    if (chance(0.03)) p = p.replace('/', '//');
    if (chance(0.06)) return '../' + pick(['w', 'a']) + '/' + p;
    return (chance(0.6) || p.startsWith('{,') ? './' : '') + p;
  };
  const not = () => pick([() => './' + pick(folders), () => '**/' + pick(folders), () => './**/' + pick(folders) + '/**', () => glob().replace(/^!+/, ''), () => './' + pick(folders) + '/' + pick(folders), () => '**/' + pick(wild)])();
  return { name, files: [...files].sort(), links, cases: some(cases, () => {
    const content = [glob()];
    while (chance(0.35)) content.push(glob());
    while (chance(0.35)) content.push('!' + not());
    return ['w', ...content];
  }) };
}

let trees = [project, workspace], out = path.join(__dirname, '..', 'testdata', 'glob.json');
if (process.argv[2] === 'random') {
  let [seed, n, cases] = process.argv.slice(3, 6).map(Number), t = seed >>> 0;
  const rnd = () => { t = (t + 0x6d2b79f5) >>> 0; let x = Math.imul(t ^ (t >>> 15), t | 1); x ^= x + Math.imul(x ^ (x >>> 7), x | 61); return ((x ^ (x >>> 14)) >>> 0) / 2 ** 32; };
  trees = Array.from({ length: n }, (_, i) => randomTree(`random ${seed}.${i}`, cases, rnd));
  out = path.resolve(process.argv[6]);
}
trees = trees.map(record);
fs.writeFileSync(out, JSON.stringify(trees, null, 1) + '\n');
const all = trees.flatMap((t) => t.cases);
console.log(trees.length, 'trees,', all.length, 'cases,', all.filter((c) => c.files.length).length, 'of them find files');
