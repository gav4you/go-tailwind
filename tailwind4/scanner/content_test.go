package scanner

import (
	"slices"
	"testing"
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

// TestPlainName compares the short way for plain names with variant and
// utility, for all texts of up to five characters that matter to them.
func TestPlainName(t *testing.T) {
	const characters = "a1-_:./!%*[( \""
	found := 0
	var check func(text string)
	check = func(text string) {
		if end, isVariant, isUtility, ok := plainName(text, 0); ok {
			found++
			variantEnd, isVariant2 := variant(text, 0)
			utilityEnd, isUtility2 := utility(text, 0)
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
