package scanner

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// TestContent: the names are always those in the files as they are.
func TestContent(t *testing.T) {
	c := NewContent()
	for _, step := range []struct {
		file, text string
		want       []string
	}{
		{"a.html", `<p class="flex p-4">`, []string{"class", "flex", "p-4"}},
		{"b.css", `.flex { color: var(--red); --blue: blue }`, []string{"--red", "class", "flex", "p-4"}},
		{"a.html", `<p class="p-4 m-2">`, []string{"--red", "class", "m-2", "p-4"}},
		{"b.css", ``, []string{"class", "m-2", "p-4"}},
		{"c.html", "p-4 \xff [&_\xff]:p-2", []string{"class", "m-2", "p-4"}},
	} {
		c.Set(step.file, []byte(step.text), step.file[2:])
		if got := slices.Sorted(slices.Values(c.Names())); !slices.Equal(got, step.want) {
			t.Errorf("after %s = %q: got %q, want %q", step.file, step.text, got, step.want)
		}
	}
	c.Remove("a.html")
	if got := c.Names(); !slices.Equal(got, []string{"p-4"}) {
		t.Errorf("without a.html: got %q", got)
	}
}

// TestVariablesInCapitals: a variable is also read by `VAR(--x)`. That is said in another way
// than by its name alone, because Tailwind doesn't see it, and Extract is what Tailwind finds.
func TestVariablesInCapitals(t *testing.T) {
	const css = "a { b: VAR(--a) Var( --b) var(--c), vAr(--d-e, --f) xvar(--g) VAR--h }"
	c := NewContent()
	c.Set("a.css", []byte(css), "css")
	if got, want := slices.Sorted(slices.Values(c.Names())), []string{"--c", "--g", "VAR(--a)", "vAr(--d-e)"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := Extract([]byte(css), "css"), []string{"--c", "--g"}; !slices.Equal(got, want) {
		t.Errorf("as Tailwind: got %q, want %q", got, want)
	}
}

// TestPlainName compares the short way for plain names with variant and
// utility, for all texts of up to five characters that matter to them.
func TestPlainName(t *testing.T) {
	const characters = "a1-_:./!%*[( \""
	found := 0
	var check func(text string)
	check = func(text string) {
		if end, isVariant, isUtility, ok := plainName(text, 0); ok {
			found++
			variantEnd, isVariant2 := variant(text, 0, nil)
			utilityEnd, isUtility2 := utility(text, 0, nil)
			if isVariant != isVariant2 || isUtility != isUtility2 ||
				isVariant && end != variantEnd || isUtility && end != utilityEnd+1 ||
				!isVariant && !isUtility && end != max(variantEnd, utilityEnd) {
				t.Errorf("%q: got %d, %v and %v; variant: %d, %v; utility: %d, %v",
					text, end, isVariant, isUtility, variantEnd, isVariant2, utilityEnd, isUtility2)
			}
		}
		if len(text) < 5 {
			for i := range len(characters) {
				check(text + characters[i:i+1])
			}
		}
	}
	check("a")
	check("1")
	if found < 1000 {
		t.Errorf("only %d plain names", found)
	}
}

// TestLongLines: the time grows with the length of a line, not with its square.
// Then these would take minutes.
func TestLongLines(t *testing.T) {
	for _, c := range []struct {
		part  string
		names int
	}{
		{"[1,2],", 0}, // the coordinates of a map
		{`(\[a:)`, 0}, // properties
		{`\[--a`, 1},  // one long variable
		{"a-1*", 0},   // names
		{"[a]:", 0},   // variants
		{"[a:]a", 0},  // properties with something after them
		{"['p-4'],", 1},
	} {
		t.Run(c.part, func(t *testing.T) {
			t.Parallel()
			names := make(chan []string, 1)
			go func() {
				content := NewContent()
				content.Set("a.html", []byte(strings.Repeat(c.part, 1_000_000/len(c.part))), "html")
				names <- content.Names()
			}()
			select {
			case got := <-names:
				if len(got) != c.names {
					t.Errorf("got %d names: %.100q", len(got), got)
				}
			case <-time.After(20 * time.Second):
				t.Fatal("this takes too long")
			}
		})
	}
}
