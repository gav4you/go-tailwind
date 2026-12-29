package go4windjs

import (
	"errors"
	goflag "flag"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gav4you/go4wind/go4wind"
	"github.com/gav4you/go4wind/internal/cssdiff"
)

var update = goflag.Bool("update", false, "write the configs in testdata/migrated anew")

// TestMigrate migrates the configs of the projects in testdata/config. The new
// ones, without an engine and without packages, have to give what the Tailwind
// CLI writes for the old ones. They are in testdata/migrated, below their notes.
// The core's projects need no change.
func TestMigrate(t *testing.T) {
	// How many rules differ where a config does what needs an engine: functions
	// for the content, and plugins that change nodes of PostCSS. Or a package has a class
	// for each icon in any file.
	differ := map[string]int{"content-functions": 2, "icons": 2}
	migrated, err := filepath.Abs("testdata/migrated")
	if err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{"testdata/config", "../testdata/config"} {
		files, _ := filepath.Glob(root + "/*/expected.css")
		for _, f := range files {
			dir := filepath.Dir(f)
			name := filepath.Base(dir)
			t.Run(name, func(t *testing.T) {
				o := project(t, dir)
				m, err := Migrate(filepath.ToSlash(o.ConfigPath)) // for the notes
				if err != nil {
					t.Fatal(err)
				}
				if name == "theme-calls" {
					// Its functions count how often they are called, which no other config can do for them.
					if len(m.Notes) == 0 || !strings.HasSuffix(m.Notes[0], "gives something else each time always gives the same now") {
						t.Errorf("the notes %q", m.Notes)
					}
					return
				}
				o.ReadConfig = m.ReadConfig
				if differ[name] == 0 {
					checkCSS(t, o, "expected.css")
				} else if r := compareCSS(t, o, "expected.css"); r.Total() != differ[name] {
					t.Errorf("not %d rules differ but: %s\n%s", differ[name], r.Summary(), r.Report(5))
				}
				if strings.HasPrefix(root, "..") {
					if m.Changed != (name == "icons") || m.Notes != nil {
						t.Errorf("changed, with the notes %q:\n%s", m.Notes, m.Config)
					}
					return
				}
				checkGolden(t, filepath.Join(migrated, name+filepath.Ext(o.ConfigPath)), m)

				project := t.TempDir()
				if err := os.CopyFS(project, os.DirFS(".")); err != nil {
					t.Fatal(err)
				}
				checkMigrated(t, filepath.Join(project, o.ConfigPath), m)
			})
		}
	}
}

// TestMigrateCases migrates the small configs in testdata/migrate. Each file has
// a config, what that reads, and then the new one with its notes. Without an
// engine that has to give the same CSS, except for what there is a note about.
func TestMigrateCases(t *testing.T) {
	files, _ := filepath.Glob("testdata/migrate/*.txt")
	for _, f := range files {
		t.Run(strings.TrimSuffix(filepath.Base(f), ".txt"), func(t *testing.T) {
			text, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			if f, err = filepath.Abs(f); err != nil {
				t.Fatal(err)
			}
			parts := regexp.MustCompile(`(?m)^-- (.+) --\n`).FindAllStringSubmatchIndex(string(text), -1)
			var config, want string
			end := len(text) // of the old files
			project := map[string]string{}
			for i, p := range parts {
				next := len(text)
				if i+1 < len(parts) {
					next = parts[i+1][0]
				}
				switch name, content := string(text[p[2]:p[3]]), string(text[p[1]:next]); {
				case i == 0:
					config = name
					project[name] = content
				case name == "new":
					want, end = content, p[0]
				default:
					project[name] = content
				}
			}
			inProject(t, project)
			throughLink(t)
			m, err := Migrate(config)
			if err != nil {
				t.Fatal(err)
			}
			if !m.Changed {
				t.Error("nothing is changed")
			}
			got := notesAndConfig(m)
			if *update {
				if err := os.WriteFile(f, []byte(string(text[:end])+"-- new --\n"+got), 0o644); err != nil {
					t.Fatal(err)
				}
			} else if got != want {
				t.Errorf("not the new config in the file but:\n%s", got)
			}

			before := buildCSS(t, go4wind.Options{ConfigPath: config, ReadConfig: ReadConfig})
			after := buildCSS(t, go4wind.Options{ConfigPath: config, ReadConfig: m.ReadConfig})
			if r := cssdiff.Compare(before, after); before != after && m.Notes == nil {
				t.Errorf("the CSS differs: %s\n%s", r.Summary(), r.Report(5))
			}
			checkMigrated(t, config, m)
		})
	}
}

// throughLink changes to a link to the current directory, where there are links.
// A module has the path without the link, in Node too.
func throughLink(t *testing.T) {
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if os.Symlink(dir, link) == nil {
		t.Chdir(link)
	}
}

// TestMigrateErrors has configs that can't be written without what they run.
func TestMigrateErrors(t *testing.T) {
	const config = "tailwind.config.js"
	for _, c := range []struct{ name, text, want string }{
		{"a mistake in it", "module.exports = {\n  theme: a.b,\n}", "tailwind.config.js:2:10: ReferenceError: a is not defined"},
		{"what is not data", "module.exports = { theme: { extend: { spacing: { a: new Date(0) } } } }", "tailwind.config.js: the config has something that is not data and that a config has no place for"},
		{"a function in darkMode that go4wind can't run", "module.exports = { darkMode: ['variant', () => { throw new Error('a'.localeCompare('b', 'da')) }] }", "tailwind.config.js: go4wind can't run the function in darkMode"},
		{"a plugin with a function as a value", "module.exports = { plugins: [Reflect.get([({ addUtilities }) => addUtilities({ '.a': { color: [() => {}] } })], 0)] }", "tailwind.config.js:1:172: a plugin has a function where Tailwind needs a plain value"},
		{"a variant that needs the package postcss", "module.exports = {\n  plugins: [({ addVariant, postcss }) => addVariant('x', ({ container }) => {\n    container.nodes = [postcss.rule({ selector: 'a', nodes: container.nodes })]\n    postcss.root().append(container.nodes)\n    return '&'\n  })],\n}", "tailwind.config.js:4: putting this CSS node there doesn't work in go4wind's JavaScript engine: install the package postcss for this project"},
		{"a plugin of a package with one", "module.exports = { plugins: [require('tw-odd')] }", "tailwind.config.js: node_modules/tw-odd/index.js:1:42: a plugin has a function where Tailwind needs a plain value"},
	} {
		t.Run(c.name, func(t *testing.T) {
			inProject(t, map[string]string{
				config:                             c.text,
				"node_modules/tw-odd/package.json": `{ "name": "tw-odd" }`,
				"node_modules/tw-odd/index.js":     "module.exports = ({ addBase }) => addBase({ a: { color: [() => {}] } })",
			})
			if _, err := Migrate(config); err == nil || filepath.ToSlash(err.Error()) != c.want {
				t.Errorf("error %v, want %s", err, c.want)
			}
		})
	}
	if _, err := Migrate("no such file.js"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("error %v for a file that is not there", err)
	}
}

// TestStopAfter stops a loop that has no end. The engine works again after it.
func TestStopAfter(t *testing.T) {
	e := newEngine(nil)
	run := func(code string, after time.Duration) string {
		defer e.stopAfter(after)()
		v, err := e.vm.RunString(code)
		if err != nil {
			return err.Error()
		}
		return v.String()
	}
	for _, c := range []struct {
		code  string
		after time.Duration
		want  string
	}{
		{"1 + 1", time.Hour, "2"},
		{"for (;;) try { for (;;) {} } catch {}", 10 * time.Millisecond, "it takes too long"},
		{"2 + 2", time.Hour, "4"},
	} {
		if got := run(c.code, c.after); !strings.Contains(got, c.want) {
			t.Errorf("%s: %s, want %s", c.code, got, c.want)
		}
	}
}

// TestMigrateLineEnds expects the line ends of the old file in the new one.
func TestMigrateLineEnds(t *testing.T) {
	inProject(t, map[string]string{
		"tailwind.config.js": "// a\r\nconst a = new Function('v', 'return v')(['1'])\r\n\r\nmodule.exports = {\r\n  content: a,\r\n  plugins: [\r\n    new Function('return this')().Array.of(({ addBase }) => addBase({ a: { top: 0 } }))[0],\r\n  ],\r\n}\r\n",
	})
	m, err := Migrate("tailwind.config.js")
	if err != nil {
		t.Fatal(err)
	}
	const want = "// a\r\nconst a = ['1']\r\n\r\nmodule.exports = {\r\n  content: a,\r\n  plugins: [\r\n    ({ addBase }) => {\r\n      addBase({ a: { top: 0 } })\r\n    },\r\n  ],\r\n}\r\n"
	if m.Config != want {
		t.Errorf("got  %q\nwant %q", m.Config, want)
	}
	checkMigrated(t, "tailwind.config.js", m)
}

// TestMigrateJSON expects that a config that runs no code stays as it is.
func TestMigrateJSON(t *testing.T) {
	const config = `{ "content": [{ "raw": "form-input p-1" }], "plugins": ["@tailwindcss/forms"] }`
	inProject(t, map[string]string{"tailwind.config.json": config})
	m, err := Migrate("tailwind.config.json")
	if err != nil {
		t.Fatal(err)
	}
	if m.Changed || m.Config != config {
		t.Errorf("changed: %s", m.Config)
	}
	if css := buildCSS(t, go4wind.Options{ReadConfig: m.ReadConfig}); !strings.Contains(css, ".form-input") {
		t.Errorf("the plugin is missing:\n%s", css)
	}
}

// checkMigrated expects that go4wind reads the new config when it is a file.
func checkMigrated(t *testing.T, file string, m *Migration) {
	t.Helper()
	if err := os.WriteFile(file, []byte(m.Config), 0o644); err != nil {
		t.Fatal(err)
	}
	if again, err := Migrate(file); err != nil {
		t.Error(err)
	} else if again.Changed || again.Config != m.Config {
		t.Errorf("the new config is changed again:\n%s", again.Config)
	}
}

func buildCSS(t *testing.T, o go4wind.Options) string {
	t.Helper()
	res, err := go4wind.Build(o)
	if err != nil {
		t.Fatal(err)
	}
	return res.CSS
}

// notesAndConfig is the new config below its notes.
func notesAndConfig(m *Migration) string {
	var b strings.Builder
	for _, n := range m.Notes {
		b.WriteString("// " + n + "\n")
	}
	return b.String() + m.Config
}

func compareCSS(t *testing.T, o go4wind.Options, file string) *cssdiff.Result {
	t.Helper()
	want, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return cssdiff.Compare(string(want), buildCSS(t, o))
}

// checkGolden expects the config and the notes in a file, or writes them there.
func checkGolden(t *testing.T, file string, m *Migration) {
	t.Helper()
	got := notesAndConfig(m)
	if *update {
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("not the config in %s but:\n%s", file, got)
	}
}
