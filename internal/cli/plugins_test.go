package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/go4wind"
)

// TestWithCommand: a plugin for a Node build runs the command that wrote it, as the
// project has that.
func TestWithCommand(t *testing.T) {
	defer func() { command = "go4wind" }()
	const tool = "module a\n\ntool (\n\tgithub.com/gav4you/go4wind/cmd/go4wind\n\tgithub.com/gav4you/go4wind/go4windjs/cmd/go4windjs\n)\n"
	dir := t.TempDir()
	for file, text := range map[string]string{
		"app/go.mod":       tool,
		"app/web/a.js":     "",
		"app/other/go.mod": "module other\n",
		"it's/go.mod":      tool,
		"no/go.mod":        "module no\n",
		"web/a.js":         "",
	} {
		file = filepath.Join(dir, file)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, tt := range []struct{ command, from, file, want string }{
		{"go4wind", "no", "go4wind.cjs", "'go4wind'"},
		{"go4windjs", "no", "../web/go4wind.cjs", "'go4windjs'"},
		{"go4wind", "app", "", "['go', 'tool', 'go4wind']"}, // standard output
		{"go4wind", "app", "web/go4wind.ts", "['go', 'tool', 'go4wind']"},
		{"go4windjs", "app/web", "go4wind.ts", "['go', 'tool', 'go4windjs']"},
		{"go4wind", "web", "../app/web/go4wind.ts", "['go', 'tool', 'go4wind']"},
		{"go4wind", "app", "../web/go4wind.ts", "['go', '-C', '../app', 'tool', 'go4wind']"},
		{"go4wind", "app/web", "../../web/new/go4wind.ts", "['go', '-C', '../../app', 'tool', 'go4wind']"},
		{"go4wind", "app", "other/go4wind.ts", "['go', '-C', '..', 'tool', 'go4wind']"}, // that folder has a go.mod of its own
		{"go4wind", "it's", "../web/go4wind.ts", `['go', '-C', '../it\'s', 'tool', 'go4wind']`},
	} {
		t.Chdir(filepath.Join(dir, tt.from))
		command = tt.command
		for name, plugin := range map[string]string{"PostCSS": go4wind.PostCSSPlugin, "Vite": go4wind.VitePlugin, "webpack": go4wind.WebpackLoader, "Bun": go4wind.BunPlugin} {
			got := withCommand(plugin, tt.file)
			before, rest, _ := strings.Cut(got, "\nconst go4wind = ")
			run, after, _ := strings.Cut(rest, "\n")
			if run != tt.want || before+"\nconst go4wind = 'go4wind'\n"+after != plugin {
				t.Errorf("%s in %s writes the plugin for %s to %q: it runs %s, want %s", tt.command, tt.from, name, tt.file, run, tt.want)
			}
		}
	}
}
