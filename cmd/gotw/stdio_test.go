package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/gotw"
)

// TestNodeBuild: the command writes the plugins for Node builds and answers what
// they ask. The plugins themselves need Node:
// reference/make-postcss-plugin-fixtures.cjs, make-postcss-fixtures.mjs and
// make-vite-fixtures.mjs in reference/tailwind4 run them.
func TestNodeBuild(t *testing.T) {
	dir := t.TempDir()
	for _, plugin := range []struct{ option, file, want string }{
		{"-postcss-plugin", "gotw.cjs", gotw.PostCSSPlugin},
		{"-vite-plugin", "gotw.js", gotw.VitePlugin},
	} {
		if out, err := command(context.Background(), dir, plugin.option, "-o", plugin.file).CombinedOutput(); err != nil || len(out) > 0 {
			t.Fatalf("gotw %s: %v, printed %q", plugin.option, err, out)
		}
		if got, err := os.ReadFile(filepath.Join(dir, plugin.file)); err != nil || string(got) != plugin.want {
			t.Errorf("gotw %s: %v, wrote\n%s", plugin.option, err, got)
		}
	}

	cmd := command(context.Background(), dir, "-stdio", "-plugins", "@tailwindcss/forms")
	cmd.Stdin = strings.NewReader(`{"id":7,"css":"a{top:0}\n.b > .c{@apply form-radio}","from":"app.css","dir":"."}` + "\n")
	out, err := cmd.Output()
	if want := `{"id":7,"css":"a{top:0}\n.b > .c{`; err != nil || !strings.HasPrefix(string(out), want) || strings.Count(string(out), "\n") != 1 {
		t.Errorf("gotw -stdio: %v, answered\n%s\nwant\n%s", err, out, want)
	}
}
