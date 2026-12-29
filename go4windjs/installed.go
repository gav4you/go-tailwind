package go4windjs

// Projects that have the package postcss installed. Their plugins make nodes
// with it and put them together with the nodes that a variant function gets, so
// those must be nodes of the package too: this file makes them, and takes over
// what the plugin did.

import (
	"path/filepath"

	"github.com/dop251/goja"

	"github.com/gav4you/go4wind/tailwind"
)

// installedPostCSS is the postcss that Tailwind would use in the project, or
// nil when there is none.
func (e *engine) installedPostCSS() *goja.Object {
	if e.postcssKnown {
		return e.postcss
	}
	e.postcssKnown = true
	from := e.tailwind()
	if _, src := e.find(from, "postcss", false); src != nil {
		e.postcss, _ = e.require(from, "postcss").(*goja.Object)
	}
	return e.postcss
}

// tailwind stands for a file of the package tailwindcss, to find what Tailwind
// itself would import. Without that package it is the config.
func (e *engine) tailwind() *module {
	from := e.files[0]
	if file, src := e.find(from, "tailwindcss/package.json", false); src != nil {
		m := &module{file: filepath.Join(filepath.Dir(file), "index.js"), name: from.name}
		if !e.v4 {
			m.loader = node
		}
		return m
	}
	return from
}

// isLineClamp reports whether o is the plugin @tailwindcss/line-clamp that
// Tailwind finds, see tailwind.LineClamp.
func (e *engine) isLineClamp(o *goja.Object) bool {
	file, src := e.find(e.tailwind(), "@tailwindcss/line-clamp", false)
	m := e.modules[file]
	return src != nil && m != nil && m.exports() == goja.Value(o)
}

// apiPostCSS is the property postcss of the plugin API.
func (e *engine) apiPostCSS() goja.Value {
	if p := e.installedPostCSS(); p != nil {
		return p
	}
	return e.builtin(e.files[0], "postcss").exports
}

// container is the object for the root with the rules that a variant changes.
func (e *engine) container(root *tailwind.Node) goja.Value {
	if o, ok := root.Object.(*goja.Object); ok {
		return o
	}
	if e.installedPostCSS() == nil {
		return e.nodeObject(root)
	}
	o := e.newForeign(root)
	root.Object = o
	e.containers = append(e.containers, root)
	return o
}

// closeContainers takes over what plugins did to the containers that they got
// after the first n.
func (e *engine) closeContainers(n int) {
	for _, root := range e.containers[n:] {
		from := e.foreignNode(root.Object.(*goja.Object))
		from.Object, from.Parent = nil, root.Parent
		*root = *from
		for _, c := range root.Nodes {
			c.Parent = root
		}
	}
	e.containers = e.containers[:n]
	if n == 0 {
		e.marked = nil
	}
}

// newForeign makes a node of the package postcss that is like n.
func (e *engine) newForeign(n *tailwind.Node) *goja.Object {
	f, _ := goja.AssertFunction(e.postcss.Get(typeOf(n.Type).function))
	from, props := &cssObject{e: e, n: n}, e.vm.NewObject()
	for _, k := range from.Keys() {
		if k != "type" && k != "parent" && k != "raws" && k != "nodes" {
			set(props, k, from.Get(k))
		}
	}
	o := e.call(f, props).(*goja.Object)
	raws := o.Get("raws").(*goja.Object)
	own := &cssRaws{e, n}
	for _, k := range own.Keys() {
		set(raws, k, own.Get(k))
	}
	// What the build knows about the node stays with it, and with its copies.
	marks := e.vm.NewObject()
	set(marks, "node", len(e.marked))
	set(raws, "tailwind", marks)
	e.marked = append(e.marked, n)
	if from.Has("nodes") {
		// Not with append(), which would change the space around them.
		list := make([]any, len(n.Nodes))
		for i, c := range n.Nodes {
			child := e.newForeign(c)
			set(child, "parent", o)
			list[i] = child
		}
		set(o, "nodes", e.vm.NewArray(list...))
	}
	return o
}

// copyMarks gives n what the build knew about the node with these raws, or
// about the one that it is a copy of.
func (e *engine) copyMarks(n *tailwind.Node, raws *goja.Object) {
	if marks, ok := raws.Get("tailwind").(*goja.Object); ok {
		if v := marks.Get("node"); v != nil && goja.IsNumber(v) {
			if i := v.ToInteger(); i >= 0 && i < int64(len(e.marked)) {
				n.CopyMarks(e.marked[i])
			}
		}
	}
}

// isForeign reports whether o is a node of a package postcss.
func (e *engine) isForeign(o *goja.Object) bool {
	if o.ClassName() != "Object" || ownNode(o) != nil {
		return false
	}
	t := o.Get("type")
	return t != nil && goja.IsString(t) && isFunction(o.Get("cleanRaws"))
}

// foreignNode makes a node of the build that is like one of the package postcss.
func (e *engine) foreignNode(o *goja.Object) *tailwind.Node {
	props := e.vm.NewObject()
	for _, k := range []string{"selector", "name", "params", "prop", "value", "important", "text", "raws"} {
		if v := o.Get(k); !isNullish(v) {
			set(props, k, v)
		}
	}
	n := e.newNode(o.Get("type").String(), props)
	if list, ok := o.Get("nodes").(*goja.Object); ok {
		n.HasBody = n.Type == tailwind.AtRuleNode
		e.vm.ForOf(list, func(v goja.Value) bool {
			child := e.foreignNode(v.(*goja.Object))
			child.Parent = n
			n.Nodes = append(n.Nodes, child)
			return true
		})
	}
	return n
}
