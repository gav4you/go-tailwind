package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/internal/setup"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// unpack returns the files of a package as npm finds them.
func unpack(t *testing.T, packed []byte) map[string]string {
	t.Helper()
	z, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for r := tar.NewReader(z); ; {
		head, err := r.Next()
		if err == io.EOF {
			return files
		} else if err != nil {
			t.Fatal(err)
		}
		text, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		name, ok := strings.CutPrefix(head.Name, "package/")
		if _, twice := files[name]; !ok || twice {
			t.Errorf("a file %s", head.Name)
		}
		files[name] = string(text)
	}
}

type about struct {
	Name, Version, License, Main, Types, Style string
	OS, CPU                                    []string
	Bin                                        map[string]string
	Exports                                    any
	Dependencies, OptionalDependencies         map[string]string
	Browser                                    map[string]string
	Scripts                                    map[string]string
}

var requires = regexp.MustCompile(`(?m)(?:require\(|require\.resolve\(|from |^import )['"](\.{1,2}/[^'"]+)['"]`)

var comments = regexp.MustCompile(`(?m)^ *//.*$`)

// checkPackage requires that all files that a package names are in it, and that nothing runs when
// npm installs it.
func checkPackage(t *testing.T, p *pack) (a about, files map[string]string) {
	t.Helper()
	packed, err := p.pack()
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := p.pack(); !bytes.Equal(again, packed) {
		t.Errorf("%s: the same files give other bytes", p.name)
	}
	files = unpack(t, packed)
	if err := json.Unmarshal([]byte(files["package.json"]), &a); err != nil {
		t.Fatalf("%s: %v", p.name, err)
	}
	if a.Name != p.name || a.Version != p.version || a.License == "" || len(a.Scripts) > 0 {
		t.Errorf("%s: %+v", p.name, a)
	}
	has := func(from, name string) {
		if name = path.Clean(name); files[name] == "" && files[name+".js"] == "" && files[name+"/index.js"] == "" {
			t.Errorf("%s: %s names the file %s, which is not there", p.name, from, name)
		}
	}
	for _, name := range append([]string{a.Main, a.Types, a.Style}, valuesOf(a.Bin)...) {
		if name != "" {
			has("package.json", name)
		}
	}
	var walk func(v any)
	walk = func(v any) {
		switch v := v.(type) {
		case string:
			has("package.json", v)
		case map[string]any:
			for _, v := range v {
				walk(v)
			}
		}
	}
	walk(a.Exports)
	for name, text := range files {
		if strings.TrimSpace(text) == "" {
			t.Errorf("%s: %s is empty", p.name, name)
		}
		if ext := path.Ext(name); ext != ".js" && ext != ".cjs" && ext != ".mjs" {
			continue
		}
		for _, m := range requires.FindAllStringSubmatch(comments.ReplaceAllString(text, ""), -1) {
			has(name, path.Join(path.Dir(name), m[1]))
		}
	}
	for _, name := range []string{"LICENSE", "NOTICE"} {
		has("the licence", name)
	}
	return a, files
}

func valuesOf(m map[string]string) (values []string) {
	for _, v := range m {
		values = append(values, v)
	}
	return values
}

func TestMainPackage(t *testing.T) {
	m := maker{version: "1.2.0", root: "../.."}
	p, err := m.main()
	if err != nil {
		t.Fatal(err)
	}
	a, files := checkPackage(t, p)
	if len(a.OptionalDependencies) != len(systems) || a.Bin["go4wind"] == "" {
		t.Errorf("%+v", a)
	}
	for name, version := range a.OptionalDependencies {
		if version != "1.2.0" {
			t.Errorf("it wants %s in version %s", name, version)
		}
	}
	for _, name := range []string{"vite.mjs", "bun-tailwind.mjs", "postcss.cjs", "webpack.cjs"} {
		if strings.Contains(files[name], "child_process") {
			t.Errorf("%s starts the program itself, and not with service.cjs", name)
		}
	}
	// What a server's or a page's code asks for is behind a file that hides the program
	for _, name := range []string{"index.cjs", "tailwind3.cjs", "helpers.cjs"} {
		m := regexp.MustCompile(`^'use strict'\n\nmodule\.exports = require\('\./outside\.cjs'\)\('\./(\w+\.cjs)'\)\n$`).FindStringSubmatch(files[name])
		if m == nil || files[m[1]] == "" {
			t.Errorf("%s: %s", name, files[name])
		}
	}
	for from, to := range a.Browser {
		if files[path.Clean(from)] == "" || files[path.Clean(to)] == "" {
			t.Errorf("in a browser %s is %s", from, to)
		}
	}
	if len(a.Browser) != 1 {
		t.Errorf("in a browser: %v", a.Browser)
	}
	// All functions in JavaScript only hand over to one in Go
	calls := regexp.MustCompile(`(?:call|callSync|ask)\(\s*'(\w+)'`)
	source, err := os.ReadFile("../../go4wind/stdio_calls.go")
	if err != nil {
		t.Fatal(err)
	}
	called := 0
	for name, text := range files {
		if strings.HasSuffix(name, ".cjs") {
			for _, m := range calls.FindAllStringSubmatch(text, -1) {
				if called++; !strings.Contains(string(source), "\t\""+m[1]+"\":") {
					t.Errorf("%s calls %s, which is not in Go", name, m[1])
				}
			}
		}
	}
	if called < 20 {
		t.Errorf("found only %d calls", called)
	}
}

func TestStandIns(t *testing.T) {
	m := maker{version: "1.2.0", root: "../.."}
	packs, err := m.standIns()
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]map[string]string{}
	line := regexp.MustCompile(`(?m)^    "(.+)": ".+"$`)
	for _, p := range packs {
		a, files := checkPackage(t, p)
		// go4wind init knows the package too
		m := line.FindStringSubmatch(files["README.md"])
		project, version := t.TempDir(), 4
		if p.version == tailwind.Version {
			version = 3
		}
		if err := os.WriteFile(filepath.Join(project, "package.json"), []byte(`{"dependencies": {"`+m[1]+`": "*"}}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if s := setup.FindStandIns(project, version); len(s.Files[0].Changes) != 1 || s.Files[0].Changes[0].New != strings.TrimSpace(m[0]) {
			t.Errorf("%s: init says %q", m[0], s.Files)
		}
		names[p.name+"@"+p.version] = files
		if a.Dependencies["go4wind"] != "^1.2.0" {
			t.Errorf("%s needs %v", p.name, a.Dependencies)
		}
	}
	three := names["@go4wind/tailwindcss@"+tailwind.Version]
	if len(names) != 10 || three == nil || names["@go4wind/vite@"+tailwind4.Version] == nil {
		t.Fatalf("%d packages", len(names))
	}
	for module, exports := range tailwind.JSHelpers() {
		text := three[strings.TrimPrefix(module, "tailwindcss/")+".js"]
		for _, name := range exports {
			if !strings.Contains(text, "exports."+name+" = ") {
				t.Errorf("%s has no %s:\n%s", module, name, text)
			}
		}
	}
}

func TestProgram(t *testing.T) {
	built, err := chosen("host")
	if err != nil {
		t.Skip(err)
	}
	m := maker{version: "1.2.0", root: "../.."}
	p, err := m.program(built[0])
	if err != nil {
		t.Fatal(err)
	}
	a, files := checkPackage(t, p)
	name := "go4wind"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if len(a.OS) != 1 || len(a.CPU) != 1 || len(files[name]) < 1_000_000 {
		t.Errorf("%+v, %d bytes", a, len(files[name]))
	}
}

// TestRun makes all packages but those with a program.
func TestRun(t *testing.T) {
	t.Chdir("../..")
	out := filepath.Join(t.TempDir(), "npm")
	if _, err := chosen("host"); err != nil {
		t.Skip(err)
	}
	if err := run("1.2.0-rc.1", out, "host"); err != nil {
		t.Fatal(err)
	}
	order, err := os.ReadFile(filepath.Join(out, "order.txt"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(order)), "\n")
	for _, line := range lines {
		file, _, _ := strings.Cut(line, " ")
		if _, err := os.Stat(filepath.Join(out, file)); err != nil {
			t.Error(err)
		}
	}
	if len(lines) != 12 || !strings.HasPrefix(lines[1], "go4wind-1.2.0-rc.1.tgz") {
		t.Errorf("the order is\n%s", order)
	}
	for _, c := range [][3]string{{"v1.2.0", t.TempDir(), "host"}, {"1.2.0", "", "host"}, {"1.2.0", out, "host"}, {"1.2.0", t.TempDir(), "amiga-68k"}} {
		if err := run(c[0], c[1], c[2]); err == nil {
			t.Errorf("%q makes packages", c)
		}
	}
	if all, _ := chosen("all"); len(all) != len(systems) {
		t.Errorf("all are %d", len(all))
	}
	if two, err := chosen("linux-x64,win32-arm64"); err != nil || !slices.Equal([]string{two[0].name(), two[1].name()}, []string{"linux-x64", "win32-arm64"}) {
		t.Errorf("%v %v", two, err)
	}
}
