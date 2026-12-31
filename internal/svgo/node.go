package svgo

import (
	"slices"
	"strings"
)

type kind uint8

const (
	document kind = iota
	element
	text
	cdata
	comment
	instruction
)

type node struct {
	kind     kind
	name     string // of an element or an instruction
	value    string // of the other kinds
	attrs    []attr
	children []*node
	parent   *node
	removed  bool
	path     []command     // see (*node).commands
	isNaN    bool          // svgo makes a path of NaN with its transform, which can't be read
	css      []declaration // of the attribute style, when it was styleOf
	styleOf  string
}

type attr struct{ name, value string }

// attr is the value of an attribute, "" if it isn't there.
func (n *node) attr(name string) string {
	v, _ := n.lookup(name)
	return v
}

func (n *node) has(name string) bool {
	_, ok := n.lookup(name)
	return ok
}

func (n *node) lookup(name string) (value string, ok bool) {
	for _, a := range n.attrs {
		if a.name == name {
			return a.value, true
		}
	}
	return "", false
}

// set gives an attribute a value. A new one becomes the last.
func (n *node) set(name, value string) {
	for i := range n.attrs {
		if n.attrs[i].name == name {
			n.attrs[i].value = value
			return
		}
	}
	n.attrs = append(n.attrs, attr{name, value})
}

func (n *node) del(names ...string) {
	n.delFunc(func(a attr) bool { return slices.Contains(names, a.name) })
}

func (n *node) delFunc(del func(a attr) bool) { n.attrs = slices.DeleteFunc(n.attrs, del) }

func (n *node) add(child *node) {
	child.parent = n
	n.children = append(n.children, child)
}

// remove takes n out of its parent. The parent gets a new slice, so a loop over
// the old one goes on.
func (n *node) remove() {
	if i := slices.Index(n.parent.children, n); i >= 0 {
		n.parent.children = slices.Concat(n.parent.children[:i], n.parent.children[i+1:])
	}
	n.removed = true
}

// walk calls enter for the elements in n, each before those in it. These are
// left out if enter returns false, or has removed the element.
func (n *node) walk(enter func(e *node) bool) {
	for _, c := range n.children {
		if c.kind == element && enter(c) && !c.removed {
			c.walk(enter)
		}
	}
}

// each calls f for all elements in n.
func (n *node) each(f func(e *node)) {
	n.walk(func(e *node) bool {
		f(e)
		return true
	})
}

// any says whether f is true for one of the elements in n.
func (n *node) any(f func(e *node) bool) bool {
	return slices.ContainsFunc(n.children, func(c *node) bool { return c.kind == element && (f(c) || c.any(f)) })
}

// drop removes the nodes for which f is true.
func (n *node) drop(f func(c *node) bool) {
	n.children = slices.DeleteFunc(n.children, f)
	for _, c := range n.children {
		c.drop(f)
	}
}

// keepsSpace says whether white space counts in n.
func (n *node) keepsSpace() bool { return data().TextElems[n.name] }

func (n *node) print(b *strings.Builder) {
	switch n.kind {
	case document:
		for _, c := range n.children {
			c.print(b)
		}
	case element:
		b.WriteString("<" + n.name)
		for _, a := range n.attrs {
			b.WriteString(" " + a.name + `="`)
			_, _ = escapeAttr.WriteString(b, a.value)
			b.WriteByte('"')
		}
		if len(n.children) == 0 {
			b.WriteString("/>")
			return
		}
		b.WriteByte('>')
		for _, c := range n.children {
			c.print(b)
		}
		b.WriteString("</" + n.name + ">")
	case text:
		_, _ = escapeText.WriteString(b, n.value)
	case cdata:
		b.WriteString("<![CDATA[" + n.value + "]]>")
	case comment:
		b.WriteString("<!--" + n.value + "-->")
	case instruction:
		b.WriteString("<?" + n.name + " " + n.value + "?>")
	}
}

var (
	escapeAttr = strings.NewReplacer("&", "&amp;", `"`, "&quot;", "<", "&lt;", ">", "&gt;")
	escapeText = strings.NewReplacer("&", "&amp;", "'", "&apos;", `"`, "&quot;", "<", "&lt;", ">", "&gt;")
)
