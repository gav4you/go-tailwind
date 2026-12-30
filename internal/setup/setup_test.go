package setup

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	script3 = `<script src="https://cdn.tailwindcss.com"></script>`
	script4 = `<script src="https://cdn.jsdelivr.net/npm/@tailwindcss/browser@4"></script>`
	base3   = "@tailwind base;\n@tailwind components;\n@tailwind utilities;\n"
	base4   = "@import \"tailwindcss\";\n"
	head    = "/** @type {import('tailwindcss').Config} */\nmodule.exports = {\n"
	below   = "module.exports = {content: ['./**/*.html']}"
	forAll  = "module.exports = {content: ['./**/*.html', 'web/*.html']}"
	plain   = head + "  content: ['./**/*.{html,templ,go}'],\n  theme: {\n    extend: {},\n  },\n  plugins: [],\n}\n"
)

type files map[string]string

// TestInit sets projects up, and compares the files that are new and what it says
// about them.
func TestInit(t *testing.T) {
	for _, tt := range []struct {
		name    string
		project files
		o       Options
		new     files
		says    string // why this version | what it did | warnings | pages
	}{
		{"nothing", files{"main.go": "package main"}, Options{},
			files{"input.css": base4},
			"4: nothing in the project is for Tailwind 3 | created input.css"},
		{"nothing, for 3", files{}, Options{Version: 3},
			files{"tailwind.config.js": plain},
			"3: | created tailwind.config.js"},
		{"other places", files{}, Options{Version: 3, Config: "conf/tw.cjs", Input: "css/in.css"},
			files{"conf/tw.cjs": plain, "css/in.css": base3},
			"3: | created conf/tw.cjs, created css/in.css"},

		// Projects that have something
		{"a stylesheet for 4", files{"css/a.css": base4, "tailwind.config.js": ""}, Options{}, nil,
			"4: css/a.css loads it | css/a.css already exists"},
		{"a stylesheet for 3", files{"css/a.css": base3}, Options{},
			files{"tailwind.config.js": plain},
			"3: css/a.css loads it | created tailwind.config.js, css/a.css already exists"},
		{"another config than that in a folder", files{"web/tailwind.config.js": "module.exports = {}"}, Options{Config: "tailwind.config.js"},
			files{"tailwind.config.js": plain},
			"3: tailwind.config.js is a config for it | created tailwind.config.js | there is web/tailwind.config.js too. If the project uses that, set it up in that folder, with -cwd"},
		{"that config", files{"web/tailwind.config.js": "module.exports = {}"}, Options{Version: 3, Config: "web/tailwind.config.js"}, nil,
			"3: | web/tailwind.config.js already exists | web/tailwind.config.js has no patterns for the files to look for classes in. These fit the project: content: ['./**/*.{html,templ,go}']"},
		{"an input that tells the version", files{"a.css": base4, "b.css": "@tailwind base;", "tailwind.config.js": "module.exports = {content: ['*.html']}"}, Options{Input: "b.css"}, nil,
			"3: b.css is for it | tailwind.config.js already exists, b.css already exists"},
		{"an input for both versions", files{"a.css": "@tailwind utilities;"}, Options{Input: "a.css"}, nil,
			"4: nothing in the project is for Tailwind 3 | a.css already exists"},
		{"a config that tells the version", files{}, Options{Config: "a.mjs"},
			files{"a.mjs": strings.Replace(plain, "module.exports =", "export default", 1)},
			"3: a.mjs is a config for it | created a.mjs"},
		{"a config without patterns", files{"tailwind.config.js": "module.exports = {content: []}", "a.vue": "<a class='b'>"}, Options{}, nil,
			"3: there is tailwind.config.js | tailwind.config.js already exists | tailwind.config.js has no patterns for the files to look for classes in. These fit the project: content: ['./**/*.{html,templ,go,vue}']"},
		{"a config with patterns", files{"tailwind.config.json": `{"content": ["*.html"]}`}, Options{}, nil,
			"3: there is tailwind.config.json | tailwind.config.json already exists"},
		{"a config that is wrong", files{"tailwind.config.js": "module.exports = {"}, Options{}, nil,
			"3: there is tailwind.config.js | tailwind.config.js already exists"},
		{"a package", files{"package.json": `{"type": "module", "devDependencies": {"tailwindcss": "^3.4.1"}}`}, Options{},
			files{"tailwind.config.js": strings.NewReplacer("module.exports =", "export default", "go}'", "go}', '!./**/node_modules/**'").Replace(plain)},
			"3: package.json asks for it | created tailwind.config.js"},
		{"an input without Tailwind", files{"input.css": "a {}"}, Options{}, nil,
			`4: nothing in the project is for Tailwind 3 | input.css already exists | input.css does not load Tailwind yet. It should begin with @import "tailwindcss";`},
		{"an input with a part of Tailwind", files{"input.css": "@tailwind utilities;"}, Options{}, nil,
			"4: nothing in the project is for Tailwind 3 | input.css already exists"},
		{"an input that imports others", files{"input.css": "@import './a.css';", "a.css": "@layer a;"}, Options{}, nil,
			"4: nothing in the project is for Tailwind 3 | input.css already exists"},
		{"files with classes", files{"a.vue": "<a class='b'>", "b.js": "a.classList.add('b')", "c.min.js": "a.className='b'", "d.svg": "<svg class='b'>", "e.md": "<a class='b'>",
			"f_test.go": script3, "g.tmpl": "class", "vendor/modules.txt": "", "vendor/a/a.php": "<a class='b'>", "z.twig": "<a class='b'>"}, Options{Version: 3},
			files{"tailwind.config.js": strings.Replace(plain, "go}'", "go,js,twig,vue}', '!./vendor/**'", 1)},
			"3: | created tailwind.config.js"},

		// Projects that have it in a folder
		{"a config in a folder", files{"css/a.css": base3, "web/tailwind.config.js": below, "web/tailwind.config.ts": "", "web/src/a.css": base3, "web/a.html": ""}, Options{}, nil,
			"3 in web: there is web/tailwind.config.js | web/tailwind.config.js already exists, web/src/a.css already exists"},
		{"a config in a folder, and the stylesheet elsewhere", files{"css/a.css": base3, "ts/tailwind.config.js": below}, Options{Version: 3}, nil,
			"3 in ts: | ts/tailwind.config.js already exists, css/a.css already exists"},
		{"a config in a folder that is for all", files{"conf/tailwind.config.js": forAll, "conf/a.html": "", "web/a.html": ""}, Options{}, nil,
			"3: there is conf/tailwind.config.js | conf/tailwind.config.js already exists"},
		{"a config in a folder that is for all, and can't be read", files{"conf/tailwind.config.js": strings.Replace(forAll, "}", ", plugins: [require('a')]}", 1), "conf/a.html": "", "web/a.html": ""}, Options{}, nil,
			"3: there is conf/tailwind.config.js | conf/tailwind.config.js already exists"},
		{"a config in a folder that finds nothing there", files{"conf/tailwind.config.js": "module.exports = {content: ['**/*.html', '!web/b.html']}", "web/a.html": ""}, Options{}, nil,
			"3: there is conf/tailwind.config.js | conf/tailwind.config.js already exists"},
		{"a config in a folder that finds more elsewhere", files{"web/tailwind.config.js": "module.exports = {content: ['**/*.html', '**/*.go']}", "web/a.html": "", "a.go": ""}, Options{}, nil,
			"3 in web: there is web/tailwind.config.js | web/tailwind.config.js already exists"},
		{"styles, and a config in a folder", files{"web/tailwind.config.js": below, "a.html": script3 + "<script>tailwind.config = {prefix: 'a-'}</script><style type=\"text/tailwindcss\">a {}</style>"}, Options{}, nil,
			"3: there is web/tailwind.config.js | web/tailwind.config.js already exists | the settings of a.html:1 are not in web/tailwind.config.js, the styles of a.html:1 are in no stylesheet yet | a.html:1"},
		{"a hidden folder", files{".a/tailwind.config.js": below, ".b/a.css": base3}, Options{},
			files{"input.css": base4},
			"4: nothing in the project is for Tailwind 3 | created input.css"},
		{"a stylesheet for 4 in a folder", files{"package.json": "{}", "web/package.json": `{"devDependencies": {"@tailwindcss/vite": "^4.1.0"}}`, "web/src/package.json": "{}", "web/src/a.css": base4, "web/tailwind.config.js": below}, Options{}, nil,
			"4 in web: web/src/a.css loads it | web/src/a.css already exists"},
		{"a stylesheet in SCSS in a folder", files{"web/package.json": `{"devDependencies": {"vite": "8"}}`, "web/vite.config.js": "import tailwindcss from '@tailwindcss/vite'\nexport default { plugins: [tailwindcss()] }\n", "web/a.scss": base4}, Options{}, nil,
			"4 in web: web/vite.config.js is for it"},
		{"a front end with go4wind's plugin, and a config for 3", files{"tailwind.config.js": below, "a.html": script3, "web/package.json": `{"devDependencies": {"next": "16"}}`, "web/postcss.config.js": "module.exports = { plugins: ['./go4wind.cjs'] }"}, Options{}, nil,
			"3: there is tailwind.config.js | tailwind.config.js already exists | | a.html:1"},
		{"a front end with go4wind's plugin, and nothing else", files{"package.json": `{"devDependencies": {"next": "16"}}`, "postcss.config.js": "module.exports = { plugins: ['./go4wind.cjs'] }"}, Options{}, nil,
			"4: nothing in the project is for Tailwind 3"},
		{"a stylesheet for 4 in a folder of a project with Tailwind", files{"package.json": `{"dependencies": {"tailwindcss": "^4"}}`, "web/package.json": `{"dependencies": {"tailwindcss": "^4"}}`, "web/a.css": base4}, Options{}, nil,
			"4: web/a.css loads it | web/a.css already exists"},

		// Pages with the script
		{"a script", files{"a.html": "<head>\n  " + script3}, Options{},
			files{"tailwind.config.js": plain},
			"3: a.html loads it in the browser | created tailwind.config.js | | a.html:2"},
		{"the script for 4", files{"a.templ": script4, "b.templ": script4, "c.templ": script3}, Options{},
			files{"input.css": base4},
			"4: a.templ loads it in the browser | created input.css | c.templ:1 loads Tailwind 3 in the browser, so the stylesheet is not for that page | a.templ:1, b.templ:1"},
		{"a copy of the script", files{"static/tw.js": "a\nconsole.warn('cdn.tailwindcss.com should not be used in production. To use …')"}, Options{},
			files{"tailwind.config.js": plain},
			"3: static/tw.js is its script for the browser | created tailwind.config.js"},
		{"generated code", files{"a.templ": script3, "a_templ.go": "// Code generated by templ - DO NOT EDIT.\n" + script3}, Options{},
			files{"tailwind.config.js": plain},
			"3: a.templ loads it in the browser | created tailwind.config.js | | a.templ:1"},
		{"plugins", files{"a.html": `<script src="https://cdn.tailwindcss.com/3.4.16?plugins=forms,typography@0.5.12&amp;x=1,line-clamp"></script>`}, Options{},
			files{"tailwind.config.js": strings.Replace(plain, "[],\n}", "[require('@tailwindcss/forms'), require('@tailwindcss/typography')],\n}", 1)},
			"3: a.html loads it in the browser | created tailwind.config.js with the settings of a.html:1 | | a.html:1"},
		{"a config in a page", files{"a.html": script3 + "\n\t\t<script>\n\t\t\t// ours\n\t\t\ttailwind.config = {\n\t\t\t\tdarkMode: 'class', // or media\n\n\t\t\t\ttheme: {\n\t\t\t\t\textend: {},\n\t\t\t\t}\n\t\t\t}\n\t\t\tstart({})\n\t\t</script>"}, Options{},
			files{"tailwind.config.js": head + "\tcontent: ['./**/*.{html,templ,go}'],\n\tdarkMode: 'class', // or media\n\n\ttheme: {\n\t\textend: {},\n\t}\n}\n"},
			"3: a.html loads it in the browser | created tailwind.config.js with the settings of a.html:1 | | a.html:1"},
		{"a config on Windows", files{"a.html": script3 + "<script>\r\n  tailwind.config = {\r\n    prefix: 'a-',\r\n    important: true\r\n  }\r\n</script>"}, Options{},
			files{"tailwind.config.js": head + "  content: ['./**/*.{html,templ,go}'],\n  prefix: 'a-',\n  important: true\n}\n"},
			"3: a.html loads it in the browser | created tailwind.config.js with the settings of a.html:1 | | a.html:1"},
		{"a config in one line", files{"a.js": "tailwind.config = { corePlugins: { preflight: false, } }", "b.html": script3}, Options{},
			files{"tailwind.config.js": head + "  content: ['./**/*.{html,templ,go}'],\n  corePlugins: { preflight: false, }\n}\n"},
			"3: b.html loads it in the browser | created tailwind.config.js with the settings of a.js:1 | | a.js:1, b.html:1"},
		{"a config alone", files{"js/tailwind.config.js": "tailwind.config = {}"}, Options{},
			files{"tailwind.config.js": head + "  content: ['./**/*.{html,templ,go}'],\n}\n"},
			"3: js/tailwind.config.js has settings for its script | created tailwind.config.js with the settings of js/tailwind.config.js:1 | | js/tailwind.config.js:1"},
		{"other settings alone", files{"a.js": "tailwind.config.prefix = 'a-'"}, Options{},
			files{"tailwind.config.js": plain},
			"3: a.js has settings for its script | created tailwind.config.js | a.js:1 has settings for the script that are put together at run time, so they are not in these files | a.js:1"},
		{"an empty config", files{"a.html": script3 + "<script>tailwind.config = {}</script>"}, Options{},
			files{"tailwind.config.js": head + "  content: ['./**/*.{html,templ,go}'],\n}\n"},
			"3: a.html loads it in the browser | created tailwind.config.js with the settings of a.html:1 | | a.html:1"},
		{"a config and plugins", files{"a.html": `<script src="//cdn.tailwindcss.com?plugins=forms,typography"></script><script>tailwind.config = {content: ['a.html'], plugins: [function () {}]}</script>`}, Options{},
			files{"tailwind.config.js": head + "  content: ['./**/*.{html,templ,go}'], plugins: [require('@tailwindcss/forms'), require('@tailwindcss/typography'), function () {}]\n}\n"},
			"3: a.html loads it in the browser | created tailwind.config.js with the settings of a.html:1 | | a.html:1"},
		{"a config with no plugins", files{"a.html": `<script src="//cdn.tailwindcss.com?plugins=forms"></script><script>tailwind.config = {plugins: [ ], content: { files: [] }, plugins: []}</script>`}, Options{},
			files{"tailwind.config.js": head + "  plugins: [ ], content: ['./**/*.{html,templ,go}'], plugins: [require('@tailwindcss/forms')]\n}\n"},
			"3: a.html loads it in the browser | created tailwind.config.js with the settings of a.html:1 | | a.html:1"},
		{"a config with plugins in lines", files{"a.html": `<script src="//cdn.tailwindcss.com?plugins=forms"></script>` + "<script>\n  tailwind.config = {\n    plugins: [\n      function () {},\n    ],\n  }</script>"}, Options{},
			files{"tailwind.config.js": head + "  content: ['./**/*.{html,templ,go}'],\n  plugins: [require('@tailwindcss/forms'),\n    function () {},\n  ],\n}\n"},
			"3: a.html loads it in the browser | created tailwind.config.js with the settings of a.html:1 | | a.html:1"},
		{"a config with other plugins", files{"a.html": `<script src="//cdn.tailwindcss.com?plugins=forms"></script><script>tailwind.config = { plugins: Array.from([]) }</script>`}, Options{},
			files{"tailwind.config.js": head + "  content: ['./**/*.{html,templ,go}'],\n  plugins: [require('@tailwindcss/forms'), ...(Array.from([]))]\n}\n"},
			"3: a.html loads it in the browser | created tailwind.config.js with the settings of a.html:1 | | a.html:1"},
		{"parts of Tailwind", files{"a.html": script3 + "<script>tailwind.config = {theme: {colors: {a: tailwind.colors.red}, fontFamily: {a: ['b', ...tailwind.defaultTheme.fontFamily.sans]}}, plugins: [tailwind.plugin(() => {})]}</script>"}, Options{},
			files{"tailwind.config.js": head + "  content: ['./**/*.{html,templ,go}'],\n  theme: {colors: {a: require('tailwindcss/colors').red}, fontFamily: {a: ['b', ...require('tailwindcss/defaultTheme').fontFamily.sans]}}, plugins: [require('tailwindcss/plugin')(() => {})]\n}\n"},
			"3: a.html loads it in the browser | created tailwind.config.js with the settings of a.html:1 | | a.html:1"},
		{"a template string", files{"a.html": script3 + "<script>\n    tailwind.config = {\n        prefix: `\n    a`.trim(),\n    }</script>"}, Options{},
			files{"tailwind.config.js": head + "    content: ['./**/*.{html,templ,go}'],\n    prefix: `\n    a`.trim(),\n}\n"},
			"3: a.html loads it in the browser | created tailwind.config.js with the settings of a.html:1 | | a.html:1"},
		{"a config that needs the script", files{"a.html": `<script src="https://cdn.tailwindcss.com?plugins=forms"></script>` + "\n<script nonce={ x() }>\n  const red = '#f00'\n  tailwind.config = { theme: { colors: { red } } }\n</script>"}, Options{},
			files{"tailwind.config.js": "const tailwind = {};\n\nconst red = '#f00'\ntailwind.config = { theme: { colors: { red } } }\n\n" +
				head + "  ...tailwind.config,\n  content: ['./**/*.{html,templ,go}'],\n  plugins: [require('@tailwindcss/forms'), ...(tailwind.config.plugins || [])],\n}\n"},
			"3: a.html loads it in the browser | created tailwind.config.js with the settings of a.html:1 | | a.html:1"},
		{"a config that needs the page", files{"a.html": script3 + "<script>const red = document.title; tailwind.config = { theme: { colors: { red } } }</script>"}, Options{},
			files{"tailwind.config.js": head + "  content: ['./**/*.{html,templ,go}'],\n  theme: { colors: { red } }\n}\n"},
			"3: a.html loads it in the browser | created tailwind.config.js with the settings of a.html:1 | | a.html:1"},

		// Settings that differ
		{"several configs", files{
			"a.html": script3 + "<script>tailwind.config = {prefix: 'a-', important: true}</script>",
			"b.html": script3 + "<script>tailwind.config = {prefix: 'b-'}</script>",
			"c.html": script3 + "<script>tailwind.config = { prefix: 'b-' }</script>",
			"d.html": script3}, Options{},
			files{"tailwind.config.js": head + "  content: ['./**/*.{html,templ,go}'],\n  prefix: 'b-'\n}\n"},
			"3: a.html loads it in the browser | created tailwind.config.js with the settings of b.html:1 | a.html:1 has other settings than b.html:1, and they are not in tailwind.config.js | a.html:1, b.html:1, c.html:1, d.html:1"},
		{"the longest config", files{
			"a.html": script3 + "<script>tailwind.config = {prefix: 'a-'}</script>",
			"b.html": script3 + "<script>tailwind.config = {prefix: 'b-', important: true}</script>"}, Options{},
			files{"tailwind.config.js": head + "  content: ['./**/*.{html,templ,go}'],\n  prefix: 'b-', important: true\n}\n"},
			"3: a.html loads it in the browser | created tailwind.config.js with the settings of b.html:1 | a.html:1 has other settings than b.html:1, and they are not in tailwind.config.js | a.html:1, b.html:1"},
		{"a config that is made at run time", files{"a.html": script3 + "\n<script>tailwind.config = {prefix: '{{.Prefix}}'}</script>", "b.js": "tailwind.config.prefix = 'a-'", "c.go": "`" + script3 + "<script>tailwind.config = {prefix: '` + p + `'}</script>`", "d.js": "tailwind.config = own"}, Options{},
			files{"tailwind.config.js": plain},
			"3: a.html loads it in the browser | created tailwind.config.js | " +
				"a.html:1 has settings for the script that are put together at run time, so they are not in these files, b.js:1 has settings for the script that are put together at run time, so they are not in these files, " +
				"c.go:1 has settings for the script that are put together at run time, so they are not in these files, d.js:1 has settings for the script that are put together at run time, so they are not in these files | a.html:1, b.js:1, c.go:1, d.js:1"},

		// Styles
		{"styles for 3", files{"a.html": script3 + "\n  <style type=\"text/tailwindcss\">\n    @layer utilities {\n      .a { @apply flex; } /* b */\n    }\n  </style>\n<style type=text/tailwindcss>a {}</style><style>b {}</style>"}, Options{},
			files{"tailwind.config.js": plain, "input.css": base3 + "\n@layer utilities {\n  .a { @apply flex; } /* b */\n}\n\na {}\n"},
			"3: a.html loads it in the browser | created tailwind.config.js, created input.css with the styles of a.html:1 | | a.html:1"},
		{"styles for 4", files{"a.html": script4 + "<style type=\"text/tailwindcss\">\n@theme { --color-a: red; }\n</style>", "b.html": script4 + "<style type=\"text/tailwindcss\">\n@theme { --color-a: red; }\n</style>"}, Options{Input: "a/b.css"},
			files{"a/b.css": base4 + "\n@theme { --color-a: red; }\n"},
			"4: a.html loads it in the browser | created a/b.css with the styles of a.html:1 | | a.html:1, b.html:1"},
		{"styles that load it", files{"a.html": script4 + "<style type=\"text/tailwindcss\">\n@import 'tailwindcss' prefix(tw);\n</style>"}, Options{},
			files{"input.css": "@import 'tailwindcss' prefix(tw);\n"},
			"4: a.html loads it in the browser | created input.css with the styles of a.html:1 | | a.html:1"},
		{"styles that load it, for 3", files{"a.html": script3 + "<style type=\"text/tailwindcss\">\n@tailwind base;\n@tailwind utilities;\n</style>"}, Options{},
			files{"tailwind.config.js": plain, "input.css": "@tailwind base;\n@tailwind utilities;\n"},
			"3: a.html loads it in the browser | created tailwind.config.js, created input.css with the styles of a.html:1 | | a.html:1"},
		{"styles that are made at run time", files{"a.templ": "`" + script4 + "<style type=\"text/tailwindcss\">` + css + `</style>`", "b.html": "<style type=\"text/tailwindcss\">a { color: {{.}} }</style>"}, Options{},
			files{"input.css": base4},
			"4: a.templ loads it in the browser | created input.css | a.templ:1 has styles for the script that are put together at run time, so they are not in these files, " +
				"b.html:1 has styles for the script that are put together at run time, so they are not in these files | a.templ:1, b.html:1"},

		// Files that were there, and lack something
		{"a config without the settings", files{"a.html": script3 + "<script>tailwind.config = { prefix: 'a-' }</script>", "tailwind.config.js": "module.exports = {content: ['*.html']}", "a.css": base3, "b.html": "<style type=\"text/tailwindcss\">a {}</style>"}, Options{}, nil,
			"3: there is tailwind.config.js | tailwind.config.js already exists, a.css already exists | the settings of a.html:1 are not in tailwind.config.js, the styles of b.html:1 are not in a.css | a.html:1, b.html:1"},
		{"a config without the plugins", files{"a.html": `<script src="https://cdn.tailwindcss.com?plugins=forms"></script>`, "tailwind.config.js": "module.exports = {content: ['*.html']}"}, Options{}, nil,
			"3: there is tailwind.config.js | tailwind.config.js already exists | the settings of a.html:1 are not in tailwind.config.js | a.html:1"},
		{"a config with the plugins", files{"a.html": `<script src="https://cdn.tailwindcss.com?plugins=forms,line-clamp"></script>`, "tailwind.config.js": "module.exports = {content: ['*.html'], plugins: [require('@tailwindcss/forms')]}"}, Options{}, nil,
			"3: there is tailwind.config.js | tailwind.config.js already exists | | a.html:1"},
		{"settings that the script for 4 doesn't read", files{"a.html": script4 + "<script>tailwind.config = { prefix: 'a-' }</script>", "b.html": script4 + "<script>tailwind.config = { prefix: 'b-' }</script>"}, Options{},
			files{"input.css": base4},
			"4: a.html loads it in the browser | created input.css | | a.html:1, b.html:1"},
		{"another version", files{"a.html": script3 + "<script>tailwind.config = { prefix: 'a-' }</script>"}, Options{Version: 4},
			files{"input.css": base4},
			"4: | created input.css | a.html:1 loads Tailwind 3 in the browser, so the stylesheet is not for that page"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := write(t, tt.project)
			o := tt.o
			o.Dir = dir
			for _, name := range []*string{&o.Config, &o.Input} {
				if *name != "" {
					*name = filepath.Join(dir, *name)
				}
			}
			r, err := Init(o)
			if err != nil {
				t.Fatal(err)
			}
			if got := saying(r, dir); got != tt.says {
				t.Errorf("says %s\nwant %s", got, tt.says)
			}
			got := read(t, dir)
			for name, text := range tt.project {
				if got[name] != text {
					t.Errorf("%s was changed", name)
				}
				delete(got, name)
			}
			for _, name := range slices.Sorted(maps.Keys(got)) {
				if got[name] != tt.new[name] {
					t.Errorf("%s:\n%s\nwant\n%s", name, got[name], tt.new[name])
				}
			}
			if len(got) != len(tt.new) {
				t.Errorf("%d new files, want %d", len(got), len(tt.new))
			}

			// Now there is nothing left to do
			before := read(t, dir)
			r, err = Init(o)
			if err != nil {
				t.Fatal(err)
			}
			for _, done := range r.Done {
				if !strings.HasSuffix(done, " already exists") {
					t.Errorf("the second time: %s", done)
				}
			}
			if len(tt.new) > 0 && slices.ContainsFunc(r.Warnings, func(w string) bool {
				return strings.Contains(w, "are not in tailwind.config.js") && !strings.Contains(w, "other settings")
			}) {
				t.Errorf("the second time: %s", r.Warnings)
			}
			if !maps.Equal(read(t, dir), before) {
				t.Error("the second time it changed the files")
			}
		})
	}
}

// TestSeveral: nobody but the user knows which of several setups to build.
func TestSeveral(t *testing.T) {
	dir := write(t, files{"a/tailwind.config.js": below, "a/tailwind.config.ts": "", "b/c/tailwind.config.mjs": strings.Replace(below, "module.exports =", "export default", 1), "b/testdata/tailwind.config.js": ""})
	before := read(t, dir)
	_, err := Init(Options{Dir: dir})
	want := "there are several setups: a/tailwind.config.js and b/c/tailwind.config.mjs. Name the folder of one with -cwd, or a new config with -c"
	if err == nil || filepath.ToSlash(strings.ReplaceAll(err.Error(), dir+string(filepath.Separator), "")) != want {
		t.Errorf("error %v\nwant %s", err, want)
	}
	if !maps.Equal(read(t, dir), before) {
		t.Error("it changed the files")
	}
	r, err := Init(Options{Dir: filepath.Join(dir, "b")})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := saying(r, dir), "3 in b/c: there is b/c/tailwind.config.mjs | b/c/tailwind.config.mjs already exists"; got != want {
		t.Errorf("says %s\nwant %s", got, want)
	}
}

// TestOutput: the stylesheet goes where the app has such files.
func TestOutput(t *testing.T) {
	for _, tt := range []struct {
		project       files
		file, address string
	}{
		{files{}, "static/app.css", "static/app.css"},
		{files{"public/a.svg": ""}, "public/app.css", "public/app.css"},
		{files{"public/a.svg": "", "static/css/app.css": "a {}", "static/css/styles.css": "/*! tailwindcss v4.1.0 */"}, "static/css/styles.css", "static/css/styles.css"},
		{files{"web/tailwind.config.js": below}, "web/static/app.css", "static/app.css"},
		{files{"web/tailwind.config.js": below, "web/public/a.svg": "", "static/a.svg": ""}, "web/public/app.css", "public/app.css"},
		{files{"web/tailwind.config.js": below, "static/a.svg": ""}, "static/app.css", "static/app.css"},
		{files{"assets/tailwind.config.js": below}, "assets/app.css", "assets/app.css"},
	} {
		dir := write(t, tt.project)
		r, err := Init(Options{Dir: dir})
		if err != nil {
			t.Fatal(err)
		}
		if file, _ := filepath.Rel(dir, r.Output); filepath.ToSlash(file) != tt.file || r.Address != tt.address {
			t.Errorf("%s: %s and %s, want %s and %s", slices.Sorted(maps.Keys(tt.project)), file, r.Address, tt.file, tt.address)
		}
	}
}

func write(t *testing.T, project files) (dir string) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range project {
		name = filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func read(t *testing.T, dir string) files {
	t.Helper()
	got := files{}
	err := filepath.WalkDir(dir, func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		text, err := os.ReadFile(name)
		rel, _ := filepath.Rel(dir, name)
		got[filepath.ToSlash(rel)] = string(text)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// saying returns what a result says, with paths that begin in dir.
func saying(r *Result, dir string) string {
	version := string(rune('0' + r.Version))
	if r.Dir != dir {
		version += " in " + r.Dir
	}
	parts := []string{version + ": " + r.Reason, strings.Join(r.Done, ", "), strings.Join(r.Warnings, ", "), strings.Join(r.Pages, ", ")}
	for len(parts) > 0 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	parts[0] = strings.TrimSpace(parts[0])
	text := strings.ReplaceAll(strings.Join(parts, " | "), dir+string(filepath.Separator), "")
	return strings.ReplaceAll(filepath.ToSlash(text), "|  |", "| |")
}
