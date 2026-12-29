package go4wind

import (
	"path/filepath"
	"strconv"

	"github.com/gav4you/go4wind/internal/filekind"
)

// This file finds className="flex" in templ and in HTML, where it stays from a component
// for React that somebody copied. Browsers don't know this attribute, so the element has
// none of these classes, although all of them are in the CSS.

const className = "className"

// classNameAt returns where the element has its classes in className while nothing makes
// a class of it, or -1.
func (b *box) classNameAt() int {
	switch ext := filepath.Ext(b.file); ext {
	case ".jsx", ".ts", ".mts", ".cts", ".tsx", ".mdx", ".vue", ".svelte", ".astro", ".go": // a program can write files for React
		return -1
	default:
		_, isKnown := displayOf[b.tag] // others can be components
		at := b.attrAt(className)
		if filekind.IsScript(ext) || !isKnown || at < 0 {
			return -1
		}
		return b.start + at
	}
}

// unknownAttr returns the problem with className on an element, if it has one.
func (c *checker) unknownAttr(b *box) (pos int, p Problem, ok bool) {
	pos = b.classNameAt()
	return pos, Problem{
		Class:   className,
		Message: strconv.Quote(className) + " gives this <" + b.tag + `> no classes, because only React knows it; write "class"`,
	}, pos >= 0 && !c.isIgnored(className)
}
