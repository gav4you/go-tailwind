package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMigrate runs the command in a project with a page and a config.
func TestMigrate(t *testing.T) {
	const (
		page     = `<p class="p-a1 hover:p-a2 strong:underline"></p>`
		copies   = "module.exports = {\n  content: ['./*.html'],\n  theme: { extend: { spacing: new Function('v', 'return v')({ a1: '1px', a2: '2px' }) } },\n}\n"
		migrated = "module.exports = {\n  content: ['./*.html'],\n  theme: { extend: { spacing: { a1: '1px', a2: '2px' } } },\n}\n"
		// A variant that changes what a rule sets.
		important = "module.exports = {\n  content: ['./*.html'],\n  plugins: [\n    ({ addVariant }) => addVariant('strong', ({ container }) => {\n      container.walkDecls(new Function('d', 'd.important = true'))\n      return '&:hover'\n    }),\n  ],\n}\n"
		// A plugin that needs an engine.
		adds = "const postcss = require('postcss')\n\nmodule.exports = {\n  content: ['./*.html'],\n  plugins: [({ addBase }) => new Function('f', 'return f()')(() => addBase(ADDED))],\n}\n"
		same = "gives the same CSS for this project (1 files, 6 candidates)\n"
	)
	for _, c := range []struct {
		name   string
		files  map[string]string
		args   string
		status int
		stdout string
		stderr string            // what it has
		want   map[string]string // the files after it, when they are others
	}{
		{"to stdout", map[string]string{"tailwind.config.js": copies}, "", 0, migrated, "go4windjs: the new config " + same, nil},
		{"in place", map[string]string{"tailwind.config.js": copies}, "-o tailwind.config.js", 0, "", "go4windjs: the new config " + same, map[string]string{"tailwind.config.js": migrated}},
		{"next to the old one", map[string]string{"tailwind.config.cjs": copies}, "-c tailwind.config.cjs -o new.js", 0, "", same, map[string]string{"tailwind.config.cjs": copies, "new.js": migrated}},
		{"in another directory", map[string]string{"web/tailwind.config.js": copies, "web/a.html": page}, "-cwd web -o tailwind.config.js", 0, "", same, map[string]string{"web/tailwind.config.js": migrated}},
		{"other content", map[string]string{"tailwind.config.js": copies, "pages/b.html": page}, "-content pages/{a,b}.html,*.html", 0, migrated, "(2 files, 6 candidates)", nil},
		{"with the CSS of the project", map[string]string{"tailwind.config.js": copies, "in.css": ".a { @apply p-a1; }"}, "-i in.css", 0, migrated, same, nil},
		{"nothing to change", map[string]string{"tailwind.config.js": migrated}, "", 0, migrated, "go4windjs: go4wind can read tailwind.config.js as it is\ngo4windjs: go4wind " + same, nil},
		{"JSON", map[string]string{"tailwind.config.json": `{ "content": ["*.html"] }`}, "", 0, `{ "content": ["*.html"] }`, "go4wind can read tailwind.config.json as it is", nil},
		{"no content", map[string]string{"tailwind.config.js": strings.Replace(copies, "html", "vue", 1)}, "", 0, strings.Replace(migrated, "html", "vue", 1), "go4windjs: the new config gives the same base styles, but no content files were found", nil},
		{"other CSS", map[string]string{"tailwind.config.js": important}, "-o new.js", 1, "",
			"go4windjs: tailwind.config.js:4: the plugin gives other CSS for strong:space-x-1, strong:p-4, strong:text-current and another one\ngo4windjs: the new config gives other CSS for this project:\n  changed: .strong\\:underline:hover\n",
			map[string]string{"new.js": "module.exports = {\n  content: ['./*.html'],\n  plugins: [\n    ({ addVariant }) => {\n      addVariant('strong', '&:hover')\n    },\n  ],\n}\n"}},
		{"a comment less", map[string]string{"tailwind.config.js": strings.Replace(adds, "ADDED", "[postcss.comment({ text: 'a' }), { a: { order: 1 } }]", 1)}, "-o new.js", 0, "",
			"go4windjs: the new config gives the same rules for this project, with other comments or spaces (1 files, 6 candidates)\n",
			map[string]string{"new.js": "module.exports = {\n  content: ['./*.html'],\n  plugins: [\n    ({ addBase }) => {\n      addBase([{ a: { order: 1 } }])\n    },\n  ],\n}\n"}},
		{"other CSS each time", map[string]string{"tailwind.config.js": strings.Replace(adds, "ADDED", "{ 'a-b': { order: Math.random() } }", 1)}, "", 1, "?",
			"go4windjs: the new config gives other CSS for this project, and so does the old one each time that it runs:\n  changed: a-b\n", nil},
		{"no config", nil, "", 1, "", "go4windjs: . has no Tailwind config (tailwind.config.js, ", nil},
		{"a config that fails", map[string]string{"tailwind.config.js": "module.exports = {\n  content: [].first.second,\n}"}, "-o tailwind.config.js", 1, "", "go4windjs: tailwind.config.js:2:", nil},
		{"an output elsewhere", map[string]string{"tailwind.config.js": copies, "web/a.html": page}, "-o web/tailwind.config.js", 1, "", "go4windjs: -o web/tailwind.config.js: the new config has to be next to the old one", nil},
		{"TypeScript as JavaScript", map[string]string{"tailwind.config.ts": "export default { content: [] }"}, "-o tailwind.config.js", 1, "", "go4windjs: -o tailwind.config.js: the new config is TypeScript", nil},
		{"an output that is no config", map[string]string{"tailwind.config.js": copies}, "-o tailwind.config.json", 1, "", "go4windjs: -o tailwind.config.json: the new config is JavaScript", nil},
		{"no option", nil, "tailwind.config.js", 2, "", "go4windjs migrate: a config needs -c before it: tailwind.config.js\nRun go4windjs migrate -h for the options.\n", nil},
		{"an unknown option", nil, "-watch", 2, "", "go4windjs migrate: there is no option -watch\n", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			files := map[string]string{"index.html": page}
			for name, s := range c.files {
				files[name] = s
			}
			for name, s := range files {
				if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(name, []byte(s), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			var stdout, stderr strings.Builder
			if status := migrate(strings.Fields(c.args), &stdout, &stderr); status != c.status {
				t.Errorf("status %d, want %d", status, c.status)
			}
			if c.stdout != "?" && stdout.String() != c.stdout {
				t.Errorf("stdout:\n%s", &stdout)
			}
			if !strings.Contains(stderr.String(), c.stderr) {
				t.Errorf("stderr has not %q:\n%s", c.stderr, &stderr)
			}
			for name, want := range c.want {
				files[name] = want
			}
			for name, want := range files {
				if got, err := os.ReadFile(name); err != nil || string(got) != want {
					t.Errorf("%s: %v\n%s", name, err, got)
				}
			}
			var n int
			filepath.WalkDir(".", func(_ string, d os.DirEntry, _ error) error {
				if !d.IsDir() {
					n++
				}
				return nil
			})
			if n != len(files) {
				t.Errorf("%d files, want %d", n, len(files))
			}
		})
	}
}
