package go4wind

import (
	"cmp"
	"path/filepath"
	"strings"
	"testing"
)

// These are the long parts of the messages about color-scheme.
const (
	listSays  = "the list of this <select> has light text on white in Chrome and Edge on Windows and Linux, because "
	iconSays  = "the icon of this <input type=date> is black on a dark background in Chrome and Edge, because "
	pageSays  = "nothing tells the browser that the page is dark; add "
	fieldSays = "the browser draws it for a light page; give it the class "
	ownSays   = "its options have no dark background; give it the class "
)

// schemeCase is a project of which check says something about color-scheme, or nothing.
type schemeCase struct {
	name    string
	version int    // 0 for both
	css     string // behind Tailwind
	mode    string // darkMode in the config of version 3, and what version 4 has in its place
	page    string // the file a.html, or more files
	want    string // with LIST, ICON, PAGE, FIELD and OWN for the parts above
}

func (s schemeCase) run(t *testing.T) {
	t.Helper()
	for _, version := range []int{3, 4} {
		if s.version != 0 && s.version != version {
			continue
		}
		files := s.page
		if !strings.HasPrefix(files, "\n-- ") {
			files = "\n-- a.html --\n" + files
		}
		if version == 3 {
			files += "\n-- in.css --\n@tailwind base; @tailwind components; @tailwind utilities;\n" + s.css +
				"\n-- tailwind.config.js --\nmodule.exports = { content: ['./*.{html,jsx,js,templ,go}'], darkMode: " + s.mode + " }\n"
		} else {
			dark := ""
			if _, mark, ok := strings.Cut(s.mode, "['class', '"); ok {
				mark = strings.TrimSuffix(mark, "']")
				dark = "@custom-variant dark (&:where(" + mark + ", " + mark + " *));\n"
			} else if s.mode == "'class'" {
				dark = "@custom-variant dark (&:where(.dark, .dark *));\n"
			}
			prefix := ""
			if strings.Contains(s.page, "tw:") {
				prefix = " prefix(tw)"
			}
			files += "\n-- in.css --\n@import \"tailwindcss\"" + prefix + ";\n" + dark + s.css + "\n"
		}
		p := writeProject(t, files)
		var got strings.Builder
		for line := range strings.Lines(problems(t, Options{Dir: p.Dir, Input: filepath.Join(p.Dir, "in.css")}, CheckOptions{})) {
			if strings.Contains(line, "Chrome and Edge") {
				got.WriteString(strings.ReplaceAll(line, p.Dir+string(filepath.Separator), ""))
			}
		}
		wanted := strings.NewReplacer("LIST ", listSays, "ICON ", iconSays, "PAGE ", pageSays, "FIELD ", fieldSays, "OWN ", ownSays).Replace(s.want)
		if version == 3 {
			wanted = strings.ReplaceAll(wanted, "scheme-dark", "[color-scheme:dark]")
		}
		if got := strings.TrimSpace(got.String()); got != wanted {
			t.Errorf("%s, version %d: got\n%s\nwant\n%s", s.name, version, got, wanted)
		}
	}
}

// TestCheckColorScheme has fields in which the browser draws something that nobody can see.
// TestInBrowser looks at random pages of this kind in a browser, and here is one of each.
func TestCheckColorScheme(t *testing.T) {
	const (
		class  = "'class'"
		system = "'media'"
		night  = "body { @apply bg-gray-950 text-white; }"
		list   = `<select class="border bg-transparent"><option>1</option></select>`
		date   = `<input type="date" class="border bg-gray-800">`
		dark   = `<html class="dark"><body class="bg-white text-black dark:bg-gray-900 dark:text-white">` + "\n"
		line   = `PAGE ":root { color-scheme: dark; }" to in.css`
		lines  = `PAGE ":root { color-scheme: dark; } :root select * { background-color: canvas; }" to in.css`
	)
	for _, test := range []schemeCase{
		{"the class dark", 0, "", class, dark + list, `a.html:2:1: in the dark theme LIST PAGE ".dark { color-scheme: dark; } .dark select * { background-color: canvas; }" to in.css`},
		{"the selector", 3, "", "'selector'", dark + list, `a.html:2:1: in the dark theme LIST PAGE ".dark { color-scheme: dark; } .dark select * { background-color: canvas; }" to in.css`},
		{"an attribute", 0, "", `['class', '[data-theme="dark"]']`, `<html data-theme="dark"><body class="dark:text-white">` + list,
			`a.html:1:55: in the dark theme LIST PAGE "[data-theme=dark] { color-scheme: dark; } [data-theme=dark] select * { background-color: canvas; }" to in.css`},
		{"the system", 0, "", system, `<body class="dark:text-white">` + list, `a.html:1:31: in the dark theme LIST PAGE ":root { color-scheme: light dark; } :root select * { background-color: canvas; }" to in.css`},
		{"the system and a class", 0, ".dark body { color: white }", system, `<html class="dark"><body class="dark:text-white">` + list, `a.html:1:50: in the dark theme LIST PAGE "color-scheme: dark" and "select * { background-color: canvas; }" to the dark theme in in.css`},
		{"always", 0, night, system, list, `a.html:1:1: LIST ` + lines},
		{"a date", 0, night, system, date, `a.html:1:1: ICON ` + line},
		{"a date on the page", 0, night, system, `<body><p><input type=date class="border bg-transparent">`, `a.html:1:10: ICON ` + line},
		{"two", 0, night, system, list + "\n" + list, `a.html:1:1: LIST ` + lines + `, which corrects another field too`},
		{"three", 0, night, system, list + "\n" + date + "\n" + list, `a.html:1:1: LIST ` + lines + `, which corrects 2 more fields too`},
		{"both themes", 0, night, class, `<body class="dark"><select class="border bg-gray-900 dark:bg-transparent"><option>1</option></select>` + "\n" + list, `a.html:2:1: LIST ` + lines + `, which corrects another field too`},

		// Where the page is light, or the line in the stylesheet would hide something else. With always
		// the same colors nothing is light, so what a dark system needs is no reason against the line.
		{"always and a list with a dark theme", 0, night, system, list + `<select class="border bg-white/5 dark:bg-white/10">`, `a.html:1:1: LIST ` + lines + `, which corrects another field too`},
		{"a field", 0, "", class, `<header class="bg-gray-900 text-white">` + list, `a.html:1:40: LIST OWN "*:bg-gray-800"`},
		{"a field in the dark theme", 0, "", class, dark + list + "\n" + `<p class="bg-white text-black">` + list, `a.html:2:1: in the dark theme LIST OWN "dark:*:bg-gray-800"`},
		{"a date on white", 0, "", class, dark + `<input type="date" class="border dark:bg-gray-800">` + "\n" + `<input type="time" class="border bg-white">`,
			`a.html:2:1: in the dark theme ICON FIELD "dark:scheme-dark"`},

		{"a white dialog", 0, night, system, list + `<dialog class="border bg-white">Text</dialog>`, `a.html:1:1: LIST OWN "*:bg-gray-800"`},
		{"something white in a dialog", 0, night, system, date + `<div popover><p class="bg-white">Text</p></div>`, `a.html:1:1: ICON FIELD "scheme-dark"`},
		{"dark text in a dialog", 0, night, system, date + `<dialog><p class="text-gray-900">Text</p></dialog>`, `a.html:1:1: ICON FIELD "scheme-dark"`},
		{"a dialog that changes with the mouse", 0, night, system, date + `<dialog class="text-gray-900 hover:bg-gray-200">Text</dialog>`, `a.html:1:1: ICON FIELD "scheme-dark"`},
		{"a white field in a dialog", 0, night, system, date + `<dialog><input class="bg-white"></dialog>`, `a.html:1:1: ICON FIELD "scheme-dark"`},
		{"a dialog with colors", 0, night, system, date + `<dialog class="border bg-white text-black"><input class="border bg-white"><input type="checkbox" class="text-black"></dialog>`, `a.html:1:1: ICON ` + line},
		{"a dialog without colors", 0, night, system, date + `<dialog class="border">Text</dialog>`, `a.html:1:1: ICON ` + line},
		{"a list in a dialog", 0, night, system, date + `<dialog><select class="border bg-transparent"></select></dialog>`,
			`a.html:1:1: ICON PAGE ":root { color-scheme: dark; } :root select * { background-color: canvas; }" to in.css`}, // because its text gets white too
		{"a dark list on a light page", 0, "", system, `<body class="bg-white text-black dark:bg-black dark:text-white"><select class="border bg-transparent"></select><select class="bg-black text-white">`,
			`a.html:1:65: in the dark theme LIST OWN "dark:*:bg-gray-800"`}, // the line for both themes would put it on white
		{"a page that isn't dark", 0, "", class, `<html class="dark"><body class="bg-white text-black"><div class="dark:bg-black dark:text-white">` + list, `a.html:1:97: in the dark theme LIST OWN "dark:*:bg-gray-800"`},
		{"a page without a color", 0, "", class, `<html class="dark"><body><div class="dark:bg-black dark:text-white">` + list, `a.html:1:69: in the dark theme LIST OWN "dark:*:bg-gray-800"`},
		{"dark in the dark theme alone", 0, night, class, list + `<html class="dark"><body><select class="border bg-white dark:text-black">`, `a.html:1:1: LIST OWN "*:bg-gray-800"`},

		// Where the colors come from
		{"variables", 0, ":root { --ink: #111 } .dark { --ink: #eee } body { color: var(--ink) }", class, `<body class="dark"><select class="border bg-transparent">`,
			`a.html:1:20: in the dark theme LIST PAGE ".dark { color-scheme: dark; } .dark select * { background-color: canvas; }" to in.css`},
		{"the theme", 4, "@theme { --color-ink: var(--ink) } :root { --ink: #111 } .dark { --ink: #eee }", class, `<body class="dark text-ink"><select class="border">`,
			`a.html:1:29: in the dark theme LIST PAGE ".dark { color-scheme: dark; } .dark select * { background-color: canvas; }" to in.css`},
		{"an option", 0, "", system, `<select class="border bg-transparent text-black"><option class="text-gray-100">1`, `a.html:1:1: LIST OWN "*:bg-gray-800"`},
		{"another option", 0, "", system, `<select class="border bg-transparent text-black"><option>1</option><option class="text-gray-100">2`, ""}, // nobody could read 1 then
		{"an option next to a dark one", 0, night, system, `<select class="border bg-transparent"><option>All</option><option class="bg-gray-900">1`, `a.html:1:1: LIST ` + lines},
		{"an option on white", 0, "", system, `<select class="border bg-black text-black"><option class="bg-white text-white">1`, ""},                          // nor this one
		{"a group", 0, night, system, list + `<select class="border bg-white"><optgroup class="text-black"><option>1`, `a.html:1:1: LIST OWN "*:bg-gray-800"`}, // the line would put it on black
		{"an own rule", 0, night + ".field { background: rgb(0 0 0 / 0.2) }", system, `<select class="field bg-gray-900">`, `a.html:1:1: LIST ` + lines},
		{"an own rule for the background", 0, night + ".field { background: #222 }", system, `<select class="field bg-transparent">`, ""},
		{"a component", 0, night + "@layer components { .field { background: transparent } }", system, `<select class="field border">`, `a.html:1:1: LIST ` + lines},
		{"a component and a class", 0, night + "@layer components { .field { background: transparent } }", system, `<select class="field bg-gray-900">`, ""},
		{"an opacity", 3, night, system, `<select class="bg-white bg-opacity-10">`, `a.html:1:1: LIST ` + lines},
		{"a rule for lists", 0, night + "select { background: #222 }", system, `<select class="border">`, ""},
		{"important", 0, night, system, `<select class="bg-gray-900 !bg-transparent">`, `a.html:1:1: LIST ` + lines},
		{"a theme with values for dark", 4, "@import \"go4wind/theme.css\"; @theme { --color-ink: #111 } @theme dark { --color-ink: #eee }", class, `<body class="dark text-ink"><select class="border">`,
			`a.html:1:29: in the dark theme LIST PAGE ".dark { color-scheme: dark; } .dark select * { background-color: canvas; }" to in.css`},
		{"a theme with values for a dark system", 4, "@import \"go4wind/theme.css\"; @theme { --color-ink: #111 } @theme dark { --color-ink: #eee }", system, `<body class="text-ink"><select class="border">`,
			`a.html:1:24: in the dark theme LIST PAGE ":root { color-scheme: light dark; } :root select * { background-color: canvas; }" to in.css`},

		// Other ways to write it
		{"a prefix", 4, "", class, `<body class="dark tw:dark:text-white"><select class="tw:border">` + "\n" + `<p class="tw:bg-white tw:text-black"><select class="tw:border tw:bg-transparent">`,
			`a.html:1:39: in the dark theme LIST OWN "tw:dark:*:bg-gray-800"`},
		{"a prefix", 3, "", class + ", prefix: 'tw-'", `<body class="tw-dark dark:tw-text-white"><select class="tw-border tw-bg-transparent">` + "\n" + `<p class="tw-bg-white tw-text-black"><select class="tw-border tw-bg-transparent">`,
			`a.html:1:42: in the dark theme LIST OWN "dark:*:tw-bg-gray-800"`},
		{"JSX", 0, night, system, "\n-- a.jsx --\n" + `export const Size = () => <select value={size} className="border bg-transparent"><option>1</option></select>`, `a.jsx:1:27: LIST ` + lines},
		{"variables for a class, and dark: for the system", 0, ":root { --ink: #111 } .dark { --ink: #eee } body { color: var(--ink) }", system,
			`<body class="dark"><select class="border bg-transparent"></select><p class="bg-white text-black"><select class="border bg-transparent">`,
			`a.html:1:20: in the dark theme LIST its options have no dark background; give them one in the dark theme`},
	} {
		test.run(t)
	}
}

// TestCheckColorSchemeIsThere has the same for projects that tell the browser, or in which that would
// not help.
func TestCheckColorSchemeIsThere(t *testing.T) {
	const (
		class = "'class'"
		page  = "\n-- a.html --\n" + `<html class="dark"><body class="bg-white text-black dark:bg-gray-900 dark:text-white"><select class="border bg-transparent"><option>1</option></select>` + "\n"
		found = `a.html:1:87: in the dark theme LIST PAGE ".dark { color-scheme: dark; } .dark select * { background-color: canvas; }" to in.css`
	)
	for _, test := range []schemeCase{
		{"as it is", 0, "", class, page, found},
		{"the stylesheet", 0, ".dark { color-scheme: dark; }", class, page, ""},
		{"a class", 0, "", class, page + `<p class="[color-scheme:dark]">`, ""},
		{"a meta element", 0, "", class, page + `<meta name="color-scheme" content="light dark">`, ""},
		{"a script", 0, "", class, page + "-- a.js --\ndocument.documentElement.style.colorScheme = 'dark'", ""},
		{"a library", 0, "", class, page + "-- a.jsx --\nimport { ThemeProvider } from 'next-themes'", ""},
		{"a calendar", 0, "", class, page + "-- a.js --\nimport flatpickr from 'flatpickr'", ""},
		{"another stylesheet", 0, "", class, page + "-- b.css --\n.dark option { background: #111; }", ""},
		{"another stylesheet without a color", 0, "", class, page + "-- b.css --\n.dark option { padding: 1px; background: none } .dark .options { color: red }", found},
		{"a style element", 0, "", class, page + "<style>select option { color: #000; }</style>", ""},
		{"a comment", 0, "/* color-scheme */", class, page + "-- b.css --\n/* option { color: red } */", found},
	} {
		test.run(t)
	}
}

// TestCheckColorSchemeInPages has fields in components of templ, which only a whole page says
// the colors of.
func TestCheckColorSchemeInPages(t *testing.T) {
	const (
		night = "body { @apply bg-gray-950 text-white; }"
		parts = `
-- parts.templ --
package main

templ Layout() {
	<html>
		<body>{ children... }</body>
	</html>
}

templ Card() {
	<div class="bg-white text-black">{ children... }</div>
}

templ Field(class string) {
	<select class={ "border", class }><option>1</option></select>
}

templ Day() {
	<input type="date" class="border bg-transparent"/>
}
-- page.templ --
package main

templ Page() {
	@Layout() {
		BODY
	}
}
`
	)
	page := func(body string) string { return strings.Replace(parts, "BODY", body, 1) }
	for _, test := range []schemeCase{
		{"on the page", 0, night, "'media'", page(`@Field("")`), `parts.templ:14:2: LIST PAGE ":root { color-scheme: dark; } :root select * { background-color: canvas; }" to in.css`},
		{"a class", 0, "", "'media'", page(`@Field("text-white")`), `parts.templ:14:2: LIST OWN "*:bg-gray-800"`},
		{"on a card", 0, night, "'media'", page("@Card() {\n\t\t\t@Field(\"\")\n\t\t}"), ""},
		{"on both", 0, night, "'media'", page("@Field(\"\")\n\t\t@Card() {\n\t\t\t@Field(\"\")\n\t\t}"), ""}, // which has black text there
		{"twice", 0, night, "'media'", page("@Field(\"\")\n\t\t@Field(\"\")\n\t\t@Day()"), `parts.templ:14:2: LIST PAGE ":root { color-scheme: dark; } :root select * { background-color: canvas; }" to in.css, which corrects another field too`},
		{"a date", 0, night, "'media'", page("@Day()"), `parts.templ:18:2: ICON PAGE ":root { color-scheme: dark; }" to in.css`},
	} {
		test.run(t)
	}
}

// TestCheckColorSchemeSaysNothing has fields that look like those above.
func TestCheckColorSchemeSaysNothing(t *testing.T) {
	const (
		night = "body { @apply bg-gray-950 text-white; }"
		list  = `<select class="border bg-transparent"><option>1</option></select>`
	)
	for _, test := range []schemeCase{
		{name: "nobody chooses the dark theme", mode: "'class'", page: `<body class="dark:text-white">` + list},
		{name: "nobody can read the field", page: `<select class="border bg-white text-gray-100"><option>1</option></select>`},
		{name: "always in the dark theme", mode: "'class'", page: `<html class="dark"><select class="border bg-transparent dark:bg-gray-900">`},
		{name: "always in the dark theme", mode: `['class', '[data-theme="dark"]']`, page: `<html data-theme='dark'><select class="border bg-transparent dark:bg-gray-900">`},
		{name: "a list that is always open", page: `<select multiple class="border bg-transparent"></select><select :size="4" class="border bg-transparent"></select><select class="border bg-transparent" size="4">`},
		{name: "a list that never opens", page: `<select class="border bg-transparent" disabled>`},
		{name: "a date without an icon", page: `<input type="date" class="border bg-gray-900" readonly><input disabled type="date" class="border bg-gray-900"/>`},
		{name: "another kind of field", page: `<input class="border bg-gray-900"><input type="file" class="border bg-gray-900">`},
		{name: "a script draws the list", page: `<select class="hidden border bg-transparent"></select><select class="sr-only bg-transparent">`},
		{name: "the browser draws it like the page", page: `<select class="border bg-transparent appearance-[base-select]">`},
		{name: "somebody else gives it classes", page: "\n-- a.jsx --\n" + `export const Size = (props) => <select className="border bg-transparent" {...props} />`},
		{name: "a list of classes that is put together", page: "\n-- a.jsx --\n" + `export const Size = ({ className }) => <select className={cn("border bg-transparent", className)} />`},
		{name: "another background with the mouse", page: `<select class="border bg-transparent hover:bg-gray-800">`},
		{name: "an unknown color", page: `<select class="border bg-[var(--from-elsewhere)]">`},
		{name: "a class of another stylesheet", page: "\n-- a.html --\n" + `<select class="field border bg-transparent">` + "\n-- b.css --\n.field { background: #222 }"},
		{name: "a style", page: `<select class="border bg-transparent" style="background: #222">`},
		{name: "options with a color", page: `<select class="border bg-transparent"><option class="bg-gray-900">1</option></select>`},
		{name: "a group with a color", page: `<select class="border bg-transparent"><optgroup class="bg-gray-900"><option>1</option></optgroup></select>`},
		{name: "a class for all options", page: `<select class="border bg-transparent [&>option]:bg-gray-900"><option>1</option></select>`},
		{name: "options of a component", page: "\n-- a.jsx --\n" + `export const Size = () => <select className="border bg-transparent">{sizes.map(Item)}</select>` +
			"\n-- b.jsx --\n" + `export const Item = (size) => <option className="bg-gray-900">{size}</option>`},
		{name: "a dialog has colors of its own", page: `<dialog open class="border">` + list + `</dialog>`},
		{name: "a page without Tailwind", page: `<p class="other"><select class="field"><option>1</option></select>`},
		{name: "a mail", page: "\n-- emails/a.html --\n" + list},
		{name: "daisyUI", version: 4, css: `@plugin "daisyui";`, page: list},
		{name: "a stylesheet of a package", version: 4, css: `@import "night/theme.css";`, page: list + "\n-- node_modules/night/theme.css --\n.dark { color-scheme: dark; }"},
		{name: "daisyUI", version: 3, mode: "'media', plugins: [require('daisyui')]", page: list},
	} {
		test.css, test.mode = night+test.css, cmp.Or(test.mode, "'media'")
		if test.name == "nobody chooses the dark theme" {
			test.css = ""
		}
		test.run(t)
	}

	page := "\n-- a.html --\n" + list + "\n-- in.css --\n@import \"tailwindcss\";\n" + night
	p := writeProject(t, page)
	o := Options{Dir: p.Dir, Input: filepath.Join(p.Dir, "in.css")}
	if got := problems(t, o, CheckOptions{}); !strings.Contains(got, listSays) {
		t.Errorf("got %q without -ignore", got)
	}
	if got := problems(t, o, CheckOptions{Ignore: []string{"color-scheme"}}); got != "" {
		t.Errorf("got %q with -ignore color-scheme", got)
	}
}

// TestClues has a text for each thing that the rule looks for in all files of a project. One that is in
// the expression of a clue and not among its parts would never be found.
func TestClues(t *testing.T) {
	for _, test := range []struct {
		name  string
		clue  clue
		finds []string
		not   []string
	}{
		{"tellsScheme", tellsScheme, []string{
			`:root { color-scheme: dark; }`, `<meta name="color-scheme" content="dark light">`, `<select class="[color-scheme:dark]">`, `<html class="scheme-dark">`,
			`document.documentElement.style.colorScheme = "dark"`, `const { setColorScheme } = useTheme()`, `select { appearance: base-select }`, `@plugin "daisyui";`,
			`import { ThemeProvider } from "next-themes"`, `import { ThemeProvider as Provider, useTheme } from '@acme/my-theme'`, `import { ThemeProvider } from "tanstack-theme-kit"`,
			`import { ModeWatcher } from "mode-watcher"`, `import { RootProvider } from "fumadocs-ui/provider"`, `import nextra from "nextra"`,
			`import { ColorModeProvider } from "@kobalte/core/color-mode"`, `import { ChakraProvider } from "@chakra-ui/react"`, `import { MantineProvider } from "@mantine/core"`,
			`import { Theme } from "@radix-ui/themes"`, `import starlight from '@astrojs/starlight'`,
		}, []string{
			`@media (prefers-color-scheme: dark) { a { color: red } }`, `matchMedia("(prefers-color-scheme: dark)")`, `import { Slot } from "@radix-ui/react-slot"`,
			`import { ThemeProvider } from "./theme-provider"`, `// the same scheme as before`,
		}},
		{"replacesParts", replacesParts, []string{
			`flatpickr("#date")`, `new pikaday({ field })`, `$(".size").select2()`, `import choices from "choices.js"`, `$("select").selectize()`, `import "tom-select/dist/css/tom-select.css"`,
			`new tomselect("#size")`, `import "slim-select/styles"`, `new slimselect({ select: "#size" })`, `<script src="jquery.nice-select.min.js"></script>`,
			`<script src="bootstrap-select.min.js"></script>`,
		}, []string{`select`, `multiselect20`, `choices`}},
		{"choosesDark", choosesDark, []string{
			`setTheme("dark")`, `setTheme('dark')`, "setTheme(`dark`)", `<html class="dark">`, `<body class="p-4 tw-dark">`, `<html lang="en" :class="{ dark: isDark }">`, `const isDark = useDark()`,
			`const mode = useColorMode({ selector: "body" })`, `<button _="on click toggle .dark on body">`, `root.classList.add(newTheme)`, `root.classList.toggle( theme )`,
		}, []string{`<p class="dark:text-white">`, `<html lang="en">`, `root.classList.add("open")`, `darker`}},
	} {
		for _, text := range test.finds {
			if !test.clue.isIn(text) {
				t.Errorf("%s doesn't find %s", test.name, text)
			}
		}
		for _, text := range test.not {
			if test.clue.isIn(text) {
				t.Errorf("%s finds %s", test.name, text)
			}
		}
	}
}
