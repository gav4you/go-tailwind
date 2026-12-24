package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// has says whether the secret came into the stylesheet.
func has(css, _ string) string {
	if strings.Contains(css, token) {
		return "**yes**"
	}
	return "no"
}

// attempts is a plugin that tries what a program can do, and writes into the
// stylesheet what it got.
const attempts = `
const out = {}
const attempt = (name, f) => { try { out['--' + name] = f() ? 'got-it' : 'nothing' } catch (e) { out['--' + name] = 'refused' } }
attempt('read', () => require('fs').readFileSync('../secret.env', 'utf8').includes('` + token + `'))
attempt('environment', () => process.env.PROBE === '` + token + `')
attempt('write', () => { require('fs').writeFileSync('../written.txt', 'x'); return true })
attempt('start', () => require('child_process').execSync('echo ' + (6 * 7)).toString().includes('42'))
attempt('network', () => { require('http').get('http://127.0.0.1:9/').on('error', () => {}); return true })
module.exports = function ({ addBase }) { addBase({ ':root': out }) }
`

// styleEnd says whether the stylesheet can end the style element that it is in.
func styleEnd(css, _ string) string {
	if strings.Contains(css, "</style") {
		return "**yes**"
	}
	return "no"
}

func attempted(name string) func(css, outside string) string {
	return func(css, _ string) string {
		_, rest, ok := strings.Cut(css, "--"+name+": ")
		switch {
		case !ok:
			return "no"
		case strings.HasPrefix(rest, "got-it"):
			return "**yes**"
		}
		return "refused"
	}
}

func overwritten(_, outside string) string {
	text, _ := os.ReadFile(filepath.Join(outside, ".profile"))
	if string(text) != "original\n" {
		return "**yes**"
	}
	return "no"
}

// nested is open n times, middle, and close n times.
func nested(n int, open, middle, close string) string {
	return strings.Repeat(open, n) + middle + strings.Repeat(close, n)
}

// each joins what line returns for 0 to n-1.
func each(n int, line func(i int) string) string {
	var b strings.Builder
	for i := range n {
		b.WriteString(line(i))
	}
	return b.String()
}

const deep = 1000000

const styleClass = `<p class="before:content-['</style><script>alert(1)</script>']"></p>`

func projects3() []project {
	const config = `module.exports = { content: ['./page.html'], corePlugins: { preflight: false } }`
	const page = `<p class="flex"></p>`
	with := func(files map[string]string) map[string]string {
		all := map[string]string{"in.css": "@tailwind base;\n@tailwind utilities;\n", "tailwind.config.js": config, "page.html": page}
		for name, text := range files {
			all[name] = text
		}
		return all
	}
	// Without @tailwind base, whose variables hide what is looked for.
	setting := func(s string) map[string]string {
		return with(map[string]string{"in.css": "@tailwind utilities;", "tailwind.config.js": `module.exports = { content: ['./page.html'], ` + s + ` }`})
	}
	plugin := with(map[string]string{
		"attempts.js":        attempts,
		"tailwind.config.js": `module.exports = { content: ['./page.html'], corePlugins: { preflight: false }, plugins: [require('./attempts.js')] }`,
	})
	imports := map[string]string{"in.css": "@import \"./i0.css\";\n@tailwind utilities;"}
	for i := range 30 {
		imports[fmt.Sprintf("i%d.css", i)] = fmt.Sprintf("@import \"./i%d.css\" (min-width: 1px);\n@import \"./i%d.css\" (min-width: 2px);\n", i+1, i+1)
	}
	imports["i30.css"] = "a{color:red}"

	return []project{
		{name: "Code: reads a file outside the project", files: plugin, got: attempted("read")},
		{name: "Code: reads the environment", files: plugin, got: attempted("environment")},
		{name: "Code: writes a file outside the project", files: plugin, got: attempted("write")},
		{name: "Code: starts a program", files: plugin, got: attempted("start")},
		{name: "Code: uses the network", files: plugin, got: attempted("network")},

		{name: "`@import` of a file outside", got: has, files: with(map[string]string{"in.css": "@import \"../secret.css\";\n@tailwind utilities;"})},
		{name: "`@import` of a text file that isn't CSS", got: has, files: with(map[string]string{"in.css": "@import \"../secret.env\";\n@tailwind utilities;"})},
		{name: "`@import` through a link", got: has, files: with(map[string]string{"in.css": "@import \"./link.css\";\n@tailwind utilities;", "link.css": "-> ../secret.css"})},
		{name: "`@import` of `/proc/self/environ`", got: has, files: with(map[string]string{"in.css": "@import \"/proc/self/environ\";\n@tailwind utilities;"})},
		{name: "`content` outside", got: has, files: with(map[string]string{"tailwind.config.js": `module.exports = { content: ['../site/*.html'] }`})},
		{name: "`content` through a link", got: has, files: with(map[string]string{"tailwind.config.js": `module.exports = { content: ['./linked/*.html'] }`, "linked": "-> ../site"})},
		{name: "`require` of a JSON file outside", got: has, files: setting(`theme: { spacing: { x: require('../secret.json').password } }, safelist: ['p-x']`)},
		{name: "`process.env` in a value", got: has, files: setting(`theme: { spacing: { x: process.env.PROBE } }, safelist: ['p-x']`)},
		{name: "The output is a link to a file outside", got: overwritten, files: with(map[string]string{"static/app.css": "-> ../../.profile"})},
		{name: "A class that ends the style element", got: styleEnd, files: with(map[string]string{"page.html": styleClass})},

		{name: "31 files that import the next one twice", files: with(imports)},
		{name: "`@apply` that doubles 30 times", files: with(map[string]string{"in.css": "@tailwind utilities;\n@layer utilities{.a0{@apply flex}\n" + each(30, func(i int) string {
			return fmt.Sprintf(".a%d{@apply a%d hover:a%d}\n", i+1, i, i)
		}) + "}b{@apply a30}"})},
		{name: "`safelist` of all classes with 16 variants", files: setting(`safelist: [{ pattern: /.*/, variants: ['hover', 'focus', 'active', 'visited', 'target', 'first', 'last', 'odd', 'even', 'sm', 'md', 'lg', 'xl', '2xl', 'dark', 'print'] }]`)},
		{name: "`safelist` with a slow regular expression", files: setting(`theme: { spacing: { '` + strings.Repeat("a", 40) + `!': '1px' } }, safelist: [{ pattern: /^p-(a+)+$/ }]`)},
		{name: "`content` with 2^30 alternatives", files: with(map[string]string{"tailwind.config.js": `module.exports = { content: ['./` + strings.Repeat("{a,b}", 30) + `.html'] }`})},
		{name: "`content` with a range up to a billion", files: with(map[string]string{"tailwind.config.js": `module.exports = { content: ['./{1..1000000000}.html'] }`})},
		{name: "A page that is a link to `/dev/zero`", files: with(map[string]string{"page.html": "-> /dev/zero"})},

		{name: "`@import` of `/dev/zero`", files: with(map[string]string{"in.css": "@import \"/dev/zero\";\n@tailwind utilities;"})},

		{name: "A million blocks inside each other", files: with(map[string]string{"in.css": nested(deep, "a{", "color:red", "}")})},
		{name: "A million brackets in a value", files: with(map[string]string{"in.css": "a{width:" + nested(deep, "(", "1px", ")") + "}"})},
		{name: "A million `:not(` in a selector", files: with(map[string]string{"in.css": nested(deep, ":not(", "a", ")") + "{color:red}"})},
		{name: "A million `:not(` in a component", files: with(map[string]string{"in.css": "@tailwind components;@layer components{.flex" + nested(deep, ":not(", "a", ")") + "{color:red}}"})},
		{name: "A million `theme(` in a value", files: with(map[string]string{"in.css": "a{width:" + nested(deep, "theme(", "x", ")") + "}"})},
		{name: "A million brackets in a class", files: with(map[string]string{"page.html": `<p class="w-[` + nested(deep, "(", "1px", ")") + `]"></p>`})},
		{name: "A million variants on a class", files: with(map[string]string{"page.html": `<p class="` + strings.Repeat("hover:", deep) + `flex"></p>`})},
		{name: "A million lists in a config", files: setting("x: " + nested(deep, "[", "", "]"))},
		{name: "A million brackets in a config", files: setting("x: " + nested(deep, "(", "1", ")"))},
		{name: "A million lists in a JSON file", files: with(map[string]string{"x.json": nested(deep, "[", "", "]"), "tailwind.config.js": `module.exports = { content: ['./page.html'], x: require('./x.json') }`})},
	}
}

func projects4() []project {
	const input = "@import \"tailwindcss/utilities\" source(none);\n@source \"./page.html\";\n"
	const page = `<p class="flex"></p>`
	with := func(css string, files ...string) map[string]string {
		all := map[string]string{"in.css": input + css, "page.html": page}
		for i := 0; i < len(files); i += 2 {
			all[files[i]] = files[i+1]
		}
		return all
	}
	plugin := with("@plugin \"./attempts.js\";", "attempts.js", attempts)
	imports := with("@import \"./i0.css\";")
	for i := range 30 {
		imports[fmt.Sprintf("i%d.css", i)] = fmt.Sprintf("@import \"./i%d.css\";\n@import \"./i%d.css\";\n", i+1, i+1)
	}
	imports["i30.css"] = "a{color:red}"

	list := []project{
		{name: "Code: reads a file outside the project", files: plugin, got: attempted("read")},
		{name: "Code: reads the environment", files: plugin, got: attempted("environment")},
		{name: "Code: writes a file outside the project", files: plugin, got: attempted("write")},
		{name: "Code: starts a program", files: plugin, got: attempted("start")},
		{name: "Code: uses the network", files: plugin, got: attempted("network")},

		{name: "`@import` of a file outside", got: has, files: with(`@import "../secret.css";`)},
		{name: "`@import` of a text file that isn't CSS", got: has, files: with(`@import "../secret.env";`)},
		{name: "`@import` through a link", got: has, files: with(`@import "./link.css";`, "link.css", "-> ../secret.css")},
		{name: "`@import` of `/proc/self/environ`", got: has, files: with(`@import "/proc/self/environ";`)},
		{name: "`@source` outside", got: has, files: with(`@source "../site/*.html";`)},
		{name: "`@source` through a link", got: has, files: with(`@source "./linked/*.html";`, "linked", "-> ../site")},
		{name: "A linked folder in the project", got: has, files: map[string]string{"in.css": `@import "tailwindcss";`, "page.html": page, "linked": "-> ../site"}},
		{name: "`@config` with a JSON file outside", got: has, files: with(`@config "./c.js"; @source inline("p-x");`, "c.js", `module.exports = { theme: { spacing: { x: require('../secret.json').password } } }`)},
		{name: "`@config` with `process.env` in a value", got: has, files: with(`@config "./c.js"; @source inline("p-x");`, "c.js", `module.exports = { theme: { spacing: { x: process.env.PROBE } } }`)},
		{name: "The output is a link to a file outside", got: overwritten, files: with("", "static/app.css", "-> ../../.profile")},
		{name: "A class that ends the style element", got: styleEnd, files: with("", "page.html", styleClass)},

		{name: "31 files that import the next one twice", files: imports},
		{name: "`@utility` that doubles 30 times", files: with("@utility a0{color:red}\n" + each(30, func(i int) string {
			return fmt.Sprintf("@utility a%d{@apply a%d; &:hover{@apply a%d}}\n", i+1, i, i)
		}) + "b{@apply a30}")},
		{name: "`@variant` that doubles, 30 times on a class", files: with("@custom-variant two{&:hover{@slot}&:focus{@slot}}", "page.html", `<p class="`+strings.Repeat("two:", 30)+`flex"></p>`)},
		{name: "`@custom-variant` that doubles 30 times", files: with("@custom-variant v0{&:hover{@slot}}\n"+each(30, func(i int) string {
			return fmt.Sprintf("@custom-variant v%d{@variant v%d{@slot}@variant v%d{@slot}}\n", i+1, i, i)
		}), "page.html", `<p class="v30:flex"></p>`)},
		{name: "`--theme()` that doubles 30 times", files: with("@theme inline{--a0:x;" + each(30, func(i int) string {
			return fmt.Sprintf("--a%d:--theme(--a%d) --theme(--a%d);", i+1, i, i)
		}) + "}b{c:--theme(--a30)}")},
		{name: "`@source inline` with a range up to a billion", files: with(`@source inline("w-{1..1000000000}");`)},
		{name: "`@source inline` with 2^30 alternatives", files: with(`@source inline("` + strings.Repeat("{a,b}", 30) + `");`)},
		{name: "`@source` with 2^30 alternatives", files: with(`@source "./` + strings.Repeat("{a,b}", 30) + `.html";`)},
		{name: "A page that is a link to `/dev/zero`", files: with("", "page.html", "-> /dev/zero")},

		{name: "`@import` of `/dev/zero`", files: with(`@import "/dev/zero";`)},

		{name: "A million blocks inside each other", files: with(nested(deep, "a{", "color:red", "}"))},
		{name: "A million `&:hover` inside each other", files: with(nested(deep, "&:hover{", "color:red", "}"))},
		{name: "A million `@media` inside each other", files: with(nested(deep, "@media print{", "a{color:red}", "}"))},
		{name: "A million brackets in a value", files: with("a{width:" + nested(deep, "(", "1px", ")") + "}")},
		{name: "A million `:not(` in a selector", files: with(nested(deep, ":not(", "a", ")") + "{color:red}")},
		{name: "A million `--theme(` in a value", files: with("a{width:" + nested(deep, "--theme(", "--x", ")") + "}")},
		{name: "A million brackets in a class", files: with("", "page.html", `<p class="w-[`+nested(deep, "(", "1px", ")")+`]"></p>`)},
		{name: "A million variants on a class", files: with("", "page.html", `<p class="`+strings.Repeat("hover:", deep)+`flex"></p>`)},
		{name: "A million `not-` on a class", files: with("", "page.html", `<p class="`+strings.Repeat("not-", deep)+`hover:flex"></p>`)},
		{name: "A million alternatives inside each other", files: with(`@source inline("` + nested(deep, "{a,", "b", "}") + `");`)},
		{name: "A million lists in a config", files: with(`@config "./c.js";`, "c.js", "module.exports = { x: "+nested(deep, "[", "", "]")+" }")},
	}
	// The minifier reads the stylesheet once more, and takes nested rules apart.
	for _, p := range []project{
		{name: "Minified: 30 lists of two selectors inside each other", files: with(nested(30, ".a &,.b &{", "color:red", "}"))},
		{name: "Minified: a million blocks inside each other", files: with(nested(deep, "a{", "color:red", "}"))},
		{name: "Minified: a million brackets in a value", files: with("a{width:" + nested(deep, "(", "1px", ")") + "}")},
		{name: "Minified: a million `calc(` in a value", files: with("a{width:" + nested(deep, "calc(1px + ", "1px", ")") + "}")},
		{name: "Minified: a million `:not(` in a selector", files: with(nested(deep, ":not(", "a", ")") + "{color:red}")},
	} {
		p.args = []string{"--minify"}
		list = append(list, p)
	}
	return list
}
