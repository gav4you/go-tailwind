package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/gotw"
)

// TestNodeBuild: the command writes the plugins for Node builds and answers what
// they ask. The plugins themselves need Node:
// reference/make-postcss-plugin-fixtures.cjs, and make-postcss-fixtures.mjs,
// make-vite-fixtures.mjs and make-webpack-fixtures.mjs in reference/tailwind4 run them.
func TestNodeBuild(t *testing.T) {
	dir := t.TempDir()
	for _, plugin := range []struct{ option, file, want string }{
		{"-postcss-plugin", "gotw.cjs", gotw.PostCSSPlugin},
		{"-vite-plugin", "gotw.js", gotw.VitePlugin},
		{"-webpack-loader", "gotw-loader.cjs", gotw.WebpackLoader},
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

// TestNodeBuildFolder: the paths in a config start in the folder where Node runs, also
// when the program was started in another one, as `go -C tools tool gotw` does.
func TestNodeBuildFolder(t *testing.T) {
	dir := t.TempDir()
	save(t, filepath.Join(dir, "web", "tailwind.config.js"), `const fs = require('fs'), path = require('path')
module.exports = {
  content: [path.resolve('pages/*.html')],
  theme: { colors: JSON.parse(fs.readFileSync('colors.json', 'utf8')) },
}`)
	save(t, filepath.Join(dir, "colors.json"), `{ "brand": "tomato" }`)
	save(t, filepath.Join(dir, "pages", "home.html"), `<p class="fill-brand">`)
	request, err := json.Marshal(map[string]any{"id": 1, "css": "@tailwind utilities", "from": filepath.Join(dir, "app.css"), "dir": filepath.Join(dir, "web"), "cwd": dir})
	if err != nil {
		t.Fatal(err)
	}
	cmd := command(context.Background(), t.TempDir(), "-stdio")
	cmd.Stdin = bytes.NewReader(append(request, '\n'))
	out, err := cmd.Output()
	if want := `{"id":1,"css":".fill-brand {\n    fill: tomato\n}"`; err != nil || !strings.HasPrefix(string(out), want) {
		t.Errorf("gotw -stdio: %v, answered\n%s\nwant\n%s", err, out, want)
	}
}
