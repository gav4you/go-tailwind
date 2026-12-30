package intellisense

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/gav4you/go4wind/tailwind"
)

// TestSuggestInSheet tests what an editor offers in a stylesheet, besides class names.
func TestSuggestInSheet(t *testing.T) {
	three, four := systems(t)
	for _, c := range []struct{ sheet, with3, with4 string }{
		// The name of a function: --alpha() is for all rules, and --value() for a @utility
		{".a { color: --al¦ }", "", "--theme() --spacing() --alpha()"},
		{".a { color: ¦ }", "", ""},
		{"@utility a-* { width: ¦ }", "", "--value() --modifier() --theme() --spacing() --alpha()"},
		{"@utility a-* { width: --v¦ }", "", "--value() --modifier() --theme() --spacing() --alpha()"},
		// A bracket right behind a string ends the rule, and one in a string doesn't
		{".a{content:\"x\"}\n@¦", "@tailwind @config @layer @screen", "@layer @import @theme @utility @custom-variant @source @source not @source inline @reference @plugin @config"},
		{".a{content:\"}\";\n@¦", "@apply @screen", "@apply @variant"},
		// The opacity of a color that has no name
		{".a { @apply bg-[#ff0000]/45¦ }", "bg-[#ff0000]/45", "bg-[#ff0000]/45"},
		{".a { @apply w-[20px]/5¦ }", "", ""},
	} {
		before, after, _ := strings.Cut(c.sheet, "¦")
		for s, want := range map[*System]string{three: c.with3, four: c.with4} {
			found, _ := s.Suggest(NewDocument("a.css", "css", before+after, &Settings{}), len(before), SuggestOptions{})
			var labels []string
			for _, item := range found.Items {
				labels = append(labels, item.Label)
			}
			if got := strings.Join(labels, " "); got != want {
				t.Errorf("%s with Tailwind %d: got %s, want %s", c.sheet, s.Version, got, want)
			}
		}
	}
}

// TestHoverAtEnds: an editor asks with the cursor on a word, or right before or behind it.
func TestHoverAtEnds(t *testing.T) {
	_, four := systems(t)
	for _, text := range []string{
		`@source inline(¦"p-{1,2}"¦);`,
		`@source ¦"./{a,b}.html"¦;`,
		`.a { color: theme(¦--color-brand¦) }`,
		`@theme ¦static¦ { --color-x: red }`,
	} {
		parts := strings.Split(text, "¦")
		doc := NewDocument("a.css", "css", strings.Join(parts, ""), &Settings{})
		start, end := len(parts[0]), len(parts[0])+len(parts[1])
		for i, isThere := range map[int]bool{start - 1: false, start: true, end: true, end + 1: false} {
			if h, ok := four.Hover(doc, i); ok != isThere || ok && (h.Start != start || h.End != end) {
				t.Errorf("%s at %d: got %+v %t, want %d to %d %t", text, i, h, ok, start, end, isThere)
			}
		}
	}
}

// TestAboutOwn: the overview has a row for each kind of class that the project has, and only what
// they start with if there are too many.
func TestAboutOwn(t *testing.T) {
	for n, want := range map[int]string{15: "a0-x a0-y\n", 16: "a0-* "} {
		s := system4(t, `@import "tailwindcss";`)
		own := map[string]string{}
		for i := range n {
			for _, last := range "xy" {
				own[fmt.Sprintf("%c%d-%c", 'a'+i, i, last)] = "app.css"
			}
		}
		s.SetOwn(own)
		if got := s.About(""); !strings.Contains(got, want) {
			t.Errorf("%d kinds: no %q in\n%s", n, want, got)
		}
	}
}

// TestAboutNames: the class for each value of the theme, also for one that has no name.
func TestAboutNames(t *testing.T) {
	cfg, err := tailwind.ResolveConfig(tailwind.NewObj("theme", tailwind.NewObj("extend", tailwind.NewObj(
		"borderRadius", tailwind.NewObj("DEFAULT", "7px", "card", "9px"),
		"colors", tailwind.NewObj("brand", tailwind.NewObj("DEFAULT", "#111111", "soft", "#222222")),
		"zIndex", tailwind.NewObj("60", "60", "70", "70"),
		"listStyleType", tailwind.NewObj("roman", "upper-roman"),
	))))
	if err != nil {
		t.Fatal(err)
	}
	e, err := tailwind.NewEditor(cfg, "@tailwind components; @tailwind utilities;", tailwind.Options{})
	if err != nil {
		t.Fatal(err)
	}
	four := system4(t, `@import "tailwindcss"; @theme { --radius-card: 9px; --color-brand: #111111; --text-own: 20px; --text-own--line-height: 30px; --sidebar: 80px; --main: 90px; }`)
	for s, want := range map[*System]string{For3(cfg, e): `
colors, as in bg-brand, text-brand and border-brand:
  brand: #111111
  brand-soft: #222222

rounded corners, as in rounded-card:
  rounded: 7px
  card: 9px

listStyleType:
  roman: upper-roman

zIndex:
  60: 60
  70: 70
`, four: `
colors, as in bg-brand, text-brand and border-brand:
  brand: #111111

text sizes, as in text-own:
  own: 20px, line-height 30px

rounded corners, as in rounded-card:
  card: 9px

other variables of the theme:
  --sidebar: 80px
  --main: 90px
`} {
		if got := s.About(""); got != strings.TrimPrefix(want, "\n") {
			t.Errorf("Tailwind %d: got\n%s\nwant\n%s", s.Version, got, want)
		}
	}
}

// TestColorModifiers: a color in brackets can have the same opacities as one of the theme. Other names
// with bg-, such as bg-linear-to-r and those of the project, have something else after the slash.
func TestColorModifiers(t *testing.T) {
	three, four := systems(t)
	few := system4(t, `@import "tailwindcss"; @theme { --color-*: initial; --color-brand: #3f3cbb; --zigzag-own: 1px; --leading-wide: 2 }
@utility bg-zigzag-* { mask-size: --value(--zigzag-*); line-height: --modifier(--leading-*); }`)
	for name, s := range map[string]*System{"three": three, "four": four, "few": few} {
		d := NewDocument("a.html", "html", "", nil)
		want := s.modifiersOf(d, "bg-brand")
		if got := s.modifiersOf(d, "bg-[#ff0000]"); len(want) < 10 || !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

// TestPathProblems: what an editor proposes for a path in the theme that stands for several values.
func TestPathProblems(t *testing.T) {
	cfg, err := tailwind.ResolveConfig(tailwind.NewObj("theme", tailwind.NewObj("colors", tailwind.NewObj(
		"none", tailwind.NewObj(),
		"brand", tailwind.NewObj("deep", tailwind.NewObj("er", "#333333"), "empty", tailwind.NewObj(), "soft", "#111111", "DEFAULT", "#222222"),
	))))
	if err != nil {
		t.Fatal(err)
	}
	e, err := tailwind.NewEditor(cfg, "@tailwind components; @tailwind utilities;", tailwind.Options{})
	if err != nil {
		t.Fatal(err)
	}
	s := For3(cfg, e)
	for path, want := range map[string]string{
		"colors.brand":      `"colors.brand" has several values, such as "colors.brand.DEFAULT"; colors.brand.DEFAULT, colors.brand.soft`,
		"colors.brand.":     `the theme has no "colors.brand.", but it has "colors.brand.DEFAULT"; colors.brand.DEFAULT, colors.brand.soft`,
		"colors.none":       `"colors.none" has no values; `,
		"colors.brand.soft": "",
	} {
		got := ""
		for _, p := range s.Problems(NewDocument("a.css", "css", ".a { color: theme('"+path+"') }", &Settings{}), "") {
			var names []string
			for _, r := range p.Repairs {
				names = append(names, r.Edits[0].Text)
			}
			got = p.Message + "; " + strings.Join(names, ", ")
		}
		if got != want {
			t.Errorf("%s: got %s, want %s", path, got, want)
		}
	}
}
