package jsmodule

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// testdata/find.json has the files of a project, and what Tailwind's loader
// finds in it for each import (reference/make-module-cases.cjs).
func TestFind(t *testing.T) {
	b, err := os.ReadFile("testdata/find.json")
	if err != nil {
		t.Fatal(err)
	}
	var project struct {
		Files, Links map[string]string
		Cases        [][3]string // directory, name, file
	}
	if err := json.Unmarshal(b, &project); err != nil {
		t.Fatal(err)
	}
	root := RealPath(t.TempDir())
	at := func(p string) string { return filepath.Join(root, filepath.FromSlash(p)) }
	for p, text := range project.Files {
		if err := os.MkdirAll(filepath.Dir(at(p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at(p), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	links := true
	for p, to := range project.Links {
		_ = os.Symlink(filepath.FromSlash(to), at(p))
	}
	for p := range project.Links {
		if _, err := os.Stat(at(p)); err != nil {
			if runtime.GOOS != "windows" {
				t.Fatal(err)
			}
			links = false // Windows allows it only to some users
		}
	}
	for _, c := range project.Cases {
		dir, name, want := c[0], c[1], c[2]
		got, src := New(os.ReadFile).Find(at(dir), name)
		if src == nil && !links && (name == "linked" || name == "dep" || name == "./link" || name == "./link.js") {
			continue
		}
		if src != nil {
			got, _ = filepath.Rel(root, got)
		}
		if got = filepath.ToSlash(got); got != want {
			t.Errorf("in %q, %q is %q; Tailwind finds %q", dir, name, got, want)
		}
	}
}

// TestDependsOnNode: Node takes a file for the condition "module-sync" since 22.10.
func TestDependsOnNode(t *testing.T) {
	dir := t.TempDir()
	for name, exports := range map[string]string{
		"new":  `{"module-sync": "./a.mjs", "default": "./a.cjs"}`,
		"last": `{"require": "./a.cjs", "import": "./a.mjs", "module-sync": "./b.mjs"}`,
		"old":  `{"node": "./a.cjs", "module-sync": "./a.mjs"}`,
		"none": `"./a.cjs"`,
	} {
		put(t, filepath.Join(dir, "node_modules", name, "package.json"), `{"exports": `+exports+`}`)
		for _, file := range []string{"a.cjs", "a.mjs", "b.mjs"} {
			put(t, filepath.Join(dir, "node_modules", name, file), "")
		}
		for _, isRequire := range []bool{true, false} {
			if got := New(os.ReadFile).DependsOnNode(dir, name, isRequire); got != (name == "new") {
				t.Errorf("DependsOnNode(%s, require: %v) = %v", name, isRequire, got)
			}
		}
	}
}

func TestVersion(t *testing.T) {
	files := map[string]string{
		"/p/package.json":                       `{ "dependencies": { "a": "^1.2.0", "b": "~2" }, "devDependencies": { "c": "latest", "@d/e": "file:../e" } }`,
		"/p/node_modules/a/package.json":        `{ "version": "1.9.3" }`,
		"/p/node_modules/nothing/package.json":  `{}`,
		"/p/app/package.json":                   `{ "devDependencies": { "b": "3.x" } }`,
		"/p/app/node_modules/@d/e/package.json": `{ "version": "4.0.0-beta.1" }`,
	}
	read := New(func(name string) ([]byte, error) {
		if s, ok := files[filepath.ToSlash(name)]; ok {
			return []byte(s), nil
		}
		return nil, os.ErrNotExist
	})
	for _, c := range [][3]string{
		{"/p", "a", "1.9.3"}, {"/p/app/src", "a", "1.9.3"}, {"/p/node_modules/a", "a", "1.9.3"}, {"/", "a", ""},
		{"/p", "b", "~2"}, {"/p/app/src", "b", "3.x"}, {"/p/app", "c", "latest"},
		{"/p", "@d/e", "file:../e"}, {"/p/app", "@d/e", "4.0.0-beta.1"},
		{"/p", "nothing", ""}, {"/p/app", "none", ""},
	} {
		if got := read.Version(filepath.FromSlash(c[0]), c[1]); got != c[2] {
			t.Errorf("in %s, %s has the version %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

// TestFinder: a Finder reads each file once and asks once for one that isn't there, until it
// forgets them. It reads long ones each time.
func TestFinder(t *testing.T) {
	files := map[string]string{
		"/p/package.json":                `{ "type": "module", "imports": { "#b": "./src/b.js" } }`,
		"/p/src/b.js":                    "b",
		"/p/node_modules/a/package.json": `{ "main": "lib", "version": "1.2.3" }`,
		"/p/node_modules/a/lib/index.js": "",
		"/p/node_modules/long/index.js":  strings.Repeat("/", maxKept),
		"/p/.pnp.cjs":                    strings.Repeat("/", maxKept), // only whether it is there matters
	}
	asked := map[string]int{}
	r := New(func(name string) ([]byte, error) {
		name = filepath.ToSlash(strings.TrimPrefix(name, filepath.VolumeName(name)))
		asked[name]++
		if s, ok := files[name]; ok {
			return append([]byte(nil), s...), nil // nil for an empty file
		}
		return nil, os.ErrNotExist
	})
	find := func(name, want string) {
		t.Helper()
		dir := filepath.FromSlash("/p/src")
		for range 3 {
			for how, find := range map[string]func(dir, name string) (string, []byte){"Import": r.Import, "Require": r.Require, "Find": r.Find} {
				file, src := find(dir, name)
				if file = filepath.ToSlash(file); file != want || (src != nil) != (want != "") || string(src) != files[want] {
					t.Errorf("%s(%q) is %q with %d bytes, want %q", how, name, file, len(src), want)
				}
			}
		}
	}
	const long = "/p/node_modules/long/index.js"
	find("a", "/p/node_modules/a/lib/index.js")
	find("#b", "/p/src/b.js")
	find("c", "")
	find("long", long)
	for range 3 {
		if v, _ := r.Installed(filepath.FromSlash("/p/src"), "a"); v != "1.2.3" {
			t.Errorf("a has the version %q", v)
		}
		if kind := r.PackageType(filepath.FromSlash("/p/src/b.js")); kind != "module" {
			t.Errorf("the type is %q", kind)
		}
	}
	if dir := filepath.FromSlash("/p"); r.packageJSON(dir) == nil || r.packageJSON(dir) != r.packageJSON(dir) {
		t.Error("the package.json is read into another value each time")
	}
	if asked[long] != 9 {
		t.Errorf("asked %d times for a file that is too long to keep, and not 9 times", asked[long])
	}
	delete(asked, long)
	for name, n := range asked {
		if n > 1 {
			t.Errorf("asked %d times for %s", n, name)
		}
	}
	for _, name := range []string{"/p/src/b.js", "/p/node_modules/c.js", "/p/src/node_modules/a/package.json", "/p/.pnp.cjs"} {
		if asked[name] != 1 {
			t.Errorf("did not ask for %s", name)
		}
	}

	files["/p/src/b.js"] = "new"
	files["/p/node_modules/c.js"] = "c"
	files["/p/node_modules/a/package.json"] = `{ "main": "lib", "version": "2.0.0" }`
	r.Forget()
	find("#b", "/p/src/b.js")
	if file, _ := r.Require(filepath.FromSlash("/p/src"), "c"); filepath.ToSlash(file) != "/p/node_modules/c.js" {
		t.Errorf("a file that is there now is not found, but %q", file)
	}
	if v, _ := r.Installed(filepath.FromSlash("/p/src"), "a"); v != "2.0.0" {
		t.Errorf("a has the version %q after a change", v)
	}
}

// TestFromDisk reads what is no regular file up to a limit: /dev/zero has no end.
func TestFromDisk(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.js")
	text := strings.Repeat("module.exports = {}\n", 10_000)
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	if b, err := FromDisk(file); err != nil || string(b) != text {
		t.Errorf("a file: got %d bytes, %v", len(b), err)
	}
	if _, err := FromDisk(dir); err == nil {
		t.Error("a folder: no error")
	}
	if _, err := FromDisk(filepath.Join(dir, "b.js")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("no file: got %v", err)
	}
	if _, err := os.Stat("/dev/zero"); err != nil {
		return // on Windows
	}
	if b, err := FromDisk("/dev/null"); err != nil || len(b) > 0 {
		t.Errorf("/dev/null: got %d bytes, %v", len(b), err)
	}
	if _, err := FromDisk("/dev/zero"); err == nil {
		t.Error("/dev/zero: no error")
	}
}

// TestReadOnce reads twice what the system gives only once.
func TestReadOnce(t *testing.T) {
	const text = "module.exports = {}\n"
	twice := func(name, path string) {
		t.Helper()
		for range 2 {
			b, err := FromDisk(path)
			if err != nil || string(b) != text {
				t.Errorf("%s: got %q, %v", name, b, err)
			}
			clear(b) // it is the caller's
		}
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	w.WriteString(text)
	w.Close()
	pipe := fmt.Sprint("/dev/fd/", r.Fd())
	if _, err := os.Stat(pipe); err != nil {
		t.Skip("what is open has no path here: ", err)
	}
	twice("a pipe", pipe)

	path := filepath.Join(t.TempDir(), "a.js")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	twice("a file that is open already", fmt.Sprint("/dev/fd/", f.Fd()))
}

// The expected texts are Node's: Buffer.from(…).toString("utf8").
func TestDecode(t *testing.T) {
	for data, want := range map[string]string{
		"":                         "",
		"caf\xe9":                  "caf\ufffd",
		"\xe9\xe9":                 "\ufffd\ufffd",
		"\xff\xfe@":                "\ufffd\ufffd@",
		"\xc3(":                    "\ufffd(",
		"\xe2\x82":                 "\ufffd",
		"\xe2\x82(":                "\ufffd(",
		"\xf0\x9f\x98 ":            "\ufffd ",
		"\xf0\x9f\x98\x80é\xe9":    "😀é\ufffd",
		"\xe0\x80\x9f":             "\ufffd\ufffd\ufffd",
		"\xf4\x90\x80\x80":         "\ufffd\ufffd\ufffd\ufffd",
		"\xed\xa0\xbd\xed\xb8\x80": "\ufffd\ufffd\ufffd\ufffd\ufffd\ufffd",
		"\ufeffa\ufffd":            "\ufeffa\ufffd",
	} {
		if got := Decode(data); got != want {
			t.Errorf("Decode(%q) = %q, want %q", data, got, want)
		}
	}
}

func TestText(t *testing.T) {
	for data, want := range map[string]string{
		"\xff\xfe":                              "",
		"\xff\xfea":                             "",
		"\xff\xfea\x00\xe9\x00":                 "aé",
		"\xfe\xff\x00a\xd8\x3d\xde\x00\xd8\x3d": "a😀\ufffd",
		"a\x00\xe9\x00":                         "a\x00\ufffd\x00",
		"\ufeffé\xe9":                           "\ufeffé\ufffd",
	} {
		if got := Text([]byte(data)); got != want {
			t.Errorf("Text(%q) = %q, want %q", data, got, want)
		}
	}
}

// TestMissing: there are no files with these names. Windows has another error for them,
// because it could not have such files.
func TestMissing(t *testing.T) {
	for _, name := range []string{"what?", "a*b.css", "line\nbreak", "a|b", `"a"`} {
		if _, err := FromDisk(filepath.Join(t.TempDir(), name)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%q: %v", name, err)
		}
	}
}
