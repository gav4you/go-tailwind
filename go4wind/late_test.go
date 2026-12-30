package go4wind

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/nodejs"
	"github.com/gav4you/go4wind/tailwind"
)

// TestMovesToNode has plugins that Go can read, but which need Node once a class of theirs is
// used. All ways to build load them again there.
func TestMovesToNode(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("needs Node: ", err)
	}
	jsmodule.HasNode.Store(true)
	t.Cleanup(func() { jsmodule.HasNode.Store(false) })
	t.Setenv("LATE_COLOR", "#0ea5e9")
	node := nodejs.Node{"node"}
	engines := Options{ReadConfig: node.ReadConfig, LoadModule: node.LoadModule}

	const plugin = `({ matchUtilities }) => matchUtilities({ late: (width) => ({ color: process.env.LATE_COLOR, width }) }, { values: { 1: '1px' } })`
	const want = "color: #0ea5e9;"
	files := map[string]string{
		"plugin.js":          "module.exports = " + plugin,
		"tailwind.config.js": "module.exports = { content: ['./*.html'], corePlugins: { preflight: false }, plugins: [" + plugin + "] }",
		"3.css":              "@tailwind utilities;",
		"4.css":              "@import 'tailwindcss/utilities' source('.');\n@plugin './plugin.js';",
		"early.html":         `<p class="flex">`,
	}
	const late = `<p class="late-1">`
	newLate := func(t *testing.T) *project {
		p := newProject(t, files)
		p.write("late.html", late)
		return p
	}
	check := func(t *testing.T, css string, err any) {
		t.Helper()
		if !strings.Contains(css, want) || !strings.Contains(css, "flex") {
			t.Errorf("%v\n%s", err, css)
		}
	}

	for _, sheet := range []string{"3.css", "4.css"} {
		t.Run("once "+sheet, func(t *testing.T) {
			p, o := newLate(t), engines
			o.Dir, o.Input = p.dir, filepath.Join(p.dir, sheet)
			res, err := Build(o)
			check(t, res.CSS, err)
		})
		t.Run("later "+sheet, func(t *testing.T) {
			p, o := newProject(t, files), engines
			o.Dir, o.Input = p.dir, filepath.Join(p.dir, sheet)
			b := NewBuilder(o)
			if res, err := b.Build(); err != nil || strings.Contains(res.CSS, want) {
				t.Fatal(err, res.CSS)
			}
			p.write("late.html", late)
			res, err := b.Build()
			check(t, res.CSS, err)
			p.write("early.html", `<p class="flex grid">`)
			res, err = b.Build()
			check(t, res.CSS, err)
		})
		t.Run("without Node "+sheet, func(t *testing.T) {
			p := newLate(t)
			_, err := Build(Options{Dir: p.dir, Input: filepath.Join(p.dir, sheet)})
			if err == nil || !strings.Contains(err.Error(), "process.env.LATE_COLOR, which has a value here, can't be read without a JavaScript engine") {
				t.Error(err)
			}
		})
	}

	b := startStdio(t, engines)
	t.Run("PostCSS", func(t *testing.T) {
		p := newProject(t, files)
		req := stdioRequest{CSS: files["3.css"], From: filepath.Join(p.dir, "3.css"), Dir: p.dir}
		if a := b.ask(req); a.Error != nil {
			t.Fatal(a.Error)
		}
		p.write("late.html", late)
		for range 2 {
			a := b.ask(req)
			check(t, a.CSS, a.Error)
		}
	})
	t.Run("Vite", func(t *testing.T) {
		p := newProject(t, files)
		file := filepath.Join(p.dir, "4.css")
		find := func(q fileQuestion) string { return "" }
		req := stdioRequest{CSS: files["4.css"], From: file, Dir: p.dir, Vite: &viteRequest{File: file}}
		if a := b.askWith(req, find); a.Error != nil {
			t.Fatal(a.Error)
		}
		p.write("late.html", late)
		for range 2 {
			a := b.askWith(req, find)
			check(t, a.CSS, a.Error)
		}
	})
	for _, args := range []string{``, `, "findsFiles": true`, `, "loadsModules": true`} {
		t.Run("a program"+args, func(t *testing.T) {
			p := newProject(t, files)
			find := func(q fileQuestion) string {
				if q.Kind == "css" {
					return ""
				}
				return filepath.Join(p.dir, q.Name)
			}
			call := func(name, args string) stdioAnswer {
				a := b.askWith(stdioRequest{Call: name, Args: json.RawMessage(args)}, find)
				if a.Error != nil {
					t.Fatal(name, *a.Error)
				}
				return a
			}
			css, _ := json.Marshal(files["4.css"])
			dir, _ := json.Marshal(p.dir)
			a := call("compile", `{"css": `+string(css)+`, "base": `+string(dir)+args+`}`)
			id, _ := json.Marshal(a.Result.(map[string]any)["id"])
			call("css", `{"id": `+string(id)+`, "classes": ["flex"]}`)
			for range 2 {
				a = call("css", `{"id": `+string(id)+`, "classes": ["late-1"]}`)
				check(t, a.Result.(string), nil)
			}
		})
	}
	t.Run("a port of go4wind", func(t *testing.T) {
		// The project's own version needs Node, so go4wind's plugin doesn't take its place
		p := newLate(t)
		p.write("node_modules/@tailwindcss/forms/package.json", `{"name": "@tailwindcss/forms", "version": "0.4.9", "main": "index.js"}`)
		p.write("node_modules/@tailwindcss/forms/index.js", "module.exports = "+plugin+"\nif (process.env.LATE_COLOR.length < 2) throw 1")
		p.write("tailwind.config.js", "module.exports = { content: ['./*.html'], corePlugins: { preflight: false }, plugins: [require('@tailwindcss/forms')] }")
		o := engines
		o.Dir, o.Input = p.dir, filepath.Join(p.dir, "3.css")
		res, err := Build(o)
		check(t, res.CSS, err)
		if len(res.Warnings) > 0 {
			t.Error(res.Warnings)
		}
	})
	if err := (&tailwind.UnsupportedError{}); nodejs.Again(os.ErrNotExist) || !nodejs.Again(err) {
		t.Error("only an error about JavaScript can go away in Node")
	}
}

// TestObjectsStay has a plugin with objects as the values of its utilities, as those for icons
// have. They stay in Node, so the plugin gets the same ones back, also when it is built again.
func TestObjectsStay(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("needs Node: ", err)
	}
	jsmodule.HasNode.Store(true)
	t.Cleanup(func() { jsmodule.HasNode.Store(false) })
	const plugin = `
		require('zlib') // which only Node has
		const icons = { star: { color: 'red' }, moon: { color: 'blue', '&:hover': { color: 'gray' } }, empty: {}, sun: 'yellow', bare: Object.create(null, { width: { value: '1px', enumerable: true } }) }
		const values = Object.values(icons)
		module.exports = ({ matchUtilities, matchComponents }) => {
			matchComponents({ icon: (value) => ({ '--at': String(values.indexOf(value)), ...(typeof value === 'object' ? value : { color: value }) }) }, { values: icons })
			matchUtilities({ away: (value, { modifier }) => ({ top: String(value), left: String(modifier) }) }, { values: icons, supportsNegativeValues: true, modifiers: { a: { b: 1 } } })
		}`
	files := map[string]string{
		"plugin.cjs":         plugin,
		"tailwind.config.js": "module.exports = { content: ['./*.html'], corePlugins: { preflight: false }, plugins: [require('./plugin.cjs')] }",
		"3.css":              "@tailwind components; @tailwind utilities;",
		"4.css":              "@import 'tailwindcss/utilities' source('.');\n@plugin './plugin.cjs';",
		"a.html":             `<p class="icon-star icon-empty icon-sun icon-bare">`,
	}
	node := nodejs.Node{"node"}
	for _, sheet := range []string{"3.css", "4.css"} {
		t.Run(sheet, func(t *testing.T) {
			p := newProject(t, files)
			b := NewBuilder(Options{Dir: p.dir, Input: filepath.Join(p.dir, sheet), ReadConfig: node.ReadConfig, LoadModule: node.LoadModule})
			for _, step := range []struct {
				classes string
				want    []string
			}{
				{"", []string{"--at: 0", "color: red", "--at: 2", "--at: 3", "color: yellow", "--at: 4", "width: 1px"}},
				{"icon-moon away-moon/a", []string{"--at: 0", "--at: 1", "color: gray", "top: [object Object]", "left: [object Object]"}},
				{"icon-moon -away-sun", []string{"--at: 1", "color: blue"}},
			} {
				runtime.GC() // which must not drop an object that is still in use
				p.write("b.html", `<p class="`+step.classes+`">`)
				res, err := b.Build()
				for _, want := range step.want {
					if !strings.Contains(res.CSS, want) {
						t.Errorf("no %q for %q: %v\n%s", want, step.classes, err, res.CSS)
					}
				}
			}
		})
	}
}
