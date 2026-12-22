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
		loops    = "module.exports = {\n  content: ['./*.html'],\n  theme: { extend: { spacing: Object.fromEntries([1, 2].map((n) => [`a${n}`, `${n}px`])) } },\n}\n"
		migrated = "module.exports = {\n  content: ['./*.html'],\n  theme: { extend: { spacing: { a1: '1px', a2: '2px' } } },\n}\n"
		// A variant that changes what a rule sets.
		important = "module.exports = {\n  content: ['./*.html'],\n  plugins: [\n    ({ addVariant }) => addVariant('strong', ({ container }) => {\n      container.walkDecls((d) => { d.important = true })\n      return '&:hover'\n    }),\n  ],\n}\n"
		same      = "gives the same CSS for this project (1 files, 6 candidates)\n"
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
		{"to stdout", map[string]string{"tailwind.config.js": loops}, "", 0, migrated, "gotwjs: the new config " + same, nil},
		{"in place", map[string]string{"tailwind.config.js": loops}, "-o tailwind.config.js", 0, "", "gotwjs: the new config " + same, map[string]string{"tailwind.config.js": migrated}},
		{"next to the old one", map[string]string{"tailwind.config.cjs": loops}, "-c tailwind.config.cjs -o new.js", 0, "", same, map[string]string{"tailwind.config.cjs": loops, "new.js": migrated}},
		{"in another directory", map[string]string{"web/tailwind.config.js": loops, "web/a.html": page}, "-cwd web -o web/tailwind.config.js", 0, "", same, map[string]string{"web/tailwind.config.js": migrated}},
		{"other content", map[string]string{"tailwind.config.js": loops, "pages/b.html": page}, "-content pages/{a,b}.html,*.html", 0, migrated, "(2 files, 6 candidates)", nil},
		{"with the CSS of the project", map[string]string{"tailwind.config.js": loops, "in.css": ".a { @apply p-a1; }"}, "-i in.css", 0, migrated, same, nil},
		{"nothing to change", map[string]string{"tailwind.config.js": migrated}, "", 0, migrated, "gotwjs: gotw can read tailwind.config.js as it is\ngotwjs: gotw " + same, nil},
		{"JSON", map[string]string{"tailwind.config.json": `{ "content": ["*.html"] }`}, "", 0, `{ "content": ["*.html"] }`, "gotw can read tailwind.config.json as it is", nil},
		{"no content", map[string]string{"tailwind.config.js": strings.Replace(loops, "html", "vue", 1)}, "", 0, strings.Replace(migrated, "html", "vue", 1), "gotwjs: the new config gives the same base styles, but no content files were found", nil},
		{"other CSS", map[string]string{"tailwind.config.js": important}, "-o new.js", 1, "",
			"gotwjs: tailwind.config.js:4: the plugin gives other CSS for strong:space-x-1, strong:underline\ngotwjs: the new config gives other CSS for this project:\n  changed: .strong\\:underline:hover\n",
			map[string]string{"new.js": "module.exports = {\n  content: ['./*.html'],\n  plugins: [\n    ({ addVariant }) => {\n      addVariant('strong', '&:hover')\n    },\n  ],\n}\n"}},
		{"no config", nil, "", 1, "", "gotwjs: . has no Tailwind config (tailwind.config.js, ", nil},
		{"a config that fails", map[string]string{"tailwind.config.js": "module.exports = {\n  content: [].first.second,\n}"}, "-o tailwind.config.js", 1, "", "gotwjs: tailwind.config.js:2:", nil},
		{"an output elsewhere", map[string]string{"tailwind.config.js": loops, "web/a.html": page}, "-o web/tailwind.config.js", 1, "", "gotwjs: -o web/tailwind.config.js: the new config has to be next to the old one", nil},
		{"TypeScript as JavaScript", map[string]string{"tailwind.config.ts": "export default { content: [] }"}, "-o tailwind.config.js", 1, "", "gotwjs: -o tailwind.config.js: the new config is TypeScript", nil},
		{"an output that is no config", map[string]string{"tailwind.config.js": loops}, "-o tailwind.config.json", 1, "", "gotwjs: -o tailwind.config.json: the new config is JavaScript", nil},
		{"an argument", nil, "tailwind.config.js", 1, "", `gotwjs: migrate has no argument "tailwind.config.js"`, nil},
		{"an unknown flag", nil, "-watch", 2, "", "flag provided but not defined: -watch", nil},
		{"help", nil, "-h", 0, "", "Usage: gotwjs migrate [flags]", nil},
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
			if stdout.String() != c.stdout {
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
