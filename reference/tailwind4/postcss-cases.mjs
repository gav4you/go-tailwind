// Projects for make-postcss-fixtures.mjs.
//
// A case has a name and the files of a project. `from` is the one that is built,
// or undefined for a stylesheet that is in no file, and `css` is its text if it is
// not among the files. With `imports`, which can have options, postcss-import runs
// first. `options` are those of the plugin: `base` is a folder of the project. `at`
// is where the mistake is that stops the build, as npm does not say it.

const HTML = '<div class="underline flex p-4 hover:text-red-500 md:shadow-sm">'
const page = { 'index.html': HTML }

const optimized = { optimize: { minify: false } }

/** The same as it is, and optimized. */
const both = (name, files, more = {}) => [
  { name, files, ...more },
  { name: `${name}, optimized`, files, ...more, options: { ...optimized, ...more.options } },
]

const example = {
  'index.html': '<div class="underline 2xl:font-bold hocus:underline inverted:flex"></div>',
  'plugin.js': `module.exports = function ({ addVariant }) {
  addVariant('inverted', '@media (inverted-colors: inverted)')
  addVariant('hocus', ['&:focus', '&:hover'])
}
`,
  'src/index.js': "const className = 'text-2xl text-black/50'",
  'src/relative-import.css': "@plugin '../plugin.js';\n",
}

/** The tests of @tailwindcss/postcss. */
const UPSTREAM = [
  { name: 'the whole of Tailwind', css: "@import 'tailwindcss'" },
  {
    name: '@apply',
    css: '@layer utilities {\n  .foo {\n    @apply text-[black];\n  }\n}\n\n@layer utilities {\n  .bar {\n    color: red;\n  }\n}',
  },
  { name: '@reference and @apply', css: "@reference 'tailwindcss/theme.css';\n.foo {\n  @apply text-red-500;\n}" },
  { name: 'no file', css: "@import 'tailwindcss'", from: undefined },
  { name: 'a plugin', css: "@import 'tailwindcss/utilities';\n@plugin './plugin.js';" },
  { name: 'a plugin from another file', css: "@import 'tailwindcss/utilities';\n@import './src/relative-import.css';" },
  { name: 'nothing for Tailwind', css: '.custom-css {\n  color: red;\n}' },
  { name: '@reference and @variant', css: '@reference "tailwindcss/theme.css";\n\n.foo {\n  @variant md {\n    bar: baz;\n  }\n}' },
  { name: 'only @variant', css: '.foo {\n  @variant data-is-hoverable {\n    bar: baz;\n  }\n}' },
  { name: '@theme and theme()', css: '@theme {\n  --color-red-500: red;\n}\n.custom-css {\n  color: theme(--color-red-500);\n}' },
  { name: 'a relative path', css: '@tailwind utilities', from: './input.css' },
].flatMap(({ name, ...rest }) => both(`npm's test: ${name}`, example, { from: 'input.css', ...rest }))

const fonts = {
  'src/index.css': `@import './fonts/local.css';
@import 'example-font/fonts.css';
@tailwind utilities;
.hero {
  background-image: url('./hero.png');
}
`,
  'src/fonts/local.css': "@font-face {\n  font-family: 'Local Sans';\n  src: url('./local.woff2') format('woff2');\n}\n",
  'node_modules/example-font/fonts.css': "@font-face {\n  font-family: 'Example Sans';\n  src: url('./fonts/ExampleSans.woff2') format('woff2');\n}\n",
}
const importers = {
  'imported by Tailwind': undefined,
  'imported by postcss-import': true,
  'imported by both': { filter: (id) => id !== './fonts/local.css' },
}
const FONTS = Object.entries(importers).flatMap(([name, imports]) =>
  [{}, { optimize: true }, optimized, { ...optimized, transformAssetUrls: false }, { transformAssetUrls: false }].map((options) => ({
    name: `addresses of fonts, ${name}, ${JSON.stringify(options)}`,
    files: fonts,
    from: 'src/index.css',
    imports,
    options,
  })),
)

const relative = {
  'example-project/src/index.css': '@source "./**/*.ts";\n@source not "./**/skip.ts";\n@plugin "./plugin.js";\n@config "../tailwind.config.js";\n',
  'example-project/src/plugin.js': "module.exports = ({ addUtilities }) => addUtilities({ '.of-plugin': { top: 0 } })",
  'example-project/src/a.ts': "'p-[1px] of-plugin text-brand'",
  'example-project/src/skip.ts': "'p-[2px]'",
  'example-project/tailwind.config.js': "module.exports = { theme: { extend: { colors: require('./colors') } } }",
  'example-project/colors.js': "module.exports = { brand: 'red' }",
  'app/src/index.css': "@import '../../example-project/src/index.css';\n@import 'tailwindcss/utilities' source(none);\n",
}

const modules = {
  'index.html': HTML,
  'src/app.css': '@import "tailwindcss";\n@theme { --color-brand: #663399; --animate-spin2: spin2 1s linear infinite; @keyframes spin2 { to { rotate: 360deg } } }\n@utility box { translate: --spacing(2); }\n@custom-variant odd2 (&:nth-child(odd));\n',
  'src/card.module.css': '@reference "./app.css";\n\n.card {\n  @apply shadow-sm translate-x-1 bg-brand/50 box odd2:p-1 animate-spin2;\n  color: --alpha(var(--color-brand) / 20%);\n}\n',
}

const SYNTAX = {
  comments: '/*! first */\n/* second */\n@tailwind /*! a */ utilities;\n.a /*! b */ .b {\n  /*! c */\n  /* d */\n  color /*! e */ : red /*! f */ blue;\n  /*!g*/ }\n@media /*! h */ (width > 1px) { /*!*/ .c { top: 0 /* i */ } }\n/*! last */',
  'without blocks': '@charset "utf-8";\n@layer a, b;\n@import url("https://example.com/a.css") layer(x) supports(display: grid) print;\n@namespace svg url(http://www.w3.org/2000/svg);\n@tailwind utilities;\n@unknown;\n@unknown {}\n.empty {}\n',
  important: '@tailwind utilities;\n.a { color: red !important; top: 0!important; left: 0 ! important; --x: 1 !important; --y: { a: b } !important }\n',
  'custom properties': '@tailwind utilities;\n:root { --a:; --b: ; --c:  { x: y; z: { } } ; --D: a  b\n c; --e: "}" ; --f: url(a;b) }\n.a { margin: 0 0\n    0 0; COLOR: Red; grid-template-areas: "a b"\n   "c d" }\n',
  'semicolons and spaces': '@tailwind utilities;;\n;.a{;color:red;;left:0;}\n\n\n\t.b\n,\n.c   >   .d{\ttop : 0 ; ; }\n@media(width>=1px){.e{top:0}}@media screen{}',
  nesting: '@tailwind utilities;\n.a { color: red; &:hover { color: blue; .b & { top: 0; @media print { left: 0; } } } > .c, + .d { right: 0 } @supports (display: grid) { bottom: 0 } color: green; }\n',
  'Windows lines': '@tailwind utilities;\r\n.a {\r\n  color: red;\r\n  @apply flex;\r\n  background:\r\n    red;\r\n}\r\n/*! a\r\nb */\r\n',
  'other lines': '@tailwind utilities;\f.a {\f  color: red;\r  @apply flex;\f}\n.b { @apply underline }',
  'a byte order mark': '\ufeff@tailwind utilities;\n.a { @apply flex; color: red }',
  characters: '/*! \u{1F33C} \u00e9 */ @tailwind utilities;\n.\u{1F33C} { content: "\u{1F33C}"; @apply flex; color: red }\n.\\31 23\\:a\\/b { --\u00e9: \\1F33C ; top: 0 }\n',
  escapes: '@tailwind utilities;\n.a\\:b { content: "\\"\\a"; background: url( "a b.png" ) } .\\[x\\] { @apply w-[calc(1px+2px)] }\n',
  'at-rules in declarations': '@tailwind utilities;\n.a { @media (width > 1px) { color: red } @layer x { top: 0 } @apply flex; color: theme(--a, 4px); width: calc(1px * 3) }\n@font-face { font-family: x; src: url(x.woff) }\n@page :first { margin: 1in }\n@keyframes k { from { top: 0 } 50.5% { top: 1px } to { top: 2px } }\n@property --z { syntax: "*"; inherits: false }\n',
  utilities: '@layer theme, utilities;\n@layer utilities { @tailwind utilities; }\n@theme { --breakpoint-md: 48rem; }\n@theme inline { --color-a: var(--b); }\n@utility tab-* { tab-size: --value(integer); }\n@utility u { &:hover { top: 0 } }\n@variant dark { .x { top: 0 } }\n.x { @variant md { left: 0 } }',
  'nothing but Tailwind': '@tailwind utilities;',
  'nothing at all': '',
  'only spaces': ' \n ',
  'rules in the wrong place': '.a { @tailwind utilities; } @media print { @import "./b.css"; }',
  'words like its rules': '/* @apply */ .a { content: "@import"; --x: @theme }',
}

const ERRORS = {
  'an unknown class': ['@tailwind utilities;\n.a {\n  color: red;\n  @apply p-1 nope;\n}\n', 'src/app.css:4:14'],
  'an unknown class in another file': ['@import "./wrong/apply.css";\n@tailwind utilities;', 'src/wrong/apply.css:4:5'],
  'a mistake in another file': ['@tailwind utilities;\n@import "./wrong/syntax.css";', 'src/wrong/syntax.css:3:8'],
  'a missing file': ['@import "tailwindcss/utilities";\n@import "./missing.css";', 'src/app.css:2:1'],
  'a missing file in another file': ['@import "./wrong/import.css";', 'src/wrong/import.css:3:1'],
  'an address where no files are': ['@tailwind utilities;\n@import "//example.com/b.css";', 'src/app.css:2:1'],
  'a missing package': ['@import "missing-package";', 'src/app.css:1:1'],
  'a missing plugin': ['@tailwind utilities;\n@plugin "./missing.js";', 'src/app.css:2:1'],
  'an unknown variant': ['@tailwind utilities;\n.a { @variant nope { color: red } }', 'src/app.css:2:6'],
  'a name that is no utility': ['@tailwind utilities;\n@utility Nope! { color: red }', 'src/app.css:2:1'],
  'a theme with a rule': ['@tailwind utilities;\n@theme { .a { color: red } }', 'src/app.css:2:10'],
  'a theme inside of a rule': ['@tailwind utilities;\n.a { @theme { --a: b } }', 'src/app.css:2:6'],
  'a missing folder': ['@tailwind utilities source("./nowhere");', 'src/app.css:1:1'],
  'a wrong option': ['@tailwind utilities;\n@source not inline("a")', 'src/app.css:2:1'],
  'a wrong function': ['@tailwind utilities;\n.a { color: --alpha(red) }', 'src/app.css:2:6'],
  'a missing value of the theme': ['@tailwind utilities;\n.a { color: theme(--nope) }', 'src/app.css:2:6'],
}
const wrong = {
  ...page,
  'src/wrong/apply.css': '/* \u00e9 */\n.b {\n  @apply flex\n    nope;\n}\n',
  'src/wrong/syntax.css': '.b {\n  color: red;\n  top: "0;\n}\n',
  'src/wrong/import.css': '\n\n@import "./gone.css";',
}

const tree = {
  '.gitignore': 'dist\n/out.html\n',
  'package.json': '{}',
  'index.html': 'p-[1px]',
  'out.html': 'p-[2px]',
  'dist/a.html': 'p-[3px]',
  'src/a.vue': '<p class="p-[4px]">',
  'src/deep/er/b.tsx': '"p-[5px]"',
  'src/deep/c.png': 'p-[6px]',
  'src/deep/d.css': '.d { color: var(--color-red-500) }',
  'src/deep/e.unknown': 'p-[7px]',
  'public/f.html': 'p-[8px]',
  'lib/dist/g.html': 'p-[9px]',
  'lib/h.html': 'p-[10px]',
}

export const CASES = [
  ...UPSTREAM,
  ...FONTS,
  ...[undefined, true].flatMap((imports) =>
    both(`relative paths${imports ? ', after postcss-import' : ''}`, relative, { from: 'app/src/index.css', imports }),
  ),
  ...[undefined, true].flatMap((imports) =>
    both(`a CSS module${imports ? ', after postcss-import' : ''}`, modules, { from: 'src/card.module.css', imports }),
  ),
  ...both('another folder than the working directory', { ...modules, 'web/other.html': 'p-[1px]' }, { options: { base: 'web' } }),
  ...both('no file and another folder', { ...modules, 'web/other.html': 'p-[1px]' }, { from: undefined, css: '@import "tailwindcss"; @import "../src/app.css";', options: { base: 'web' } }),
  ...Object.entries(SYNTAX).flatMap(([name, css]) => both(name, { ...page, 'src/app.css': css, 'src/b.css': '.from-b { top: 0 }' })),
  ...Object.entries(ERRORS).map(([name, [css, at]]) => ({ name, files: { ...wrong, 'src/app.css': css }, at })),
  ...['', ' source("../src")', ' source("./deep")', ' source(none)', ' source("./**/*.tsx")'].map((source) => ({
    name: `files to watch${source}`,
    files: { ...tree, 'src/app.css': `@tailwind utilities${source};\n` },
  })),
  {
    name: 'more files to watch',
    files: { ...tree, 'src/app.css': '@tailwind utilities;\n@source "../dist";\n@source "../out.html";\n@source "./*.css";\n@source not "./deep";\n@source "../lib/**/*.{html,js}";\n@source "../nowhere/**/*.html";' },
  },
  {
    name: 'files of a config and a plugin',
    files: {
      ...page,
      'src/app.css': '@config "../config/tailwind.config.js";\n@plugin "../plugins/a";\n@plugin "@tailwindcss/typography";\n@import "./more/b.css";\n@tailwind utilities;',
      'config/tailwind.config.js': "const { brand } = require('./colors.js')\nmodule.exports = { theme: { extend: { colors: { brand } } }, plugins: [require('../plugins/b.js')] }",
      'config/colors.js': "module.exports = { brand: 'red' }",
      'plugins/a/index.js': "module.exports = ({ addUtilities }) => addUtilities(require('./styles'))",
      'plugins/a/styles.js': "module.exports = { '.styled': { top: 0 } }",
      'plugins/b.js': 'module.exports = () => {}',
      'src/more/b.css': '@import "./c.css";\n@import "./c.css" print;',
      'src/more/c.css': '.c { top: 0 }',
      'page.html': 'text-brand styled prose',
    },
  },
]
