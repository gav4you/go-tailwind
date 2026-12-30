package tailwind4

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// canonicalizeCall is a list of class names, and what Tailwind makes of it.
type canonicalizeCall struct {
	Classes, Result             []string
	Rem                         float64
	Collapse, LogicalToPhysical bool
}

func (c *canonicalizeCall) options() CanonicalizeOptions {
	return CanonicalizeOptions{Rem: c.Rem, Collapse: c.Collapse, LogicalToPhysical: c.LogicalToPhysical}
}

// TestCanonicalizeUpstream runs Tailwind's own tests.
func TestCanonicalizeUpstream(t *testing.T) {
	var data struct {
		Texts   []string
		Records []struct {
			Test, CSS string
			Sheets    map[string]int
			Modules   map[string]string
			Calls     []canonicalizeCall
		}
	}
	readRecorded(t, "../testdata/tailwind4/canonicalize-upstream.json.gz", &data)
	for _, record := range data.Records {
		t.Run(record.Test, func(t *testing.T) {
			t.Parallel()
			compiler, err := func() (c *Compiler, err error) {
				defer catch(&err)
				load := loaders{budget: newBudget(0), unclosed: new([]*Place)}
				load.stylesheet = func(id, _ string) (Stylesheet, error) {
					return Stylesheet{Content: data.Texts[record.Sheets[id]]}, nil
				}
				load.module = func(r ModuleRequest) (Module, error) {
					r.ReadFile = func(path string) ([]byte, error) {
						if filepath.Base(path) == "module.js" {
							return []byte(record.Modules[r.ID]), nil
						}
						return nil, fs.ErrNotExist
					}
					return readModule("module.js", r)
				}
				c = compile(fixes{}.parseCSS(record.CSS), "", load, atPropertyPolyfill|colorMixPolyfill)
				return c, c.mistakes.first
			}()
			if err != nil {
				t.Fatal(err)
			}
			canonicalizers := map[CanonicalizeOptions]*Canonicalizer{}
			for _, call := range record.Calls {
				z := canonicalizers[call.options()]
				if z == nil {
					z = compiler.Canonicalizer(call.options())
					canonicalizers[call.options()] = z
				}
				if got := z.Classes(call.Classes); !slices.Equal(got, call.Result) {
					t.Errorf("%s\n got %s\nwant %s", strings.Join(call.Classes, " "), strings.Join(got, " "), strings.Join(call.Result, " "))
				}
			}
		})
	}
}

// canonicalLists are lists of class names, what Tailwind makes of them, and that in the order
// in which its command writes them.
type canonicalLists struct {
	CSS     string
	Options struct {
		Rem                         float64
		Collapse, LogicalToPhysical bool
	}
	Classes, Results, Sorted []string
}

// check compares them. The stylesheet is an argument, since it can ask for more than Tailwind
// was given.
func (r *canonicalLists) check(t *testing.T, css string) {
	compiler, err := Compile(css, Options{LoadModule: LoadModule})
	if err != nil {
		t.Fatal(err)
	}
	z := compiler.Canonicalizer(CanonicalizeOptions(r.Options))
	for i, classes := range r.Classes {
		names := strings.Fields(classes)
		if got := z.Classes(names); strings.Join(got, " ") != r.Results[i] {
			t.Errorf("%s\n got %s\nwant %s", classes, strings.Join(got, " "), r.Results[i])
		}
		if got := z.List(classes); got != r.Sorted[i] {
			t.Errorf("%s in order\n got %s\nwant %s", classes, got, r.Sorted[i])
		}
		for _, name := range names {
			if got, want := z.Canonical(name), z.Classes([]string{name}); len(want) != 1 || got != want[0] {
				t.Errorf("%s alone is %s, and as a list %s", name, got, want)
			}
		}
	}
}

// TestCanonicalize compares random lists of class names with Tailwind.
func TestCanonicalize(t *testing.T) {
	var data struct{ Records []canonicalLists }
	file := "canonicalize.json.gz"
	if name := os.Getenv("GO4WIND_CANONICALIZE"); name != "" {
		file = name
	}
	readRecorded(t, "../testdata/tailwind4/"+file, &data)
	for i, record := range data.Records {
		t.Run(fmt.Sprint("stylesheet ", i+1), func(t *testing.T) {
			t.Parallel()
			record.check(t, asked(record.CSS))
		})
	}
}

// TestCanonicalizeBetter has what is different from Tailwind on purpose. NOTES.md has the
// reasons.
func TestCanonicalizeBetter(t *testing.T) {
	compiler, err := Compile(`@import "tailwindcss";`, Options{})
	if err != nil {
		t.Fatal(err)
	}
	z := compiler.Canonicalizer(CanonicalizeOptions{Collapse: true, LogicalToPhysical: true})
	for _, c := range []struct{ classes, want, tailwind string }{
		// Tailwind does this only when it has read other names before
		{"overflow-x-auto overflow-y-auto", "overflow-auto", "overflow-x-auto overflow-y-auto"},
		// It isn't in-[&], which looks for an element around this one
		{"[&_&]:flex", "[&_&]:flex", "in-[&]:flex"},
		// Tailwind writes this name in another way in one place
		{"[&:nth-last-of-type(2)]:flex", "nth-last-of-type-2:flex", "[&:nth-last-of-type(2)]:flex"},
		// aria-[…] adds the aria- by itself
		{`[&[aria-foo~="true"]]:flex`, `aria-[foo~="true"]:flex`, `aria-[aria-foo~="true"]:flex`},
		// The result is the same in any order
		{"gap-2 gap-x-[2px] gap-y-[2px]", "gap-[2px]", "gap-2 gap-[2px]"},
		{"gap-y-[2px] gap-x-[2px] gap-2", "gap-[2px]", "gap-[2px]"},
		// Tailwind stops with an error
		{"bg-[theme()] p-1", "bg-[theme()] p-1", ""},
	} {
		for range 2 { // the second time it knows them
			if got := strings.Join(z.Classes(strings.Fields(c.classes)), " "); got != c.want {
				t.Errorf("%s: got %s, want %s", c.classes, got, c.want)
			}
		}
	}
}

// TestCanonicalizeChildren has variants for what is in an element. The answers are those of
// Tailwind 4.3.5.
func TestCanonicalizeChildren(t *testing.T) {
	compiler, err := Compile(`@import "tailwindcss";`, Options{})
	if err != nil {
		t.Fatal(err)
	}
	z := compiler.Canonicalizer(CanonicalizeOptions{})
	for class, want := range map[string]string{
		"[&>:first-child]:flex":       "*:first:flex",
		"[&_:first-child]:flex":       "**:first:flex",
		"[&>:disabled]:flex":          "*:disabled:flex",
		"[&_:disabled]:flex":          "**:disabled:flex",
		"[&>:hover]:flex":             "*:[:hover]:flex",
		"[&>:nth-child(2)]:flex":      "[&>:nth-child(2)]:flex",
		"[&>:not(:first-child)]:flex": "[&>:not(:first-child)]:flex",
	} {
		if got := z.Canonical(class); got != want {
			t.Errorf("%s: got %s, want %s", class, got, want)
		}
	}
}

// TestSmallTexts: the steps for the parts of a class name, with what is too short, not
// closed or closed too often.
func TestSmallTexts(t *testing.T) {
	for in, want := range map[string]string{
		`[\61)`: "[a)", `[)\61`: "[)a", `[)\61_`: "[)a", `[)\61 b`: "[)ab", `bg-[\61)]`: "bg-[a)]", `[a(b)\61_c]`: `[a(b)\61_c]`, `[)a\_b]`: `[)a\_b]`, `[)\_\61]`: `[)\_a]`,
	} {
		if got := normalizeEscapes(in); got != want {
			t.Errorf("escapes of %q: %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		`'' `: `''`, `'' (`: `''(`, `'' )`: `'')`, `' ' `: `' '`, `"a"  "b"`: `"a" "b"`, `"a b"  and (c)`: `"a b" and(c)`, `( "a" )`: `("a")`,
	} {
		for _, canHaveSelectors := range []bool{false, true} {
			if got := trimParams(in, canHaveSelectors); got != want {
				t.Errorf("params %q: %q, want %q", in, got, want)
			}
		}
	}
	for in, want := range map[string]string{`"`: `"`, `""`: "", `"a"`: "a", `'a'`: "a", `'a"`: `'a"`, `sp\69n`: "spin"} {
		if got := keyframesName(in); got != want {
			t.Errorf("animation %q: %q, want %q", in, got, want)
		}
	}
}

// With many class names for the same properties it can't try all combinations of them.
func TestCanonicalizeMany(t *testing.T) {
	css, names := `@import "tailwindcss";`, []string{"mt-1", "mb-1", "p-1"}
	for i := range 20 {
		css += fmt.Sprintf(" @utility space%d { margin-top: 4px; margin-bottom: %dpx; }", i, i)
		names = append(names, fmt.Sprint("space", i))
	}
	compiler, err := Compile(css, Options{})
	if err != nil {
		t.Fatal(err)
	}
	z := compiler.Canonicalizer(CanonicalizeOptions{Collapse: true, LogicalToPhysical: true})
	got := z.Classes(names)
	if !z.LooksSame(names, got) || len(got) > 5 {
		t.Errorf("%s is %s", names, got)
	}
}

// A list can have all the names that a script uses. Then most of them hide each other, and it
// has to be right without trying what Tailwind tries.
func TestCanonicalizeLong(t *testing.T) {
	compiler, err := Compile(`@import "tailwindcss";`, Options{})
	if err != nil {
		t.Fatal(err)
	}
	z := compiler.Canonicalizer(CanonicalizeOptions{Collapse: true, LogicalToPhysical: true})
	var all []string
	for color := range strings.FieldsSeq("red orange amber yellow lime green emerald teal cyan sky blue indigo violet purple fuchsia pink rose slate gray zinc neutral stone") {
		for shade := range strings.FieldsSeq("50 100 200 300 400 500 600 700 800 900 950") {
			for name := range strings.FieldsSeq("bg text border hover:bg") {
				all = append(all, name+"-"+color+"-"+shade)
			}
		}
	}
	for n := range 1000 {
		all = append(all, fmt.Sprint("p-", n))
	}
	for _, c := range []struct{ classes, want string }{
		{strings.Join(all, " "), "bg-zinc-950 text-zinc-950 border-zinc-950 p-999 hover:bg-zinc-950"},
		// p-3 px-3 is p-3, but then px-3 would no longer hide a part of p-8
		{"p-1 p-2 p-3 p-4 p-5 p-6 p-7 p-8 px-1 px-2 px-3 px-4 px-5", "p-8 px-5"},
		{"p-1 p-2 p-3 p-4 p-5 p-6 p-7 p-8 px-1 px-2 px-3 px-4 px-5 py-5", "p-5"},
		// p-9 pb-9 is p-9, but then py-8 would hide it
		{"px-12 py-1 px-2 p-7 p-8 px-1 px-8 px-6 p-6 py-2 pt-8 pb-9 p-1 py-8 p-9", "px-12 pt-8 pb-9 py-8 p-9"},
	} {
		names := strings.Fields(c.classes)
		got := z.Classes(names)
		if strings.Join(got, " ") != c.want {
			t.Errorf("%d names that end with %s: got %s, want %s", len(names), names[len(names)-1], strings.Join(got, " "), c.want)
		}
		if !z.LooksSame(names, got) {
			t.Errorf("%s don't look like the %d names that end with %s", got, len(names), names[len(names)-1])
		}
	}
}

func TestLooksSame(t *testing.T) {
	compiler, err := Compile(`@import "tailwindcss" prefix(tw);`, Options{})
	if err != nil {
		t.Fatal(err)
	}
	z := compiler.Canonicalizer(CanonicalizeOptions{Collapse: true, LogicalToPhysical: true})
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"mt-2 mb-2", "my-2", true},
		{"mt-2 mb-2 my-4", "my-2", true}, // my-4 comes before them in the stylesheet
		{"mt-2 mb-2 my-4", "my-4", false},
		{"mt-1 mb-1 mt-0.5", "my-1 mt-0.5", false}, // there mt-1 wins, and here my-1 doesn't
		{"hover:mt-2 hover:mb-2 flex", "flex hover:my-2", true},
		{"hover:mt-2 mb-2", "my-2", false},
		{"flex! p-1", "p-1 flex!", true},
		{"flex! p-1", "p-1 flex", false},
		{"flex", "block", false},
		{"flex-shrink-0", "shrink-0", true},
		{"", "", true},
		{"flex flex", "flex", true},
	} {
		names := func(list string) (names []string) {
			for _, name := range strings.Fields(list) {
				names = append(names, "tw:"+name)
			}
			return names
		}
		if got := z.LooksSame(names(c.a), names(c.b)); got != c.want {
			t.Errorf("%q and %q: %v", c.a, c.b, got)
		}
	}
	// Those that are not Tailwind's
	for _, own := range []string{"card", "tw:text-card"} {
		if !z.LooksSame([]string{own, "tw:mt-2", "tw:mb-2"}, []string{"tw:my-2", own}) || z.LooksSame([]string{own}, nil) || z.LooksSame([]string{own}, []string{"tw:text-box"}) {
			t.Errorf("%q is a name of the project, and counts", own)
		}
	}
}

func TestSortClasses(t *testing.T) {
	compiler, err := Compile(`@import "tailwindcss";`, Options{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := compiler.SortClasses(strings.Fields("hover:flex b p-1 flex a mt-2"))
	if want := "a b mt-2 flex p-1 hover:flex"; err != nil || strings.Join(got, " ") != want {
		t.Errorf("got %s, %v, want %s", got, err, want)
	}
}

// A name that Tailwind suggests needs no table of all the others, and is the same as with it.
func TestCanonicalOfSuggested(t *testing.T) {
	t.Run("as Tailwind", func(t *testing.T) { checkSuggested(t, "") })
	t.Run("corrected", func(t *testing.T) { checkSuggested(t, forFixes) })
}

func checkSuggested(t *testing.T, line string) {
	t.Parallel()
	compiler, err := Compile(line+`@import "tailwindcss" prefix(tw); @theme {
		--spacing-small: 1rem; --spacing-under: -1rem; --spacing-hair: -1px; --color-brand: var(--color-red-500); --radius-lg: 0.25rem;
	} @utility tab-* { tab-size: --value(integer); } @utility fill { fill: red; }`, Options{})
	if err != nil {
		t.Fatal(err)
	}
	quick, whole := compiler.Canonicalizer(CanonicalizeOptions{}), compiler.Canonicalizer(CanonicalizeOptions{})
	whole.Canonical("tw:p-[1px]")
	if whole.known == nil {
		t.Fatal("there is no table")
	}
	changed := 0
	for i, class := range compiler.ClassList() {
		if class[0] == '-' || isDigit(class[len(class)-1]) && i%20 != 0 { // most are numbers and colors
			continue
		}
		class = "tw:hover:" + class
		got, want := quick.Canonical(class), whole.Canonical(class)
		if got != want {
			t.Errorf("%s: got %s, want %s", class, got, want)
		}
		if got != class {
			changed++
		}
		if quick.known != nil {
			t.Fatalf("%s needs the table", class)
		}
	}
	t.Log(changed, "of them have a shorter form")
	for class, want := range map[string]string{ // which need it
		"tw:-mt-4": "tw:mt-under", "tw:-mt-px": "tw:mt-hair", "tw:-mt-6": "tw:-mt-6",
		"tw:bg-left-top": "tw:bg-top-left", "tw:text-sm/6": "tw:text-sm/6", "tw:tab-3": "tw:tab-3",
	} {
		if quick.known = nil; quick.Canonical(class) != want || quick.known == nil {
			t.Errorf("%s: got %s, want %s", class, quick.Canonical(class), want)
		}
	}
}

// What is found out about class names must not change what a stylesheet has.
func TestCanonicalizerLeavesCompiler(t *testing.T) {
	const css = `@import "tailwindcss/theme.css" theme(inline); @import "tailwindcss/utilities.css";`
	classes := []string{"text-red-500", "mt-2", "mb-2", "max-w-3xl"}
	build := func(c *Compiler) string {
		out, err := c.Build(classes)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	a, err := Compile(css, Options{})
	if err != nil {
		t.Fatal(err)
	}
	b, err := Compile(css, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := b.Canonicalizer(CanonicalizeOptions{Collapse: true, LogicalToPhysical: true}).Classes(classes); len(got) != 3 {
		t.Error(got)
	}
	if got, want := build(b), build(a); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}
