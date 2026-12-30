package go4wind

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestComponentDocs takes the part of docs/go.md about the sizes and colors of a component at its
// word: the code compiles, and the build, the check and sorting know the classes in it.
func TestComponentDocs(t *testing.T) {
	b, err := os.ReadFile("../docs/go.md")
	if err != nil {
		t.Fatal(err)
	}
	example, err := os.ReadFile("../go4windhttp/example_sizes_test.go")
	if err != nil {
		t.Fatal(err)
	}
	t.Parallel()
	lines := strings.NewReplacer("\r\n", "\n")
	_, docs, _ := strings.Cut(lines.Replace(string(b)), "\n## Sizes and colors of a component\n")
	docs, _, _ = strings.Cut(docs, "\n## ")
	blocks := regexp.MustCompile("(?s)```(templ|go)\n(.*?)```").FindAllStringSubmatch(docs, -1)
	if len(blocks) != 4 {
		t.Fatalf("%d examples, want 4", len(blocks))
	}
	code := map[string]string{}
	for _, m := range blocks {
		code[m[1]] += "\n" + m[2]
	}
	component, method := "package ui\n"+code["templ"], "package ui\n"+code["go"]

	// The example that go test runs has the same code, up to the component in templ
	table, _, _ := strings.Cut(blocks[0][2], "\ntempl ")
	for _, part := range []string{table, code["go"]} {
		if !strings.Contains(lines.Replace(string(example)), part) {
			t.Errorf("go4windhttp/example_sizes_test.go doesn't have\n%s", part)
		}
	}

	if err := compiles(component + code["go"]); err != nil {
		t.Error(err)
	}
	if err := compiles(strings.Replace(component, "Size: Large", "Size: Lage", 1) + code["go"]); err == nil || !strings.Contains(err.Error(), "undefined: Lage") {
		t.Errorf("a size that doesn't exist: %v", err)
	}

	o := writeProject(t, "\n-- go.mod --\nmodule example.com/shop\n-- app.css --\n@import \"tailwindcss\";\n-- ui/button.templ --\n"+component+"\n-- ui/look.go --\n"+method)
	o.Input, o.ConfigPath, o.Content = filepath.Join(o.Dir, "app.css"), "", nil
	want(t, problems(t, o, CheckOptions{}), "")
	res, err := Build(o)
	if err != nil {
		t.Fatal(err)
	}
	listRe := regexp.MustCompile(`"([^"]+)"`)
	for _, m := range listRe.FindAllStringSubmatch(component, -1) {
		for _, name := range strings.Fields(m[1]) {
			if !strings.Contains(res.CSS, "."+strings.ReplaceAll(name, ":", `\:`)) {
				t.Errorf("the stylesheet lacks %s", name)
			}
		}
	}

	// All lists the wrong way round
	rewrite := func(change func(list string) string) (count int) {
		write := func(name, text string) {
			text = listRe.ReplaceAllStringFunc(text, func(list string) string {
				count++
				return `"` + change(strings.Trim(list, `"`)) + `"`
			})
			addFiles(t, o.Dir, "\n-- ui/"+name+" --\n"+text)
		}
		write("button.templ", component)
		write("look.go", method)
		return count
	}
	rewrite(func(list string) string {
		names := strings.Fields(list)
		slices.Reverse(names)
		return strings.Join(names, " ")
	})
	sorted, err := Sort(o, SortOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := sorted.Write(); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"button.templ": component, "look.go": method} {
		if got, err := os.ReadFile(filepath.Join(o.Dir, "ui", name)); err != nil || strings.TrimSpace(string(got)) != strings.TrimSpace(text) {
			t.Errorf("sorted: %v\n%s", err, got)
		}
	}

	// A wrong class in each place, and no right one that could give it away
	count := rewrite(func(string) string { return "text-smm" })
	if got := strings.Count(problems(t, o, CheckOptions{}), `unknown class "text-smm"; did you mean "text-sm"?`); got != count {
		t.Errorf("%d of %d misspelled classes", got, count)
	}
}

// compiles checks the Go code in a templ file, with the classes and the components that it uses.
func compiles(src string) error {
	src = regexp.MustCompile(`(?ms)^templ (\w+\([^\n]*\)) \{\n(.*?)^\}`).ReplaceAllStringFunc(src, func(component string) string {
		head, body, _ := strings.Cut(strings.TrimPrefix(component, "templ"), "\n")
		uses := regexp.MustCompile(`(?m)class=\{ (.*) \}>|@(.*) \{$`).ReplaceAllString(body, "$0\n\x00_ = []string{$1}; $2\n")
		var out strings.Builder
		for _, line := range strings.Split(uses, "\n") {
			if used, ok := strings.CutPrefix(line, "\x00"); ok {
				out.WriteString(used + "\n")
			}
		}
		return "func " + head + "\n" + out.String() + "}"
	})
	set := token.NewFileSet()
	file, err := parser.ParseFile(set, "ui.go", src+"\nvar styles interface{ Merge(classes ...string) string }\n", 0)
	if err != nil {
		return err
	}
	_, err = new(types.Config).Check("ui", set, []*ast.File{file}, nil)
	return err
}
