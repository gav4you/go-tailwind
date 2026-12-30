package tailwind

import (
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"testing"
)

// TestReadFileSync: a config gets the text of files that a stylesheet can show, and
// nothing that could be a secret, whatever a link to it is called.
func TestReadFileSync(t *testing.T) {
	dir := t.TempDir()
	const secret = " can't be read without a JavaScript engine"
	for name, want := range map[string]string{
		"icon.svg": "", "DATA.JSON": "", "input.css": "", "theme.scss": "", "sub.json/icon.svg": "", "empty.svg": "",
		".env": secret, "key.pem": secret, "id_rsa": secret, "config.yaml": secret, "icon.svg.bak": secret, "sub.json/key": secret,
	} {
		file := filepath.Join(dir, filepath.FromSlash(name))
		text := "text of " + name
		if name == "empty.svg" {
			text = ""
		}
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		files := map[string]string{name: want}
		if link := name + ".json"; os.Symlink(file, filepath.Join(dir, filepath.FromSlash(link))) == nil {
			files[link] = want
		}
		if link := name + ".txt"; want == "" && os.Symlink(file, filepath.Join(dir, filepath.FromSlash(link))) == nil {
			files[link] = ""
		}
		for name, want := range files {
			got, err := readIn(dir, "module.exports = { x: require('fs').readFileSync(__dirname + '/"+name+"', 'utf8') }")
			switch {
			case want == "" && (err != nil || got.lookup("x") != text):
				t.Errorf("%s: got %v, %v", name, got, err)
			case want != "" && (err == nil || !strings.Contains(err.Error(), "neither JSON nor SVG") || !strings.HasSuffix(err.Error(), want)):
				t.Errorf("%s: got %v, %v", name, got, err)
			}
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "latin1.svg"), []byte("\xe9"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := readIn(dir, "module.exports = { x: require('fs').readFileSync(__dirname + '/latin1.svg', 'utf8') }"); err == nil || !strings.Contains(err.Error(), "latin1.svg, which is not in UTF-8, can't be read") {
		t.Errorf("got %v, %v", got, err)
	}
}

// readIn reads the text of a config as if it was in this folder.
func readIn(dir, src string) (*Obj, error) {
	config, err := filepath.Abs(filepath.Join(dir, "tailwind.config.js"))
	if err != nil {
		return nil, err
	}
	return ReadConfigFile(config, func(name string) ([]byte, error) {
		if name == config {
			return []byte(src), nil
		}
		return os.ReadFile(name)
	})
}

// TestFilesInMemory: the functions of fs see the files that a program gives to the
// reader, and no others.
func TestFilesInMemory(t *testing.T) {
	files := map[string]string{
		"/p/tailwind.config.js": `const fs = require('fs'), code = (f) => { try { return f() } catch (e) { return e.code } }
			module.exports = {
				text: fs.readFileSync('/p/icon.svg', 'utf8'),
				exists: ['/p/icon.svg', '/p/other.svg', '` + filepath.ToSlash(t.TempDir()) + `'].map((f) => fs.existsSync(f)),
				kind: fs.statSync('/p/icon.svg').isFile(),
				folder: code(() => fs.readdirSync('/p/icons')),
			}`,
		"/p/icon.svg": "<svg/>",
	}
	got, err := ReadConfigFile("/p/tailwind.config.js", func(name string) ([]byte, error) {
		if text, ok := files[unixPaths(name)]; ok {
			return []byte(text), nil
		}
		return nil, os.ErrNotExist
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := toJSON(t, got), `{"text":"\u003csvg/\u003e","exists":[true,false,false],"kind":true,"folder":"ENOENT"}`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// TestBaseStyles: configs that change Tailwind's base styles find them without the npm
// package too. One that is installed has its own.
func TestBaseStyles(t *testing.T) {
	const lib, src = "tailwindcss/lib/css/preflight.css", "tailwindcss/src/css/preflight.css"
	files := map[string]string{
		"/p/tailwind.config.js": `const fs = require('fs')
const size = (file) => { try { return fs.readFileSync(file(), 'utf8').length } catch (e) { return e.code } }
module.exports = { got: [() => require.resolve('` + lib + `'), () => require.resolve('` + src + `'), () => require('other'),
  () => __dirname + '/node_modules/` + lib + `', () => require.resolve('tailwindcss/lib/css/other.css')].map(size) }`,
		"/p/node_modules/other/index.js": "module.exports = require.resolve('" + lib + "')",
	}
	size := strconv.Itoa(len(preflightCSS))
	for _, want := range []string{
		"[" + strings.Repeat(size+",", 4) + `"MODULE_NOT_FOUND"]`,
		`["MODULE_NOT_FOUND","MODULE_NOT_FOUND","MODULE_NOT_FOUND","ENOENT","MODULE_NOT_FOUND"]`,
		`[9,"MODULE_NOT_FOUND",9,9,"MODULE_NOT_FOUND"]`,
	} {
		got, err := ReadConfigFile("/p/tailwind.config.js", readFiles(files))
		if err != nil {
			t.Fatal(err)
		}
		if got := toJSON(t, got.lookup("got")); got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
		if files["/p/node_modules/tailwindcss/package.json"] != "" {
			files["/p/node_modules/"+lib] = "/* own */"
		}
		files["/p/node_modules/tailwindcss/package.json"] = `{ "version": "3.0.0" }`
	}
}

// TestMemory: a config that keeps more and more stops before the memory is full.
func TestMemory(t *testing.T) {
	defer func(max uint64) { maxMemory = max }(maxMemory)
	maxMemory = 1 << 20
	defer debug.SetGCPercent(debug.SetGCPercent(10)) // what the tests before this one left counts too
	runtime.GC()
	for _, src := range []string{"let a\nwhile (true) a = { a }", "const a = []\nwhile (true) a.push(() => a)", "const a = []\nwhile (true) { const b = []; b.length = 1e4; a.push(b) }"} {
		if _, err := readIn("/p", src); err == nil || !strings.HasSuffix(err.Error(), "a config that needs so much memory can't be read without a JavaScript engine") {
			t.Errorf("%s: got %v", src, err)
		}
	}
	// One that keeps nothing can go on, although it uses some 75 MB on the way
	src := "let n = 0\nfor (let i = 0; i < 3e5; i++) n += [i, { i }].length\nmodule.exports = { x: n }"
	if got, err := readIn("/p", src); err != nil || got.lookup("x") != 6e5 {
		t.Errorf("%s: got %v, %v", src, got, err)
	}
}
