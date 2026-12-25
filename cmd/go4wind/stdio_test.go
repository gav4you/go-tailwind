package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/go4wind"
)

// TestNodeBuild: the command writes the PostCSS plugin and answers what the
// plugin asks. The plugin itself needs Node:
// reference/make-postcss-plugin-fixtures.cjs runs it.
func TestNodeBuild(t *testing.T) {
	dir := t.TempDir()
	if out, err := command(context.Background(), dir, "-postcss-plugin", "-o", "go4wind.cjs").CombinedOutput(); err != nil || len(out) > 0 {
		t.Fatalf("go4wind -postcss-plugin: %v, printed %q", err, out)
	}
	if plugin, err := os.ReadFile(filepath.Join(dir, "go4wind.cjs")); err != nil || string(plugin) != go4wind.PostCSSPlugin {
		t.Errorf("go4wind.cjs: %v, content\n%s", err, plugin)
	}

	cmd := command(context.Background(), dir, "-stdio", "-plugins", "@tailwindcss/forms")
	cmd.Stdin = strings.NewReader(`{"id":7,"css":"a{top:0}\n.b > .c{@apply form-radio}","from":"app.css","dir":"."}` + "\n")
	out, err := cmd.Output()
	if want := `{"id":7,"css":"a{top:0}\n.b > .c{`; err != nil || !strings.HasPrefix(string(out), want) || strings.Count(string(out), "\n") != 1 {
		t.Errorf("go4wind -stdio: %v, answered\n%s\nwant\n%s", err, out, want)
	}
}
