package tailwind

import (
	"os"
	"path/filepath"
	"testing"
)

// configFixtures calls f for every project in testdata/config
// (reference/make-config-fixtures.cjs) with its directory and config file.
func configFixtures(t *testing.T, f func(t *testing.T, dir, file string)) {
	t.Helper()
	entries, err := os.ReadDir("../testdata/config")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join("../testdata/config", e.Name())
		files, _ := filepath.Glob(dir + "/tailwind.config.*")
		more, _ := filepath.Glob(dir + "/config/tailwind.config.*")
		if files = append(files, more...); len(files) != 1 {
			t.Fatalf("%s has %d config files", dir, len(files))
		}
		t.Run(e.Name(), func(t *testing.T) { f(t, dir, files[0]) })
	}
}

// TestConfigFiles reads config files as projects write them and expects what
// Tailwind's own loader and resolveConfig make of them.
func TestConfigFiles(t *testing.T) {
	defaults := jsonFile(t, "../testdata/default-resolved-config.json").M["theme"].(*Obj)
	configFixtures(t, func(t *testing.T, dir, file string) {
		cfg, err := LoadConfigFile(file, nil)
		if err != nil {
			t.Fatal(err)
		}
		want := jsonFile(t, filepath.Join(dir, "expected.json"))
		if got, want := toJSON(t, cfg.Theme.Keys), toJSON(t, want.M["sections"]); got != want {
			t.Errorf("theme sections\ngot  %s\nwant %s", got, want)
		}
		differs := want.M["theme"].(*Obj)
		for k, v := range cfg.Theme.All() {
			w, ok := differs.Get(k)
			if !ok {
				w, _ = defaults.Get(k)
			}
			if got, want := toJSON(t, v), toJSON(t, w); got != want {
				i := 0
				for i < min(len(got), len(want)) && got[i] == want[i] {
					i++
				}
				i = max(0, i-60)
				t.Errorf("theme.%s from byte %d\ngot  %.200s\nwant %.200s", k, i, got[min(i, len(got)):], want[min(i, len(want)):])
			}
		}
	})
}
