package tailwind4

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func build(t testing.TB, css string, classes []string) string {
	t.Helper()
	c, err := Compile(asked(css), Options{})
	if err != nil {
		t.Fatal(err)
	}
	out, err := c.Build(classes)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

type recordedClasses struct {
	Lists []struct {
		Name    string
		Classes []string
		CSS     string
	}
	// Modifiers are those that each of the first list's classes takes. With them
	// there are 336,085 classes, so there is only a hash of the CSS of each part.
	Modifiers struct {
		Lists  [][]string
		Of     []int // the list of each class
		Size   int   // of a part, in classes without their modifiers
		SHA256 []string
	}
}

// TestClasses builds every utility and variant that Tailwind suggests in
// editors, and a sample of unusual ones, most of which are not valid.
func TestClasses(t *testing.T) {
	var data recordedClasses
	readRecorded(t, "../testdata/tailwind4/classes.json.gz", &data)
	for _, list := range data.Lists {
		t.Run(list.Name, func(t *testing.T) {
			t.Parallel()
			if css := build(t, `@import "tailwindcss";`, list.Classes); css != list.CSS {
				t.Error(difference(css, list.CSS))
			}
		})
	}

	m := data.Modifiers
	for i, want := range m.SHA256 {
		t.Run(fmt.Sprintf("modifiers %d", i), func(t *testing.T) {
			if testing.Short() {
				t.Skip("slow")
			}
			t.Parallel()
			var classes []string
			utilities := data.Lists[0].Classes
			for j := i * m.Size; j < min((i+1)*m.Size, len(utilities)); j++ {
				classes = append(classes, utilities[j])
				for _, modifier := range m.Lists[m.Of[j]] {
					classes = append(classes, utilities[j]+"/"+modifier)
				}
			}
			css := build(t, `@import "tailwindcss";`, classes)
			if sum := sha256.Sum256([]byte(css)); hex.EncodeToString(sum[:]) != want {
				t.Errorf("not the same CSS for the %d classes from %s to %s", len(classes), classes[0], classes[len(classes)-1])
			}
		})
	}
}

// TestClassList compares what editors suggest, with the default stylesheet and
// with unusual ones. Two of them have a plugin and a config.
func TestClassList(t *testing.T) {
	type list struct {
		recorded
		Classes, Empty, Variants []string // Empty: the classes that have no CSS
	}
	var unusual struct{ Lists []list }
	readRecorded(t, "../testdata/tailwind4/class-lists.json.gz", &unusual)
	var data recordedClasses
	readRecorded(t, "../testdata/tailwind4/classes.json.gz", &data)
	byDefault := list{recorded: recorded{CSS: `@import "tailwindcss";`}, Classes: data.Lists[0].Classes}
	for _, class := range data.Lists[1].Classes { // each variant, with a few utilities
		if variant, ok := strings.CutSuffix(class, ":flex"); ok {
			byDefault.Variants = append(byDefault.Variants, variant)
		}
	}
	for i, want := range append(unusual.Lists, byDefault) {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			want.fixes = withFixes
			c, err := want.compile("")
			if err != nil {
				t.Fatal(err)
			}
			classes := c.ClassList()
			if !slices.Equal(classes, want.Classes) {
				t.Errorf("not the same classes: %s", difference(strings.Join(classes, "\n"), strings.Join(want.Classes, "\n")))
			}
			if variants := c.Variants(); !slices.Equal(variants, want.Variants) {
				t.Errorf("not the same variants: %s", difference(strings.Join(variants, "\n"), strings.Join(want.Variants, "\n")))
			}
			prefix := ""
			if c.Prefix() != "" {
				prefix = c.Prefix() + ":"
			}
			empty := map[string]bool{}
			for _, class := range want.Empty {
				empty[class] = true
			}
			for _, class := range classes {
				if c.HasClass(prefix+class) == empty[class] {
					t.Errorf("HasClass(%q) = %v", prefix+class, empty[class])
				}
			}
		})
	}
}

// TestHasClass asks for class names of which most are not valid.
func TestHasClass(t *testing.T) {
	var data recordedClasses
	readRecorded(t, "../testdata/tailwind4/classes.json.gz", &data)
	c, err := Compile(asked(`@import "tailwindcss";`), Options{})
	if err != nil {
		t.Fatal(err)
	}
	inSelector := regexp.MustCompile(`\.((?:\\[0-9a-f]{1,6} ?|\\.|[\w-]|[^\x00-\x7f])+)`)
	for _, list := range data.Lists[2:] {
		made := map[string]bool{}
		for _, m := range inSelector.FindAllStringSubmatch(list.CSS, -1) {
			made[m[1]] = true
		}
		for _, class := range list.Classes {
			if want := made[escape(class)]; c.HasClass(class) != want {
				t.Errorf("HasClass(%q) = %v", class, !want)
			}
		}
	}
}

// TestIsWord leaves out the names that are only words, of which the CSS is the same.
func TestIsWord(t *testing.T) {
	var data recordedClasses
	readRecorded(t, "../testdata/tailwind4/classes.json.gz", &data)
	names := strings.Fields("Words of a page, flexible or not: my-class bar-1 barn https://go.dev x:y tw:flex tw:nix [a] -- --color-red-500 --x")
	for _, list := range data.Lists[2:] {
		names = append(names, list.Classes...)
	}
	var last *Compiler
	for i, tt := range []struct{ css, word, no string }{
		{`@import "tailwindcss";`, "Words of a page, flexible not bar-1 barn [a] nix", "my-class or: flex x:y tw:flex -- --x text-nix foo:nix"},
		{forFixes + `@import "tailwindcss";`, "Words of a page, flexible not bar-1 barn [a] nix var() Var(x)", "my-class or: flex x:y tw:flex -- --x text-nix foo:nix VAR(--x) Var(--color-red-500)"},
		{`@import "tailwindcss" prefix(tw);`, "Words flex text-red-500 bar-1 VAR(--x)", "tw:flex tw:nix flex: --x"},
		{`@import "tailwindcss"; @utility bar-* { width: --value(integer) }`, "Words barn barn-1 bar1", "bar-1 bar-x"},
		{`@import "tailwindcss"; @utility bar-* { height: --value(integer) }`, "Words barn", "bar-1"},
	} {
		compile := func() *Compiler {
			c, err := Compile(tt.css, Options{})
			if err != nil {
				t.Fatal(err)
			}
			return c
		}
		c := compile()
		if last != nil && c.HasSameWords(last) != (i == 4) || !c.HasSameWords(compile()) {
			t.Errorf("%s: other words", tt.css)
		}
		last = c
		for _, name := range append(strings.Fields(tt.word), strings.Fields(tt.no)...) {
			if want := slices.Contains(strings.Fields(tt.word), name); c.IsWord(name) != want {
				t.Errorf("%s: IsWord(%q) = %v", tt.css, name, !want)
			}
		}
		all, err := compile().Build(names)
		if err != nil {
			t.Fatal(err)
		}
		classes := slices.DeleteFunc(slices.Clone(names), c.IsWord)
		if css, err := c.Build(classes); err != nil || css != all {
			t.Errorf("%s: error %v, %s", tt.css, err, difference(css, all))
		}

		// It doesn't parse a name that no utility can have
		parts := strings.Fields("- - - - / ! [ ] ( ) @ _ . % 1 a bar bg flex text mt w inset red 500 -- 1/2 [&] [1px] [a:b] (--x) @container @md container é")
		random, parsed := rand.New(rand.NewPCG(1, 2)), 0
		for range 50_000 {
			name := ""
			for range 1 + random.IntN(7) {
				name += parts[random.IntN(len(parts))]
			}
			if strings.HasPrefix(name, "--") || strings.Contains(name, ":") {
				continue
			}
			if c.ds.utilities.mayHave(name) {
				parsed++
			} else if len(c.ds.parse(name)) > 0 {
				t.Errorf("%s: %q can be a class", tt.css, name)
			}
		}
		if parsed < 1000 || parsed > 45_000 {
			t.Errorf("%d names can be classes", parsed)
		}
	}
}

// themePaths are paths into the theme of Tailwind 3, and what they give with each theme.
type themePaths struct {
	Paths   []string
	Results []struct{ Theme, CSS string }
}

// lookUp returns a stylesheet that uses all of them.
func (p *themePaths) lookUp(theme string) string {
	var css strings.Builder
	css.WriteString(theme + "\n")
	for i, path := range p.Paths {
		fmt.Fprintf(&css, ".p%d { a: theme(%s, none); }\n", i, path)
	}
	return css.String()
}

// TestThemePaths looks up every path into the theme of Tailwind 3.
func TestThemePaths(t *testing.T) {
	var data themePaths
	readRecorded(t, "../testdata/tailwind4/theme-paths.json.gz", &data)
	for i, r := range data.Results {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			if css := build(t, data.lookUp(r.Theme), nil); css != r.CSS {
				t.Error(difference(css, r.CSS))
			}
		})
	}
}

// BenchmarkBuild makes the CSS of a large project from nothing.
func BenchmarkBuild(b *testing.B) {
	var data recordedClasses
	readRecorded(b, "../testdata/tailwind4/classes.json.gz", &data)
	var classes []string
	for i, class := range data.Lists[0].Classes {
		if i%10 == 0 {
			classes = append(classes, class, "md:hover:"+class)
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		build(b, `@import "tailwindcss";`, classes)
	}
}
