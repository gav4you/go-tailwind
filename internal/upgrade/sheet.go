package upgrade

import (
	"slices"

	"github.com/gav4you/go4wind/tailwind"
)

// Port of stylesheet.ts and utils/walk.ts.

// sheet is a stylesheet of the project.
type sheet struct {
	file string // its full path, or empty
	root *tailwind.Node

	// isRoot says that the CSS of Tailwind is in this one, so that the config belongs to it.
	isRoot bool
	config string // the path of the config, or empty

	parents, children []connection
	// cannotChange says that it is imported both as utilities and as other CSS.
	cannotChange bool
	extension    string // what its name ends with

	hasConfig []string // the configs whose CSS is in it
}

// connection is an `@import` of one stylesheet by another. The layers are those that the
// import names.
type connection struct {
	sheet  *sheet
	layers []string
}

// parse reads a stylesheet.
func parse(css string) (root *tailwind.Node, err error) {
	defer func() {
		switch e := recover().(type) {
		case nil:
		case *tailwind.BuildError:
			err = e
		default:
			panic(e)
		}
	}()
	return tailwind.ParseCSS(css), nil
}

func parents(s *sheet) []connection  { return s.parents }
func children(s *sheet) []connection { return s.children }

// follow calls f for all sheets that are connected with s, those furthest away first, with
// the connections up to there. Port of walkDepth.
func (s *sheet) follow(connections func(*sheet) []connection, f func(path []connection)) {
	var walk func(s *sheet, path []connection)
	walk = func(s *sheet, path []connection) {
		for _, c := range connections(s) {
			path := append(slices.Clip(path), c)
			walk(c.sheet, path)
			f(path)
		}
	}
	walk(s, nil)
}

// layers returns the layers that the sheet is imported into, by others that are imported
// themselves too.
func (s *sheet) layers() []string {
	var layers []string
	for _, path := range s.pathsToRoot() {
		for _, c := range path {
			for _, layer := range c.layers {
				if !slices.Contains(layers, layer) {
					layers = append(layers, layer)
				}
			}
		}
	}
	return layers
}

// pathsToRoot returns the ways from the sheet to those that nothing imports.
func (s *sheet) pathsToRoot() (paths [][]connection) {
	s.follow(parents, func(path []connection) {
		if len(path[len(path)-1].sheet.parents) == 0 {
			paths = append(paths, path)
		}
	})
	return paths
}

// isUtilityLayer reports whether what is in this layer becomes utilities.
func isUtilityLayer(name string) bool { return name == "utilities" || name == "components" }

// ---- nodes ----

// marks are what the changes to a stylesheet remember about a node. The tool has them in
// its raws.
type marks struct {
	// pretty says that the node needs to be formatted, because it wasn't there before.
	pretty bool
	// addedLayer says of an `@import` that its `layer(…)` is new.
	addedLayer bool
	// imports is the sheet that an `@import` names, and before what it said at first.
	imports *sheet
	before  string
}

// CloneFor gives a copy of a node the same marks. [tailwind.Node.Clone] calls it.
func (m *marks) CloneFor(clone *tailwind.Node) {
	c := *m
	clone.Object = &c
}

// mark returns the marks of a node, to change them.
func mark(n *tailwind.Node) *marks {
	m, ok := n.Object.(*marks)
	if !ok {
		m = &marks{}
		n.Object = m
	}
	return m
}

// marksOf returns the marks of a node, to read them.
func marksOf(n *tailwind.Node) marks {
	if m, ok := n.Object.(*marks); ok {
		return *m
	}
	return marks{}
}

// walk calls f for all nodes in n, each before those in it, until it returns false. f can
// add, move and remove nodes meanwhile. It is Container#walk of PostCSS.
func walk(n *tailwind.Node, f func(*tailwind.Node) bool) bool {
	return n.Each(func(c *tailwind.Node, _ int) bool { return f(c) && walk(c, f) })
}

// walkAtRules calls f for the at-rules in n with a name, or for all without one.
func walkAtRules(n *tailwind.Node, name string, f func(*tailwind.Node) bool) bool {
	return walk(n, func(c *tailwind.Node) bool { return !isAtRule(c, name) || f(c) })
}

// each is [walkAtRules] with a function that sees all of them.
func each(n *tailwind.Node, name string, f func(*tailwind.Node)) {
	walkAtRules(n, name, func(c *tailwind.Node) bool { f(c); return true })
}

func isAtRule(n *tailwind.Node, name string) bool {
	return n.Type == tailwind.AtRuleNode && (name == "" || n.Name == name)
}

// walkInto calls f for the nodes in n, and for those in one of them if f returns true for it.
func walkInto(n *tailwind.Node, f func(*tailwind.Node) bool) {
	n.Each(func(c *tailwind.Node, _ int) bool {
		if f(c) {
			walkInto(c, f)
		}
		return true
	})
}

// walkDeep calls f for all nodes in n, each after those in it.
func walkDeep(n *tailwind.Node, f func(*tailwind.Node)) {
	n.Each(func(c *tailwind.Node, _ int) bool {
		walkDeep(c, f)
		f(c)
		return true
	})
}

// replace puts nodes in place of another one. It is Node#replaceWith of PostCSS.
func replace(n *tailwind.Node, nodes ...*tailwind.Node) {
	if parent := n.Up(); parent != nil {
		parent.InsertBefore(n, slices.Clone(nodes)...)
		n.Remove()
	}
}

// before returns the node in front of n, or nil.
func before(n *tailwind.Node) *tailwind.Node { return beside(n, -1) }

// after returns the node behind n, or nil.
func after(n *tailwind.Node) *tailwind.Node { return beside(n, 1) }

func beside(n *tailwind.Node, by int) *tailwind.Node {
	parent := n.Up()
	if parent == nil {
		return nil
	}
	if i := parent.Index(n) + by; i >= 0 && i < len(parent.Nodes) {
		return parent.Nodes[i]
	}
	return nil
}

// statement is an at-rule without braces.
func statement(name, params string) *tailwind.Node {
	return &tailwind.Node{Type: tailwind.AtRuleNode, Name: name, Params: params}
}
