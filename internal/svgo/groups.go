package svgo

// The steps for hidden elements, shapes and groups.

import (
	"slices"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// removeHiddenElems removes the elements that nobody can see.
func (m *image) removeHiddenElems() {
	var apart []*node // are only seen where something refers to them
	var removedIDs []string
	remove := func(n *node) {
		if id, ok := n.lookup("id"); ok && n.parent.kind == element && n.parent.name == "defs" {
			removedIDs = append(removedIDs, id)
		}
		n.remove()
	}
	m.walk(func(n *node) bool {
		if data().ElemsGroups["nonRendering"][n.name] {
			if n.has("id") {
				apart = append(apart, n)
			} else {
				n.remove()
			}
			return false
		}
		if opacity, _ := n.style("opacity"); opacity == "0" {
			remove(n)
		}
		return true
	})

	var defs []*node
	uses := map[string][]*node{}
	referred := map[string]bool{}
	deoptimized := false
	m.walk(func(n *node) bool {
		if n.name == "style" && len(n.children) > 0 || n.hasScripts() {
			deoptimized = true
			return true
		}
		switch n.name {
		case "defs":
			defs = append(defs, n)
		case "use":
			for _, a := range n.attrs {
				if isHref(a.name) {
					id := a.value[min(1, len(a.value)):]
					uses[id] = append(uses[id], n)
				}
			}
		}
		if n.isHidden() {
			remove(n)
			return true
		}
		for _, a := range n.attrs {
			for _, id := range m.references(a) {
				referred[id] = true
			}
		}
		return true
	})
	for _, id := range removedIDs {
		for _, n := range uses[id] {
			n.remove()
		}
	}
	if !deoptimized {
		for _, n := range apart {
			if !referred[n.attr("id")] {
				n.remove()
			}
		}
	}
	for _, n := range defs {
		if len(n.children) == 0 {
			n.remove()
		}
	}
}

func (n *node) isHidden() bool {
	if visibility, _ := n.style("visibility"); visibility == "hidden" && !n.any(func(c *node) bool { return c.attr("visibility") == "visible" }) {
		return true
	}
	if display, _ := n.style("display"); display == "none" && n.name != "marker" {
		return true
	}
	zero := func(attrs ...string) bool {
		return slices.ContainsFunc(attrs, func(name string) bool { return n.attr(name) == "0" })
	}
	empty := len(n.children) == 0
	switch n.name {
	case "circle":
		return empty && zero("r")
	case "ellipse":
		return empty && zero("rx", "ry")
	case "rect":
		return empty && zero("width", "height")
	case "pattern", "image":
		return zero("width", "height")
	case "polyline", "polygon":
		return !n.has("points")
	case "path":
		commands := parsePath(n.attr("d"))
		_, start := n.style("marker-start")
		_, end := n.style("marker-end")
		return len(commands) == 0 || len(commands) == 1 && !start && !end
	}
	return false
}

var pointNumber = lazyregexp.New(`[-+]?(?:[0-9]*\.[0-9]+|[0-9]+\.?)(?:[eE][-+]?[0-9]+)?`)

// convertShapeToPath writes rectangles without round corners, lines and polygons
// as paths, which are shorter.
func (m *image) convertShapeToPath() {
	m.each(func(n *node) {
		number := func(name string) float64 { return jsmath.Number(n.attr(name)) }
		var path []command
		var used []string
		switch n.name {
		case "rect":
			if !n.has("width") || !n.has("height") || n.has("rx") || n.has("ry") {
				return
			}
			x, y, width, height := number("x"), number("y"), number("width"), number("height")
			path = []command{{'M', []float64{x, y}}, {'H', []float64{x + width}}, {'V', []float64{y + height}}, {'H', []float64{x}}, {'z', nil}}
			if sum := x - y + width - height; sum != sum {
				return
			}
			used = []string{"x", "y", "width", "height"}
		case "line":
			x1, y1, x2, y2 := number("x1"), number("y1"), number("x2"), number("y2")
			path = []command{{'M', []float64{x1, y1}}, {'L', []float64{x2, y2}}}
			if sum := x1 - y1 + x2 - y2; sum != sum {
				return
			}
			used = []string{"x1", "y1", "x2", "y2"}
		case "polyline", "polygon":
			if !n.has("points") {
				return
			}
			var numbers []float64
			for _, at := range pointNumber.FindAllStringIndex(n.attr("points"), -1) {
				numbers = append(numbers, jsmath.Number(n.attr("points")[at[0]:at[1]]))
			}
			if len(numbers) < 4 {
				n.remove()
				return
			}
			for point := range slices.Chunk(numbers, 2) {
				path = append(path, command{'L', point})
			}
			path[0].name = 'M'
			if n.name == "polygon" {
				path = append(path, command{'z', nil})
			}
			used = []string{"points"}
		default:
			return
		}
		n.name = "path"
		n.set("d", printPath(path, -1))
		n.del(used...)
	})
}

func (m *image) convertEllipseToCircle() {
	m.each(func(n *node) {
		if n.name != "ellipse" {
			return
		}
		radius := func(name string) string {
			if s := n.attr(name); s != "" {
				return s
			}
			return "0"
		}
		rx, ry := radius("rx"), radius("ry")
		if rx != ry && rx != "auto" && ry != "auto" {
			return
		}
		if rx == "auto" {
			rx = ry
		}
		n.name = "circle"
		n.del("rx", "ry")
		n.set("r", rx)
	})
}

// moveElemsAttrsToGroup gives a group the attributes that all elements in it
// have.
func (m *image) moveElemsAttrsToGroup() {
	if m.any(func(n *node) bool { return n.name == "style" }) {
		return
	}
	var move func(n *node)
	move = func(n *node) {
		for _, c := range n.children {
			move(c)
		}
		if n.name != "g" || len(n.children) <= 1 {
			return
		}
		var common []attr
		first, onlyPaths := true, true
		for _, c := range n.children {
			if c.kind != element {
				continue
			}
			onlyPaths = onlyPaths && data().PathElems[c.name]
			if first {
				common = slices.DeleteFunc(slices.Clone(c.attrs), func(a attr) bool { return !data().InheritableAttrs[a.name] })
			} else {
				common = slices.DeleteFunc(common, func(a attr) bool { return !slices.Contains(c.attrs, a) })
			}
			first = false
		}
		if n.has("clip-path") || n.has("mask") || onlyPaths {
			common = slices.DeleteFunc(common, func(a attr) bool { return a.name == "transform" })
		}
		for _, a := range common {
			if transform, ok := n.lookup("transform"); ok && a.name == "transform" {
				a.value = transform + " " + a.value
			}
			n.set(a.name, a.value)
			for _, c := range n.children {
				c.del(a.name)
			}
		}
	}
	move(m.node)
}

// moveGroupAttrsToElems gives the transform of a group to the paths, texts and
// groups in it, if there is nothing else.
func (m *image) moveGroupAttrsToElems() {
	m.each(func(n *node) {
		transform, ok := n.lookup("transform")
		if n.name != "g" || !ok || len(n.children) == 0 ||
			slices.ContainsFunc(n.attrs, func(a attr) bool {
				return data().ReferencesProps[a.name] && urlReference.MatchString(a.value)
			}) ||
			slices.ContainsFunc(n.children, func(c *node) bool {
				return c.kind != element || !data().PathElems[c.name] && c.name != "g" && c.name != "text" || c.has("id")
			}) {
			return
		}
		for _, c := range n.children {
			if own, ok := c.lookup("transform"); ok {
				c.set("transform", transform+" "+own)
			} else {
				c.set("transform", transform)
			}
		}
		n.del("transform")
	})
}

// collapseGroups removes the groups that do nothing, or nothing more than their
// only element could do.
func (m *image) collapseGroups() {
	animation := data().ElemsGroups["animation"]
	var collapse func(n *node)
	collapse = func(n *node) {
		// The elements of a group come in its place, and are visited again but for
		// the first one.
		for i := 0; i < len(n.children); i++ {
			collapse(n.children[i])
		}
		if n.name != "g" || len(n.children) == 0 || n.parent.kind == document || n.parent.name == "switch" {
			return
		}
		if len(n.children) == 1 && n.canCollapseInto(n.children[0]) {
			only := n.children[0]
			for _, a := range slices.Clone(n.attrs) {
				animates := func(c *node) bool { return animation[c.name] && c.attr("attributeName") == a.name }
				if animates(only) || only.any(animates) {
					return
				}
				own, ok := only.lookup(a.name)
				switch {
				case !ok || own == "inherit" && a.name != "transform":
					only.set(a.name, a.value)
				case a.name == "transform":
					only.set(a.name, a.value+" "+own)
				case !data().InheritableAttrs[a.name] && own != a.value:
					return
				}
				n.del(a.name)
			}
		}
		if len(n.attrs) > 0 || slices.ContainsFunc(n.children, func(c *node) bool { return c.kind == element && animation[c.name] }) {
			return
		}
		i := slices.Index(n.parent.children, n)
		n.parent.children = slices.Replace(n.parent.children, i, i+1, n.children...)
		for _, c := range n.children {
			c.parent = n.parent
		}
	}
	collapse(m.node)
}

func (n *node) canCollapseInto(c *node) bool {
	clips := n.has("clip-path") || n.has("mask")
	return c.kind == element && !c.has("id") && !n.has("filter") && !(n.has("class") && c.has("class")) &&
		(!clips || c.name == "g" && !n.has("transform") && !c.has("transform"))
}

// removeEmptyContainers removes groups and the like with nothing in them, the
// inner ones first.
func (m *image) removeEmptyContainers() {
	var clean func(n *node)
	clean = func(n *node) {
		n.children = slices.DeleteFunc(n.children, func(c *node) bool {
			clean(c)
			if c.kind != element || c.name == "svg" || !data().ElemsGroups["container"][c.name] || len(c.children) > 0 {
				return false
			}
			keep := n.name == "switch" || c.name == "pattern" && len(c.attrs) > 0 || c.name == "g" && c.has("filter") || c.name == "mask" && c.has("id")
			return !keep
		})
	}
	clean(m.node)
}
