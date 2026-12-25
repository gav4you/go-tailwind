package go4wind

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestInputImportsAndLayers builds an input with a custom layer and two
// imports, one of which holds a layer too. The expected CSS is what the
// Tailwind CLI, postcss([postcss-import, tailwindcss]) and
// postcss([tailwindcss]) print, for Next minified by npm lightningcss.
func TestInputImportsAndLayers(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{
		"in.css": `@import "./buttons.css";
@import "./print.css" print;
@tailwind components;
@tailwind utilities;

@layer utilities {
  .center {
    text-align: center;
  }
}
`,
		"buttons.css": `@layer components {
  .btn {
    @apply px-4 font-bold;
  }
}
`,
		"print.css": ".nav { display: none }\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const minified = `@media print{.nav{display:none}}.btn{padding-left:1rem;padding-right:1rem;font-weight:700}.center{text-align:center}@media (min-width:768px){.md\:btn{padding-left:1rem;padding-right:1rem;font-weight:700}}`
	for _, tc := range []struct {
		name     string
		pipeline Pipeline
		inline   bool
		want     string
		warnings int
	}{
		{"cli", CLI, false, `@media print {
  .nav {
    display: none
  }
}

.btn {
  padding-left: 1rem;
  padding-right: 1rem;
  font-weight: 700
}

.center {
  text-align: center;
}

@media (min-width: 768px) {
  .md\:btn {
    padding-left: 1rem;
    padding-right: 1rem;
    font-weight: 700
  }
}
`, 0},
		{"next inlined", Next, true, minified, 0},
		{"next", Next, false, `@import "./buttons.css";@import "./print.css" print;.center{text-align:center}`, 2},
		{"postcss", PostCSS, false, `@import "./buttons.css";
@import "./print.css" print;
  .center {
    text-align: center;
  }
`, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := Build(Options{
				ConfigPath:    "../testdata/default-resolved-config.json",
				Input:         filepath.Join(dir, "in.css"),
				Candidates:    []string{"btn", "md:btn", "center"},
				Pipeline:      tc.pipeline,
				InlineImports: tc.inline,
			})
			if err != nil {
				t.Fatal(err)
			}
			if res.CSS != tc.want {
				t.Errorf("want\n%s\ngot\n%s", tc.want, res.CSS)
			}
			if len(res.Warnings) != tc.warnings {
				t.Errorf("want %d warnings, got %q", tc.warnings, res.Warnings)
			}
			for _, w := range res.Warnings {
				if !strings.Contains(w, "in.css:") || !strings.Contains(w, "InlineImports") {
					t.Errorf("warning %q does not say where or what to do", w)
				}
			}
		})
	}
}

// TestWrite writes a stylesheet into folders that are not there yet, and then
// leaves the file alone as long as the CSS is the same.
func TestWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "static", "css", "app.css")
	long := time.Now().Add(-time.Hour).Truncate(time.Second)
	for _, tc := range []struct {
		class  string
		writes bool
	}{{"flex", true}, {"flex", false}, {"grid", true}} {
		if err := Write(Options{Dir: t.TempDir(), Candidates: []string{tc.class}}, path); err != nil {
			t.Fatal(err)
		}
		css, err := os.ReadFile(path)
		if err != nil || !strings.Contains(string(css), "."+tc.class+" {") {
			t.Fatalf("no .%s in the file, %v", tc.class, err)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if wrote := !info.ModTime().Equal(long); wrote != tc.writes {
			t.Errorf("%s: wrote the file: %v, want %v", tc.class, wrote, tc.writes)
		}
		if err := os.Chtimes(path, long, long); err != nil {
			t.Fatal(err)
		}
	}
}
