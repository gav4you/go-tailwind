package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestMain is the command itself when TestCommands runs this program.
func TestMain(m *testing.M) {
	if os.Getenv("GOTWJS_TEST_MAIN") != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

// TestCommands: the commands that gotw has too work without options.
func TestCommands(t *testing.T) {
	for _, tt := range []struct{ command, want string }{
		{"check", "\ngotwjs: 0 problems in 1 file\n"},
		{"init", "\n    gotwjs -i input.css -o static/app.css\n"},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(dir+"/index.html", []byte(`<p class="p-1">`), 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(os.Args[0], tt.command)
		cmd.Dir, cmd.Env = dir, append(os.Environ(), "GOTWJS_TEST_MAIN=1")
		if out, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(out), tt.want) {
			t.Errorf("gotwjs %s: %v\n%s", tt.command, err, out)
		}
	}
}
