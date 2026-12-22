package tailwind4

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
)

func build(t testing.TB, css string, classes []string) string {
	t.Helper()
	c, err := Compile(css, Options{})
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

// TestThemePaths looks up every path into the theme of Tailwind 3.
func TestThemePaths(t *testing.T) {
	var data struct {
		Paths   []string
		Results []struct{ Theme, CSS string }
	}
	readRecorded(t, "../testdata/tailwind4/theme-paths.json.gz", &data)
	for i, r := range data.Results {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			var css strings.Builder
			css.WriteString(r.Theme + "\n")
			for i, path := range data.Paths {
				fmt.Fprintf(&css, ".p%d { a: theme(%s, none); }\n", i, path)
			}
			if css := build(t, css.String(), nil); css != r.CSS {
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
