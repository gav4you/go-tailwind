package svgo

// The steps that remove or shorten what an image doesn't need: comments,
// unknown attributes, long names and numbers.

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

func (m *image) removeDoctype() {
	m.drop(func(n *node) bool { return n.kind == doctype })
}

func (m *image) removeXMLProcInst() {
	m.drop(func(n *node) bool { return n.kind == instruction && n.name == "xml" })
}

func (m *image) removeComments() {
	m.drop(func(n *node) bool { return n.kind == comment && !strings.HasPrefix(n.value, "!") })
}

func (m *image) removeMetadata() {
	m.drop(func(n *node) bool { return n.kind == element && n.name == "metadata" })
}

func (m *image) removeTitle() {
	m.drop(func(n *node) bool { return n.kind == element && n.name == "title" })
}

func (m *image) removeDesc() {
	m.drop(func(n *node) bool {
		if n.kind != element || n.name != "desc" {
			return false
		}
		if len(n.children) == 0 {
			return true
		}
		first := n.children[0]
		return first.kind == text && (strings.HasPrefix(first.value, "Created with") || strings.HasPrefix(first.value, "Created using"))
	})
}

func (m *image) removeEmptyText() {
	m.drop(func(n *node) bool {
		return n.kind == element && ((n.name == "text" || n.name == "tspan") && len(n.children) == 0 || n.name == "tref" && !n.has("xlink:href"))
	})
}

// removeEditorsNSData removes the namespaces of Inkscape and the like, and what
// has their prefix.
func (m *image) removeEditorsNSData() {
	prefixes := names{}
	foreign := func(name string) bool {
		prefix, _, ok := strings.Cut(name, ":")
		return ok && prefixes[prefix]
	}
	m.walk(func(n *node) bool {
		if n.name == "svg" {
			n.delFunc(func(a attr) bool {
				prefix, ok := strings.CutPrefix(a.name, "xmlns:")
				if !ok || !data().EditorNamespaces[a.value] {
					return false
				}
				prefixes[prefix] = true
				return true
			})
		}
		n.delFunc(func(a attr) bool { return foreign(a.name) })
		if foreign(n.name) {
			n.remove()
		}
		return true
	})
}

var (
	newlineInText = lazyregexp.New(`(` + notSpaceRE + `)\r?\n(` + notSpaceRE + `)`)
	newline       = lazyregexp.New(`\r?\n`)
	manySpaces    = lazyregexp.New(spaceRE + `{2,}`)
)

// cleanupAttrs removes the line breaks and the white space that values don't
// need. Where a letter is all there is between two breaks, the second one goes
// without a space in its place, as in svgo.
func (m *image) cleanupAttrs() {
	m.each(func(n *node) {
		for i, a := range n.attrs {
			s := a.value
			if strings.Contains(s, "\n") {
				s = newlineInText.ReplaceAllString(s, "$1 $2")
				s = newline.ReplaceAllString(s, "")
			}
			n.attrs[i].value = manySpaces.ReplaceAllString(trim(s), " ")
		}
	})
}

// removeUselessDefs removes from <defs> what can't be referred to.
func (m *image) removeUselessDefs() {
	m.walk(func(n *node) bool {
		if n.name != "defs" {
			if data().ElemsGroups["nonRendering"][n.name] && !n.has("id") {
				n.remove()
			}
			return true
		}
		var useful []*node
		var collect func(in *node)
		collect = func(in *node) {
			for _, c := range in.children {
				if c.kind != element {
					continue
				}
				if c.has("id") || c.name == "style" {
					useful = append(useful, c)
				} else {
					collect(c)
				}
			}
		}
		collect(n)
		if len(useful) == 0 {
			n.remove()
		}
		n.children = nil
		for _, c := range useful {
			n.add(c)
		}
		return true
	})
}

var (
	viewBoxSeparator = lazyregexp.New(spaceRE + `,?` + spaceRE + `*|,` + spaceRE + `*`)
	numericValue     = lazyregexp.New(`^([-+]?[0-9]*\.?[0-9]+(?:[eE][-+]?[0-9]+)?)(px|pt|pc|mm|cm|m|in|ft|em|ex|%)?$`)
)

// pixels is how many of them the absolute units have.
var pixels = func() map[string]float64 {
	inch := 96.0
	return map[string]float64{"cm": inch / 2.54, "mm": inch / 25.4, "in": inch, "pt": inch / 72, "pc": 16, "px": 1}
}()

// cleanupNumericValues rounds numbers to three digits, and writes lengths
// without a unit where that is shorter.
func (m *image) cleanupNumericValues() {
	m.each(func(n *node) {
		if viewBox, ok := n.lookup("viewBox"); ok {
			numbers := viewBoxSeparator.Split(viewBox, -1)
			for i, s := range numbers {
				if x := jsmath.Number(s); x == x {
					numbers[i] = jsmath.Format(jsmath.Fixed(x, 3))
				}
			}
			n.set("viewBox", strings.Join(numbers, " "))
		}
		for i, a := range n.attrs {
			match := numericValue.FindStringSubmatch(a.value)
			if match == nil || a.name == "version" {
				continue
			}
			x, unit := jsmath.Number(match[1]), match[2]
			number := jsmath.Fixed(x, 3)
			if perUnit, ok := pixels[unit]; ok {
				if px := jsmath.Fixed(perUnit*x, 3); len(jsmath.Format(px)) < len(a.value) {
					number, unit = px, ""
				}
			}
			if unit == "px" {
				unit = ""
			}
			n.attrs[i].value = formatNumber(number) + unit
		}
	})
}

// formatNumber prints a number without a 0 before the point.
func formatNumber(x float64) string {
	s := jsmath.Format(x)
	if rest, ok := strings.CutPrefix(s, "0."); ok {
		return "." + rest
	}
	if rest, ok := strings.CutPrefix(s, "-0."); ok {
		return "-." + rest
	}
	return s
}

const (
	colorPart  = `([+-]?(?:[0-9]*\.[0-9]+|[0-9]+\.?)%?)`
	colorComma = spaceRE + `*,` + spaceRE + `*`
)

var rgbColor = lazyregexp.New(`^rgb\(` + spaceRE + `*` + colorPart + colorComma + colorPart + colorComma + colorPart + spaceRE + `*\)$`)

// convertColors writes a colour as #rrggbb, #rgb or a name, what is shortest.
func (m *image) convertColors() {
	m.each(func(n *node) {
		for i, a := range n.attrs {
			if !data().ColorsProps[a.name] {
				continue
			}
			color := a.value
			if hex, ok := data().ColorsNames[strings.ToLower(color)]; ok {
				color = hex
			}
			if match := rgbColor.FindStringSubmatch(color); match != nil {
				color = "#"
				for _, s := range match[1:] {
					number, percent := strings.CutSuffix(s, "%")
					x := jsmath.Number(number)
					if percent {
						x = jsmath.Round(x * 2.55)
					}
					color += fmt.Sprintf("%02X", int(max(0, min(x, 255))))
				}
			}
			if len(color) == 7 && color[0] == '#' && color[1] == color[2] && color[3] == color[4] && color[5] == color[6] && strings.Trim(color[1:], "0123456789abcdefABCDEF") == "" {
				color = "#" + color[1:2] + color[3:4] + color[5:6]
			}
			if name, ok := data().ColorsShortNames[strings.ToLower(color)]; ok {
				color = name
			}
			n.attrs[i].value = color
		}
	})
}

// removeUnknownsAndDefaults removes elements and attributes that SVG doesn't
// have, and attributes with the value that they would have anyway.
func (m *image) removeUnknownsAndDefaults() {
	m.dropStandalone()
	m.walk(func(n *node) bool {
		if n.name == "foreignObject" {
			return false
		}
		if strings.Contains(n.name, ":") {
			return true
		}
		rules := data().Elems[n.name]
		parent := n.parent
		if parent.kind == element {
			if in := data().Elems[parent.name]; in != nil && in.hasContent() {
				if !in.allowsElement(n.name) {
					n.remove()
					return true
				}
			} else if rules == nil {
				n.remove()
				return true
			}
		}
		for _, a := range slices.Clone(n.attrs) {
			if a.name == "xmlns" || strings.HasPrefix(a.name, "data-") || strings.HasPrefix(a.name, "aria-") {
				continue
			}
			if prefix, _, ok := strings.Cut(a.name, ":"); ok && prefix != "xml" && prefix != "xlink" {
				continue
			}
			if rules != nil && !rules.allowsAttr(a.name) {
				n.del(a.name)
			}
			if n.has("id") {
				continue
			}
			inherited, ok := parent.style(a.name)
			if !ok && rules != nil {
				if value, ok := rules.defaultValue(a.name); ok && value == a.value {
					n.del(a.name)
				}
			}
			if ok && inherited == a.value && !data().PresentationNonInheritableGroupAttrs[a.name] {
				n.del(a.name)
			}
		}
		return true
	})
}

var standalone = lazyregexp.New(spaceRE + `*standalone` + spaceRE + `*=` + spaceRE + `*(?:"no"|'no')`)

// dropStandalone takes standalone="no" out of the instructions that are left.
func (n *node) dropStandalone() {
	for _, c := range n.children {
		if c.kind == instruction {
			if at := standalone.FindStringIndex(c.value); at != nil {
				c.value = c.value[:at[0]] + c.value[at[1]:]
			}
		}
		if c.kind == element && c.name != "foreignObject" {
			c.dropStandalone()
		}
	}
}

// removeNonInheritableGroupAttrs removes the attributes of <g> that do nothing
// there and that the elements in it don't get.
func (m *image) removeNonInheritableGroupAttrs() {
	m.each(func(n *node) {
		if n.name == "g" {
			n.delFunc(func(a attr) bool {
				return isPresentation(a.name) && !data().InheritableAttrs[a.name] && !data().PresentationNonInheritableGroupAttrs[a.name]
			})
		}
	})
}

// removeUselessStrokeAndFill removes how a line would look that isn't drawn.
func (m *image) removeUselessStrokeAndFill() {
	if m.any(func(n *node) bool { return n.name == "style" || n.hasScripts() }) {
		return
	}
	m.walk(func(n *node) bool {
		if n.has("id") {
			return false
		}
		if !data().ElemsGroups["shape"][n.name] {
			return true
		}
		stroke, hasStroke := n.style("stroke")
		fill, hasFill := n.style("fill")
		strokeOpacity, _ := n.style("stroke-opacity")
		strokeWidth, _ := n.style("stroke-width")
		fillOpacity, _ := n.style("fill-opacity")
		_, hasMarker := n.style("marker-end")
		parentStroke, parentHasStroke := n.parent.style("stroke")
		if (!hasStroke || stroke == "none" || strokeOpacity == "0" || strokeWidth == "0") && (strokeWidth == "0" || !hasMarker) {
			n.delFunc(func(a attr) bool { return strings.HasPrefix(a.name, "stroke") })
			if parentHasStroke && parentStroke != "none" {
				n.set("stroke", "none")
			}
		}
		if fill == "none" || fillOpacity == "0" {
			n.delFunc(func(a attr) bool { return strings.HasPrefix(a.name, "fill-") })
			if !hasFill || fill != "none" {
				n.set("fill", "none")
			}
		}
		return true
	})
}

var viewBoxSpaces = lazyregexp.New(`[ ,]+`)

// removeViewBox removes a viewBox that says the same as width and height.
func (m *image) removeViewBox() {
	m.each(func(n *node) {
		if n.name != "svg" && n.name != "pattern" && n.name != "symbol" || n.name == "svg" && n.parent.kind != document {
			return
		}
		viewBox, ok := n.lookup("viewBox")
		width, ok2 := n.lookup("width")
		height, ok3 := n.lookup("height")
		if !ok || !ok2 || !ok3 {
			return
		}
		numbers := viewBoxSpaces.Split(viewBox, -1)
		if len(numbers) >= 4 && numbers[0] == "0" && numbers[1] == "0" && numbers[2] == strings.TrimSuffix(width, "px") && numbers[3] == strings.TrimSuffix(height, "px") {
			n.del("viewBox")
		}
	})
}

func (m *image) removeEmptyAttrs() {
	m.each(func(n *node) {
		// An empty one of these is false.
		n.delFunc(func(a attr) bool { return a.value == "" && !data().AttrsGroups["conditionalProcessing"][a.name] })
	})
}

func (m *image) removeUnusedNS() {
	unused := map[string]bool{}
	use := func(name string) {
		if prefix, _, ok := strings.Cut(name, ":"); ok {
			delete(unused, prefix)
		}
	}
	for _, root := range m.children {
		if root.kind != element {
			continue
		}
		if root.name == "svg" {
			for _, a := range root.attrs {
				if name, ok := strings.CutPrefix(a.name, "xmlns:"); ok {
					unused[name] = true
				}
			}
		}
		count := func(n *node) {
			use(n.name)
			for _, a := range n.attrs {
				use(a.name)
			}
		}
		count(root)
		root.each(count)
		if root.name == "svg" {
			root.delFunc(func(a attr) bool {
				name, ok := strings.CutPrefix(a.name, "xmlns:")
				return ok && unused[name]
			})
		}
	}
}

var attrOrder = []string{"id", "width", "height", "x", "x1", "x2", "y", "y1", "y2", "cx", "cy", "r", "fill", "stroke", "marker", "d", "points"}

// sortAttrs puts the attributes in an order that compresses well.
func (m *image) sortAttrs() {
	rank := func(name string) int {
		switch {
		case name == "xmlns":
			return -4
		case strings.HasPrefix(name, "xmlns:"):
			return -3
		case strings.Contains(name, ":"):
			return -2
		}
		return -1
	}
	place := func(name string) int {
		first, _, _ := strings.Cut(name, "-")
		if i := slices.Index(attrOrder, first); i >= 0 {
			return i
		}
		return len(attrOrder)
	}
	m.each(func(n *node) {
		slices.SortStableFunc(n.attrs, func(a, b attr) int {
			return cmp.Or(rank(a.name)-rank(b.name), place(a.name)-place(b.name), strings.Compare(a.name, b.name))
		})
	})
}

// sortDefsChildren puts the elements that there are most of first.
func (m *image) sortDefsChildren() {
	m.each(func(n *node) {
		if n.name != "defs" {
			return
		}
		count := map[string]int{}
		for _, c := range n.children {
			if c.kind == element {
				count[c.name]++
			}
		}
		slices.SortStableFunc(n.children, func(a, b *node) int {
			if a.kind != element || b.kind != element {
				return 0
			}
			return cmp.Or(count[b.name]-count[a.name], len(b.name)-len(a.name), strings.Compare(b.name, a.name))
		})
	})
}
