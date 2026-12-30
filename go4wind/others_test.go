package go4wind

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestCheckOthers has classes that a project has from elsewhere.
func TestCheckOthers(t *testing.T) {
	const (
		page = `
-- a.templ --
<p class="flex gap-2 p-4 p-13 bg-brand-500 hover:bg-base-200 hover:btn-xl focus:input-bordered text-cente"></p>`
		all   = "p-13 bg-brand-500 hover:bg-base-200 hover:btn-xl focus:input-bordered text-cente"
		brand = `{ theme: { extend: { colors: { brand: { 500: "red" }, "/*}": 'a\'}' /* } */ // }
} } } }`
		theme = "@theme { --color-brand-500: red }"
		link  = "\n-- b.html --\n<link rel=\"stylesheet\" href="
	)
	for _, tt := range []struct{ name, files, want string }{
		{"nothing else", "", all},
		{"another config", "\n-- admin/tailwind.config.js --\nmodule.exports = " + brand, "p-13 hover:bg-base-200 hover:btn-xl focus:input-bordered text-cente"},
		{"two of them", "\n-- admin/tailwind.config.js --\nmodule.exports = " + brand + "\n-- shop/tailwind.config.ts --\nexport default { theme: { spacing: { 13: '1px' } } }", "hover:bg-base-200 hover:btn-xl focus:input-bordered text-cente"},
		{"one that needs Node", "\n-- admin/tailwind.config.js --\nmodule.exports = { theme: require('fs').readFileSync('a') }", all},
		{"a script of Tailwind's", "\n-- static/tailwind-3.4.5.js --\nmodule.exports = " + brand + "//" + strings.Repeat(" ", 4000), all},
		{"one in a test", "\n-- testdata/tailwind.config.js --\nmodule.exports = " + brand, all},
		{"a stylesheet for Tailwind 4", "\n-- admin/app.css --\n@import \"tailwindcss\";\n@import \"./missing.css\";\n" + theme, "hover:bg-base-200 hover:btn-xl focus:input-bordered text-cente"},
		{"any other stylesheet", "\n-- admin/app.css --\n/* tailwind */ " + theme, all},
		{"a broken stylesheet", "\n-- admin/app.css --\n@import \"tailwindcss\"; @utility a b {}", all},

		{"a config in a page", "\n-- b.html --\n<script src=\"https://cdn.tailwindcss.com\"></script><script>tailwind.config = " + brand + "</script>", "p-13 hover:bg-base-200 hover:btn-xl focus:input-bordered text-cente"},
		{"a config in a script", "\n-- static/theme.js --\n// }\nwindow.tailwind.config =\n" + brand + ";\nfoo({})", "p-13 hover:bg-base-200 hover:btn-xl focus:input-bordered text-cente"},
		{"a script in a comment", "\n-- b.html --\n<!-- <script src=\"https://cdn.tailwindcss.com\"></script><script>tailwind.config = " + brand + "</script> -->", all},
		{"comments right behind the values", "\n-- static/theme.js --\ntailwind.config = { theme: { extend: { colors: { brand: { 500: 'red'// it's }\n}/*/ } */ } }, spacing: { a: 1/2 } } }", "p-13 hover:bg-base-200 hover:btn-xl focus:input-bordered text-cente"},
		{"half a comment there", "\n-- static/theme.js --\ntailwind.config = { theme: { extend: { colors: { brand: { 500: 'red' }/* } } } } }", all},
		{"a config from a call", "\n-- static/theme.js --\ntailwind.config = load(" + brand + ")", all},
		{"half a config", "\n-- static/theme.js --\ntailwind.config = { theme: { colors: {", all},
		{"a theme in a page", "\n-- b.html --\n<script src=\"https://cdn.jsdelivr.net/npm/@tailwindcss/browser@4\"></script>\n<style type=\"text/tailwindcss\">\n" + theme + "\n</style>", "hover:bg-base-200 hover:btn-xl focus:input-bordered text-cente"},
		{"a page that stands alone", "\n-- b.html --\n<html><script src=\"https://cdn.tailwindcss.com\"></script><script>tailwind.config = " + brand + "</script><p class=\"flex gap-2 p-4 bg-brand-500 bg-brand-600\">", all},
		{"a page with a script of the project's", "\n-- b.html --\n<html><script src=\"https://cdn.tailwindcss.com\"></script><script src=\"app.js\"></script><script>tailwind.config = " + brand + "</script>", "p-13 hover:bg-base-200 hover:btn-xl focus:input-bordered text-cente"},
		{"a page that is a template", "\n-- b.html --\n<html><script src=\"https://cdn.tailwindcss.com\"></script><script>tailwind.config = " + brand + "</script>{{template \"a\"}}", "p-13 hover:bg-base-200 hover:btn-xl focus:input-bordered text-cente"},
		{"a page with a module", "\n-- b.html --\n<html><script src=\"https://cdn.tailwindcss.com\"></script><script>tailwind.config = " + brand + "</script><script type=\"module\">import { a } from './a.js'</script>", "p-13 hover:bg-base-200 hover:btn-xl focus:input-bordered text-cente"},
		{"a page with parts from the server", "\n-- b.html --\n<html><script src=\"https://cdn.tailwindcss.com\"></script><script>tailwind.config = " + brand + "</script><div hx-get=\"/a\">", "p-13 hover:bg-base-200 hover:btn-xl focus:input-bordered text-cente"},
		{"a page in a test", "\n-- b_test.go --\nconst page = `<script src=\"https://cdn.jsdelivr.net/npm/@tailwindcss/browser@4\"></script>`", all},

		{"daisyUI 4 from a server", link + `"https://cdn.jsdelivr.net/npm/daisyui@4.12.10/dist/full.min.css">`, "p-13 bg-brand-500 hover:btn-xl text-cente"},
		{"daisyUI 5 from a server", link + `"https://cdn.jsdelivr.net/npm/daisyui@5">`, "p-13 bg-brand-500 focus:input-bordered text-cente"},
		{"daisyUI, any version", link + `"https://unpkg.com/daisyui/daisyui.css">`, "p-13 bg-brand-500 text-cente"},
		{"Bootstrap from a server", link + `"https://stackpath.bootstrapcdn.com/bootstrap/4.5.2/css/bootstrap.min.css">`, "hover:bg-base-200 hover:btn-xl focus:input-bordered text-cente"},
		{"semantic-ui from a server", link + `'//cdn.jsdelivr.net/npm/semantic-ui-css@2.5/semantic.min.css'>`, "hover:bg-base-200 hover:btn-xl focus:input-bordered text-cente"},
		{"Tailwind 2 from a server", link + `"https://cdn.jsdelivr.net/npm/tailwindcss@2.2.19/dist/tailwind.min.css">`, all},
		{"icons from a server", link + `"https://cdn.jsdelivr.net/npm/bootstrap-icons@1.11.3/font/bootstrap-icons.min.css">`, all},
		{"Bootstrap in a page that stands alone", "\n-- b.html --\n<html><link rel=\"stylesheet\" href=\"https://stackpath.bootstrapcdn.com/bootstrap/4.5.2/css/bootstrap.min.css\">", all},
		{"a link to Bootstrap", "\n-- b.html --\n<a href=\"https://github.com/twbs/bootstrap\">", all},

		{"a copy of a stylesheet", "\n-- static/vendor/a.css --\n.bg-brand-500, .a { color: red }\n@import \"tailwindcss\";", "p-13 hover:bg-base-200 hover:btn-xl focus:input-bordered text-cente"},
		{"Go's vendor folder", "\n-- vendor/modules.txt --\n\n-- vendor/x/a.css --\n.bg-brand-500 { color: red }", all},
		{"Go's module cache", "\n-- mod/x@v1.0.0/a.css --\n.bg-brand-500 { color: red }", all},
	} {
		o := writeProject(t, page+tt.files+"\n-- tailwind.config.js --\nmodule.exports = { content: ['./*.templ'] }")
		t.Setenv("GOMODCACHE", filepath.Join(o.Dir, "mod"))
		if got := reported(t, Options{Dir: o.Dir, Version: 3}); got != tt.want {
			t.Errorf("%s: got %s\nwant %s", tt.name, got, tt.want)
		}
	}

	// With Tailwind 4, a config counts only if there is still a stylesheet for it
	for _, tt := range []struct{ name, files, want string }{
		{"nothing else", "", "bg-opacity-50 bg-brand-500 hover:bg-base-200"},
		{"a config that nothing loads", "\n-- tailwind.config.js --\nmodule.exports = " + brand, "bg-opacity-50 bg-brand-500 hover:bg-base-200"},
		{"with its stylesheet", "\n-- tailwind.config.js --\nmodule.exports = " + brand + "\n-- old.css --\n@tailwind base; @tailwind utilities;", "hover:bg-base-200"},
		{"a stylesheet without a config", "\n-- old.css --\n@tailwind base; @tailwind utilities;", "bg-brand-500 hover:bg-base-200"},
		{"Tailwind 3 from a server", "\n-- b.html --\n<script src=\"https://cdn.tailwindcss.com?plugins=forms,none\"></script>", "bg-brand-500 hover:bg-base-200"},
		{"daisyUI from a server", link + `"https://cdn.jsdelivr.net/npm/daisyui@5/daisyui.css">`, "bg-opacity-50 bg-brand-500"},
	} {
		o := writeProject(t, "\n-- a.templ --\n<p class=\"flex gap-2 p-13 bg-opacity-50 bg-brand-500 hover:bg-base-200\"></p>\n-- app.css --\n@import \"tailwindcss\";"+tt.files)
		if got := reported(t, Options{Dir: o.Dir, Input: filepath.Join(o.Dir, "app.css")}); got != tt.want {
			t.Errorf("Tailwind 4, %s: got %s\nwant %s", tt.name, got, tt.want)
		}
	}
}

// TestCheckUnreadConfig has a project that moved to Tailwind 4, which does not look for a
// config by itself.
func TestCheckUnreadConfig(t *testing.T) {
	const (
		page = "\n-- a.templ --\n<p class=\"mt-2 p-4 font-head bg-opacity-50\"></p>"
		css  = "\n-- web/app.css --\n@import \"tailwindcss\";"
		some = `{ theme: { extend: { fontFamily: { head: ["a"] } } } }`

		opacity = `"bg-opacity-50" is not in Tailwind 4`
		lacks   = `unknown class "font-head": the theme has no font "head"`
		unread  = `unknown class "font-head": Tailwind 4 doesn't read tailwind.config.js, which has it; add '@config "../tailwind.config.js";' to web/app.css`
	)
	for _, tt := range []struct {
		name, files string
		want        []string
	}{
		{"no config", css, []string{lacks, opacity}},
		{"one that nothing reads", css + "\n-- tailwind.config.js --\nmodule.exports = " + some, []string{unread, opacity}},
		{"next to the stylesheet", css + "\n-- web/tailwind.config.ts --\nexport default " + some, []string{
			`unknown class "font-head": Tailwind 4 doesn't read web/tailwind.config.ts, which has it; add '@config "./tailwind.config.ts";' to web/app.css`, opacity}},
		{"one that is read", css + "@config '../tailwind.config.js';\n-- tailwind.config.js --\nmodule.exports = " + some, []string{opacity}},
		{"one that lacks it too", css + "\n-- tailwind.config.js --\nmodule.exports = { theme: { extend: { fontFamily: { body: ['a'] } } } }", []string{lacks, opacity}},
		{"one that needs Node", css + "\n-- tailwind.config.js --\nmodule.exports = { theme: require('fs').readFileSync('a') }", []string{lacks, opacity}},
		{"a prefix", strings.Replace(css, `";`, `" prefix(tw);`, 1) + "\n-- b.templ --\n<p class=\"tw:mt-2 tw:p-4 tw:font-head\"></p>\n-- tailwind.config.js --\nmodule.exports = " + some, []string{
			opacity, strings.Replace(unread, "font-head", "tw:font-head", 1)}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Chdir(writeProject(t, page+tt.files).Dir)
			res, err := Check(Options{Input: filepath.FromSlash("web/app.css")}, CheckOptions{})
			if err != nil {
				t.Fatal(err)
			}
			got := make([]string, len(res.Problems))
			for i, p := range res.Problems {
				got[i] = filepath.ToSlash(p.Message)
			}
			if !slices.EqualFunc(got, tt.want, strings.HasPrefix) {
				t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}
}
