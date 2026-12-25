// Projects for make-vite-fixtures.mjs.
//
// A case has a name and the files of a project. `from` is the stylesheet that is
// built, and `id` what Vite calls it, if that is not its path. `config` is the one
// for Vite, or a function that makes it for the folder of the project. `edits` are
// files that are saved later, one after the other.
import path from 'node:path'
import { CASES } from './postcss-cases.mjs'

const page = { 'index.html': '<div class="underline flex p-4 hover:text-red-500 md:shadow-sm brand">' }
const app = '@import "tailwindcss/theme";\n@import "tailwindcss/utilities";\n'
const styled = (name) => `.${name} { color: red; }\n`
const plugin = (name) => `module.exports = ({ addUtilities }) => addUtilities({ '.brand': { content: '"${name}"' } })\n`
const json = JSON.stringify

/** The names of files that Vite knows and Tailwind doesn't. */
const NAMES = {
  'an alias for a folder': {
    files: { 'src/app.css': `${app}@import "@/parts/a.css";\n@import "@/parts/b";\n@plugin "@/plugin.js";`, 'src/parts/a.css': '@import "@/parts/c.css";\n' + styled('a'), 'src/parts/b.css': styled('b'), 'src/parts/c.css': styled('c'), 'src/plugin.js': plugin('alias') },
    alias: (folder) => ({ '@': path.join(folder, 'src') }),
  },
  'aliases for files': {
    files: { 'src/app.css': `${app}@import "#css";\n@plugin "#js";\n@config "#config";`, 'src/parts/a.css': styled('a'), 'src/plugin.js': plugin('alias'), 'src/config.js': 'module.exports = { theme: { extend: { spacing: { 4: "4px" } } } }' },
    alias: (folder) => ({ '#css': path.join(folder, 'src/parts/a.css'), '#js': path.join(folder, 'src/plugin.js'), '#config': path.join(folder, 'src/config.js') }),
  },
  'aliases with an expression': {
    files: { 'src/app.css': `${app}@import "~ui/a.css";\n@import "theme:dark";`, 'node_modules/ui/package.json': '{}', 'node_modules/ui/a.css': styled('a'), 'src/themes/dark.css': styled('dark') },
    alias: (folder) => [{ find: /^~(.*)$/, replacement: '$1' }, { find: /^theme:(.*)$/, replacement: `${folder}/src/themes/$1.css` }],
  },
  'an alias for a package': {
    files: {
      'src/app.css': `${app}@import "ui/a.css";\n@plugin "ui";`,
      'node_modules/ui/package.json': '{}',
      'node_modules/ui/a.css': styled('wrong'),
      'node_modules/ui/index.js': plugin('wrong'),
      'node_modules/ui2/package.json': '{}',
      'node_modules/ui2/a.css': styled('right'),
      'node_modules/ui2/index.js': plugin('right'),
    },
    alias: () => ({ ui: 'ui2' }),
  },
  'an alias without a folder': {
    files: { 'src/app.css': `${app}@import "@/a.css";`, 'src/parts/a.css': styled('a') },
    alias: () => ({ '@': './parts' }),
  },
  'an alias for another kind of file': {
    files: { 'src/app.css': `${app}@import "ui";\n@plugin "ui";`, 'src/x.js': plugin('alias'), 'node_modules/ui/package.json': json({ main: 'index.js', style: 'index.css' }), 'node_modules/ui/index.js': plugin('package'), 'node_modules/ui/index.css': styled('package') },
    alias: (folder) => ({ ui: path.join(folder, 'src/x.js') }),
  },
  'an alias for nothing': {
    files: { 'src/app.css': `${app}\n@import "@/a.css";` },
    alias: (folder) => ({ '@': path.join(folder, 'gone') }),
    at: 'src/app.css:4:1',
  },
  'files next to the stylesheet, without a dot': {
    files: { 'src/app.css': `${app}@import "a.css";\n@import "parts/b.css";\n@import "./c";`, 'src/a.css': styled('a'), 'src/parts/b.css': styled('b'), 'src/c.css': styled('c'), 'node_modules/a.css': styled('wrong') },
  },
  'fields of a package': {
    files: {
      'src/app.css': `${app}@import "one";\n@import "two";\n@plugin "one";\n@plugin "two";`,
      'node_modules/one/package.json': json({ main: './main.js', module: './module.mjs', style: './style.css' }),
      'node_modules/one/main.js': plugin('main'),
      'node_modules/one/module.mjs': `export default ({ addUtilities }) => addUtilities({ '.brand': { content: '"module"' } })\n`,
      'node_modules/one/style.css': styled('style'),
      'node_modules/one/index.css': styled('index'),
      'node_modules/two/package.json': json({ main: './main.js', browser: './browser.js', style: 'style' }),
      'node_modules/two/main.js': plugin('main'),
      'node_modules/two/browser.js': plugin('browser'),
      'node_modules/two/style.css': styled('style2'),
    },
  },
  'exports of a package': {
    files: {
      'src/app.css': `${app}@import "ui";\n@import "ui/theme.css";\n@import "ui/mode.css";\n@import "ui/icons/a.css";\n@plugin "ui/plugin";`,
      'node_modules/ui/package.json': json({
        exports: {
          '.': { style: './style.css', default: './index.js' },
          './theme.css': './css/theme.css',
          './mode.css': { development: './css/development.css', production: './css/production.css' },
          './icons/*': './css/icons/*',
          './plugin': { browser: './js/browser.js', import: './js/import.mjs', require: './js/require.js' },
        },
      }),
      'node_modules/ui/style.css': styled('style'),
      'node_modules/ui/css/theme.css': styled('theme'),
      'node_modules/ui/css/development.css': styled('development'),
      'node_modules/ui/css/production.css': styled('production'),
      'node_modules/ui/css/icons/a.css': styled('icon'),
      'node_modules/ui/js/browser.js': plugin('browser'),
      'node_modules/ui/js/import.mjs': `export default ({ addUtilities }) => addUtilities({ '.brand': { content: '"import"' } })\n`,
      'node_modules/ui/js/require.js': plugin('require'),
    },
  },
  'extensions of plugins': {
    files: { 'src/app.css': `${app}@plugin "./one";\n@plugin "./two";`, 'src/one.mjs': `export default ({ addUtilities }) => addUtilities({ '.brand': { content: '"mjs"' } })\n`, 'src/one.js': plugin('js'), 'src/one.ts': plugin('ts'), 'src/two/index.js': plugin('index') },
  },
  'extensions from the config': {
    files: { 'src/app.css': `${app}@plugin "./one";`, 'src/one.js': plugin('js'), 'src/one.server.js': plugin('server') },
    resolve: { extensions: ['.server.js', '.js'] },
  },
  'conditions from the config': {
    files: { 'src/app.css': `${app}@plugin "ui";\n@import "ui/a.css";`, 'node_modules/ui/package.json': json({ exports: { '.': { special: './special.js', default: './default.js' }, './a.css': { special: './special.css', default: './default.css' } } }), 'node_modules/ui/special.js': plugin('special'), 'node_modules/ui/default.js': plugin('default'), 'node_modules/ui/special.css': styled('special'), 'node_modules/ui/default.css': styled('default') },
    resolve: { conditions: ['special'] },
  },
}

const sheet = 'src/app.css'
const tailwind = { ...page, [sheet]: `${app}.a { @apply p-1; }\n` }
const component = '@reference "./app.css";\n.title { @apply underline p-2; color: --alpha(red / 50%); }\n'
const IDS = [
  ...['?inline', '?direct', '?used', '?t=1700000000000', '?inline&t=1', '?transform-only', '#x'].map((end) => [sheet, end]),
  ...['?raw', '?url', '?worker', '?sharedworker', '?inline&url', '?x=url', '?urls', '?commonjs-proxy', '?x&raw'].map((end) => [sheet, end]),
  ['src/App.vue', '?vue&type=style&index=0&scoped=7a7a37b1&lang.css'],
  ['src/App.vue', '?vue&type=style&index=0&lang.module.css'],
  ['src/App.vue', '?vue&type=style&index=0&lang.scss'],
  ['src/App.vue', '?vue&type=script&setup=true&lang.ts'],
  ['src/App.svelte', '?svelte&type=style&lang.css'],
  ['src/page.astro', '?astro&type=style&index=1&lang.css'],
  ['index.html', '?html-proxy&index=0.css'],
  ['index.html', '?html-proxy&inline-css&index=0.css'],
  ['index.html', '?html-proxy&inline-css&style-attr&index=12.css'],
  ['index.html', '?html-proxy&index=0.js'],
  ['node_modules/.vite/deps/ui.css', ''],
  ['src/.css', ''],
  ['src/app.scss', ''],
  ['src/app.css.js', ''],
  ['src/app.module.css', ''],
  ['src/a.js', '?b.css'],
]

const tree = { ...page, 'lib/a.js': '"p-1"', 'lib/deep/b.js': '"p-2"', 'web/index.html': 'p-3', 'web/src/c.vue': 'p-5', 'web/public/d.txt': 'p-6' }

export const VITE_CASES = [
  // Those for PostCSS that have a file and no other plugin
  ...CASES.filter(({ options = {}, imports, ...c }) => !imports && !('from' in c && !c.from?.match(/^\w/)) && !options.optimize && options.transformAssetUrls === undefined).map(
    ({ options, css, from = sheet, files, ...c }) => ({ ...c, from, files: css === undefined ? files : { ...files, [from]: css }, root: options?.base }),
  ),
  ...Object.entries(NAMES).map(([name, { files, alias, resolve, at }]) => ({ name, files: { ...page, ...files }, at, config: (folder) => ({ resolve: { ...resolve, alias: alias?.(folder) } }) })),
  ...IDS.map(([from, end]) => ({ name: `the id ${from}${end}`, files: { ...tailwind, [from]: from === sheet ? tailwind[from] : component }, from, id: from + end })),
  { name: 'the id of a stylesheet that is no file', files: tailwind, id: '\0virtual:app.css', text: '@reference "./src/app.css"; .a { @apply p-1 }' },
  { name: 'a comment inside the name of a rule', files: { ...page, 'src/app.css': '@tail/* c */wind utilities;' } },
  { name: 'a mistake in a stylesheet that Tailwind has nothing to do with', files: { ...page, 'src/app.css': '.a { color: red }\n.b { color: blue\n' }, at: 'src/app.css:2:1' },
  { name: 'the id of a stylesheet that Tailwind has nothing to do with', files: { ...page, 'src/b.css': '@import "./c.css"; @theme { --a: b }', 'src/c.css': styled('c') }, from: 'src/b.css' },
  { name: 'a folder of its own for the front end', files: { ...tree, 'web/src/app.css': app }, from: 'web/src/app.css', root: 'web' },
  { name: 'files outside of it', files: { ...tree, 'web/src/app.css': `${app}@source "../../lib";\n@source "../../lib/**/*.vue";\n@source not "../public";` }, from: 'web/src/app.css', root: 'web' },
  { name: 'a stylesheet outside of it', files: { ...tree, 'lib/app.css': app }, from: 'lib/app.css', root: 'web' },
  { name: 'a pattern where a folder has to be', files: { ...tree, 'src/app.css': '@import "tailwindcss/utilities" source("../lib/**/*.js");' }, at: 'src/app.css:1:1' },
  { name: 'a folder that is not there', files: { ...tree, 'src/app.css': '@import "tailwindcss/utilities" source("../gone");' }, at: 'src/app.css:1:1' },
  { name: 'images with odd names', files: { ...page, 'src/app.css': app, 'src/a#b.svg': '<svg class="p-7">', 'src/c.svg': '<svg class="p-8">', 'src/#d/e.html': 'p-9' } },
  {
    name: 'one save after the other',
    files: { ...page, 'src/app.css': `${app}@import "./theme.css";\n@plugin "./plugin.js";`, 'src/theme.css': '@theme { --spacing: 1px; }', 'src/plugin.js': plugin('first') },
    edits: [
      {},
      { 'src/new.html': 'p-1 m-2' },
      { 'src/theme.css': '@theme { --spacing: 2px; }' },
      { 'src/plugin.js': plugin('second') },
      { 'src/app.css': `${app}@import "./theme.css";\n.a { @apply m-3; }` },
      { 'src/app.css': '.nothing { color: red }' },
      { 'src/app.css': `${app}@import "./gone.css";` },
      { 'src/app.css': `${app}@import "./found.css";`, 'src/found.css': '.a { @apply nope }' },
      { 'src/found.css': styled('again') },
    ],
  },
]

const main = (names) => names.map((name, i) => `import x${i} from ${json(name)}\nconsole.log(x${i})\n`).join('')
const image = '<svg xmlns="http://www.w3.org/2000/svg" width="1" height="1"/>'
const site = {
  'index.html': '<!doctype html><html><head><link rel="stylesheet" href="./src/app.css"></head><body class="p-4 flex hover:underline"><script type="module" src="./src/main.js"></script></body></html>',
  'src/main.js': main(['./card.module.css', './text.css?inline', './image.js']) + "import './button.css'\n",
  'src/image.js': `export default '${'<img class="shadow-lg md:rotate-45">'}'`,
  'src/app.css': '@import "tailwindcss";\n@import "./fonts/fonts.css";\n@theme { --color-brand: #663399; }\n.hero { background: url("./hero.svg"); }\n',
  'src/fonts/fonts.css': '@font-face { font-family: "Local"; src: url("./local.woff2") format("woff2"); }\n',
  'src/fonts/local.woff2': 'x'.repeat(5000),
  'src/hero.svg': image + ' '.repeat(5000),
  'src/card.module.css': '@reference "./app.css";\n.card { @apply bg-brand p-2 shadow-sm; }\n',
  'src/text.css': '@reference "./app.css";\n.text { @apply text-sm/6; color: theme(--color-red-500/50%); }\n',
  'src/button.css': '.button { color: red; &:hover { color: blue } }\n',
}

/** Whole sites for `vite build` and for the dev server, with the files to ask it for. */
export const SITES = [
  { name: 'a site', files: site, ask: ['/src/app.css', '/src/app.css?direct', '/src/card.module.css', '/src/text.css?inline', '/src/button.css', '/src/main.js', '/index.html'] },
  { name: 'a site with source maps', files: site, config: { css: { devSourcemap: true }, build: { sourcemap: true } }, ask: ['/src/app.css', '/src/app.css?direct', '/src/card.module.css'] },
  { name: 'a site without minification', files: site, config: { build: { cssMinify: false, minify: false } } },
  { name: 'a site with other targets', files: site, config: { build: { cssTarget: ['chrome80', 'safari13'], cssCodeSplit: false } } },
  { name: 'a site for a server', files: { ...site, 'src/main.js': main(['./app.css?url', './card.module.css', './text.css?inline']) }, config: { build: { ssr: 'src/main.js' } } },
  { name: 'a library', files: { ...site, 'src/main.js': `import './app.css'\n${main(['./card.module.css'])}` }, config: { build: { lib: { entry: 'src/main.js', formats: ['es'], fileName: 'lib' } } } },
  {
    name: 'a page with its own styles',
    files: { ...site, 'index.html': '<!doctype html><html><head><style>\n@reference "./src/app.css";\nbody { @apply p-3 text-brand; }\n</style><style>.plain { color: red }</style></head><body style="color: blue" class="m-4"></body></html>' },
  },
  {
    name: 'a site with several pages',
    files: { ...site, 'about.html': site['index.html'].replace('flex', 'grid') },
    config: (folder) => ({ build: { rollupOptions: { input: [`${folder}/index.html`, `${folder}/about.html`] } } }),
  },
  { name: 'a site with a stylesheet that has mistakes', files: { ...site, 'src/text.css': '.text {\n  color: red;\n  @apply nope;\n}\n' }, ask: ['/src/text.css?inline'] },
]
