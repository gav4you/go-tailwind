package go4wind

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind4"
)

// TestExtraStylesheet: go4wind/extra.css is there for files and for texts. With @reference it
// gets through Vite's own postcss-import. A project can also have a copy of it, for editors
// and for npm's Tailwind.
func TestExtraStylesheet(t *testing.T) {
	const page = `<p class="pb-safe-or-4 md:rounded-inherit clear-icon:hidden flex pb-[env(safe-area-inset-bottom)]">`
	sheet, ok := tailwind4.PackageStylesheet("go4wind/extra.css")
	if !ok {
		t.Fatal("there is no go4wind/extra.css")
	}
	var want string
	for _, name := range []string{`@import "go4wind/extra.css"`, `@import "go4wind/extra"`, `@reference "go4wind/extra.css"`, `@import "./extra.css"`} {
		css := `@import "tailwindcss"; ` + name + `;`
		p := newProject(t, map[string]string{"app.css": css, "a.html": page})
		files := []string{"app.css"}
		if strings.Contains(name, "./") {
			files = append(files, "extra.css")
			p.write("extra.css", sheet.Content)
		}
		res, err := Build(Options{Dir: p.dir, Input: p.path("app.css"), Minify: true})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if want == "" {
			want = res.CSS
		}
		for _, part := range []string{
			`.pb-safe-or-4{padding-bottom:max(env(safe-area-inset-bottom), calc(var(--spacing) * 4))}`,
			`.md\:rounded-inherit{border-radius:inherit}`,
			`.clear-icon\:hidden::-webkit-search-cancel-button{display:none}`,
		} {
			if !strings.Contains(res.CSS, part) {
				t.Errorf("%s: %s is not in\n%s", name, part, res.CSS)
			}
		}
		if res.CSS != want || len(res.Warnings) > 0 {
			t.Errorf("%s: warnings %q, CSS\n%s\nwant\n%s", name, res.Warnings, res.CSS, want)
		}
		var inputs []string
		for _, path := range res.Inputs {
			inputs = append(inputs, filepath.Base(path))
		}
		if slices.Sort(inputs); !slices.Equal(inputs, files) {
			t.Errorf("%s: it is made of %q, want %q", name, inputs, files)
		}
		text, err := BuildText(TextOptions{CSS: css, FS: os.DirFS(p.dir), Content: []string{page}, Minify: true})
		if err != nil || text.CSS != want {
			t.Errorf("%s: error %v, CSS from texts\n%s\nwant\n%s", name, err, text.CSS, want)
		}
	}
}

// TestExtraInBrowser: Chrome understands all classes of go4wind/extra.css but those that
// only iPhones have. It runs only when CHROME names a browser, which has to be version 148
// or later.
func TestExtraInBrowser(t *testing.T) {
	if os.Getenv("CHROME") == "" {
		t.Skip("there is no browser in CHROME")
	}
	load := tailwind4.Options{Base: t.TempDir(), LoadStylesheet: tailwind4.LoadFile}
	tailwinds, err := tailwind4.Compile(`@import "tailwindcss";`, load)
	if err != nil {
		t.Fatal(err)
	}
	all, err := tailwind4.Compile(`@import "tailwindcss"; @import "go4wind/extra.css";`, load)
	if err != nil {
		t.Fatal(err)
	}
	var classes []string
	for _, class := range all.ClassList() {
		if !tailwinds.HasClass(class) {
			classes = append(classes, class)
		}
	}
	for _, variant := range all.Variants() {
		if !slices.Contains(tailwinds.Variants(), variant) {
			classes = append(classes, variant+":p-1")
		}
	}
	css, err := all.Build(classes)
	if err != nil {
		t.Fatal(err)
	}
	answers := question{CSS: css, Width: 800, Look: "unknown", Groups: [][]string{{`<p class="` + strings.Join(classes, " ") + `"></p>`}}}.ask(t)
	if got, want := answers[0][0], "touch-callout-default touch-callout-none"; got != want {
		t.Errorf("of %d classes the browser doesn't understand\n%s\nwant\n%s", len(classes), got, want)
	}
}
