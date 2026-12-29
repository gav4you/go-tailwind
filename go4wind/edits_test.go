package go4wind

import (
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// editGroup is files of a project that can each have one of the texts.
type editGroup struct{ files, texts []string }

// editGroups returns the files of a project in which everything can change. The first
// text is the one at the start. The first group has the stylesheets to build, and the
// second one the pages.
func editGroups(version int) []editGroup {
	utilities := func(css string) string {
		return "module.exports = ({ addUtilities }) => addUtilities({ '.own': { " + css + " } })"
	}
	pages := editGroup{[]string{"src/a.html", "src/b.html", "src/deep/c.vue", "src/deep/new/d.tsx", "ignored/e.txt", "top.templ"}, []string{
		"p-1 text-brand", "p-1 hover:p-2 own", "underline card", "", "p-pkg own animate-in pkg", "own-x tab-4 icon-one icon-two", "text-other dark:p-2 bg-[url(x.png)]", "tw-p-1 md_own",
	}}
	common := []editGroup{
		{[]string{".gitignore", "src/.gitignore"}, []string{"", "a.html", "deep/", "ignored/\n", "*.html\n!b.html\n", "node_modules\nignored"}},
		{[]string{"conf.js", "conf.ts", "conf/index.js", "conf.json"}, []string{
			"module.exports = { content: ['./src/**/*'], theme: { extend: { colors: { brand: '#111' } } } }",
			"module.exports = { content: ['./src/**/*'], theme: { extend: { colors: require('./colors') } } }",
			`{ "theme": { "extend": { "colors": { "brand": "#222" } } } }`,
		}},
		{[]string{"colors.js", "colors.ts", "colors/index.js", "colors.json"}, []string{
			"module.exports = { brand: 'green' }", "module.exports = { brand: 'brown', other: 'black' }", `{ "brand": "#444" }`, "nope",
		}},
		{[]string{"plugin/index.js"}, []string{
			utilities("top: 0"), utilities("left: 0"), utilities("width: require('./size.json').size"), "module.exports = require('./other')",
			"const fs = require('fs'), dir = __dirname + '/icons/'\n" +
				"module.exports = ({ addUtilities }) => { for (const f of fs.readdirSync(dir)) addUtilities({ ['.icon-' + f.replace('.svg', '')]: { content: fs.readFileSync(dir + f, 'utf8') } }) }",
		}},
		{[]string{"plugin/other.js"}, []string{
			"module.exports = ({ matchUtilities }) => matchUtilities({ own: (gap) => ({ gap }) }, { values: { DEFAULT: '1px', x: '2px' } })",
			"module.exports = ({ matchUtilities }) => matchUtilities({ own: (gap) => ({ gap }) }, { values: { DEFAULT: '3px', x: '4px' } })",
		}},
		{[]string{"plugin/size.json"}, []string{`{ "size": "1px" }`, `{ "size": "33px" }`}},
		{[]string{"plugin/icons/one.svg", "plugin/icons/two.svg"}, []string{"'1'", "'2'"}},
		{[]string{"node_modules/pkg/package.json"}, []string{`{ "style": "index.css" }`, `{ "style": "other.css" }`, `{ "exports": { ".": { "style": "./other.css" }, "./other.css": "./index.css" } }`, "{}"}},
		{[]string{"node_modules/own/package.json"}, []string{`{ "main": "main.js" }`, "{}", `{ "exports": { "require": "./main.js", "import": "./index.js" } }`}},
		{[]string{"node_modules/tailwindcss-animate/package.json"}, []string{`{ "version": "1.0.7" }`, `{ "version": "0.9.0" }`}},
		{[]string{"node_modules/tailwindcss-animate/index.js"}, []string{"module.exports = ({ addUtilities }) => addUtilities({ '.animate-in': { top: '1px' } })", "module.exports = {"}},
	}
	if version == 3 {
		configs := []string{
			"module.exports = { content: ['./src/**/*.{html,vue,tsx}'], theme: { extend: { colors: require('./colors') } } }",
			"module.exports = { content: ['./src/**/*.html'], theme: { colors: require('./colors') }, separator: '_', important: true }",
			"module.exports = { content: ['./src/*.html', './ignored/**'], prefix: 'tw-' }",
			"module.exports = { presets: [require('own')], content: ['./src/**/*'], plugins: [require('./plugin')] }",
			"module.exports = { presets: [require('./conf')], plugins: [require('tailwindcss-animate')] }",
			"module.exports = {",
		}
		return append([]editGroup{
			{[]string{"app.css", "admin.css"}, []string{
				"@tailwind base;\n@tailwind components;\n@tailwind utilities;\n@layer components { .card { @apply p-3 } }\n",
				"@import './theme.css';\n@tailwind utilities;\n.card { color: theme('colors.brand', blue) }\n",
				"@config './other.config.js';\n@tailwind utilities;\n",
				"@config './conf';\n@tailwind utilities;\n",
				"@import 'pkg';\n@import 'pkg/other.css';\n@import './more/a';\n@tailwind utilities;\n",
				"@tailwind utilities;\n.card { @apply nope }\n",
				".card { color: red }",
			}},
			pages,
			{[]string{"theme.css"}, []string{"@layer utilities { .card { background: url(./a.png) } }", "@import './more/a.css' print;", "@layer utilities {", "@theme { --spacing: 1px }"}},
			{[]string{"more/a.css", "more/a"}, []string{"@layer components { .card { @apply underline } }", ".card { background: url(../x.png) }", "@utility card { top: 0 }"}},
			{[]string{"tailwind.config.js", "tailwind.config.ts", "tailwind.config.cjs"}, configs},
			{[]string{"other.config.js"}, configs},
			{[]string{"node_modules/pkg/index.css", "node_modules/pkg/other.css"}, []string{".pkg { top: 0 }", "@layer utilities { .pkg { @apply p-1 } }", ".pkg { color: theme('colors.brand', red) }"}},
			{[]string{"node_modules/own/main.js", "node_modules/own/index.js"}, []string{
				"module.exports = { theme: { extend: { colors: { brand: '#abc' } } }, plugins: [({ addUtilities }) => addUtilities({ '.own': { height: '9px' } })] }",
				"module.exports = { theme: { extend: { colors: { brand: '#def' } } } }",
			}},
		}, common...)
	}
	return append([]editGroup{
		{[]string{"app.css", "admin.css", "card.module.css", "comp/deep/x.css"}, []string{
			"@import './theme.css';\n@tailwind utilities;\n.card { @apply p-3 }\n",
			"@import './theme.css';\n@config './tailwind.config';\n@tailwind utilities;\n",
			"@import './theme.css';\n@plugin './plugin';\n@tailwind utilities source('./src/deep');\n@source './src/*.html';\n",
			"@import './theme.css';\n@plugin './one.mjs';\n@config './conf';\n@tailwind utilities;\n@source './linked/**/*.vue';",
			"@import 'pkg';\n@plugin 'own' { size: 3px }\n@tailwind utilities;\n@source './ignored';\n@theme { --spacing: 3px }",
			"@import 'pkg/other.css';\n@plugin 'tailwindcss-animate';\n@tailwind utilities source(none);\n@source inline('underline animate-in');\n@theme { --spacing: 3px }",
			"@reference './app.css';\n.card { @apply p-1 hover:underline own }",
			"@reference '../../theme.css';\n.card { @apply bg-brand; @variant dark { top: 0 } }",
			"@tailwind utilities;\n.card { @apply nope }\n",
			"@tailwind base;\n@tailwind utilities;\n",
			".card { color: red }",
		}},
		pages,
		{[]string{"theme.css"}, []string{
			"@theme { --spacing: 1px; --color-brand: red }",
			"@theme { --spacing: 2px; --color-brand: blue }\n.card { background: url(./a.png) }",
			"@theme { --spacing: 1px }\n@import './more/a.css' print;",
			"@import './more/a.css';\n@theme { --spacing: 1px }\n@config './conf';",
			"@utility tab-* { tab-size: --value(integer); }\n@theme { --spacing: 1px }",
			"@theme {",
		}},
		{[]string{"more/a.css"}, []string{".more { background: url('../x.png') }", "@custom-variant dark (.dark &);", "@plugin './b.js';", "@source '../ignored/';"}},
		{[]string{"more/b.js"}, []string{"module.exports = require('../plugin')", "module.exports = require('../plugin/other')"}},
		{[]string{"tailwind.config.js", "tailwind.config.ts"}, []string{
			"module.exports = { theme: { extend: { colors: require('./colors') } } }",
			"module.exports = { theme: { extend: { spacing: { 1: '1em' } } }, content: ['./ignored/**/*.txt'] }",
			"module.exports = { presets: [require('./conf')], plugins: [require('./plugin')] }",
			"module.exports = {",
		}},
		{[]string{"one.mjs"}, []string{"import c from './colors.js'\nexport default ({ addUtilities }) => addUtilities({ '.own': { color: c.brand } })", "export default ({ addUtilities }) => addUtilities({ '.own': { bottom: 0 } })"}},
		{[]string{"node_modules/pkg/index.css", "node_modules/pkg/other.css"}, []string{"@theme { --spacing-pkg: 1px; }", "@theme { --spacing-pkg: 2px; --color-brand: gold }", ".pkg { color: red }", "@utility own { right: 0 }"}},
		{[]string{"node_modules/own/main.js", "node_modules/own/index.js"}, []string{
			"module.exports = require('tailwindcss/plugin').withOptions((o = {}) => ({ addUtilities }) => addUtilities({ '.own': { height: o.size || '9px' } }))",
			"module.exports = require('tailwindcss/plugin').withOptions((o = {}) => ({ addUtilities }) => addUtilities({ '.own': { width: o.size || '8px' } }))",
		}},
	}, common...)
}

// FuzzEdits: whatever happens to the files of a project, a program that goes on running
// gives the same as a new one: a Builder, Watch, and Stdio for each of the plugins for
// Node builds. The choices say what happens. reference/fuzz/hunt.mjs looks for some that
// make a difference.
func FuzzEdits(f *testing.F) {
	projects := 40
	if flag.Lookup("test.fuzz").Value.String() != "" {
		projects = 200 // to begin with
	}
	for i := range projects {
		choices := make([]byte, 250)
		rand.NewChaCha8([32]byte{byte(i)}).Read(choices)
		choices[0] = byte(i)
		f.Add(choices)
	}
	kinds := []struct {
		version int
		tool    string
		compare func(p *project, version int, tool string, options int) (different func(sheets []string) string)
	}{
		{4, "Builder", compareBuilder}, {4, "Watch", compareWatch},
		{4, "vite", compareStdio}, {4, "webpack", compareStdio}, {4, "bundler", compareStdio}, {4, "postcss", compareStdio},
		{3, "Builder", compareBuilder}, {3, "Watch", compareWatch}, {3, "postcss", compareStdio},
	}
	f.Fuzz(func(t *testing.T, choices []byte) {
		t.Parallel()
		choices = choices[:min(len(choices), 1000)]
		next := func(n int) int {
			if len(choices) == 0 {
				return 0
			}
			c := int(choices[0]) % n
			choices = choices[1:]
			return c
		}
		pick := func(from ...string) string { return from[next(len(from))] }

		kind := kinds[next(len(kinds))]
		p := newProject(t, nil)
		groups := editGroups(kind.version)
		sheets := groups[0].files
		for _, g := range groups {
			for i, name := range g.files {
				// Some come later: they would take the place of the first of their group
				if i == 0 || !strings.Contains(name, "conf") && !strings.HasPrefix(name, "colors") && name != "more/a" {
					p.write(name, g.texts[0])
				}
			}
		}
		os.Symlink("src/deep", p.path("linked"))
		inYarn := map[string]string{} // the folders of packages
		different := kind.compare(p, kind.version, kind.tool, next(16))

		aside := t.TempDir()
		takeAway := func(name string) (to string, err error) {
			to = filepath.Join(aside, fmt.Sprint(len(choices), filepath.Base(name)))
			return to, os.Rename(p.path(name), to)
		}
		step := func() string { // returns "" if there was nothing to do
			g := groups[next(len(groups))]
			if next(3) == 0 {
				g = groups[next(4)] // the stylesheets and the pages more often
			}
			name := pick(g.files...)
			switch what := next(16); what {
			case 0, 1, 2:
				if os.Remove(p.path(name)) != nil {
					return ""
				}
				return "remove " + name
			case 3, 4:
				dir := pick("src", "src/deep", "plugin", "plugin/icons", "node_modules/pkg", "node_modules/own", "node_modules", "ignored", "more", "conf", "colors")
				to, err := takeAway(dir)
				if err != nil {
					return ""
				}
				if what == 3 {
					return "take away " + dir
				}
				if err := os.Rename(to, p.path(dir)); err != nil {
					t.Fatal(err)
				}
				return "take away and put back " + dir
			case 5:
				from, to := pick("src", "src/deep", "ignored"), pick("src/other", "ignored/x", "moved")
				if os.Rename(p.path(from), p.path(to)) != nil {
					return ""
				}
				return "rename " + from + " to " + to
			case 6: // as with pnpm, a link leads to another version of a package
				pkg, version := pick("pkg", "own"), pick("1", "2")
				p.write("store/"+pkg+version+"/index.css", "@theme { --spacing-pkg: "+version+"em; }")
				p.write("store/"+pkg+version+"/index.js", "module.exports = ({ addUtilities }) => addUtilities({ '.own': { top: '"+version+"em' } })")
				takeAway("node_modules/" + pkg)
				os.MkdirAll(p.path("node_modules"), 0o755)
				if os.Symlink("../store/"+pkg+version, p.path("node_modules/"+pkg)) != nil {
					return "take away node_modules/" + pkg
				}
				return "link node_modules/" + pkg + " to store/" + pkg + version
			case 7: // with Yarn's Plug'n'Play, it is in a zip file, or its folder has another path
				pkg, version := pick("pkg", "own"), pick("1", "2")
				files := map[string]string{
					"index.css": "@theme { --spacing-pkg: " + version + "ex; }",
					"index.js":  "module.exports = ({ addUtilities }) => addUtilities({ '.own': { top: '" + version + "ex' } })",
				}
				folder := "yarn/" + pkg + version
				if inYarn[pkg] = "./" + folder + ".zip/node_modules/" + pkg + "/"; next(2) == 0 {
					p.write(folder+".zip", zipped(t, pkg, files))
				} else {
					inYarn[pkg] = "./yarn/__virtual__/" + pkg + "/1/" + folder + "/"
					for name, text := range files {
						p.write(folder+"/"+name, text)
					}
				}
				takeAway("node_modules/" + pkg)
				p.write(".pnp.cjs", plugAndPlay(inYarn))
				return "take away node_modules/" + pkg + " and have it in " + inYarn[pkg]
			}
			text, how := pick(g.texts...), pick("write ", "write ", "remove and write ", "replace ", "replace by an older ")
			path := p.path(name)
			to := path
			switch how {
			case "remove and write ":
				os.Remove(path)
			case "replace ", "replace by an older ":
				to += ".tmp~"
			}
			os.MkdirAll(filepath.Dir(path), 0o755)
			if os.WriteFile(to, []byte(text), 0o644) != nil {
				return "" // the folder has the name of a file now, or the other way round
			}
			if how == "replace by an older " {
				at := time.Unix(1e9+int64(len(choices)), 0)
				os.Chtimes(to, at, at)
			}
			if to != path && os.Rename(to, path) != nil {
				os.Remove(to)
				return ""
			}
			return fmt.Sprintf("%s%s: %.60q", how, name, text)
		}

		steps := []string{fmt.Sprintf("Tailwind %d, %s, after these steps:", kind.version, kind.tool)}
		for {
			if next(4) > 0 || len(choices) == 0 { // else more happens at once
				some := slices.Clone(sheets)
				if i := next(2 * len(some)); i < len(some) {
					some = slices.Delete(some, i, i+1) // a program doesn't build each of them each time
				}
				if d := different(some); d != "" {
					t.Fatalf("%s\n%s", strings.Join(steps, "\n"), strings.ReplaceAll(d, p.dir, ""))
				}
			}
			if len(choices) == 0 {
				return
			}
			if s := step(); s != "" {
				steps = append(steps, s)
			}
		}
	})
}

// otherFields shows the fields in which two structs of the same type differ.
func otherFields(got, want any) string {
	var out strings.Builder
	a, b := reflect.ValueOf(got), reflect.ValueOf(want)
	for i := range a.NumField() {
		x, y := a.Field(i).Interface(), b.Field(i).Interface()
		if reflect.DeepEqual(x, y) {
			continue
		}
		g, w := asJSON(x), asJSON(y)
		same := 0
		for same < min(len(g), len(w)) && g[same] == w[same] {
			same++
		}
		from := max(0, same-100)
		fmt.Fprintf(&out, "%s, from byte %d:\n%.500s\nwant\n%.500s\n", a.Type().Field(i).Name, from, g[from:], w[from:])
	}
	return out.String()
}

func editOptions(p *project, version int, sheet string, options int) Options {
	o := Options{Dir: p.dir, Input: p.path(sheet), Minify: options%4 == 0}
	if version == 4 {
		o.SourceMap = options&4 != 0
		return o
	}
	o.Pipeline = []Pipeline{CLI, PostCSS, Next}[options%3]
	if options&4 != 0 {
		o.ConfigPath = p.path("other.config.js")
	}
	if options&8 != 0 {
		o.Content = []string{"./src/**/*.html", "./ignored"}
	}
	return o
}

// The next three compare what a running program makes of stylesheets with what a new one
// makes of them, and show the differences.

func compareBuilder(p *project, version int, _ string, options int) func(sheets []string) string {
	type running struct {
		*Builder
		last    Result
		lastErr error
	}
	all := map[string]*running{}
	return func(sheets []string) string {
		for _, sheet := range sheets {
			o := editOptions(p, version, sheet, options)
			b, isNew := all[sheet], false
			if b == nil {
				b, isNew = &running{Builder: NewBuilder(o)}, true
				all[sheet] = b
			}
			rev := b.rev
			got, gotErr := b.Build()
			want, wantErr := Build(o)
			switch {
			case fmt.Sprint(gotErr) != fmt.Sprint(wantErr):
				return fmt.Sprintf("%s: error %v, want %v", sheet, gotErr, wantErr)
			case gotErr == nil && !reflect.DeepEqual(got, want):
				return sheet + ": " + otherFields(got, want)
			case !isNew && got.CSS != b.last.CSS && fmt.Sprint(gotErr) == fmt.Sprint(b.lastErr) && len(b.changedSince(rev)) == 0:
				return sheet + ": new CSS, but no file that Watch can report"
			}
			b.last, b.lastErr = got, gotErr
		}
		return ""
	}
}

func compareWatch(p *project, version int, _ string, options int) func(sheets []string) string {
	all := map[string]*calmWatch{}
	return func(sheets []string) string {
		for _, sheet := range sheets {
			o := editOptions(p, version, sheet, options)
			w := all[sheet]
			if w == nil {
				w = &calmWatch{watcher: watcher{b: NewBuilder(o)}}
				all[sheet] = w
			}
			want, wantErr := Build(o)
			d := w.diff(want, wantErr)
			if d != "" { // it can take until the next search to find a new file
				w.next = time.Time{}
				w.search()
				d = w.diff(want, wantErr)
			}
			if d != "" {
				return sheet + ": " + d
			}
		}
		return ""
	}
}

func compareStdio(p *project, version int, tool string, options int) func(sheets []string) string {
	t := p.t.(*testing.T)
	find := func(q fileQuestion) string { // Vite knows some of the files
		path := filepath.Join(q.Base, q.Name)
		if info, err := os.Stat(path); options%2 == 0 || err != nil || info.IsDir() || strings.Contains(q.Name, "more") {
			return ""
		}
		return filepath.ToSlash(path)
	}
	running := startStdio(t, Options{})
	return func(sheets []string) string {
		var requests []stdioRequest
		for _, sheet := range sheets {
			css, err := os.ReadFile(p.path(sheet))
			if err != nil {
				continue // then Node builds don't ask
			}
			req := stdioRequest{CSS: string(css), From: p.path(sheet), Dir: p.dir}
			if version == 4 {
				req.RebaseURLs, req.Optimize, req.Minify = true, options&2 != 0, options&2 != 0
				switch tool {
				case "vite":
					req.Vite = &viteRequest{File: req.From, Environment: "client", SourceMap: options&4 != 0}
				case "webpack":
					req.Webpack = &webpackRequest{File: req.From, SourceMap: options&4 != 0}
				case "bundler":
					req.Bundler = &bundlerRequest{SourceMap: options&4 != 0}
					if options&8 != 0 {
						req.Bundler.Loaded = []string{p.path("src/a.html"), p.path("ignored/e.txt"), p.path("node_modules/own/main.js"), p.path("app.css")}
					}
				case "postcss":
					req.CSS, req.Tree = "", treeOf(t, req.CSS, req.From)
				}
			} else if options&4 != 0 {
				req.Config = p.path("other.config.js")
			}
			requests = append(requests, req)
		}
		for i, got := range running.askAtOnce(requests, find) {
			want := startStdio(t, Options{}).askWith(requests[i], find)
			got.ID, want.ID = 0, 0
			if e := want.Error; e != nil && strings.HasSuffix(e.Reason, "does not exist or is not a directory.") {
				continue // the folder in source(…) is gone, and Tailwind's own plugins go on without a word too
			}
			if version == 3 {
				got.Warnings, want.Warnings = nil, nil // those about a config are only in the first answer
				if !slices.ContainsFunc(want.Files, func(file string) bool { return !slices.Contains(got.Files, file) }) {
					got.Files = want.Files // a plugin can have read more for another stylesheet
				}
			}
			if d := otherFields(got, want); d != "" {
				return requests[i].From + ": " + d
			}
		}
		return ""
	}
}
