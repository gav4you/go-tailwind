package tailwind

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/internal/culori"
)

// TestDaisyUIClasses builds with every class of daisyUI, and expects the CSS
// that Tailwind and daisyUI make (reference/make-daisyui-fixtures.cjs, which
// can also write that CSS to a directory, to see where it differs).
func TestDaisyUIClasses(t *testing.T) {
	fixtures := jsonFile(t, "../testdata/daisyui-classes.json")
	classes := strings.Fields(fixtures.lookup("classes").(string))
	for _, b := range fixtures.lookup("builds").([]any) {
		b := b.(*Obj)
		t.Run(b.lookup("name").(string), func(t *testing.T) {
			candidates := strings.Fields(b.lookup("more").(string))
			for _, before := range b.lookup("before").([]any) {
				for _, c := range classes {
					candidates = append(candidates, before.(string)+c)
				}
			}
			cfg, err := ResolveConfig(b.lookup("config").(*Obj), "daisyui")
			if err != nil {
				t.Fatal(err)
			}
			css, err := BuildWith(cfg, "@tailwind base;\n@tailwind components;\n@tailwind utilities;\n", candidates, Options{PostCSS: true})
			if err != nil {
				t.Fatal(err)
			}
			if hash := sha256.Sum256([]byte(css)); hex.EncodeToString(hash[:]) != b.lookup("sha256") {
				t.Errorf("not the CSS of daisyUI: %d bytes, want %v", len(css), b.lookup("size"))
			}
		})
	}
}

// TestDaisyUIColors reads colours in every notation of CSS, and wrong ones, and
// expects daisyUI's values for them, for text on them and for two darker ones.
func TestDaisyUIColors(t *testing.T) {
	data, err := os.ReadFile("../testdata/daisyui-colors.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases [][5]any // the values are false for what is not a colour
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, want := range cases {
		s := want[0].(string)
		got := [5]any{s, false, false, false, false}
		if color, ok := culori.Parse3(s); ok {
			derived := daisyuiDerived(NewObj("base-100", s))
			got = [5]any{s, oklchString(color.OKLCH()), derived.lookup("--bc"), derived.lookup("--b2"), derived.lookup("--b3")}
		}
		if got != want {
			t.Errorf("got  %q\nwant %q", got, want)
		}
	}
}

func TestDaisyUIWarnings(t *testing.T) {
	custom := NewObj(
		"mine", NewObj("primary", "#abc", "--rounded-btn", "1px", "extra", 1),
		"broken", NewObj("secondary", "red", "primary", "nocolour", "accent", "#12"),
		"number", NewObj("base-100", 100))
	for _, c := range []struct {
		name   string
		config *Obj
		want   []string
	}{
		{"no options", NewObj(), nil},
		{"all themes", NewObj("daisyui", NewObj("themes", true)), nil},
		{"no themes", NewObj("daisyui", NewObj("themes", false)), nil},
		{"some themes", NewObj("daisyui", NewObj("themes", []any{"light", custom, "mine", "midnight", "cupcake"})), []string{
			`daisyUI has no theme "midnight", so it is left out.`,
			`The daisyUI theme "broken" is left out: its color primary is "nocolour", which daisyUI can't read.`,
			`The daisyUI theme "number" is left out: its color base-100 is "100", which daisyUI can't read.`,
		}},
	} {
		c.config.Set("content", []any{"*.html"})
		cfg, err := ResolveConfig(c.config, "daisyui")
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if !slices.Equal(cfg.Warnings, c.want) {
			t.Errorf("%s:\ngot  %q\nwant %q", c.name, cfg.Warnings, c.want)
		}
	}
}
