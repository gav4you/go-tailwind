package tailwind

import (
	"encoding/json"
	"os"
	"testing"
)

func toJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func jsonFile(t *testing.T, path string) *Obj {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	v, err := ParseJSON(b)
	if err != nil {
		t.Fatal(err)
	}
	return v.(*Obj)
}

// TestResolveDefault resolves an empty config and expects the theme
// Tailwind's resolveConfig returns, keys in the same order.
func TestResolveDefault(t *testing.T) {
	cfg, err := ResolveConfig(NewObj())
	if err != nil {
		t.Fatal(err)
	}
	want := jsonFile(t, "../testdata/default-resolved-config.json").values["theme"]
	if got, want := toJSON(t, cfg.Theme), toJSON(t, want); got != want {
		t.Fatalf("theme differs\ngot  %.2000s\nwant %.2000s", got, want)
	}
}

// TestResolveResolved resolves configs that are resolved already (JSON
// exports of real Tailwind) and expects them unchanged.
func TestResolveResolved(t *testing.T) {
	for _, f := range []string{"default", "postiz"} {
		o := jsonFile(t, "../testdata/"+f+"-resolved-config.json")
		cfg, err := ResolveConfig(o)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := toJSON(t, cfg.Theme), toJSON(t, o.values["theme"]); got != want {
			t.Errorf("%s: theme changed\ngot  %.2000s\nwant %.2000s", f, got, want)
		}
	}
}
