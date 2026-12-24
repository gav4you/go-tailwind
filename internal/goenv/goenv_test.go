package goenv

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestCaches compares with what the go command says itself.
func TestCaches(t *testing.T) {
	dir := t.TempDir()
	in := func(name string) string { return filepath.Join(dir, name) }
	two := in("a") + string(filepath.ListSeparator) + in("b")
	file := in("env")
	if err := os.WriteFile(file, []byte("GOPATH="+two+"\nGOCACHE="+in("c")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, set := range []map[string]string{
		{},
		{"GOENV": "off"},
		{"GOPATH": two},
		{"GOPATH": two, "GOMODCACHE": in("d"), "GOCACHE": in("e")},
		{"GOENV": file},
		{"GOENV": file, "GOPATH": in("f"), "GOCACHE": in("g")},
	} {
		for _, name := range []string{"GOENV", "GOPATH", "GOMODCACHE", "GOCACHE"} {
			t.Setenv(name, set[name])
		}
		out, err := exec.Command("go", "env", "GOMODCACHE", "GOCACHE").Output()
		if err != nil {
			t.Fatal(err)
		}
		setting := Settings()
		got := ModuleCache(setting) + "\n" + BuildCache(setting)
		if want := strings.TrimSpace(strings.ReplaceAll(string(out), "\r\n", "\n")); got != want {
			t.Errorf("%v\n got %q\nwant %q", set, got, want)
		}
	}
}
