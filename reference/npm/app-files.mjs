// Small apps with the usual tools, each as somebody would write it for Tailwind's packages.
// `needs` are their packages, `build` the command, and `out` the folder with the result.
// Of `pages` the text has to be the same too. `keeps` is how many packages of Tailwind stay.
const CLASSES = `flex min-h-screen flex-col items-center justify-between gap-4 bg-white p-6 text-gray-900 dark:bg-gray-950 dark:text-gray-100
sm:flex-row md:grid md:grid-cols-3 lg:gap-8 hover:bg-blue-500/50 focus-visible:ring-2 focus-visible:ring-offset-2 rounded-lg border shadow-md
w-1/2 max-w-screen-lg -mt-2 space-x-2 divide-y divide-gray-200 text-sm/6 font-semibold tracking-tight underline-offset-4 group-hover:opacity-75
peer-checked:translate-x-4 before:absolute before:content-[''] after:block bg-gradient-to-r from-pink-500 via-red-500 to-yellow-500 bg-clip-text
animate-spin transition duration-300 ease-in-out scale-95 rotate-45 blur-sm backdrop-blur-md grid-cols-[1fr_2fr] top-[3px] [mask-type:luminance]
data-[open]:block aria-expanded:rotate-180 supports-[display:grid]:grid print:hidden motion-reduce:animate-none first:pt-0 last:pb-0 odd:bg-gray-50
line-clamp-3 aspect-video object-cover sr-only not-sr-only text-brand bg-brand/20`.replaceAll('\n', ' ')

const theme4 = `@theme {
  --color-brand: oklch(0.7 0.15 200);
  --font-display: 'Inter', sans-serif;
}
@utility tab-4 {
  tab-size: 4;
}
@custom-variant pointer-coarse (@media (pointer: coarse));
.card {
  @apply rounded-xl p-4 shadow-lg hover:shadow-xl;
  color: --alpha(var(--color-brand) / 50%);
}
`
const css4 = `@import "tailwindcss";\n${theme4}`
const css3 = `@tailwind base;\n@tailwind components;\n@tailwind utilities;\n@layer components {\n  .card {\n    @apply rounded-xl p-4 shadow-lg hover:shadow-xl;\n    color: theme('colors.brand');\n  }\n}\n`
const config3 = (content) => `const colors = require('tailwindcss/colors')
const plugin = require('tailwindcss/plugin')

/** @type {import('tailwindcss').Config} */
module.exports = {
  content: ${JSON.stringify(content)},
  darkMode: 'class',
  theme: { extend: { colors: { brand: '#0ea5e9', neutral: colors.stone }, fontFamily: { display: ['Inter', ...require('tailwindcss/defaultTheme').fontFamily.sans] } } },
  plugins: [plugin(({ addUtilities }) => addUtilities({ '.tab-4': { tabSize: '4' } }))],
}
`
const html = (body = '', head = '') => `<!doctype html>\n<html lang="en">\n<head><meta charset="utf-8"><title>App</title>${head}</head>\n<body>${body}</body>\n</html>\n`
const jsx = `export default function App() {\n  return (\n    <main className="${CLASSES}">\n      <p className="card tab-4 pointer-coarse:p-8">Hi</p>\n    </main>\n  )\n}\n`
const layout = `import './globals.css'\n\nexport default function Layout({ children }) {\n  return (\n    <html lang="en">\n      <body>{children}</body>\n    </html>\n  )\n}\n`
const page = `<main class="${CLASSES}"><p class="card tab-4 pointer-coarse:p-8">Hi</p></main>`

const TW4 = { tailwindcss: '4.3.5' }
const TW3 = { tailwindcss: '3.4.19' }
const VITE4 = { ...TW4, '@tailwindcss/vite': '4.3.5', vite: '^8.0.0' }
const REACT = { react: '^19.0.0', 'react-dom': '^19.0.0' }

export const apps = {
  'vite-react': {
    needs: { ...VITE4, ...REACT, '@vitejs/plugin-react': '*' },
    files: {
      'vite.config.js': `import react from '@vitejs/plugin-react'\nimport tailwindcss from '@tailwindcss/vite'\n\nexport default { plugins: [react(), tailwindcss()] }\n`,
      'index.html': html('<div id="root"></div><script type="module" src="/src/main.jsx"></script>'),
      'src/main.jsx': `import { createRoot } from 'react-dom/client'\nimport './index.css'\nimport App from './App.jsx'\n\ncreateRoot(document.getElementById('root')).render(<App />)\n`,
      'src/App.jsx': jsx, 'src/index.css': css4,
    },
    build: 'vite build', out: 'dist',
  },
  'vite-vue': {
    needs: { ...VITE4, vue: '^3.5.0', '@vitejs/plugin-vue': '*' },
    files: {
      'vite.config.ts': `import { defineConfig } from 'vite'\nimport vue from '@vitejs/plugin-vue'\nimport tailwindcss from '@tailwindcss/vite'\n\nexport default defineConfig({ plugins: [vue(), tailwindcss()] })\n`,
      'index.html': html('<div id="app"></div><script type="module" src="/src/main.ts"></script>'),
      'src/main.ts': `import { createApp } from 'vue'\nimport './style.css'\nimport App from './App.vue'\n\ncreateApp(App).mount('#app')\n`,
      'src/App.vue': `<template>${page}</template>\n\n<style scoped>\n@reference "./style.css";\nmain {\n  @apply border-brand font-display;\n}\n</style>\n`, 'src/style.css': css4,
    },
    build: 'vite build', out: 'dist',
  },
  'vite-postcss-3': {
    needs: { ...TW3, vite: '^7.0.0', postcss: '*', autoprefixer: '*' },
    files: {
      'postcss.config.js': `module.exports = { plugins: { tailwindcss: {}, autoprefixer: {} } }\n`,
      'tailwind.config.js': config3(['./index.html', './src/**/*.{js,ts,jsx,tsx}']),
      'index.html': html(page + '<script type="module" src="/src/main.js"></script>'),
      'src/main.js': `import './index.css'\n`, 'src/index.css': css3,
    },
    build: 'vite build', out: 'dist',
  },
  sveltekit: {
    needs: { ...VITE4, '@sveltejs/kit': '^2.0.0', '@sveltejs/adapter-static': '^3.0.0', '@sveltejs/vite-plugin-svelte': '^7.0.0', svelte: '^5.0.0' },
    files: {
      'vite.config.js': `import tailwindcss from '@tailwindcss/vite'\nimport { sveltekit } from '@sveltejs/kit/vite'\n\nexport default { plugins: [tailwindcss(), sveltekit()] }\n`,
      'svelte.config.js': `import adapter from '@sveltejs/adapter-static'\n\nexport default { kit: { adapter: adapter() } }\n`,
      'src/app.html': html('<div>%sveltekit.body%</div>', '%sveltekit.head%'), 'src/app.css': css4,
      'src/routes/+layout.js': `export const prerender = true\n`,
      'src/routes/+layout.svelte': `<script>\n  import '../app.css'\n  let { children } = $props()\n</script>\n\n{@render children()}\n`,
      'src/routes/+page.svelte': `${page}\n\n<style>\n  @reference "../app.css";\n  main {\n    @apply border-brand;\n  }\n</style>\n`,
    },
    module: true, build: 'vite build', out: 'build',
  },
  astro: {
    needs: { ...TW4, '@tailwindcss/vite': '4.3.5', astro: '*' },
    files: {
      'astro.config.mjs': `import { defineConfig } from 'astro/config'\nimport tailwindcss from '@tailwindcss/vite'\n\nexport default defineConfig({ vite: { plugins: [tailwindcss()] } })\n`,
      'src/pages/index.astro': `---\nimport '../styles/global.css'\n---\n\n${html(page)}\n<style>\n  @reference "../styles/global.css";\n  main {\n    @apply border-brand;\n  }\n</style>\n`,
      'src/styles/global.css': css4,
    },
    module: true, build: 'astro build', out: 'dist',
  },
  nuxt: {
    needs: { ...TW4, '@tailwindcss/vite': '4.3.5', nuxt: '^4.0.0', vue: '^3.5.0' },
    files: {
      'nuxt.config.ts': `import tailwindcss from '@tailwindcss/vite'\n\nexport default defineNuxtConfig({ compatibilityDate: '2026-01-01', css: ['~/assets/css/main.css'], telemetry: false, vite: { plugins: [tailwindcss()] } })\n`,
      'app/app.vue': `<template>${page}</template>\n`, 'app/assets/css/main.css': css4,
    },
    module: true, build: 'nuxt build', out: '.output/public',
  },
  next: {
    needs: { ...TW4, '@tailwindcss/postcss': '4.3.5', ...REACT, next: '^16.0.0' },
    files: {
      'postcss.config.mjs': `export default { plugins: { '@tailwindcss/postcss': {} } }\n`,
      'app/layout.js': layout,
      'app/page.js': jsx, 'app/globals.css': css4,
    },
    build: 'next build', out: '.next/static',
  },
  'next-3': {
    needs: { ...TW3, ...REACT, next: '^16.0.0', postcss: '*', autoprefixer: '*' },
    files: {
      'postcss.config.js': `module.exports = { plugins: { tailwindcss: {}, autoprefixer: {} } }\n`,
      'tailwind.config.js': config3(['./app/**/*.{js,ts,jsx,tsx,mdx}']),
      'app/layout.js': layout,
      'app/page.js': jsx, 'app/globals.css': css3,
    },
    build: 'next build', out: '.next/static',
  },
  // These ask Tailwind for something while the server makes a page
  'next-server': {
    needs: { ...TW4, '@tailwindcss/postcss': '4.3.5', ...REACT, next: '^16.0.0', 'react-email': '*' },
    files: {
      'postcss.config.mjs': `export default { plugins: { '@tailwindcss/postcss': {} } }\n`,
      'app/layout.js': layout, 'app/globals.css': css4,
      'app/page.js': `import { compile } from 'tailwindcss'
import { Body, Button, Html, render, Tailwind } from 'react-email'

export default async function App() {
  const mail = await render(<Tailwind><Html><Body className="bg-white p-4"><Button className="rounded-lg bg-red-500/50" href="https://example.com">Go</Button></Body></Html></Tailwind>)
  const { build } = await compile('@theme { --color-brand: #0ea5e9 } @tailwind utilities;')
  return <main className="flex p-4"><pre>{build(['text-brand', 'flex'])}</pre><pre>{mail}</pre></main>
}
`,
    },
    build: 'next build', out: '.next', pages: ['server/app/index.html'],
  },
  'next-server-3': {
    // In the browser there is no go4wind, so there the page takes Tailwind's package
    needs: { ...TW3, 'tailwindcss-in-page': 'npm:tailwindcss@3.4.19', ...REACT, next: '^16.0.0', postcss: '*', autoprefixer: '*' }, keeps: 1,
    files: {
      'postcss.config.js': `module.exports = { plugins: { tailwindcss: {}, autoprefixer: {} } }\n`,
      'tailwind.config.js': config3(['./app/**/*.{js,ts,jsx,tsx,mdx}']),
      'app/layout.js': layout, 'app/globals.css': css3,
      'app/page.js': `import resolveConfig from 'tailwindcss/resolveConfig'
import config from '../tailwind.config.js'
import Client from './client'

const { theme } = resolveConfig(config)

export default function App() {
  return <main className="flex p-4 tab-4">{theme.colors.brand} {theme.colors.neutral[500]} {theme.screens.md} {theme.fontFamily.display.join()} <Client /></main>
}
`,
      'app/client.js': `'use client'
import resolveConfig from 'tailwindcss-in-page/resolveConfig'
import config from '../tailwind.config.js'

const { theme } = resolveConfig(config)

export default function Client() {
  return <b>{theme.colors.brand}</b>
}
`,
    },
    build: 'next build', out: '.next', pages: ['server/app/index.html'],
  },
  webpack: {
    needs: { ...TW4, '@tailwindcss/webpack': '4.3.5', webpack: '^5.0.0', 'webpack-cli': '*', 'css-loader': '*', 'mini-css-extract-plugin': '*' },
    files: {
      'webpack.config.js': `const Extract = require('mini-css-extract-plugin')\n\nmodule.exports = {\n  mode: 'production',\n  plugins: [new Extract()],\n  module: { rules: [{ test: /\\.css$/, use: [Extract.loader, 'css-loader', '@tailwindcss/webpack'] }] },\n}\n`,
      'src/index.js': `import './index.css'\ndocument.body.innerHTML = ${JSON.stringify(page)}\n`, 'src/index.css': css4,
    },
    build: 'webpack', out: 'dist',
  },
  'webpack-3': {
    needs: { ...TW3, webpack: '^5.0.0', 'webpack-cli': '*', 'css-loader': '*', 'postcss-loader': '*', postcss: '*', autoprefixer: '*', 'mini-css-extract-plugin': '*' },
    files: {
      'webpack.config.js': `const Extract = require('mini-css-extract-plugin')\n\nmodule.exports = {\n  mode: 'production',\n  plugins: [new Extract()],\n  module: { rules: [{ test: /\\.css$/, use: [Extract.loader, 'css-loader', 'postcss-loader'] }] },\n}\n`,
      'postcss.config.js': `module.exports = { plugins: [require('tailwindcss'), require('autoprefixer')] }\n`,
      'tailwind.config.js': config3(['./src/**/*.js']),
      'src/index.js': `import './index.css'\ndocument.body.innerHTML = ${JSON.stringify(page)}\n`, 'src/index.css': css3,
    },
    build: 'webpack', out: 'dist',
  },
  rsbuild: {
    needs: { ...TW4, '@rsbuild/core': '^2.0.0', '@rsbuild/plugin-tailwindcss': '*' },
    files: {
      'rsbuild.config.js': `import { pluginTailwindcss } from '@rsbuild/plugin-tailwindcss'\n\nexport default { plugins: [pluginTailwindcss()] }\n`,
      'src/index.js': `import './index.css'\ndocument.body.innerHTML = ${JSON.stringify(page)}\n`, 'src/index.css': css4,
    },
    module: true, build: 'rsbuild build', out: 'dist',
  },
  parcel: {
    needs: { ...TW4, '@tailwindcss/postcss': '4.3.5', parcel: '^2.0.0', postcss: '*' },
    pins: { '@lezer/lr': '1.4.2' }, // later ones break Parcel, whoever makes the CSS
    files: { '.postcssrc': '{ "plugins": { "@tailwindcss/postcss": {} } }\n', 'src/index.html': html(page, '<link rel="stylesheet" href="./index.css">'), 'src/index.css': css4 },
    build: 'parcel build src/index.html --no-cache', out: 'dist',
  },
  'postcss-cli': {
    needs: { ...TW4, '@tailwindcss/postcss': '4.3.5', postcss: '*', 'postcss-cli': '*' },
    files: { 'postcss.config.mjs': `import tailwindcss from '@tailwindcss/postcss'\n\nexport default { plugins: [tailwindcss()] }\n`, 'index.html': html(page), 'src/index.css': css4 },
    build: 'postcss src/index.css -o dist/index.css', out: 'dist',
  },
  cli: {
    needs: { ...TW4, '@tailwindcss/cli': '4.3.5' },
    files: { 'index.html': html(page), 'src/index.css': css4 },
    build: 'tailwindcss -i src/index.css -o dist/index.css --minify', out: 'dist',
  },
  'cli-3': {
    needs: TW3,
    files: { 'index.html': html(page), 'src/index.css': css3, 'tailwind.config.js': config3(['./*.html']) },
    build: 'tailwindcss -i src/index.css -o dist/index.css --minify', out: 'dist',
  },
  // Tailwind 3 between other plugins for PostCSS, some of the project's own
  'cli-postcss-3': {
    needs: { ...TW3, 'postcss-import': '*', 'postcss-custom-media': '*', autoprefixer: '*' },
    files: {
      'index.html': html(page), 'tailwind.config.js': config3(['./*.html']),
      'postcss.config.js': `module.exports = ({ env }) => ({
  plugins: {
    'postcss-import': {}, './before.js': { env }, 'tailwindcss/nesting': {}, tailwindcss: {}, autoprefixer: {},
    'postcss-custom-media': {}, './after.js': {}, cssnano: false,
  },
})
`,
      'before.js': `module.exports = ({ env }) => ({ postcssPlugin: 'before', Declaration: { '--from-before': (decl) => { decl.value = env } } })
module.exports.postcss = true
`,
      'after.js': `module.exports = () => ({
  postcssPlugin: 'after',
  Once(root, { result }) {
    root.append({ selector: '.count', nodes: [] })
    root.last.append({ prop: '--rules', value: String(root.nodes.length) }, { prop: 'user-select', value: 'none' })
    root.walkRules('.p-4', (rule) => rule.cloneAfter({ selector: '.like-p-4' }))
  },
})
module.exports.postcss = true
`,
      'src/index.css': `@import './more.css';\n${css3}\n@custom-media --small (max-width: 30em);\n@media (--small) { .card { @apply p-2; &:hover { @apply underline; } } }\n:root { --from-before: x; }\n`,
      'src/more.css': '.more { @apply flex select-none; }\n@layer components { .part { color: theme(colors.red.500); } }\n',
    },
    build: 'tailwindcss -i src/index.css -o dist/index.css --postcss', out: 'dist',
  },
  // Rules inside of rules, a config that the PostCSS config holds, and plugins that are programs
  'nested-3': {
    needs: { ...TW3, vite: '^7.0.0', postcss: '*', 'postcss-nesting': '*', autoprefixer: '*', '@tailwindcss/forms': '*', '@tailwindcss/typography': '*' },
    files: {
      'postcss.config.js': `const plugin = require('tailwindcss/plugin')
const flatten = require('tailwindcss/lib/util/flattenColorPalette').default

const list = [1, 2, 3].map((n) => ({ [\`.card-\${n}\`]: { padding: \`\${n * 3}px\`, '&:hover': { opacity: String(1 / n) } } }))
module.exports = {
  plugins: [
    require('tailwindcss/nesting'),
    require('tailwindcss')({
      content: ['./index.html'],
      theme: { extend: { colors: { brand: '#123456' }, spacing: ({ theme }) => ({ brand: \`calc(\${theme('fontSize.xl')[0]} * 2)\` }) } },
      plugins: [
        require('@tailwindcss/forms'), require('@tailwindcss/typography'),
        plugin(({ addComponents, matchUtilities, theme }) => {
          addComponents(Object.assign({}, ...list))
          matchUtilities({ glow: (value) => ({ boxShadow: \`0 0 9px \${value}\` }) }, { values: flatten(theme('colors')), type: 'color' })
        }),
      ],
    }),
    require('autoprefixer'),
  ],
}
`,
      'index.html': html(page + '<p class="card-2 glow-sky-300 md:hover:glow-brand p-brand prose"><input type="text"></p><script type="module" src="/src/main.js"></script>'),
      'src/main.js': `import './index.css'\nimport './more.css'\n`,
      'src/index.css': css3 + '.nav { @apply p-2; & a { @apply text-brand; &:hover { @apply underline } } @screen md { .open & { display: flex } } }\n',
      'src/more.css': '.more { color: red; .less & { color: theme(\'colors.brand\') } @media print { &-er { top: 0 } } }\n',
    },
    build: 'vite build', out: 'dist',
  },
  'react-router': {
    needs: { ...VITE4, ...REACT, 'react-router': '^7.0.0', '@react-router/dev': '^7.0.0', '@react-router/node': '^7.0.0', isbot: '^5.0.0' },
    files: {
      'vite.config.ts': `import { reactRouter } from '@react-router/dev/vite'\nimport tailwindcss from '@tailwindcss/vite'\nimport { defineConfig } from 'vite'\n\nexport default defineConfig({ plugins: [tailwindcss(), reactRouter()] })\n`,
      'app/root.jsx': `import { Links, Meta, Outlet, Scripts } from 'react-router'\nimport './app.css'\n\nexport default function Root() {\n  return (\n    <html lang="en">\n      <head>\n        <Meta />\n        <Links />\n      </head>\n      <body>\n        <Outlet />\n        <Scripts />\n      </body>\n    </html>\n  )\n}\n`,
      'app/routes.js': `import { index } from '@react-router/dev/routes'\n\nexport default [index('./home.jsx')]\n`, 'app/home.jsx': jsx, 'app/app.css': css4,
    },
    module: true, build: 'react-router build', out: 'build/client',
  },
  vitepress: {
    needs: { ...TW4, '@tailwindcss/vite': '4.3.5', vitepress: '^1.0.0', vue: '^3.5.0' },
    files: {
      '.vitepress/config.mjs': `import tailwindcss from '@tailwindcss/vite'\n\nexport default { title: 'Docs', vite: { plugins: [tailwindcss()] } }\n`,
      '.vitepress/theme/index.js': `import Theme from 'vitepress/theme'\nimport './style.css'\n\nexport default Theme\n`, '.vitepress/theme/style.css': css4, 'index.md': `# Hi\n\n${page}\n`,
    },
    module: true, build: 'vitepress build', out: '.vitepress/dist',
  },
  'nuxt-ui': {
    needs: { ...TW4, '@nuxt/ui': '^4.0.0', nuxt: '^4.0.0', vue: '^3.5.0' },
    files: {
      'nuxt.config.ts': `export default defineNuxtConfig({ compatibilityDate: '2026-01-01', modules: ['@nuxt/ui'], css: ['~/assets/css/main.css'], telemetry: false, fonts: { providers: { google: false, bunny: false, fontshare: false, fontsource: false, googleicons: false } } })\n`,
      'app/app.vue': `<template><UApp><UButton color="primary">Go</UButton>${page}</UApp></template>\n`, 'app/assets/css/main.css': `@import "tailwindcss";\n@import "@nuxt/ui";\n${theme4}`,
    },
    module: true, build: 'nuxt build', out: '.output/public',
  },
}
