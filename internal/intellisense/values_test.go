package intellisense

import (
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4"
)

// withPrefix returns a system for each version whose classes begin with a prefix.
func withPrefix(t *testing.T) (three, four *System) {
	t.Helper()
	cfg, err := tailwind.ResolveConfig(tailwind.NewObj("prefix", "tw-"))
	if err != nil {
		t.Fatal(err)
	}
	e, err := tailwind.NewEditor(cfg, "@tailwind components; @tailwind utilities;", tailwind.Options{})
	if err != nil {
		t.Fatal(err)
	}
	c, err := tailwind4.Compile(`@import "tailwindcss" prefix(tw);`, tailwind4.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return For3(cfg, e), For4(c)
}

// TestFromCSSWithPrefix tests the classes that the search makes up itself. In Tailwind 3 the prefix
// is also in the names that a class is made of, such as tw-leading-6 for tw-text-sm/6.
func TestFromCSSWithPrefix(t *testing.T) {
	three, four := withPrefix(t)
	for _, x := range []struct{ css, with3, with4 string }{
		{"transition: color 0.15s", "tw-transition-colors", "tw:transition-colors"},
		{"transition: color 0.2s", "tw-duration-200 tw-transition-colors", "tw:duration-200 tw:transition-colors"},
		{"font-size: 14px; line-height: 24px", "tw-text-sm/6", "tw:text-sm/6"},
		{"font-size: 14px; line-height: 1.625", "tw-text-sm/relaxed", "tw:text-sm/relaxed"},
		{"filter: none", "tw-filter-none", "tw:filter-none"},
		{"background: linear-gradient(to right, #000 10% 20%, #fff)", "tw-bg-[linear-gradient(to_right,#000_10%_20%,#fff)]", "tw:bg-[linear-gradient(to_right,#000_10%_20%,#fff)]"},
		{"padding: 1rem; color: #fff", "tw-p-4 tw-text-white", "tw:p-4 tw:text-white"},
		{"margin-top: 17px", "tw-mt-[17px]", "tw:mt-4.25"},
	} {
		for s, want := range map[*System]string{three: x.with3, four: x.with4} {
			if got := strings.TrimSpace(answerOf(s, x.css)); got != want {
				t.Errorf("Tailwind %d, %s: got %s, want %s", s.Version, x.css, got, want)
			}
		}
	}
}

// TestPrefixOfVariables: with the prefix tw the variables of the theme look like those that Tailwind's
// classes set for each other: --tw-spacing and --tw-leading. All is as with another prefix.
func TestPrefixOfVariables(t *testing.T) {
	const sheet = `@import "tailwindcss" prefix(tw);
@theme { --color-brand: #3f3cbb; --shadow: 0 1px 2px red; --spacing-1\.5: 7px }
.card { @apply tw:text-sm tw:bg-brand; margin: var(--tw-spacing-1\.5) var(--tw-spacing) }`
	tw := system4(t, sheet)
	ui := system4(t, strings.NewReplacer("prefix(tw)", "prefix(ui)", "tw:", "ui:", "--tw-spacing", "--ui-spacing").Replace(sheet))
	a, b := tw.withSets(), ui.withSets()
	tw.withText()
	ui.withText()
	if len(a) != len(b) || len(a) < 20_000 {
		t.Fatalf("%d classes and variants with one prefix, %d with the other", len(a), len(b))
	}
	wrong := 0
	for i := range a {
		if x, y := a[i], b[i]; x.Name != y.Name || x.kind == AClass && (x.rule != y.rule || x.text != y.text || x.uses != y.uses || !slices.Equal(x.sets, y.sets) || !slices.Equal(x.usual, y.usual)) {
			if wrong++; wrong <= 5 {
				t.Errorf("%s and %s:\n%+v\n%+v", x.Name, y.Name, *x.meaning, *y.meaning)
			}
		}
	}
	if wrong > 5 {
		t.Errorf("%d more", wrong-5)
	}
	card := func(s *System) string { return s.OwnRule("card", func() []*tailwind4.TreeNode { return nil }) }
	const want = "{ background-color: #3f3cbb; font-size: 0.875rem /* 14px */; line-height: 1.428571; margin: 7px 0.25rem /* 4px */; }"
	if got := card(tw); got != want || card(ui) != want {
		t.Errorf("got\n%s\n%s\nwant\n%s", got, card(ui), want)
	}
	for _, words := range []string{"--color-brand", "--tw-color-brand", "var(--tw-color-brand)", "--spacing", "--tw-spacing", "--tw-shadow", "--tw-leading"} {
		found, others := tw.Find(words, 5), ui.Find(strings.ReplaceAll(strings.ReplaceAll(words, "--tw-color", "--ui-color"), "--tw-spacing", "--ui-spacing"), 5)
		var got, want []string
		for _, f := range found.Found {
			got = append(got, strings.TrimPrefix(f.Name, "tw:"))
		}
		for _, f := range others.Found {
			want = append(want, strings.TrimPrefix(f.Name, "ui:"))
		}
		if len(got) == 0 || !slices.Equal(got, want) {
			t.Errorf("%s: got %q, and with the other prefix %q", words, got, want)
		}
	}
}

// TestFindColors: as in Tailwind's own server the first eight digits are a color, whatever follows.
func TestFindColors(t *testing.T) {
	for _, x := range []struct{ value, want string }{
		{"#f00", "#f00"},
		{"1px solid #ff0000", "#ff0000"},
		{"#ff000080 #ff0", "#ff000080 #ff0"},
		{"#ff0000801 red", "#ff000080 red"},
		{"#ff00001", ""},
		{"#ff000x", ""},
		{"#ff0000,#0f0)", "#ff0000 #0f0"},
		{"rgb(1 2 3)red", "rgb(1 2 3)"},
		{"redish not-red red", "red"},
	} {
		var got []string
		for _, place := range findColors(x.value) {
			got = append(got, x.value[place[0]:place[1]])
		}
		if got := strings.Join(got, " "); got != x.want {
			t.Errorf("%s: got %s, want %s", x.value, got, x.want)
		}
	}
}

// TestClosing: a bracket in a string or behind a backslash closes nothing. Without the right one it
// is the end of the text.
func TestClosing(t *testing.T) {
	for _, s := range []string{`a(1px¦)`, `a(b(1px)¦) c)`, `a(")" 'b)'¦)`, `a(\)¦)`, `a(1px¦`, `a(¦`, `a(")¦`, `a(b(1px)¦`} {
		text := strings.ReplaceAll(s, "¦", "")
		if got, want := closing(text, 2), strings.Index(s, "¦"); got != want {
			t.Errorf("%s: got %d, want %d", s, got, want)
		}
	}
}

func TestNumber(t *testing.T) {
	for n, want := range map[int]string{0: "0", 12: "12", 123: "123", 1234: "1,234", 123456: "123,456", 1234567: "1,234,567"} {
		if got := number(n); got != want {
			t.Errorf("%d: got %s, want %s", n, got, want)
		}
	}
}

// TestElementsOf: of a list of selectors the first of the shortest says which part of the page it is.
func TestElementsOf(t *testing.T) {
	for list, want := range map[string]string{
		".dark":                             ".dark",
		".dark, .dusk":                      ".dark",
		".dark-mode, .dark":                 ".dark",
		`[data-theme="dark"], .dark, .dusk`: ".dark",
		".dark, :root":                      "",
	} {
		if got := elementsOf(list); got != want {
			t.Errorf("%s: got %q, want %q", list, got, want)
		}
	}
}

// TestReferences: what a function names of the theme, without the opacity and the options after it.
func TestReferences(t *testing.T) {
	for _, x := range []struct{ value, want string }{
		{"theme(colors.red.500)", "colors.red.500"},
		{"theme('colors.red.500' / 50%)", "colors.red.500"},
		{"theme(colors.red.500 / 50%)", "colors.red.500"},
		{"theme('colors.red.500 / 50%')", "colors.red.500"},
		{"theme(spacing[1/2])", "spacing[1/2]"},
		{"theme(/50%)", ""},
		{"theme('/50%')", ""},
		{"--theme(--color-red-500 inline)", "--color-red-500"},
		{"--theme(--color-red-500  inline, red)", "--color-red-500"},
		{"theme(--color-red-500 inline)", "--color-red-500 inline"}, // only --theme() has it
	} {
		var got []string
		for _, r := range NewDocument("a.css", "css", ".a { color: "+x.value+" }", nil).References() {
			got = append(got, r.Path)
		}
		if !slices.Equal(got, strings.Fields(x.want)) && strings.Join(got, "|") != x.want {
			t.Errorf("%s: got %q, want %q", x.value, got, x.want)
		}
	}
}

// TestPartsOf splits names at the colons between variants. A quote in brackets needs no other one.
func TestPartsOf(t *testing.T) {
	for _, x := range [][]string{
		{"md:hover:p-4", "md", "hover", "p-4"},
		{"[&:hover]:p-4", "[&:hover]", "p-4"},
		{"data-[a=':']:p-4", "data-[a=':']", "p-4"},
		{"data-[a='']:p-4", "data-[a='']", "p-4"},
		{`content-['']:"a"`, "content-['']", `"a"`},
		{"[&_it's]:p-4", "[&_it's]", "p-4"},
		{`a\:b:p-4`, `a\:b`, "p-4"},
		{"]:p-4", "]", "p-4"},
		{"", ""},
	} {
		if got := partsOf(x[0], ":"); !slices.Equal(got, x[1:]) {
			t.Errorf("%s: got %q, want %q", x[0], got, x[1:])
		}
	}
}
