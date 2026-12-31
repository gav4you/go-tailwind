package go4wind

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckDark(t *testing.T) {
	t.Parallel()
	const (
		three = `
-- in.css --
@tailwind utilities;
-- tailwind.config.js --
module.exports = { content: ["./*.{html,templ,js,go}"] }
-- card.html --
<p class="bg-white dark:bg-black">x</p>
`
		four = `
-- in.css --
@import "tailwindcss";
-- card.html --
<p class="bg-white dark:bg-black">x</p>
`
		class     = `"dark" doesn't switch the classes with dark:, because these go by the setting of the system; `
		attribute = `"data-theme" doesn't switch the classes with dark:, because these go by the setting of the system; `
		addClass  = `add "@custom-variant dark (&:where(.dark, .dark *));" to in.css`
		addTheme  = `add "@custom-variant dark (&:where([data-theme=dark], [data-theme=dark] *));" to in.css`
		setClass  = `set darkMode: "selector" in tailwind.config.js`
		setTheme  = `set darkMode: ["selector", "[data-theme=dark]"] in tailwind.config.js`
	)
	tests := []struct {
		name, files, want string
	}{
		{"class", four + `-- page.html --
<html lang="en" class="h-full dark">
`, `page.html:1:31: ` + class + addClass},
		{"class with version 3", three + `-- page.html --
<html lang="en" class="h-full dark">
`, `page.html:1:31: ` + class + setClass},
		{"class of a component", four + `-- page.templ --
package main

templ Page(isDark bool) {
	<body class={ "h-full", templ.KV("dark", isDark) }></body>
}
`, `page.templ:4:36: ` + class + addClass},
		{"class around others", four + `-- page.html --
<p class="dark">x</p><div class="dark"><b>y</b></div>
<div class="flex dark"><b class="dark:flex">y</b></div>
`, `page.html:2:18: ` + class + addClass},
		{"bound class", four + `-- page.html --
<html x-data="{ on: localStorage.dark == '1' }" :class="{ flex: true, dark: on }">
`, `page.html:1:71: ` + class + addClass},
		{"bound class of Svelte", four + `-- page.html --
<body lang="en" class:dark={on}>
`, `page.html:1:23: ` + class + addClass},
		{"script", four + `-- theme.js --
// classList.add("dark")
button.addEventListener("click", () => document.documentElement.classList.toggle("dark"))
`, `theme.js:2:83: ` + class + addClass},
		{"script with jQuery", three + `-- theme.js --
if (localStorage.theme === "dark") $("html").addClass('dark')
`, `theme.js:1:56: ` + class + setClass},
		{"script with a variable for classList", four + `-- theme.js --
const root = document.documentElement.classList
if (localStorage.dark) root.add("dark")
`, `theme.js:2:34: ` + class + addClass},
		{"script with a variable for the theme", four + `-- theme.js --
const themes = ["light", "dark"], theme = localStorage.theme
root.classList.add(theme)
`, `theme.js:2:20: ` + class + addClass},
		{"script with a condition", four + `-- theme.js --
root.classList.add(localStorage.dark ? 'dark' : 'light')
`, `theme.js:1:41: ` + class + addClass},
		{"script with a condition the other way round", four + `-- theme.js --
const saved = localStorage.getItem("theme")
root.classList.add(saved === 'light' || (!saved && isDay) ? "light" : "dark")
`, `theme.js:2:72: ` + class + addClass},
		{"hyperscript", four + `-- page.html --
<button _="on click add .dark to <html/>">x</button>
`, `page.html:1:26: ` + class + addClass},
		{"script in Go", four + `-- page.go --
package main

const page = ` + "`" + `<i class="dark:flex">x</i><script>if (localStorage.dark) document.body.classList.add("dark")</script>` + "`" + `
`, `page.go:3:101: ` + class + addClass},
		{"attribute", four + `-- page.html --
<html data-theme="light">
`, `page.html:1:7: ` + attribute + addTheme},
		{"attribute with version 3", three + `-- page.html --
<html data-theme="light">
`, `page.html:1:7: ` + attribute + setTheme},
		{"attribute in a script", four + `-- theme.js --
root.setAttribute('data-theme', localStorage.getItem("theme") || "dark")
`, `theme.js:1:20: ` + attribute + addTheme},
		{"attribute in a script for rules", strings.Replace(four, ";", ";\n[data-theme=\"dark\"] { color: red }", 1) + `-- theme.js --
document.documentElement.dataset.theme = localStorage.theme
`, `theme.js:1:34: ` + attribute + addTheme},
		{"class before attribute", four + `-- a.html --
<html data-theme="dark">
-- b.html --
<html class="dark">
`, `b.html:1:14: ` + class + addClass},
		{"go4windhttp's switch", four + `-- main.go --
package main

func main() {
	styles.ThemeSwitch = true
}
-- page.html --
<button data-set-theme="light,dark">x</button>
`, `main.go:4:9: ` + strings.Replace(class, `"dark"`, `"ThemeSwitch"`, 1) + addClass},
		{"button for a switch", four + `-- page.html --
<button data-set-theme="light">x</button>
<button data-set-theme="dark">x</button>
`, `page.html:2:9: ` + strings.Replace(attribute, "data-theme", "data-set-theme", 1) + addTheme},
		{"button for theme-change", three + `-- page.html --
<button data-toggle-theme="dark,light">x</button>
`, `page.html:1:9: ` + strings.Replace(attribute, "data-theme", "data-toggle-theme", 1) + setTheme},
		{"list for a switch", four + `-- page.html --
<select data-set-theme>
	<option value="">As the system</option>
	<option value="dark">Dark</option>
</select>
`, `page.html:1:9: ` + strings.Replace(attribute, "data-theme", "data-set-theme", 1) + addTheme},
		// Without a class with dark:, but with colors for it
		{"theme", `
-- in.css --
@import "tailwindcss";
@import "go4wind/theme.css";
@theme { --color-surface: white; }
@theme dark { --color-surface: black; }
-- page.html --
<html class="dark"><p class="bg-surface">x</p></html>
`, `page.html:1:14: ` + strings.Replace(class, "the classes with dark:", `the values of "@theme dark"`, 1) + addClass},
		{"with a prefix", `
-- in.css --
@import "tailwindcss" prefix(tw);
-- page.html --
<html class="dark"><p class="tw:dark:bg-black">x</p></html>
`, `page.html:1:14: ` + class + addClass},
		{"with a CDN", four + `-- page.html --
<html class="dark"><script src="https://cdn.tailwindcss.com"></script></html>
`, `page.html:1:14: ` + class + addClass},

		{"with a config that nothing reads", four + `-- page.html --
<html class="dark">
-- tailwind.config.js --
module.exports = { darkMode: "class", content: ["./*.html"] }
`, `page.html:1:14: ` + class + addClass},
		{"with a comment about it", strings.Replace(three, "{ content", "{ // darkMode: \"class\",\n content", 1) + `-- page.html --
<html class="dark">
`, `page.html:1:14: ` + class + setClass},

		{"nothing", four, ""},
		{"theme that goes by the class", `
-- in.css --
@import "tailwindcss";
@import "go4wind/theme.css";
@custom-variant dark (&:where(.dark, .dark *));
@theme { --color-surface: white; }
@theme dark { --color-surface: black; }
-- page.html --
<html class="dark"><p class="bg-surface">x</p></html>
`, ""},
		{"no class with dark:", strings.Replace(four, "dark:bg-black", "hover:bg-black", 1) + `-- page.html --
<html class="dark" data-theme="dark">
`, ""},
		{"variant for the class", strings.Replace(four, ";", ";\n@custom-variant dark (&:where(.dark, .dark *));", 1) + `-- page.html --
<html class="dark" data-theme="dark">
`, ""},
		{"variant for both", strings.Replace(four, ";", ";\n@custom-variant dark { &:where(.dark, .dark *) { @slot } @media (prefers-color-scheme: dark) { @slot } }", 1) + `-- page.html --
<html class="dark">
`, ""},
		{"darkMode", strings.Replace(three, "{ content", `{ darkMode: "class", content`, 1) + `-- page.html --
<html class="dark">
`, ""},
		{"darkMode for the attribute", strings.Replace(three, "{ content", `{ darkMode: ["selector", "[data-theme=dark]"], content`, 1) + `-- page.html --
<html data-theme="dark">
`, ""},
		{"darkMode for the system", strings.Replace(three, "{ content", `{ darkMode: "media", content`, 1) + `-- page.html --
<html class="dark">
`, ""},
		{"variant for the system", strings.Replace(four, ";", ";\n@custom-variant dark (@media (prefers-color-scheme: dark));", 1) + `-- page.html --
<html class="dark">
`, ""},
		{"prefix with version 3", `
-- in.css --
@tailwind utilities;
-- tailwind.config.js --
module.exports = { content: ["./*.html"], prefix: "tw-" }
-- page.html --
<html class="dark"><p class="dark:tw-flex">x</p></html>
`, ""},
		{"script that does what the system says", four + `-- theme.js --
const dark = matchMedia("(prefers-color-scheme: dark)")
dark.addEventListener("change", () => document.documentElement.classList.toggle("dark", dark.matches))
document.documentElement.dataset.theme = dark.matches ? "dark" : "light"
`, ""},
		{"script for a page without these classes", four + `-- page.go --
package main

const page = "<script>if (localStorage.dark) document.body.classList.add('dark')</script>"
`, ""},
		{"names of themes without dark", four + `-- theme.js --
root.classList.add(localStorage.theme || theme); body.classList.add(theme)
`, ""},
		{"other themes", four + `-- page.html --
<html data-theme="cupcake"><button onclick="document.documentElement.dataset.theme = 'dracula'">x</button>
`, ""},
		{"a condition for something else", four + `-- theme.js --
root.classList.add(localStorage.big ? 'big' : 'small'); show(isDark ? 'dark' : 'light')
`, ""},
		{"a switch for other themes", four + `-- page.html --
<button data-set-theme="cupcake">x</button><select data-set-theme><option>dracula</option></select>
`, ""},
		{"a switch that is off", four + `-- main.go --
package main

func main() {
	// styles.ThemeSwitch = true
	styles.ThemeSwitch = false
}
`, ""},
		{"comments", four + `-- page.html --
<!-- <html class="dark" data-theme="dark"> --><p class="dark">x</p>
`, ""},
		{"another stylesheet", four + `-- page.html --
<html class="dark">
-- other.css --
@import "tailwindcss";
@custom-variant dark (&:where(.dark, .dark *));
`, ""},
		{"another config", three + `-- page.html --
<html class="dark">
-- admin/tailwind.config.js --
module.exports = { darkMode: "class", content: ["./*.html"] }
`, ""},
		{"another stylesheet for Tailwind 3", four + `-- page.html --
<html class="dark">
-- old.css --
@tailwind base;
@tailwind utilities;
`, ""},
		{"a CDN", four + `-- page.html --
<html class="dark"><script src="https://cdn.tailwindcss.com"></script><script>tailwind.config = { darkMode: "class" }</script></html>
`, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			o := writeProject(t, test.files)
			o = Options{Dir: o.Dir, Input: filepath.Join(o.Dir, "in.css")}
			if got := strings.TrimSpace(strings.ReplaceAll(problems(t, o, CheckOptions{}), o.Dir+string(filepath.Separator), "")); got != test.want {
				t.Errorf("got  %s\nwant %s", got, test.want)
			}
			if got := problems(t, o, CheckOptions{Ignore: []string{"dark", "data-*theme", "ThemeSwitch"}}); got != "" {
				t.Errorf("ignored, but got %s", got)
			}
		})
	}
}
