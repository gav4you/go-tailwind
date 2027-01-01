package go4wind

import (
	"cmp"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestSortWrap breaks the lists in testdata/class-order/lines.txt into lines.
// "go test ./go4wind -run TestSortWrap$ -update" writes what comes out.
func TestSortWrap(t *testing.T) {
	const file, same = "../testdata/class-order/lines.txt", "The same.\n"
	text, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	dir := folderWith(t, map[string]string{"app.css": `@import "tailwindcss";`})
	s, err := NewSorter(Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(string(text), "\n== ")
	for i, part := range parts[1:] {
		title, rest, _ := strings.Cut(part, " ==\n")
		input, want, _ := strings.Cut(rest, "---->\n")
		name, _, _ := strings.Cut(title, ":")
		name, width, _ := strings.Cut(name, ", ")
		s.Wrap, _ = strconv.Atoi(width)
		got := input
		for run := range 2 {
			before := got
			if got, err = s.Text(filepath.Join(dir, name), before); err != nil {
				t.Fatal(err)
			}
			if run > 0 && got != before {
				t.Errorf("%s: the second time it is\n%s", title, got)
			}
		}
		// The same with the line ends of Windows
		crlf := strings.NewReplacer("\n", "\r\n")
		if other, err := s.Text(filepath.Join(dir, name), crlf.Replace(input)); err != nil || other != crlf.Replace(got) {
			t.Errorf("%s: with \\r\\n it is %v\n%q", title, err, other)
		}
		if got == input {
			got = same
		}
		if got != want && !*updateEditors {
			t.Errorf("%s: got\n%s\nwant\n%s", title, got, want)
		}
		parts[i+1] = title + " ==\n" + input + "---->\n" + got
	}
	if *updateEditors {
		if err := os.WriteFile(file, []byte(strings.Join(parts, "\n== ")), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// TestSortWrapWidth counts the characters in a line.
func TestSortWrapWidth(t *testing.T) {
	const page = "\t<p title=\"é\" class=\"flex items-center p-4\">"
	const lines = "\t<p title=\"é\" class=\"\n\t\tflex items-center p-4\n\t\">"
	const css, applied = "a {\n  @apply flex items-center p-4;\n}", "a {\n  @apply\n    flex items-center p-4\n  ;\n}"
	s, err := NewSorter(Options{Dir: folderWith(t, map[string]string{"app.css": `@import "tailwindcss";`})})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, text string
		wrap       int
		want       string
	}{
		{"a.html", page, 46, page}, // 4 for the tab, and all up to the last quote
		{"a.html", page, 45, lines},
		{"a.html", page, 0, page},
		{"a.html", lines, 46, page},
		{"a.html", lines, 45, lines},
		{"a.html", lines, 0, lines},
		{"a.html", strings.Repeat("a", 2000) + page, 45, strings.Repeat("a", 2000) + page}, // nobody wrote that
		{"a.css", css, 30, css}, // up to the last name
		{"a.css", css, 29, applied},
		{"a.css", applied, 30, css},
	} {
		s.Wrap = c.wrap
		if got, err := s.Text(c.name, c.text); err != nil || got != c.want {
			t.Errorf("%s with %d: got %q, want %q, %v", c.name, c.wrap, got, c.want, err)
		}
	}
}

// TestSortWrapVariants: names go together when they have the same variants, whatever is between
// a variant and a name in the project, and without its prefix.
func TestSortWrapVariants(t *testing.T) {
	for _, c := range []struct{ name, css, config, text, want string }{
		{
			"Tailwind 3", `@tailwind utilities;`, `module.exports = { content: [], prefix: 'tw-', separator: '_' }`,
			`tw-flex tw-p-4 hover_tw-bg-[url(a_b.png)] hover_tw-flex md_hover_tw-p-4`,
			"tw-flex tw-p-4\n  hover_tw-flex hover_tw-bg-[url(a_b.png)]\n  md_hover_tw-p-4",
		},
		{
			"Tailwind 4", `@import "tailwindcss" prefix(tw);`, "",
			`tw:flex tw:p-4 tw:hover:p-4 tw:hover:flex tw:[&:hover]:p-4 tw:data-[a=b:c]:flex tw:bg-[url(a:b.png)] tw:nth-(--x):flex tw:nth-(--y):flex tw:bg-(color:--x)`,
			"tw:flex tw:bg-(color:--x)\n  tw:bg-[url(a:b.png)] tw:p-4\n  tw:hover:flex tw:hover:p-4\n  tw:data-[a=b:c]:flex\n  tw:nth-(--x):flex\n  tw:nth-(--y):flex\n  tw:[&:hover]:p-4",
		},
	} {
		files := map[string]string{"app.css": c.css}
		if c.config != "" {
			files["tailwind.config.js"] = c.config
		}
		s, err := NewSorter(Options{Dir: folderWith(t, files)})
		if err != nil {
			t.Fatal(err)
		}
		s.Wrap = 45
		got, err := s.Text("a.html", `<p class="`+c.text+`">`)
		if want := "<p class=\"\n  " + c.want + "\n\">"; err != nil || got != want {
			t.Errorf("%s: got %s, want %s, %v", c.name, got, want, err)
		}
	}
}

// TestSortWrapChanges: a change says how many lines the list takes, if that is something new.
func TestSortWrapChanges(t *testing.T) {
	const long = "flex items-center rounded-md px-4 py-2 text-sm font-medium"
	dir := folderWith(t, map[string]string{
		"app.css": `@import "tailwindcss"; [class^="grid"] { color: red }`,
		"a.html": `<p class="` + long + `">
<p class="
  flex
  p-4
">
<p class="p-4 flex">
<p class="flex p-4">
<p class="grid px-4 items-center rounded-md py-2 text-sm font-medium">
<p class="grid items-center rounded-md px-4 py-2 text-sm font-medium">
<p class="px-4 grid">
`})
	res, err := Sort(Options{Dir: dir}, SortOptions{Wrap: 50})
	if err != nil {
		t.Fatal(err)
	}
	var got strings.Builder
	for _, c := range res.Changes {
		fmt.Fprintf(&got, "%d:%d %s, %d\n", c.Line, c.Column, c.New, c.Lines)
	}
	for _, k := range res.Kept {
		fmt.Fprintf(&got, "%d:%d %s, %s\n", k.Line, k.Column, k.Names, k.Why)
	}
	// A selector goes by how the attribute starts, so grid has to stay there
	want := "1:11 " + long + `, 4
3:3 flex p-4, 1
6:11 flex p-4, 0
8:11 grid items-center rounded-md px-4 py-2 text-sm font-medium, 0
9:11 grid items-center rounded-md px-4 py-2 text-sm font-medium, of the selector [class^="grid"]
10:11 px-4 grid, of the selector [class^="grid"]
`
	if got.String() != want {
		t.Errorf("got\n%s\nwant\n%s", got.String(), want)
	}

	s, err := NewSorter(Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	s.Wrap = 50
	const start = "\t<p id=\"a\" class=\"grid "
	const templ = start + "px-4 items-center rounded-md py-2 text-sm font-medium\">"
	if got, err := s.Text("a.templ", templ); err != nil || got != start+"items-center rounded-md px-4 py-2 text-sm font-medium\">" {
		t.Errorf("got %q, %v", got, err)
	}
}

// TestSortWrapAsESLint compares with the rules enforce-consistent-line-wrapping and
// enforce-consistent-class-order of eslint-plugin-better-tailwindcss, see
// reference/tailwind4/make-line-fixtures.mjs.
func TestSortWrapAsESLint(t *testing.T) {
	f, err := os.Open(cmp.Or(os.Getenv("GO4WIND_LINES"), "../testdata/class-order/lines.json.gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var recorded struct {
		Stylesheets []string
		Files       []struct {
			Name             string
			Stylesheet, Wrap int
			Input, Output    string
		}
	}
	if err := json.NewDecoder(z).Decode(&recorded); err != nil {
		t.Fatal(err)
	}
	var sorters []*Sorter
	dir := t.TempDir()
	for i, css := range recorded.Stylesheets {
		file := filepath.Join(dir, strconv.Itoa(i)+".css")
		if err := os.WriteFile(file, []byte(css), 0o644); err != nil {
			t.Fatal(err)
		}
		s, err := NewSorter(Options{Dir: dir, Input: file})
		if err != nil {
			t.Fatal(err)
		}
		sorters = append(sorters, s)
	}
	same := 0
	for i, file := range recorded.Files {
		s := sorters[file.Stylesheet]
		s.Wrap = file.Wrap
		got, err := s.Text(filepath.Join(dir, file.Name), file.Input)
		if err != nil {
			t.Fatal(err)
		}
		if got == file.Output {
			same++
		} else {
			t.Errorf("file %d, %s with %d characters:\n%s", i, file.Name, file.Wrap, otherLines(file.Input, file.Output, got))
		}
		if again, err := s.Text(filepath.Join(dir, file.Name), got); err != nil || again != got {
			t.Errorf("file %d, %s: another text the second time, %v", i, file.Name, err)
		}
	}
	t.Log(same, "of", len(recorded.Files), "files are the same")
}
