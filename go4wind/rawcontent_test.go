package go4wind

import (
	"os"
	"path/filepath"
	"testing"
)

// TestRawContent: text in the config's content is scanned like the files, and
// Content and Candidates replace both. Safelisted classes always stay.
func TestRawContent(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	write("a.html", `<p class="p-1">`)
	write("b.txt", `p-4`)
	opts := Options{
		ConfigPath: write("tailwind.json", `{
			"content": ["*.html", {"raw": "<p class=\"p-2\">", "extension": "html"}],
			"safelist": ["p-3"],
			"corePlugins": ["padding"],
			"theme": {"padding": {"1": "1px", "2": "2px", "3": "3px", "4": "4px"}}
		}`),
		Dir:      dir,
		Input:    write("input.css", "@tailwind utilities;\n"),
		Pipeline: Next,
	}
	for _, c := range []struct {
		name                string
		content, candidates []string
		want                string
	}{
		{"config", nil, nil, ".p-1{padding:1px}.p-2{padding:2px}.p-3{padding:3px}"},
		{"Content", []string{"*.txt"}, nil, ".p-3{padding:3px}.p-4{padding:4px}"},
		{"Candidates", nil, []string{"p-4"}, ".p-3{padding:3px}.p-4{padding:4px}"},
		{"no Candidates", nil, []string{}, ".p-3{padding:3px}"},
	} {
		t.Run(c.name, func(t *testing.T) {
			o := opts
			o.Content, o.Candidates = c.content, c.candidates
			res, err := Build(o)
			if err != nil {
				t.Fatal(err)
			}
			if res.CSS != c.want {
				t.Errorf("got %q, want %q", res.CSS, c.want)
			}
		})
	}
}
