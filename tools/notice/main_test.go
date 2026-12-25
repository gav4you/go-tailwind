package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestNotice fails when CREDITS.md or licenses/ has changed since NOTICE was made,
// and when one of them has a project that the other lacks.
func TestNotice(t *testing.T) {
	want, err := notice("../..")
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile("../../NOTICE")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Error("NOTICE is out of date, this makes it again: go run ./tools/notice")
	}
}

// TestServeOnly checks what NOTICE and the README say: an app that only serves the
// finished stylesheet has none of the ported code in it.
func TestServeOnly(t *testing.T) {
	const module = "github.com/gav4you/go4wind/"
	out, err := exec.Command("go", "list", "-deps", module+"go4windhttp").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, pkg := range strings.Fields(string(out)) {
		if strings.HasPrefix(pkg, module) && pkg != module+"go4windhttp" {
			t.Errorf("go4windhttp imports %s", pkg)
		}
	}
}
