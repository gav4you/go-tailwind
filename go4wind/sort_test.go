package go4wind

import (
	"cmp"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestSortPrettier compares with files that Prettier formatted, once without and once with its
// plugin for Tailwind, see reference/make-prettier-fixtures.mjs.
func TestSortPrettier(t *testing.T) {
	f, err := os.Open(cmp.Or(os.Getenv("GO4WIND_SORTED"), "../testdata/class-order/files.json.gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var recorded struct {
		Config, Stylesheet string
		Files              []struct {
			Version             int
			Name, Input, Output string
		}
	}
	if err := json.NewDecoder(z).Decode(&recorded); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(name, text string) string {
		file := filepath.Join(dir, name)
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return file
	}
	sorters := map[int]*Sorter{}
	for version, o := range map[int]Options{
		3: {Dir: dir, Version: 3, ConfigPath: write("tailwind.config.js", recorded.Config)},
		4: {Dir: dir, Version: 4, Input: write("main.css", recorded.Stylesheet)},
	} {
		if sorters[version], err = NewSorter(o); err != nil {
			t.Fatal(err)
		}
	}
	same := 0
	for i, file := range recorded.Files {
		got, err := sorters[file.Version].Text(filepath.Join(dir, file.Name), file.Input)
		if err != nil {
			t.Fatal(err)
		}
		if got == file.Output {
			same++
		} else {
			t.Errorf("file %d, %s with Tailwind %d:\n%s", i, file.Name, file.Version, otherLines(file.Input, file.Output, got))
		}
	}
	t.Log(same, "of", len(recorded.Files), "files are the same")
}

// otherLines shows the lines that are not as they should be.
func otherLines(input, want, got string) string {
	var out strings.Builder
	inputs, wants, gots := strings.Split(input, "\n"), strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := range min(len(wants), len(gots)) {
		if wants[i] != gots[i] {
			if len(inputs) == len(wants) {
				out.WriteString("from " + inputs[i] + "\n")
			}
			out.WriteString("got  " + gots[i] + "\nwant " + wants[i] + "\n")
		}
	}
	if len(wants) != len(gots) {
		out.WriteString("and another number of lines\n")
	}
	return out.String()
}

// sortedBy returns the text of a file with its class names in order.
func sortedBy(t *testing.T, version int, css, file, text string) string {
	t.Helper()
	dir := folderWith(t, map[string]string{"app.css": css, "tailwind.config.js": "module.exports = { content: ['*'] }", file: text})
	o := Options{Dir: dir, Version: version, Input: filepath.Join(dir, "app.css")}
	if version == 3 {
		o.ConfigPath = filepath.Join(dir, "tailwind.config.js")
	}
	s, err := NewSorter(o)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Text(filepath.Join(dir, file), text)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := s.Text(filepath.Join(dir, file), got); err != nil || again != got {
		t.Errorf("another text the second time: %s, %v", again, err)
	}
	return got
}

// loads has a stylesheet for each version of Tailwind.
var loads = map[int]string{3: "@tailwind base; @tailwind components; @tailwind utilities;", 4: `@import "tailwindcss";`}

// TestSortText has what Prettier's plugin doesn't sort: files that Prettier can't read, and
// class names in code that no option names.
func TestSortText(t *testing.T) {
	for _, c := range []struct{ name, file, before, after string }{
		{"templ", "a.templ", `<p class="p-4 flex" { attrs... }>`, `<p class="flex p-4" { attrs... }>`},
		{"an expression", "a.templ", `<p class={ "p-4 flex", templ.KV("sm:p-2 p-1", on), more }>`, `<p class={ "flex p-4", templ.KV("p-1 sm:p-2", on), more }>`},
		{"joined texts", "a.templ", `<p class={ "p-4 flex " + more + " p-4 flex " }>`, `<p class={ "flex p-4 " + more + " flex p-4 " }>`},
		{"a field", "a.templ", `@card(props{Class: "p-4 flex", Title: "The p-4 flex"})`, `@card(props{Class: "flex p-4", Title: "The p-4 flex"})`},
		{"a comment", "a.templ", `<!-- <p class="p-4 flex"> --><p class="p-4 flex">`, `<!-- <p class="p-4 flex"> --><p class="flex p-4">`},
		{"styles", "a.templ", `<style>.a { @apply p-4 flex; }</style>`, `<style>.a { @apply flex p-4; }</style>`},
		{"Go", "a.go", "var a, b = \"p-4 flex\", `p-4 flex`", "var a, b = \"flex p-4\", `flex p-4`"},
		{"HTML in Go", "a.go", "a := `<p class=\"p-4 flex ` + b + `\"><p class=\" p-4 flex \">`", "a := `<p class=\"flex p-4 ` + b + `\"><p class=\"flex p-4\">`"},
		{"a format", "a.go", `fmt.Sprintf("p-4 flex w-%d p-4 flex %s", w, b)`, `fmt.Sprintf("flex p-4 w-%d flex p-4 %s", w, b)`},
		{"a message", "a.go", `errors.New("p-4 or flex is missing")`, `errors.New("p-4 or flex is missing")`},
		{"a name and another word", "a.go", `flexClass := "flex card"`, `flexClass := "flex card"`},
		{"words of a text", "a.go", `a := "table flex"; b := "p-4 / flex"`, `a := "table flex"; b := "p-4 / flex"`},
		{"a template", "a.html", `<p class="p-4 flex {{if .On}}sm:p-2 p-1{{else}} p-4 flex {{end}} p-4 w-{{.W}} flex">`, `<p class="flex p-4 {{if .On}}p-1 sm:p-2{{else}} flex p-4 {{end}} p-4 w-{{.W}} flex">`},
		{"another one", "a.tmpl", `<p class="{{template "a"}} p-4 flex"><p class="p-4{{.A}} flex">`, `<p class="{{template "a"}} flex p-4"><p class="p-4{{.A}} flex">`},
		{"more than one line", "a.html", "<p class=\"\n  p-4  flex\n  sm:p-2\n  text-sm a\n\">", "<p class=\"\n  a flex\n  p-4\n  text-sm sm:p-2\n\">"},
		{"Windows' ends of lines", "a.html", "<p class=\"p-4\r\n  sm:p-2 flex\r\n\">", "<p class=\"flex\r\n  p-4 sm:p-2\r\n\">"},
		{"a name twice", "a.html", `<p class="p-4 flex p-4 a b a">`, `<p class="a b a flex p-4">`},
		{"a name twice in lines", "a.html", "<p class=\"p-4\n  p-4 flex\n  sm:p-2\">", "<p class=\"flex\n  p-4\n  sm:p-2\">"},
		{"nothing of Tailwind's", "a.html", `<p class="b  a a">`, `<p class="b  a a">`},
		{"no quotes", "a.html", `<p class=p-4><p class=" p-4 ">`, `<p class=p-4><p class="p-4">`},
		{"Alpine", "a.html", `<p :class="{'p-4 flex': on}" x-transition:enter="p-4 flex">`, `<p :class="{'flex p-4': on}" x-transition:enter="flex p-4">`},
		{"Svelte", "a.svelte", `<p class="p-4 flex {on ? 'p-4 flex' : 'sm:p-2 p-1'} p-4 flex" class:flex={on}>`, `<p class="flex p-4 {on ? 'flex p-4' : 'p-1 sm:p-2'} flex p-4" class:flex={on}>`},
		{"Astro", "a.astro", `<p class:list={["p-4 flex", { "sm:p-2 p-1": on }]}>`, `<p class:list={["flex p-4", { "p-1 sm:p-2": on }]}>`},
		{"Laravel and Razor", "a.html", `<p class="p-4 @if($on == 1) flex @else grid @endif"><p class="p-4 @(On ? "flex" : "grid")"><p class="p-4 flex">`, `<p class="p-4 @if($on == 1) flex @else grid @endif"><p class="p-4 @(On ? "flex" : "grid")"><p class="flex p-4">`},
		{"other delimiters in Go", "a.html", `<p class="p-4 [[if .On]] flex [[end]]"><p class="p-4 <<if .On>> flex <<end>>">`, `<p class="p-4 [[if .On]] flex [[end]]"><p class="p-4 <<if .On>> flex <<end>>">`},
		{"a space in brackets", "a.html", `<p class="p-4 w-[calc(1rem + 2px)] flex">`, `<p class="p-4 w-[calc(1rem + 2px)] flex">`},
		{"Elixir", "a.heex", `<p class={"p-4 flex #{if(@on, do: "p-2", else: "p-3")} p-4 flex"}>`, `<p class={"flex p-4 #{if(@on, do: "p-2", else: "p-3")} flex p-4"}>`},
		{"Python", "a.py", "a = b.split('<p class=\"p-4 flex')[1:] if c in d else e(d)\nf = \"p-4 flex\"", "a = b.split('<p class=\"p-4 flex')[1:] if c in d else e(d)\nf = \"flex p-4\""},
		{"PHP", "a.php", `$class = 'p-4 flex text-' . $color . ' sm:p-2 p-1'; f(['class' => ($on ? 'p-4 flex text-' : 'p-4 flex') . $color])`, `$class = 'flex p-4 text-' . $color . ' p-1 sm:p-2'; f(['class' => ($on ? 'p-4 flex text-' : 'flex p-4') . $color])`},
		{"a function", "a.js", "a(`p-4 flex ${b} sm:p-2 p-1`, 'p-4 flex')", "a(`flex p-4 ${b} p-1 sm:p-2`, 'flex p-4')"},
		{"an assignment", "a.js", `a.className="p-4 flex " + b; a.className = "p-4 flex "`, `a.className="flex p-4 " + b; a.className = "flex p-4 "`},
		{"a selector", "a.js", `a.querySelector(".p-4 .flex")`, `a.querySelector(".p-4 .flex")`},
		{"names for later", "a.jsx", `<p className="... p-4 flex">`, `<p className="flex p-4 ...">`},
		{"a stylesheet", "a.css", ".a { @apply p-4 flex\n  sm:p-2 p-1 !important }", ".a { @apply flex p-1\n  p-4 sm:p-2 !important }"},
		{"Sass", "a.scss", ".a { @apply p-4 flex #{!important}; @apply p-4 #{$a} flex; } // @apply p-4 flex;", ".a { @apply flex p-4 #{!important}; @apply p-4 #{$a} flex; } // @apply p-4 flex;"},
	} {
		for version, css := range loads {
			if c.name == "a stylesheet" && version == 3 {
				continue // p-4 and p-1 are for the same there, see TestSortApplied
			}
			t.Run(fmt.Sprint(c.name, " ", version), func(t *testing.T) {
				t.Parallel()
				if got := sortedBy(t, version, css, c.file, c.before); got != c.after {
					t.Errorf("got  %s\nwant %s", got, c.after)
				}
			})
		}
	}
}

func TestIsPiece(t *testing.T) {
	for _, word := range strings.Fields(`flex -mt-2 p-1.5! ... … w-1/2 bg-red-500/50 @container @container/main @sm:flex @max-[20rem]/a:hidden *:p-2 [&>a]:p-2
		[@media(any-hover:hover){&:hover}]:m-2 bg-(--a) before:content-['('] after:content-["]"] [&_svg:not([class*='size-'])]:size-4 before:content-[\'x\']
		event=Weekly+Click ~p-2/4 größe $reset flex, [[.Class]]`) {
		if isPiece(word) {
			t.Errorf("%s is a piece", word)
		}
	}
	for _, word := range strings.Fields(`{if { } )} ) "a", 'text-sm ' == ? - | [ ] text- sm:grid-cols- @if($on) @if($on @( @else @endif @Model.Class [[if <<if .On>> <c:if #{if(@on, h-[calc(100vh
		1rem)] bg-[url('/a b.png')] cn('flex p-4'.$c.'`) {
		if !isPiece(word) {
			t.Errorf("%s is no piece", word)
		}
	}
}

// TestSortKeeps has lists whose order matters.
func TestSortKeeps(t *testing.T) {
	for _, c := range []struct{ name, css, file, text, want string }{
		{"a selector for the start", `[class^="p-"] { color: red }`, "a.html", `<p class="p-4 flex"><p class="sm:p-4 flex">`, `1:11: p-4 flex stays as it is, because of the selector [class^="p-"]`},
		{"one in the page", ``, "a.html", `<style>[class$=b] {}</style><p class="p-4 b"><p class="p-4 flex">`, `1:39: p-4 b stays as it is, because of the selector [class$=b]`},
		{"one for a part", `[class*="p-4 f"] {} [class*=flex] {}`, "a.html", `<p class="p-4 flex"><p class="px-4 flex">`, `1:11: p-4 flex stays as it is, because of the selector [class*="p-4 f"]`},
		{"one for a word and what is behind a dash", `[class|=flex] {}`, "a.html", `<p class="p-4 flex-1"><p class="p-4 inline-flex">`, `1:11: p-4 flex-1 stays as it is, because of the selector [class|=flex]`},
		{"one for both cases", `[class^="icon-"], [class*=" icon-"] {}`, "a.html", `<p class="p-4 icon-a flex">`, ``},
		{"one for other elements", `.b[class^="p-"] {}`, "a.html", `<p class="p-4 flex"><p class="p-4 flex b">`, `1:31: p-4 flex b stays as it is, because of the selector [class^="p-"]`},
		{"one for all but some", `p:not([class$="b"]) {}`, "a.html", `<p class="p-4 flex"><p class="p-4 flex b">`, `1:31: p-4 flex b stays as it is, because of the selector [class$="b"]`},
		{"a component", ``, "a.jsx", `<Card className="p-4 flex" /><Card className="px-2 p-4 flex" />`, `1:47: px-2 p-4 flex stays as it is, because "px-2" and "p-4" are for the same, and the last one can win here`},
		{"names with a no-break space", ``, "a.jsx", "<Card className=\"content-['a\u00a0c'] content-['a\u00a0b'] flex\" />", "1:18: content-['a\u00a0c'] content-['a\u00a0b'] flex stays as it is, because \"content-['a\\u00a0c']\" and \"content-['a\\u00a0b']\" are for the same, and the last one can win here"},
		{"the same for all", ``, "a.jsx", `<Card className="overflow-hidden truncate flex" /><Card className="truncate overflow-hidden flex" />`, ``},
		{"a merging function", ``, "a.templ", `<p class={ utils.TwMerge("px-2 p-4 flex", c) } />`, `1:27: px-2 p-4 flex stays as it is, because "px-2" and "p-4" are for the same, and the last one can win here`},
		{"an element", ``, "a.jsx", `<p className="px-2 p-4 flex" />`, ``},
		{"one in a variant", ``, "a.html", `<i class="md:[.b:not([class$=hidden])~&]:p-4 [&_.b[class^='p-']]:p-2"><p class="p-4 md:hidden flex"><p class="p-4 md:hidden flex b">`, `1:111: p-4 md:hidden flex b stays as it is, because of the selector [class$=hidden]`},
		{"an element in a script", ``, "a.js", `a.className = "px-2 p-4 flex"; a.setAttribute("class", "px-2 p-4 flex"); card({ className: "px-2 p-4 flex" })`, `1:93: px-2 p-4 flex stays as it is, because "px-2" and "p-4" are for the same, and the last one can win here`},
		{"gomponents", ``, "a.go", `import . "maragu.dev/gomponents/html"; Div(Class("px-2 p-4 flex"), h.Class("px-2 p-4 flex "+c), Class("a "+Merge("px-2 p-4 flex")))`, `1:115: px-2 p-4 flex stays as it is, because "px-2" and "p-4" are for the same, and the last one can win here`},
		{"another function", ``, "a.go", `Div(Class("px-2 p-4 flex"))`, `1:12: px-2 p-4 flex stays as it is, because "px-2" and "p-4" are for the same, and the last one can win here`},
		{"code in the list", ``, "a.html", `<p class="p-4 @if($on) flex @endif b"><p class="flex p-4 @if($on) px-8 @endif">`, `1:11: p-4 @if($on) flex @endif b stays as it is, because "@if($on)" is no class name`},
		{"a space in a name", ``, "a.html", `<p class="p-4 w-[calc(1rem + 2px)] flex"><p class="flex w-[calc(1rem + 2px)] p-4">`, `1:11: p-4 w-[calc(1rem + 2px)] flex stays as it is, because "w-[calc(1rem" is no class name`},
	} {
		for version, css := range loads {
			t.Run(fmt.Sprint(c.name, " ", version), func(t *testing.T) {
				t.Parallel()
				dir := folderWith(t, map[string]string{"app.css": css + "\n" + c.css, "tailwind.config.js": "module.exports = { content: ['*.*'] }", c.file: c.text})
				o := Options{Dir: dir, Version: version, Input: filepath.Join(dir, "app.css")}
				if version == 3 {
					o.ConfigPath = filepath.Join(dir, "tailwind.config.js")
				}
				res, err := Sort(o, SortOptions{Files: []string{filepath.Join(dir, c.file)}})
				if err != nil {
					t.Fatal(err)
				}
				var got []string
				for _, k := range res.Kept {
					got = append(got, strings.TrimPrefix(k.String(), k.File+":"))
				}
				if strings.Join(got, "\n") != c.want {
					t.Errorf("got  %s\nwant %s", strings.Join(got, "\n"), c.want)
				}
				if len(res.Changes)+len(res.Kept) == 0 {
					t.Error("nothing is in another order")
				}
			})
		}
	}
}

// TestSortKeepsOwn has a class of the project that is for the same as one of Tailwind's. Prettier's
// plugin doesn't know it with Tailwind 3 and puts it first, and with Tailwind 4 it comes last.
func TestSortKeepsOwn(t *testing.T) {
	const page = `<Card className="tall h-4 flex" /><Card className="h-4 tall flex" />`
	for version, c := range map[int]struct{ css, want string }{
		3: {"@layer utilities { .tall { height: 9rem } }", `1:52: h-4 tall flex stays as it is, because "h-4" and "tall" are for the same, and the last one can win here`},
		4: {"@utility tall { height: 9rem; }", `1:18: tall h-4 flex stays as it is, because "tall" and "h-4" are for the same, and the last one can win here`},
	} {
		dir := folderWith(t, map[string]string{"app.css": loads[version] + "\n" + c.css, "a.jsx": page})
		res, err := Sort(Options{Dir: dir, Version: version, Input: filepath.Join(dir, "app.css"), Content: map[int][]string{3: {"*.jsx"}}[version]}, SortOptions{Files: []string{filepath.Join(dir, "a.jsx")}})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, k := range res.Kept {
			got = append(got, strings.TrimPrefix(k.String(), k.File+":"))
		}
		if strings.Join(got, "\n") != c.want {
			t.Errorf("Tailwind %d:\ngot  %s\nwant %s", version, strings.Join(got, "\n"), c.want)
		}
	}
}

// TestSortApplied has lists in @apply. With Tailwind 3 the last one wins of those that Tailwind
// has from one plugin.
func TestSortApplied(t *testing.T) {
	for _, c := range []struct{ before, after3, after4 string }{
		{"py-2 px-4", "px-4 py-2", ""},
		{"px-4 px-2", "px-4 px-2", "px-2 px-4"},
		{"p-4 px-2 flex", "flex p-4 px-2", ""}, // from two plugins
		{"rounded-t-lg rounded-r-sm", "rounded-t-lg rounded-r-sm", ""},
		{"rounded-tl-lg rounded-br-sm", "rounded-br-sm rounded-tl-lg", "rounded-tl-lg rounded-br-sm"},
		{"ml-1 me-2", "ml-1 me-2", "me-2 ml-1"},
		{"mr-1 me-2", "mr-1 me-2", "me-2 mr-1"},
		{"mt-1 ms-2", "ms-2 mt-1", ""},
		{"ml-1 mt-2 a", "a ml-1 mt-2", "a mt-2 ml-1"},
		{"ps-1 ml-2", "ml-2 ps-1", ""}, // two properties
		{"border-s-2 border-b-2 border-l", "border-s-2 border-b-2 border-l", "border-s-2 border-b-2 border-l"},
		{"border-b-2 border-s-2 border-l-2", "border-b-2 border-s-2 border-l-2", "border-s-2 border-b-2 border-l-2"},
		{"text-red-500 underline text-blue-500", "text-red-500 underline text-blue-500", "text-blue-500 text-red-500 underline"},
		{"hover:text-red-500 text-blue-500", "text-blue-500 hover:text-red-500", ""},
		{"md:px-4 md:px-2 flex", "md:px-4 md:px-2 flex", "flex md:px-2 md:px-4"},
	} {
		for version, css := range loads {
			want := c.after3
			if version == 4 && c.after4 != "" {
				want = c.after4
			}
			before, after := css+"\n.x { @apply "+c.before+"; }", css+"\n.x { @apply "+want+"; }"
			if got := sortedBy(t, version, css, "a.css", before); got != after {
				t.Errorf("Tailwind %d:\ngot  %s\nwant %s", version, got, after)
			}
		}
	}
}

// TestOverlap has properties of which one can take back what the other one sets, and others.
func TestOverlap(t *testing.T) {
	for _, c := range []struct {
		pairs string
		want  bool
	}{
		{"color color, --tw-shadow --tw-shadow, padding padding-left, border border-top-width, inset left, inset-inline-start left", true},
		{"border-width border-left-width, border-inline-width border-inline-start-width, border-left-width border-inline-end-width, border-block-width border-top-width", true},
		{"margin-inline margin-right, scroll-margin-block-end scroll-margin-bottom, border-start-start-radius border-top-right-radius, border-radius border-end-end-radius", true},
		{"place-content align-content, justify-items place-items, row-gap gap, border-color border-left-color", true},
		{"color background-color, --tw-shadow --tw-shadow-color, padding margin-left, border-left-width border-right-width, inset-inline-start top", false},
		{"border-inline-start-width border-inline-end-width, border-inline-width border-block-end-width, border-top-width border-inline-width", false},
		{"margin-block margin-left, border-start-start-radius border-end-end-radius, border-top-left-radius border-top-right-radius", false},
		{"justify-content align-content, justify-items place-content, row-gap column-gap, border-left-color border-left-width", false},
	} {
		for _, pair := range strings.Split(c.pairs, ", ") {
			a, b, _ := strings.Cut(pair, " ")
			if overlap(a, b) != c.want || overlap(b, a) != c.want {
				t.Errorf("%s and %s: want %v", a, b, c.want)
			}
		}
	}
}

// TestSortNotApplied has a class that no @apply can have. The other lists get sorted.
func TestSortNotApplied(t *testing.T) {
	dir := folderWith(t, map[string]string{
		"tailwind.config.js": `module.exports = { content: [], plugins: [({ addComponents, matchUtilities }) => {
			addComponents({ '.a': { '@apply b': {} }, '.b': { '@apply a': {} } })
			matchUtilities({ c: (v) => (v === '1' ? { paddingLeft: v } : { marginInlineStart: v }) }, { values: { 1: '1', 2: '2' } })
		}] }`,
		"app.css": loads[3],
		"a.css":   ".x { @apply p-4 a; }\n.x { @apply p-4 none flex; }\n.x { @apply c-2 c-1; }",
	})
	t.Chdir(dir)
	res, err := Sort(Options{Input: "app.css", ConfigPath: "tailwind.config.js"}, SortOptions{Files: []string{"a.css"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Changes) != 2 || res.Changes[0].New != "none flex p-4" || res.Changes[1].New != "c-1 c-2" {
		t.Errorf("changes %v", res.Changes)
	}
	if len(res.Kept) != 1 || res.Kept[0].Names != "p-4 a" || !strings.Contains(res.Kept[0].Why, "circular") {
		t.Errorf("kept %v", res.Kept)
	}
}

// TestSort sorts a project, and writes it.
func TestSort(t *testing.T) {
	files := map[string]string{
		"app.css":            `@import "tailwindcss"; .a { @apply p-4 flex; }`,
		"b.css":              `.a { color: red }`,
		"theme/c.css":        `.c { @apply p-4 flex; }`,
		"views/a.html":       "<p class=\"p-4 flex\">\n<p class=\"flex\">\n  é<b class=\" p-4  a flex\">",
		"views/b.go":         "package views\n",
		"views/a_templ.go":   "// Code generated by templ - DO NOT EDIT.\n\nvar class = \"p-4 flex\"",
		"README.md":          `<p class="p-4 flex">`,
		"node_modules/d.css": `.d { @apply p-4 flex; }`,
		"dist/e.css":         `/*! tailwindcss v4.3.5 | MIT License */ .p-4{padding:1px}`,
	}
	want := map[string]string{
		"app.css":      `@import "tailwindcss"; .a { @apply flex p-4; }`,
		"theme/c.css":  `.c { @apply flex p-4; }`,
		"views/a.html": "<p class=\"flex p-4\">\n<p class=\"flex\">\n  é<b class=\"a flex p-4\">",
	}
	dir := folderWith(t, files)
	t.Chdir(dir)
	res, err := Sort(Options{Input: "app.css"}, SortOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range res.Changes {
		got = append(got, fmt.Sprintf("%s:%d:%d: %s -> %s", filepath.ToSlash(c.File), c.Line, c.Column, c.Old, c.New))
	}
	slices.Sort(got)
	if want := []string{
		"app.css:1:36: p-4 flex -> flex p-4",
		"theme/c.css:1:13: p-4 flex -> flex p-4",
		"views/a.html:1:11: p-4 flex -> flex p-4",
		"views/a.html:3:15: p-4 a flex -> a flex p-4",
	}; !slices.Equal(got, want) || res.Version != 4 || res.Kept != nil {
		t.Errorf("got  %s\nwant %s\nand  %v", strings.Join(got, "\n     "), strings.Join(want, "\n     "), res.Kept)
	}
	check := func(changed map[string]string) {
		t.Helper()
		for name, text := range files {
			if b, err := os.ReadFile(name); err != nil || string(b) != cmp.Or(changed[name], text) {
				t.Errorf("%s has %s, %v", name, b, err)
			}
		}
	}
	check(nil)
	if err := res.Write(); err != nil {
		t.Fatal(err)
	}
	check(want)
	if res, err = Sort(Options{Input: "app.css"}, SortOptions{}); err != nil || res.Changes != nil {
		t.Errorf("the second time it changes %v, %v", res.Changes, err)
	}
	if err := os.WriteFile("README.md", []byte(files["README.md"]), 0o644); err != nil {
		t.Fatal(err)
	}
	if res, err = Sort(Options{Input: "app.css"}, SortOptions{Files: []string{"README.md"}}); err != nil || len(res.Changes) != 1 {
		t.Errorf("a file that is named: %v, %v", res.Changes, err)
	}
}

// TestSortStylesheets has stylesheets where Tailwind doesn't look for class names.
func TestSortStylesheets(t *testing.T) {
	for version, load := range map[int]string{3: loads[3], 4: `@import "tailwindcss" source(none);`} {
		dir := folderWith(t, map[string]string{
			"app.css": load, "theme/c.css": ".c { @apply p-4 flex; }", "b.css": ".b { color: red }", "vendor/x/d.css": ".d { @apply p-4 flex; }",
			"a.html": `<p class="p-4 flex">`,
		})
		res, err := Sort(Options{Dir: dir, Version: version, Input: filepath.Join(dir, "app.css"), Content: map[int][]string{3: {"none/*"}}[version]}, SortOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Changes) != 1 || !strings.HasSuffix(filepath.ToSlash(res.Changes[0].File), "/theme/c.css") {
			t.Errorf("Tailwind %d: sorts %v", version, res.Changes)
		}
	}
}

// TestSortLinked has files that are found under two names.
func TestSortLinked(t *testing.T) {
	dir := folderWith(t, map[string]string{"real/app.css": loads[3] + " .a { @apply p-4 flex }", "real/tailwind.config.js": "module.exports = { content: ['./*.{css,html}'] }", "real/a.html": `<p class="p-4 flex">`})
	link := filepath.Join(dir, "link")
	if err := os.Symlink(filepath.Join(dir, "real"), link); err != nil {
		t.Skip(err)
	}
	if _, err := os.Stat(link); err != nil { // Wine makes links that it can't follow
		t.Skip(err)
	}
	t.Chdir(link)
	for _, files := range [][]string{nil, {"app.css", "a.html", "app.css", filepath.Join(dir, "real", "a.html")}} {
		res, err := Sort(Options{Input: "app.css"}, SortOptions{Files: files})
		if err != nil || len(res.Changes) != 2 || len(res.Files) != 2 {
			t.Errorf("%q: got %v in %v, %v", files, res.Changes, res.Files, err)
		}
	}
}

func TestSorterNames(t *testing.T) {
	for _, o := range []Options{
		{Version: 4, Dir: folderWith(t, map[string]string{"app.css": `@import "tailwindcss"; @utility tall { height: 9rem; } @layer components { .card { margin: 0 } }`})},
		{Version: 3, Dir: folderWith(t, map[string]string{"tailwind.config.js": `module.exports = { plugins: [({ addUtilities }) => addUtilities({ '.tall': { height: '9rem' } })] }`, "app.css": loads[3]})},
		{Version: 3, Dir: folderWith(t, map[string]string{"tailwind.config.js": `module.exports = { plugins: [({ addUtilities }) => addUtilities({ '.tall': { height: '9rem' } })] }`})},
	} {
		s, err := NewSorter(o)
		if err != nil {
			t.Fatal(err)
		}
		for list, want := range map[string]string{
			"":                                   "",
			"p-4":                                "p-4",
			" p-4\n\tflex  p-4 ":                 "flex p-4",
			"sm:p-1 hover:p-2 p-4 own tall card": map[int]string{3: "own card p-4 tall hover:p-2 sm:p-1", 4: "own card tall p-4 hover:p-2 sm:p-1"}[o.Version],
			"p-4 ... b a b":                      "b a b p-4 ...",
			"p-4 {{ .Class }} flex":              "p-4 {{ .Class }} flex",
			"[color:red] flex [color:blue]":      "flex [color:blue] [color:red]",
		} {
			if got := s.List(list); got != want {
				t.Errorf("Tailwind %d: %q became %q, not %q", o.Version, list, got, want)
			}
		}
		if got := s.Names([]string{"p-4", "a b", "flex"}); !slices.Equal(got, []string{"a b", "flex", "p-4"}) {
			t.Errorf("got %q", got)
		}
	}
}

func TestSortErrors(t *testing.T) {
	dir := folderWith(t, map[string]string{
		"app.css": loads[4], "bad.css": loads[4] + "a { @apply none; }", "old.css": loads[3], "bad.config.js": "module.exports = { theme: x }", "a.html": "",
		"tailwind.config.js": "module.exports = { content: ['a.html'], plugins: [({ matchUtilities }) => matchUtilities({ bad: () => ({ color: () => 1 }) }, { values: { a: 'a' } })] }",
	})
	for _, c := range []struct {
		o    Options
		so   SortOptions
		want string
	}{
		{Options{Dir: dir, Version: 5}, SortOptions{}, "5"},
		{Options{Dir: filepath.Join(dir, "none"), Version: 4}, SortOptions{}, "none"},
		{Options{Dir: dir, Input: filepath.Join(dir, "bad.css")}, SortOptions{}, "none"},
		{Options{Dir: dir, Input: filepath.Join(dir, "none.css")}, SortOptions{}, "none.css"},
		{Options{Dir: dir, Input: filepath.Join(dir, "app.css"), Content: []string{"*"}}, SortOptions{}, "no content globs"},
		{Options{Dir: dir, Input: filepath.Join(dir, "app.css")}, SortOptions{Files: []string{"none.html"}}, "none.html"},
		{Options{Dir: dir, Input: filepath.Join(dir, "old.css"), ConfigPath: filepath.Join(dir, "bad.config.js"), Version: 3}, SortOptions{}, "bad.config.js"},
	} {
		if _, err := Sort(c.o, c.so); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: got %v, want %s", c.o, err, c.want)
		}
	}
}
