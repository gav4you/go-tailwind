package intellisense

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestFindWords: which classes have a word in their name or in their CSS.
func TestFindWords(t *testing.T) {
	s := system4(t, `@import "tailwindcss"; @utility glow { &:hover { box-shadow: var(--tw-inset-shadow), var(--tw-shadow); } }`)
	for _, x := range []struct {
		words, name string
		is          bool
	}{
		{"rid", "grid", true},
		{"id", "grid", false}, // two letters are in too many names
		{"padding", "p-4", true},
		{"adding", "p-4", false},
		{"box-shadow", "shadow-md", true},
		{"box-shadow", "glow", true}, // although its rule doesn't show what only puts others together
	} {
		found := s.Find(x.words, 100_000).Found
		if is := slices.ContainsFunc(found, func(f Found) bool { return f.Name == x.name }); is != x.is {
			t.Errorf("%q finds %s: %v, want %v", x.words, x.name, is, x.is)
		}
	}
}

// TestNearest: of names that only differ in a number, it is the one with the nearest number.
func TestNearest(t *testing.T) {
	for _, x := range []struct {
		written, want string
		names         []string
	}{
		{"w-1.4", "w-1.5", []string{"w-1", "w-1.5", "w-4", "w-14"}},
		{"w-13", "w-12", []string{"w-1", "w-3", "w-12", "w-16"}},
		{"w-5.5", "w-5", []string{"h-5.5", "w-4", "w-5", "w-7"}},
		{"meduim", "medium", []string{"small", "medium", "large"}},
		{"nothing", "", []string{"small", "medium", "large"}},
	} {
		if got := nearest(x.written, x.names); got != x.want {
			t.Errorf("%s: got %q, want %q", x.written, got, x.want)
		}
	}
}

func TestHexed(t *testing.T) {
	for _, x := range [][3]string{
		{"1px solid rgb(255 0 0)", "1px solid #ff0000", "1px solid #ff0000"},
		{"rgb(255 0 0 / 0.5) 1px", "#ff000080 1px", "rgb(255 0 0 / 0.5) 1px"},
		{"rgb(255 0 0 / 1)", "#ff0000", "#ff0000"},
		{"linear-gradient(rgb(0 0 0),hsl(0 100% 50%))", "linear-gradient(#000000,#ff0000)", "linear-gradient(#000000,#ff0000)"},
		{"calc(1px + 2px) 'rgb(255 0 0)'", "calc(1px + 2px) 'rgb(255 0 0)'", "calc(1px + 2px) 'rgb(255 0 0)'"},
	} {
		if got, opaque := hexed(x[0], false), hexed(x[0], true); got != x[1] || opaque != x[2] {
			t.Errorf("%s: got %s, and %s for those that nothing can be seen through", x[0], got, opaque)
		}
	}
}

// TestSourcePath: a stylesheet names folders with class names, and one that isn't there is a
// mistake. A path with a / at its start is not one in the folder of the stylesheet.
func TestSourcePath(t *testing.T) {
	_, s := systems(t)
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "views"), 0o755); err != nil {
		t.Fatal(err)
	}
	paths := map[string]bool{"./views": true, "views/**/*.html": true, "../nothing-like-this": false, "./nothing/*.html": false}
	if filepath.VolumeName(dir) == "" { // Tailwind knows none with C:
		paths[dir+"/views"], paths[dir+"/nothing"] = true, false
	}
	for path, isThere := range paths {
		text := fmt.Sprintf("@import \"tailwindcss\";\n@source %q;", path)
		found := s.Problems(NewDocument("app.css", "css", text, nil), dir)
		if isThere && len(found) > 0 || !isThere && (len(found) != 1 || !strings.HasPrefix(found[0].Message, "there is no ")) {
			t.Errorf("%s: %v", path, found)
		}
	}
}
