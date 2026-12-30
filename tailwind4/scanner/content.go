package scanner

import (
	"iter"
	"unicode/utf8"

	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/nameset"
)

// Content has the names that Extract finds in a set of files. Of a stylesheet it also has
// what reads a CSS variable with capital letters, such as `VAR(--x)`. That means something to
// a [tailwind4.Compiler] only if it corrects what Tailwind gets wrong.
type Content struct{ names *nameset.Set }

// NewContent returns an empty Content.
func NewContent() *Content { return &Content{nameset.New()} }

// Set records the text of a file, in place of what it held before. The extension
// has no dot. Several goroutines can call Set at once, for different files.
func (c *Content) Set(file string, text []byte, extension string) {
	c.names.Set(file, names(text, extension, usedInAnyCase))
}

// Remove forgets a file.
func (c *Content) Remove(file string) { c.names.Remove(file) }

// Names returns the names in all files, in no order.
func (c *Content) Names() []string { return c.names.Names() }

// names goes through the names in a text, and can come to one again and again.
// A compiled program and the like have none. used goes through those of a stylesheet.
func names(text []byte, extension string, used func(css string) iter.Seq[string]) iter.Seq[string] {
	if filekind.HasNoClasses(text) {
		return func(func(string) bool) {}
	}
	found := namesIn
	if extension == "css" {
		found = used
	}
	in := string(preprocess(text, extension))
	if utf8.ValidString(in) {
		return found(in)
	}
	return func(yield func(string) bool) {
		for name := range found(in) {
			if utf8.ValidString(name) && !yield(name) {
				return
			}
		}
	}
}
