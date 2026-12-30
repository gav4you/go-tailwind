package upgrade

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/internal/jsread"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// loadConfig reads a config of a project with Tailwind 3.
func loadConfig(path string) (*tailwind.Obj, error) {
	module, err := tailwind4.LoadModule(tailwind4.ModuleRequest{
		Kind: tailwind4.ConfigModule, ID: "./" + filepath.Base(path), Base: filepath.Dir(path), Tailwind3: true,
	})
	return module.Config, err
}

// TestStaticPlugins runs the tests of Tailwind's upgrade tool for finding plugins in a config.
func TestStaticPlugins(t *testing.T) {
	var data struct {
		Calls []struct {
			Test, Name string
			Args       []json.RawMessage
			Result     json.RawMessage
		}
	}
	read(t, "upgrade-parts", &data)
	n, maps := 0, 0
	for _, call := range data.Calls {
		var text string
		switch call.Name {
		case "findStaticPlugins":
			n++
			unmarshal(t, call.Args[0], &text)
			plugins, ok := staticPlugins("tailwind.config.ts", text)
			got := []any{}
			for _, p := range plugins {
				got = append(got, p.recorded())
			}
			if !ok {
				got = nil
			}
			sameJSON(t, call.Test+"\n"+text, got, call.Result)
		case "extractStaticImportMap":
			maps++
			unmarshal(t, call.Args[0], &text)
			file, err := jsread.Parse("tailwind.config.ts", text)
			if err != nil {
				t.Fatal(err)
			}
			got := map[string]any{}
			for name, from := range importsOf(file) {
				export := any(from.export)
				if export == "" {
					export = nil
				}
				got[name] = map[string]any{"module": from.module, "export": export}
			}
			sameJSON(t, call.Test+"\n"+text, got, call.Result)
		}
	}
	if n == 0 || maps == 0 {
		t.Error("there are no calls")
	}
	t.Log(n, maps)
}

// recorded is the plugin as the tool has it.
func (p plugin) recorded() any {
	if p.options == nil {
		return []any{p.path, nil}
	}
	asJSON := func(value any) any {
		if value == any(tailwind.Null{}) {
			return nil
		}
		return value
	}
	options := map[string]any{}
	for _, o := range p.options {
		if list, ok := o.value.([]any); ok {
			values := make([]any, len(list))
			for i, v := range list {
				values[i] = asJSON(v)
			}
			options[o.name] = values
			continue
		}
		options[o.name] = asJSON(o.value)
	}
	return []any{p.path, options}
}

// sameJSON compares a value with one that is written as JSON.
func sameJSON(t *testing.T, what string, got any, want json.RawMessage) {
	t.Helper()
	text, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var a, z any
	unmarshal(t, text, &a)
	unmarshal(t, want, &z)
	a, z = sorted(a), sorted(z)
	if a != z {
		t.Errorf("%s\n got %s\nwant %s", what, a, z)
	}
}

func sorted(v any) string { text, _ := json.Marshal(v); return string(text) }

// recordedConfig is a config and what the tool makes of it.
type recordedConfig struct {
	Name, Text string
	Prefix     *string
	CSS        *struct {
		Sources []struct{ Base, Pattern string }
		Plugins []struct {
			Base, Path string
			Options    json.RawMessage
		}
		CSS string
	}
	Error   string
	Classes map[string]*string
}

// TestRandomConfigs compares what becomes of a config with what the tool makes of it, and
// class names in a project that has it.
func TestRandomConfigs(t *testing.T) {
	var data struct {
		Files []string
		Cases []recordedConfig
	}
	read(t, cmp.Or(os.Getenv("UPGRADE_CONFIGS"), "upgrade-configs"), &data)

	const parts = 4
	for part := range parts {
		t.Run(fmt.Sprint(part), func(t *testing.T) {
			t.Parallel()
			compareConfigs(t, data.Files, data.Cases[len(data.Cases)*part/parts:len(data.Cases)*(part+1)/parts])
		})
	}
}

func compareConfigs(t *testing.T, files []string, cases []recordedConfig) {
	base := filepath.Join(t.TempDir(), "app")
	write := func(name, text string) {
		file := filepath.Join(base, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range files {
		write(name, "flex")
	}
	write(".gitignore", "dist\n")
	write(".git/HEAD", "")
	write("plugin.js", "module.exports = require('tailwindcss/plugin')(({ addUtilities }) => addUtilities({ '.x': { color: 'red' } }))\n")

	wrong, failed, moved, classes := 0, 0, 0, 0
	for _, r := range cases {
		if wrong > 20 {
			t.Fatal("and more")
		}
		if strings.Contains(r.Text, "({ colors })") {
			continue // the tool gives such a function the palette of version 4, and this the one of version 3
		}
		problem := func(format string, args ...any) {
			wrong++
			t.Errorf("--- config\n%s\n"+format, append([]any{r.Text}, args...)...)
		}
		write(r.Name, r.Text)
		c, err := readConfig(filepath.Join(base, r.Name), base, true, loadConfig)
		if err := os.Remove(filepath.Join(base, r.Name)); err != nil {
			t.Fatal(err)
		}
		switch {
		case r.Error != "":
			if failed++; err == nil && testing.Verbose() {
				t.Logf("the tool fails with %s, and this doesn't:\n%s", r.Error, r.Text)
			}
			continue
		case err != nil:
			problem("%v", err)
			continue
		}
		if prefix := c.u.Prefix(); r.Prefix != nil && prefix != *r.Prefix || r.Prefix == nil && prefix != "" {
			problem("the prefix is %q", prefix)
		}
		switch {
		case r.CSS == nil && c.css == nil:
		case r.CSS == nil:
			problem("it stays with the tool, and this moves it")
		case c.css == nil:
			problem("it stays: %s\n--- want\n%s", c.stays, r.CSS.CSS)
		default:
			moved++
			if c.css.css != r.CSS.CSS {
				problem("--- got\n%s\n--- want\n%s", c.css.css, r.CSS.CSS)
			}
			var got, want []string
			for _, source := range c.css.sources {
				folder, _ := filepath.Rel(base, source.Base)
				got = append(got, strings.TrimPrefix(folder, ".")+": "+source.Pattern)
			}
			for _, source := range r.CSS.Sources {
				want = append(want, source.Base+": "+source.Pattern)
			}
			if !slices.Equal(got, want) {
				problem("the sources are %q, want %q", got, want)
			}
			var plugins []any
			for _, p := range c.css.plugins {
				plugins = append(plugins, p.recorded())
			}
			var wanted []any
			for _, p := range r.CSS.Plugins {
				wanted = append(wanted, []any{p.Path, p.Options})
			}
			text, _ := json.Marshal(wanted)
			sameJSON(t, r.Text, plugins, text)
		}
		for _, name := range slices.Sorted(maps.Keys(r.Classes)) {
			want := name
			if now := r.Classes[name]; now != nil {
				want = *now
			}
			classes++
			if got := c.u.Class(name); got != want {
				problem("%s\n got %s\nwant %s", name, got, want)
			}
		}
	}
	t.Logf("%d configs, %d moved, the tool fails for %d; %d class names", len(cases), moved, failed, classes)
}
