package main

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestPromise fails when a name, an option or a plugin that version 1 promises to
// keep is gone or has changed. New ones are fine.
func TestPromise(t *testing.T) {
	broken, _, err := compare("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range broken {
		t.Errorf("version 1 has to keep this as it was: %s", line)
	}
}

// TestCommands fails when the program has a command that is not in the list, so that
// nobody would notice if a later version changed it.
func TestCommands(t *testing.T) {
	text, err := os.ReadFile("../../internal/cli/cli.go")
	if err != nil {
		t.Fatal(err)
	}
	_, function, _ := strings.Cut(string(text), "\nfunc Main(")
	function, _, _ = strings.Cut(function, "\nfunc ")
	found := regexp.MustCompile(`(?m)^\t+case "([^"]+)":`).FindAllStringSubmatch(function, -1)
	if len(found) == 0 {
		t.Fatal("no command found in the function Main of internal/cli")
	}
	for _, m := range found {
		if !slices.ContainsFunc(commands, func(c struct{ name, dir, function string }) bool { return c.name == "go4wind "+m[1] }) {
			t.Errorf("the command %s is missing in the list commands of tools/api/main.go", m[1])
		}
	}
}
