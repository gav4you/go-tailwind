package go4wind

import (
	"archive/zip"
	"bytes"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// zipped returns a zip file with a package, as Yarn has it.
func zipped(t testing.TB, name string, files map[string]string) string {
	t.Helper()
	var data bytes.Buffer
	w := zip.NewWriter(&data)
	for _, file := range slices.Sorted(maps.Keys(files)) {
		f, err := w.Create("node_modules/" + name + "/" + file)
		if err == nil {
			_, err = f.Write([]byte(files[file]))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return data.String()
}

// plugAndPlay returns the .pnp.cjs with which Yarn says in what folders the packages are.
func plugAndPlay(folders map[string]string) string {
	uses, all := [][2]string{}, []any{}
	for name, folder := range folders {
		uses = append(uses, [2]string{name, "1.0.0"})
		all = append(all, []any{name, []any{[]any{"1.0.0", map[string]any{"packageLocation": folder}}}})
	}
	project := map[string]any{"packageLocation": "./", "packageDependencies": uses}
	return "const RAW_RUNTIME_STATE =\n'" + asJSON(map[string]any{"__info": nil, "packageRegistryData": append(all, []any{nil, []any{[]any{nil, project}}})}) + "';\n"
}

// TestYarn: packages that Yarn's Plug'n'Play has in zip files, and those of the project at
// their virtual paths, give the same as in node_modules, also when they change.
func TestYarn(t *testing.T) {
	const icons = "const fs = require('fs'), dir = __dirname + '/icons/'\n" +
		"module.exports = ({ addUtilities }) => { for (const f of fs.readdirSync(dir)) addUtilities({ ['.icon-' + f.replace('.svg', '')]: { content: fs.readFileSync(dir + f, 'utf8') } }) }"
	badge := func(version string) map[string]string {
		return map[string]string{
			"package.json": `{ "main": "main.js" }`, "main.js": icons, "icons/" + version + ".svg": "'" + version + "'",
			"badge.css": ".badge" + version + " { background: url(./badge.png) }", "src/badge.js": "p-" + version,
		}
	}
	for version, web := range map[int]map[string]string{
		4: {
			"app.css": "@import 'badge/badge.css';\n@import '@org/ui/ui.css';\n@tailwind utilities;\n@theme { --spacing: 1px; }\n@plugin 'badge';\n",
		},
		3: {
			"app.css": "@import 'badge/badge.css';\n@import '@org/ui/ui.css';\n@tailwind utilities;\n",
			"tailwind.config.js": "const path = require('path'), inside = (pkg) => path.join(path.dirname(require.resolve(pkg)), 'src/**/*.{js,tsx}')\n" +
				"module.exports = { presets: [require('@org/ui')], plugins: [require('badge'), require('@org/ui/plugin')], content: ['./a.html', inside('badge'), inside('@org/ui')] }",
		},
	} {
		web["a.html"] = "m-ui icon-1 icon-2 icon-a icon-b"
		ui := map[string]string{
			"package.json": `{ "main": "index.js" }`, "index.js": "module.exports = { theme: { extend: { spacing: { ui: '1em' } } } }",
			"ui.css": ".ui { top: 0 }", "plugin.js": icons, "icons/a.svg": "'a'", "src/button.tsx": "underline",
		}
		if version == 4 {
			ui["ui.css"] = "@config './index.js';\n@plugin './plugin';\n@source './src';\n" + ui["ui.css"]
		}
		normal, yarn := newProject(t, nil), newProject(t, nil)
		edit := func(files map[string]string) { // those of the project's own package
			for name, text := range files {
				normal.write("node_modules/@org/ui/"+name, text)
				yarn.write("packages/ui/"+name, text)
			}
		}
		install := func(version string) {
			if err := os.RemoveAll(normal.path("node_modules/badge")); err != nil {
				t.Fatal(err)
			}
			folders := map[string]string{"@org/ui": "./web/.yarn/__virtual__/ui-virtual-3b1f/2/packages/ui/"}
			if version != "" {
				for name, text := range badge(version) {
					normal.write("node_modules/badge/"+name, text)
				}
				yarn.write("cache/badge-"+version+".zip", zipped(t, "badge", badge(version)))
				folders["badge"] = "./cache/badge-" + version + ".zip/node_modules/badge/"
			}
			yarn.write(".pnp.cjs", plugAndPlay(folders))
		}
		for name, text := range web {
			normal.write("web/"+name, text)
			yarn.write("web/"+name, text)
		}
		builders := map[*project]*Builder{}
		build := func(p *project) (css, problem string, changed []string) {
			b := builders[p]
			if b == nil {
				b = NewBuilder(Options{Dir: p.path("web"), Input: p.path("web/app.css")})
				builders[p] = b
			}
			rev := b.rev
			res, err := b.Build()
			if err != nil {
				problem = strings.ReplaceAll(filepath.ToSlash(err.Error()), filepath.ToSlash(p.dir), "")
			}
			for _, file := range res.Inputs {
				if _, err := os.Stat(file); err != nil {
					t.Errorf("a program can't watch %v", err)
				}
			}
			return res.CSS, problem, b.changedSince(rev)
		}
		for _, step := range []struct {
			change func()
			want   string // in the CSS or in the error
			file   string // that Watch reports
		}{
			{func() { edit(ui); install("1") }, ".badge1", ""},
			{func() { edit(map[string]string{"ui.css": ui["ui.css"] + " .new { top: 0 }"}) }, ".new", "packages/ui/ui.css"},
			{func() { edit(map[string]string{"src/deep/card.tsx": "italic"}) }, ".italic", ""},
			{func() { edit(map[string]string{"icons/b.svg": "'b'"}) }, ".icon-b", "packages/ui/icons/"},
			{func() { install("2") }, ".badge2", ""},
			{func() { install("") }, "badge", ""},
			{func() { install("1") }, ".icon-1", ""},
		} {
			step.change()
			want, wantErr, _ := build(normal)
			got, gotErr, changed := build(yarn)
			if got != want || gotErr != wantErr || !strings.Contains(got+gotErr, step.want) {
				t.Errorf("Tailwind %d, %s: it is\n%s%s\nwant\n%s%s", version, step.want, got, gotErr, want, wantErr)
			}
			if file := filepath.ToSlash(yarn.dir) + "/" + step.file; step.file != "" && !slices.Equal(changed, []string{file}) {
				t.Errorf("Tailwind %d, %s: %q changed, want %q", version, step.want, changed, file)
			}
		}
	}
}
