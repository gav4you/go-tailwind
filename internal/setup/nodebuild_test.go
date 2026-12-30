package setup

import (
	"fmt"
	"maps"
	"path/filepath"
	"strings"
	"testing"
)

// TestNodeBuild has projects with front ends that a tool in Node builds. It compares
// what they get for the package of Tailwind there.
func TestNodeBuild(t *testing.T) {
	const (
		vite      = `{"devDependencies": {"@tailwindcss/vite": "^4", "vite": "^8"}}`
		next      = `{"dependencies": {"next": "16"}, "devDependencies": {"tailwindcss": "^3.4.1"}}`
		bun       = `{"dependencies": {"bun-plugin-tailwind": "^0.1.2", "tailwindcss": "4"}}`
		viteFile  = "import { defineConfig } from 'vite'\nimport tailwindcss from '@tailwindcss/vite'\n\nexport default defineConfig({\n  optimizeDeps: { exclude: ['@tailwindcss/vite'] },\n  plugins: [tailwindcss()],\n})\n"
		viteOwn   = "import tailwindcss from './go4wind.js'\n\nexport default {\n  plugins: [tailwindcss()],\n}\n"
		postCSS3  = "module.exports = {\n  plugins: {\n    'postcss-import': {},\n    'tailwindcss/nesting': {},\n    tailwindcss: {},\n    autoprefixer: {},\n  },\n}\n"
		postCSS4  = "export default {\n  plugins: [\"@tailwindcss/postcss\"],\n}\n"
		config3   = "module.exports = { content: ['./src/**/*.tsx'] }"
		vite4     = "@tailwindcss/vite | -vite-plugin -o "
		postCSS   = "[process.cwd() + '/go4wind.cjs']"
		forVite   = " | import tailwindcss from '@tailwindcss/vite' > import tailwindcss from './go4wind"
		forLayout = `<body class="p-1">{{ block "main" . }}</body>`
	)
	for _, tt := range []struct {
		name    string
		project files
		o       Options
		want    string // version | input | node build | changes | other builds | template | Dockerfiles | config with nothing to do
	}{
		{"Vite", files{"web/package.json": vite, "web/vite.config.ts": viteFile, "web/src/app.css": base4}, Options{},
			"4 | web/src/app.css | web/vite.config.ts makes web/src/app.css with " + vite4 + "web/go4wind.ts" + forVite + "'"},
		{"in its folder", files{"web/package.json": vite, "web/vite.config.mjs": viteFile, "web/src/app.css": base4}, Options{Dir: "web"},
			"4 | web/src/app.css | web/vite.config.mjs makes web/src/app.css with " + vite4 + "web/go4wind.mjs" + forVite + ".mjs'"},
		{"a given stylesheet", files{"web/package.json": vite, "web/vite.config.js": viteFile, "web/src/a.css": base4, "web/src/b.css": base4}, Options{Input: "web/src/b.css"},
			"4 | web/src/b.css | web/vite.config.js makes web/src/b.css with " + vite4 + "web/go4wind.js" + forVite + ".js'"},
		{"PostCSS, with Tailwind 3", files{"package.json": next, "postcss.config.js": postCSS3, "tailwind.config.js": config3, "src/app.css": base3}, Options{},
			"3 | src/app.css | postcss.config.js makes src/app.css with tailwindcss | -postcss-plugin -o go4wind.cjs | tailwindcss: {}, > " + postCSS + ": {},"},
		{"a list of plugins", files{"web/package.json": next, "web/postcss.config.mjs": postCSS4, "web/app/a.css": base4}, Options{},
			`4 | web/app/a.css | web/postcss.config.mjs makes web/app/a.css with @tailwindcss/postcss | -postcss-plugin -o web/go4wind.cjs | plugins: ["@tailwindcss/postcss"], > plugins: [process.cwd() + '/go4wind.cjs'],`},
		{"Expo", files{"package.json": `{"dependencies": {"expo": "58"}}`, "postcss.config.mjs": postCSS4, "src/a.css": base4}, Options{},
			`4 | src/a.css | postcss.config.mjs makes src/a.css with @tailwindcss/postcss | -postcss-plugin -o go4wind.cjs | plugins: ["@tailwindcss/postcss"], > plugins: [process.cwd() + '/go4wind.cjs'],`},
		{"JSON", files{"web/package.json": `{"devDependencies": {"@angular/build": "22"}}`, "web/.postcssrc.json": `{ "plugins": { "@tailwindcss/postcss": {} } }`, "web/src/a.css": base4}, Options{},
			`4 | web/src/a.css | web/.postcssrc.json makes web/src/a.css with @tailwindcss/postcss | -postcss-plugin -o web/go4wind.cjs | { "plugins": { "@tailwindcss/postcss": {} } } > { "plugins": { "./go4wind.cjs": {} } }`},
		{"PostCSS in the config of Vite", files{"package.json": `{"dependencies": {"vite": "8"}}`, "tailwind.config.ts": "import type {Config} from 'tailwindcss'\nexport default {content: ['*.vue']} satisfies Config",
			"vite.config.ts": "// import tailwindcss from 'tailwindcss'\nimport tailwindcss from 'tailwindcss'\nexport default { css: { postcss: { plugins: [tailwindcss()] } } }", "a.css": base3}, Options{},
			"3 | a.css | vite.config.ts makes a.css with tailwindcss | -postcss-plugin -o go4wind.cjs | import tailwindcss from 'tailwindcss' > import tailwindcss from './go4wind.cjs'"},
		{"a config in a folder", files{"web/package.json": next, "web/conf/postcss.config.cjs": "module.exports = { plugins: [require('tailwindcss')('./tw.js'), require('autoprefixer')] }", "web/conf/a.css": base3}, Options{},
			"3 | web/conf/a.css | web/conf/postcss.config.cjs makes web/conf/a.css with tailwindcss | -postcss-plugin -o web/go4wind.cjs | module.exports = { plugins: [require('tailwindcss')('./tw.js'), require('autoprefixer')] } > module.exports = { plugins: [require('../go4wind.cjs')('./tw.js'), require('autoprefixer')] }"},
		{"a loader", files{"web/package.json": "{}", "web/webpack.config.js": "module.exports = {\n  module: { rules: [{ test: /\\.css$/, use: [\n    'css-loader',\n    { loader: '@tailwindcss/webpack' },\n  ] }] },\n}", "web/a.css": base4}, Options{},
			"4 | web/a.css | web/webpack.config.js makes web/a.css with @tailwindcss/webpack | -webpack-loader -o web/go4wind-loader.cjs | { loader: '@tailwindcss/webpack' }, > { loader: './go4wind-loader.cjs' },"},
		{"Rsbuild", files{"web/package.json": "{}", "web/rsbuild.config.ts": "import { pluginTailwindcss } from '@rsbuild/plugin-tailwindcss'\n\nexport default { plugins: [pluginTailwindcss()] }\n", "web/a.css": base4}, Options{},
			"4 | web/a.css | web/rsbuild.config.ts makes web/a.css with @rsbuild/plugin-tailwindcss | -webpack-loader -o web/go4wind-loader.cjs | import { pluginTailwindcss } from '@rsbuild/plugin-tailwindcss' > import { pluginTailwindcss } from './go4wind-loader.cjs'"},
		{"Bun", files{"package.json": bun, "tsconfig.json": "{}", "build.ts": "import tailwind from \"bun-plugin-tailwind\";\nawait Bun.build({ entrypoints: [\"a.html\"], external: [\"bun-plugin-tailwind\"], plugins: [tailwind] });\n", "bunfig.toml": "[serve.static]\n# plugins = [\"bun-plugin-tailwind\"]\nplugins = [\"bun-plugin-tailwind\"]\n", "a.css": base4}, Options{},
			`4 | a.css | build.ts makes a.css with bun-plugin-tailwind | -bun-plugin -o go4wind-tailwind.ts | import tailwind from "bun-plugin-tailwind"; > import tailwind from "./go4wind-tailwind";; bunfig.toml: plugins = ["bun-plugin-tailwind"] > plugins = ["./go4wind-tailwind"]`},
		{"Bun, with a script in a folder", files{"web/package.json": bun, "web/scripts/bundle.js": "const { default: tailwind } = await import('bun-plugin-tailwind')\n", "web/bunfig.toml": "[serve.static]\nplugins = [\n  'bun-plugin-tailwind', # for the CSS\n]\n", "web/a.css": base4}, Options{},
			"4 | web/a.css | web/bunfig.toml makes web/a.css with bun-plugin-tailwind | -bun-plugin -o web/go4wind-tailwind.js | 'bun-plugin-tailwind', # for the CSS > './go4wind-tailwind.js', # for the CSS; web/scripts/bundle.js: const { default: tailwind } = await import('bun-plugin-tailwind') > const { default: tailwind } = await import('../go4wind-tailwind.js')"},
		{"Nuxt", files{"web/package.json": `{"devDependencies": {"nuxt": "4"}}`, "web/nuxt.config.ts": "export default defineNuxtConfig({\n  css: ['~/a.css'],\n  postcss: {\n    plugins: {\n      tailwindcss: {},\n      autoprefixer: {},\n    },\n  },\n  build: {\n    tailwindcss: {},\n    transpile: ['tailwindcss'],\n  },\n})\n", "web/tailwind.config.js": config3, "web/a.css": base3}, Options{},
			"3 | web/a.css | web/nuxt.config.ts makes web/a.css with tailwindcss | -postcss-plugin -o web/go4wind.cjs | tailwindcss: {}, > " + postCSS + ": {},"},
		{"Nuxt with Tailwind 4", files{"package.json": `{"devDependencies": {"nuxt": "4"}}`, "nuxt.config.ts": "export default defineNuxtConfig({\n  postcss: { plugins: { '@tailwindcss/postcss': {} } },\n  hooks: {\n    '@tailwindcss/postcss': () => {},\n  },\n})\n", "a.css": base4}, Options{},
			"4 | a.css | nuxt.config.ts makes a.css with @tailwindcss/postcss | -postcss-plugin -o go4wind.cjs | postcss: { plugins: { '@tailwindcss/postcss': {} } }, > postcss: { plugins: { " + postCSS + ": {} } },"},
		{"Nuxt, with a comment", files{"package.json": `{"devDependencies": {"nuxt": "4"}}`, "nuxt.config.ts": "export default defineNuxtConfig({\n  postcss: { // what Nuxt adds to the plugins that it has\n    plugins: {\n      tailwindcss: {},\n    },\n  },\n})\n", "tailwind.config.js": config3, "a.css": base3}, Options{},
			"3 | a.css | nuxt.config.ts makes a.css with tailwindcss | -postcss-plugin -o go4wind.cjs | tailwindcss: {}, > " + postCSS + ": {},"},
		{"Nuxt, with nothing before the option", files{"package.json": `{"devDependencies": {"nuxt": "4"}}`, "nuxt.config.ts": "export default defineNuxtConfig({\npostcss: { plugins: { tailwindcss: {} } },\n})\n", "tailwind.config.js": config3, "a.css": base3}, Options{},
			"3 | a.css | nuxt.config.ts makes a.css with tailwindcss | -postcss-plugin -o go4wind.cjs | postcss: { plugins: { tailwindcss: {} } }, > postcss: { plugins: { " + postCSS + ": {} } },"},
		{"Nuxt's module", files{"package.json": `{"devDependencies": {"nuxt": "4"}}`, "nuxt.config.ts": "export default defineNuxtConfig({\n  modules: ['@nuxtjs/tailwindcss'],\n  postcss: { plugins: { tailwindcss: {} } },\n})\n", "tailwind.config.js": config3, "a.css": base3}, Options{},
			"3 | a.css | nuxt.config.ts makes a.css with @nuxtjs/tailwindcss | -postcss-plugin -o go4wind.cjs"},
		{"names for the loader of PostCSS", files{"package.json": "{}", "webpack.config.js": "module.exports = { module: { rules: [{ test: /css$/, use: ['css-loader', {\n  loader: 'postcss-loader',\n  options: { postcssOptions: {\n    plugins: {\n      '@tailwindcss/postcss': {},\n    },\n  } },\n}] }] } }", "a.css": base4}, Options{},
			"4 | a.css | webpack.config.js makes a.css with @tailwindcss/postcss | -postcss-plugin -o go4wind.cjs | '@tailwindcss/postcss': {}, > " + postCSS + ": {},"},
		{"Laravel Mix", files{"package.json": `{"devDependencies": {"laravel-mix": "6"}}`, "webpack.mix.js": "const mix = require('laravel-mix')\n\nmix.postCss('css/a.css', 'public/css', [\n  require('tailwindcss'),\n])\n", "tailwind.config.js": config3, "css/a.css": base3}, Options{},
			"3 | css/a.css | webpack.mix.js makes css/a.css with tailwindcss | -postcss-plugin -o go4wind.cjs | require('tailwindcss'), > require('./go4wind.cjs'),"},
		{"Docusaurus", files{"docs/package.json": "{}", "docs/docusaurus.config.js": "export default {\n  plugins: [() => ({\n    name: 'tailwind',\n    configurePostCss(options) {\n      options.plugins.push(require('@tailwindcss/postcss'))\n      return options\n    },\n  })],\n}\n", "docs/src/a.css": base4}, Options{},
			"4 | docs/src/a.css | docs/docusaurus.config.js makes docs/src/a.css with @tailwindcss/postcss | -postcss-plugin -o docs/go4wind.cjs | options.plugins.push(require('@tailwindcss/postcss')) > options.plugins.push(require('./go4wind.cjs'))"},
		{"a plugin of the project for Docusaurus", files{"docs/package.json": "{}", "docs/docusaurus.config.js": "module.exports = { plugins: ['./plugins/tailwind-config.cjs'] }", "docs/plugins/tailwind-config.cjs": "module.exports = () => ({\n  name: 'tailwind',\n  configurePostCss(options) {\n    options.plugins = options.plugins.filter((name) => !name.startsWith('tailwindcss'))\n    options.plugins.push(\n      require('@tailwindcss/postcss')({ optimize: false }),\n    )\n    return options\n  },\n})\n", "docs/src/a.css": base4}, Options{},
			"4 | docs/src/a.css | docs/plugins/tailwind-config.cjs makes docs/src/a.css with @tailwindcss/postcss | -postcss-plugin -o docs/go4wind.cjs | require('@tailwindcss/postcss')({ optimize: false }), > require('../go4wind.cjs')({ optimize: false }),"},
		{"the package of 4, and the stylesheet of 3", files{"web/package.json": next, "web/postcss.config.mjs": postCSS4, "web/tailwind.config.js": config3, "web/a.css": base3}, Options{},
			`4 | web/a.css | web/postcss.config.mjs makes web/a.css with @tailwindcss/postcss | -postcss-plugin -o web/go4wind.cjs | plugins: ["@tailwindcss/postcss"], > plugins: [process.cwd() + '/go4wind.cjs'],`},
		{"two configs", files{"package.json": vite, "vite.config.js": viteFile, "postcss.config.cjs": postCSS3, "a.css": base4}, Options{},
			"4 | a.css | vite.config.js makes a.css with " + vite4 + "go4wind.js" + forVite + ".js' | | | | postcss.config.cjs"},
		{"two configs for the same version", files{"package.json": vite, "vite.config.js": viteFile, "postcss.config.mjs": postCSS4, "a.css": base4}, Options{},
			"4 | a.css | vite.config.js makes a.css with " + vite4 + "go4wind.js" + forVite + ".js' | | | | postcss.config.mjs"},
		{"two configs, and the plugin for Vite is there", files{"web/package.json": vite, "web/vite.config.js": viteOwn, "web/postcss.config.mjs": postCSS4, "web/a.css": base4}, Options{},
			"4 | web/a.css | web/vite.config.js makes web/a.css with web/go4wind.js | | | | | web/postcss.config.mjs"},
		{"two configs, and both plugins are there", files{"web/package.json": vite, "web/vite.config.js": viteOwn, "web/postcss.config.js": strings.Replace(postCSS3, "tailwindcss:", postCSS+":", 1), "web/a.css": base4}, Options{},
			"4 | web/a.css | web/vite.config.js makes web/a.css with web/go4wind.js | | | | | web/postcss.config.js"},
		{"two configs, and SCSS", files{"web/package.json": vite, "web/vite.config.js": viteFile, "web/postcss.config.js": postCSS4, "web/a.scss": base4}, Options{},
			"4: web/vite.config.js is for it | | web/vite.config.js makes something with " + vite4 + "web/go4wind.js" + forVite + ".js' | | | | web/postcss.config.js"},
		{"two configs, and one is for another front end too", files{"ui/package.json": `{"name": "ui", "devDependencies": {"vite": "8"}}`, "ui/vite.config.js": viteFile, "ui/postcss.config.mjs": postCSS4, "ui/a.css": base4,
			"web/package.json": `{"dependencies": {"next": "16", "ui": "*"}}`, "web/postcss.config.mjs": "export { default } from 'ui/postcss.config.mjs'\n", "app/package.json": `{"dependencies": {"next": "16", "ui": "*"}}`, "app/postcss.config.mjs": "export { default } from 'ui/postcss.config.mjs'\n"}, Options{},
			"4 | ui/a.css | ui/postcss.config.mjs makes ui/a.css with @tailwindcss/postcss | -postcss-plugin -o ui/go4wind.cjs | plugins: [\"@tailwindcss/postcss\"], > plugins: [process.cwd() + '/../ui/go4wind.cjs'], | ui/vite.config.js"},
		{"plugins for PostCSS in Vite's config, which reads no other then", files{"package.json": vite, "vite.config.js": "import tailwind from 'tailwindcss'\n\nexport default {\n  css: {\n    postcss: { plugins: [tailwind()] },\n  },\n}\n", "postcss.config.js": postCSS3, "tailwind.config.js": config3, "a.css": base3}, Options{},
			"3 | a.css | vite.config.js makes a.css with tailwindcss | -postcss-plugin -o go4wind.cjs | import tailwind from 'tailwindcss' > import tailwind from './go4wind.cjs'; postcss.config.js: tailwindcss: {}, > " + postCSS + ": {},"},

		// Without a stylesheet in CSS
		{"SCSS", files{"web/package.json": vite, "web/vite.config.js": viteFile, "web/src/app.scss": base4}, Options{},
			"4: web/vite.config.js is for it | | web/vite.config.js makes something with " + vite4 + "web/go4wind.js" + forVite + ".js'"},
		{"SCSS, with Tailwind 3", files{"web/package.json": next, "web/postcss.config.js": postCSS3, "web/conf/tw.js": config3, "web/src/app.scss": base3}, Options{},
			"3: web/postcss.config.js is for it | | web/postcss.config.js makes something with tailwindcss | -postcss-plugin -o web/go4wind.cjs | tailwindcss: {}, > " + postCSS + ": {},"},

		{"SCSS, and the plugin for PostCSS is there", files{"package.json": next, "postcss.config.js": strings.Replace(postCSS3, "tailwindcss:", postCSS+":", 1), "conf/tw.js": config3, "app.scss": base3}, Options{},
			"3 | | postcss.config.js makes something with go4wind.cjs"},

		// Something else
		{"the plugin is there", files{"web/package.json": vite, "web/vite.config.js": viteOwn, "web/app.css": base4}, Options{},
			"4 | web/app.css | web/vite.config.js makes web/app.css with web/go4wind.js"},
		{"the plugin for PostCSS is there", files{"package.json": next, "postcss.config.js": strings.Replace(postCSS3, "tailwindcss:", postCSS+":", 1), "tailwind.config.js": config3, "app.css": base3}, Options{},
			"3 | app.css | postcss.config.js makes app.css with go4wind.cjs"},
		{"the plugin for Bun is there", files{"package.json": bun, "build.ts": "import tailwind from './go4wind-tailwind'\n", "app.css": base4}, Options{},
			"4 | app.css | build.ts makes app.css with go4wind-tailwind"},
		{"a script that builds something else", files{"package.json": bun, "build.ts": "import { compile } from 'tailwindcss'\n", "app.css": base4}, Options{},
			"4 | app.css"},
		{"a tool that is only in a script", files{"package.json": `{"scripts": {"build": "webpack --mode production"}}`, "postcss.config.mjs": postCSS4, "a.css": base4}, Options{},
			`4 | a.css | postcss.config.mjs makes a.css with @tailwindcss/postcss | -postcss-plugin -o go4wind.cjs | plugins: ["@tailwindcss/postcss"], > plugins: [process.cwd() + '/go4wind.cjs'],`},
		{"a config for PostCSS that nothing reads", files{"package.json": `{"scripts": {"css": "tailwindcss -i in.css -o out.css"}, "dependencies": {"vite": "8"}}`, "postcss.config.js": postCSS3, "tailwind.config.js": config3, "in.css": base3}, Options{},
			"3 | in.css"},
		{"the same with a tool that has its own", files{"package.json": `{"devDependencies": {"postcss": "8", "react-scripts": "5"}}`, "postcss.config.js": postCSS3, "tailwind.config.js": config3, "in.css": base3}, Options{},
			"3 | in.css"},
		{"the same with both", files{"package.json": `{"scripts": {"build": "react-scripts build"}, "devDependencies": {"react-scripts": "5", "webpack": "5"}}`, "postcss.config.js": postCSS3, "tailwind.config.js": config3, "in.css": base3}, Options{},
			"3 | in.css"},
		{"the same with one that reads it after all", files{"package.json": `{"dependencies": {"react-scripts": "5"}, "devDependencies": {"@craco/craco": "7"}}`, "postcss.config.js": postCSS3, "tailwind.config.js": config3, "in.css": base3}, Options{},
			"3 | in.css | postcss.config.js makes in.css with tailwindcss | -postcss-plugin -o go4wind.cjs | tailwindcss: {}, > " + postCSS + ": {},"},
		{"another stylesheet too", files{"web/package.json": vite, "web/vite.config.js": viteFile, "web/src/app.css": base4, "views/app.css": base4}, Options{},
			"4 | views/app.css | web/vite.config.js makes web/src/app.css with " + vite4 + "web/go4wind.js" + forVite + ".js'"},
		{"a stylesheet that does not load it, in the second front end", files{"a/package.json": vite, "a/vite.config.js": viteFile, "a/app.css": base4, "web/package.json": vite, "web/vite.config.js": viteFile, "web/new.css": "a {}"}, Options{Input: "web/new.css"},
			"4 | web/new.css | web/vite.config.js makes web/new.css with " + vite4 + "web/go4wind.js" + forVite + ".js' | a/vite.config.js"},
		{"another one for React Native", files{"app/package.json": `{"dependencies": {"nativewind": "5"}}`, "app/global.css": base4, "web/package.json": vite, "web/vite.config.js": viteFile, "web/src/app.css": base4}, Options{},
			"4 | web/src/app.css | web/vite.config.js makes web/src/app.css with " + vite4 + "web/go4wind.js" + forVite + ".js'"},
		{"only that for React Native", files{"package.json": `{"dependencies": {"nativewind": "5"}}`, "global.css": base4}, Options{},
			"4 | global.css"},
		{"another one for 3", files{"web/package.json": vite, "web/vite.config.js": viteFile, "web/src/app.css": base4, "tailwind.config.js": below, "views/app.css": base3}, Options{},
			"3 | views/app.css | web/vite.config.js makes web/src/app.css with " + vite4 + "web/go4wind.js" + forVite + ".js'"},
		{"several front ends", files{"a/package.json": vite, "a/vite.config.js": viteFile, "a/app.css": base4, "b/package.json": next, "b/postcss.config.mjs": postCSS4, "b/app.css": base4, "c/package.json": vite, "c/vite.config.js": viteFile, "c/vitest.config.js": viteFile}, Options{},
			"4 | a/app.css | a/vite.config.js makes a/app.css with " + vite4 + "a/go4wind.js" + forVite + ".js' | b/postcss.config.mjs, c/vite.config.js"},
		{"templates", files{"web/package.json": vite, "web/vite.config.js": viteFile, "web/app.css": base4, "web/index.html": forLayout, "docs/a.html": `<p class="p-1">`, "views/layout.html": forLayout, "views/a.templ": `<p class="p-1">`}, Options{},
			"4 | web/app.css | web/vite.config.js makes web/app.css with " + vite4 + "web/go4wind.js" + forVite + ".js' | | views/a.templ static/app.css"},
		{"Dockerfiles", files{"web/package.json": vite, "web/vite.config.js": viteFile, "web/app.css": base4,
			"Dockerfile": "FROM golang:1.27 AS build\nFROM --platform=$BUILDPLATFORM docker.io/library/node:24-alpine AS web\n", "Containerfile": "ARG GO=1.27\nfrom oven/bun:1\n", "web/Dockerfile.dev": "FROM ${NODE_IMAGE}\n",
			"docker/ready.Dockerfile": "FROM node:24\nCOPY --from=go /go4wind /usr/local/bin/\n", "docker/Dockerfile": "# FROM node:24\nFROM ubuntu:24.04\nCOPY --from=node:24 /a /b\n"}, Options{},
			"4 | web/app.css | web/vite.config.js makes web/app.css with " + vite4 + "web/go4wind.js" + forVite + ".js' | | | Containerfile, Dockerfile, web/Dockerfile.dev"},
		{"pages with the script", files{"web/package.json": vite, "web/vite.config.js": viteFile, "web/app.scss": base4, "a.html": script4 + "<p class='p-1'>"}, Options{},
			"4: web/vite.config.js is for it | input.css"},
	} {
		checkNodeBuild(t, tt.name, tt.project, tt.o, tt.want)
	}
}

// checkNodeBuild compares what Init says about the project, whose folder it gets as an
// absolute path and as one from the working directory.
func checkNodeBuild(t *testing.T, name string, project files, o Options, want string) {
	t.Helper()
	for _, isShort := range []bool{false, true} {
		dir, o := write(t, project), o
		base := dir
		if isShort {
			t.Chdir(dir)
			base = "."
		}
		if o.Dir = filepath.Join(base, o.Dir); o.Input != "" {
			o.Input = filepath.Join(base, o.Input)
		}
		r, err := Init(o)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		version := fmt.Sprint(r.Version)
		if strings.HasSuffix(r.Reason, ".js is for it") {
			version += ": " + r.Reason
		}
		parts := []string{version, r.Input, "", "", "", "", strings.Join(r.Dockerfiles, ", "), ""}
		if b := r.Node; b != nil {
			stylesheet := b.Stylesheet
			if stylesheet == "" {
				stylesheet = "something"
			}
			parts[2] = b.Config + " makes " + stylesheet + " with " + b.Plugin
			if b.Package != "" {
				parts[2] = b.Config + " makes " + stylesheet + " with " + b.Package + " | " + b.Option + " -o " + b.Plugin
			}
			var changes []string
			for _, c := range b.Changes {
				changes = append(changes, c.Old+" > "+c.New)
			}
			for _, other := range b.Also {
				for _, c := range other.Changes {
					changes = append(changes, other.Config+": "+c.Old+" > "+c.New)
				}
			}
			parts[3], parts[4] = strings.Join(changes, "; "), strings.Join(r.More, ", ")
			if r.Template != "" {
				parts[5] = r.Template + " " + r.Output
			}
			if b.Idle != nil {
				parts[7] = b.Idle.Config
			}
		}
		for parts[len(parts)-1] == "" {
			parts = parts[:len(parts)-1]
		}
		got := filepath.ToSlash(strings.ReplaceAll(strings.Join(parts, " | "), dir+string(filepath.Separator), ""))
		if got = strings.ReplaceAll(got, "  ", " "); got != want {
			t.Errorf("%s:\n%s\nwant\n%s", name, got, want)
		}
		if after := read(t, dir); r.Node != nil && r.Node.Stylesheet == r.Input && !maps.Equal(after, project) {
			t.Errorf("%s: it changed the files", name)
		}
	}
}
