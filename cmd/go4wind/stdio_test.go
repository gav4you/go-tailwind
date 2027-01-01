package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gav4you/go4wind/go4wind"
)

// TestNodeBuild: the command writes the plugins for Node builds and answers what
// they ask. The plugins themselves need Node:
// reference/make-postcss-plugin-fixtures.cjs, and make-postcss-fixtures.mjs,
// make-vite-fixtures.mjs, make-webpack-fixtures.mjs and make-bun-fixtures.mjs in
// reference/tailwind4 run them.
func TestNodeBuild(t *testing.T) {
	dir := t.TempDir()
	for _, plugin := range []struct{ option, file, want string }{
		{"-postcss-plugin", "go4wind.cjs", go4wind.PostCSSPlugin},
		{"-vite-plugin", "go4wind.js", go4wind.VitePlugin},
		{"-webpack-loader", "go4wind-loader.cjs", go4wind.WebpackLoader},
		{"-bun-plugin", "go4wind-tailwind.js", go4wind.BunPlugin},
	} {
		if out, err := command(context.Background(), dir, plugin.option, "-o", plugin.file).CombinedOutput(); err != nil || len(out) > 0 {
			t.Fatalf("go4wind %s: %v, printed %q", plugin.option, err, out)
		}
		if got, err := os.ReadFile(filepath.Join(dir, plugin.file)); err != nil || string(got) != plugin.want {
			t.Errorf("go4wind %s: %v, wrote\n%s", plugin.option, err, got)
		}
	}

	cmd := command(context.Background(), dir, "-stdio", "-plugins", "@tailwindcss/forms")
	cmd.Stdin = strings.NewReader(`{"id":7,"css":"a{top:0}\n.b > .c{@apply form-radio}","from":"app.css","dir":"."}` + "\n")
	out, err := cmd.Output()
	if want := `{"id":7,"css":"a{top:0}\n.b > .c{`; err != nil || !strings.HasPrefix(string(out), want) || strings.Count(string(out), "\n") != 1 {
		t.Errorf("go4wind -stdio: %v, answered\n%s\nwant\n%s", err, out, want)
	}
}

// TestNodeBuildFolder: the paths in a config start in the folder where Node runs, also
// when the program was started in another one, as `go -C tools tool go4wind` does.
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
		t.Errorf("go4wind -stdio: %v, answered\n%s\nwant\n%s", err, out, want)
	}
}

// TestNodeBuildAtOnce: Node and the command never wait for each other, although a pipe
// between them holds only a part of one of these stylesheets.
func TestNodeBuildAtOnce(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("needs Node")
	}
	dir := t.TempDir()
	save(t, filepath.Join(dir, "build.cjs"), go4wind.PostCSSPlugin+`
const css = Array.from({ length: 10000 }, (_, i) => '.a' + i + ' { top: 0 }\n').join('')
const request = (i) => ({ css, from: __dirname + '/' + i + '.css', dir: __dirname })
Promise.all(Array.from({ length: 40 }, (_, i) => ask(process.argv[2], request(i)))).then((answers) => {
  console.log(answers.filter((a) => a.css === css).length)
})
`)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, "build.cjs", os.Args[0])
	cmd.Dir, cmd.Env = dir, append(os.Environ(), "GO4WIND_TEST_MAIN=1")
	if out, err := cmd.CombinedOutput(); err != nil || string(out) != "40\n" {
		t.Errorf("%v, printed %s", err, out)
	}
}
