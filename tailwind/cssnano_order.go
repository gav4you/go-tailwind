package tailwind

// cssnano's postcss-ordered-values: the parts of a shorthand in the order of
// the specification, so that more declarations are the same.

import (
	"slices"
	"strings"
)

var orderedValues = func() map[string]func(nodes []*vpNode) string {
	rules := map[string]func(nodes []*vpNode) string{
		"animation":       orderAnimation,
		"box-shadow":      orderBoxShadow,
		"columns":         orderColumns,
		"flex-flow":       orderFlexFlow,
		"grid-auto-flow":  orderGridAutoFlow,
		"grid-column-gap": orderGridGap,
		"grid-row-gap":    orderGridGap,
		"list-style":      orderListStyle,
		"transition":      orderTransition,
	}
	for _, prop := range []string{"border", "border-block", "border-inline", "border-block-end", "border-block-start",
		"border-inline-end", "border-inline-start", "border-top", "border-right", "border-bottom", "border-left",
		"outline", "column-rule"} {
		rules[prop] = orderBorder
	}
	for _, prop := range []string{"grid-column", "grid-row", "grid-row-start", "grid-row-end", "grid-column-start", "grid-column-end"} {
		rules[prop] = orderGridLines
	}
	return rules
}()

func (m *cssnano) orderValues(root *Node) {
	// A value gets the order of the first property that has it, whatever the
	// property is.
	cache := map[string]string{}
	eachValue(root, func(prop, value string) string {
		order := orderedValues[vendorUnprefixed(prop)]
		if order == nil {
			return value
		}
		if ordered, ok := cache[value]; ok {
			return ordered
		}
		nodes := vpParse(value)
		ordered := value
		if len(nodes) > 1 && !hasUnknownParts(nodes) {
			ordered = order(nodes)
		}
		cache[value] = ordered
		return ordered
	})
}

func hasUnknownParts(nodes []*vpNode) bool {
	found := false
	vpWalk(nodes, func(n *vpNode, _ int) bool {
		if n.typ == "comment" || isVariableFunction(n) || n.typ == "word" && strings.Contains(n.value, "___CSS_LOADER_IMPORT___") {
			found = true
		}
		return !found
	})
	return found
}

// orderArguments puts the nodes of each argument, but for the spaces, in the
// order of the slots that slot chooses for them.
func orderArguments(nodes []*vpNode, slot func(n *vpNode, slots [][]*vpNode) int) string {
	args := vpArguments(nodes)
	if len(args[0]) == 0 {
		return vpStringify(nodes)
	}
	var b strings.Builder
	for i, arg := range args {
		slots := make([][]*vpNode, 8)
		for _, n := range arg {
			if n.typ != "space" {
				at := slot(n, slots)
				slots[at] = append(slots[at], n)
			}
		}
		for j, n := range slices.Concat(slots...) {
			if j > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(vpStringifyNode(n))
		}
		if len(arg) > 0 && i < len(args)-1 {
			b.WriteByte(',')
		}
	}
	return b.String()
}

func orderAnimation(nodes []*vpNode) string {
	return orderArguments(nodes, func(n *vpNode, slots [][]*vpNode) int {
		word := strings.ToLower(n.value)
		_, unit, isNumber := vpUnit(word)
		isTime := unit == "ms" || unit == "s"
		free := func(slot int, is bool) bool { return is && len(slots[slot]) == 0 }
		switch {
		case free(1, isTime):
			return 1
		case free(2, isTimingWord(word) || n.typ == "function" && (word == "steps" || word == "cubic-bezier" || word == "frames")):
			return 2
		case free(3, isTime):
			return 3
		case free(4, word == "infinite" || isNumber && unit == ""):
			return 4
		case free(5, word == "normal" || word == "reverse" || word == "alternate" || word == "alternate-reverse"):
			return 5
		case free(6, word == "none" || word == "forwards" || word == "backwards" || word == "both"):
			return 6
		case free(7, word == "running" || word == "paused"):
			return 7
		}
		return 0 // the name
	})
}

func isTimingWord(word string) bool {
	switch word {
	case "ease", "ease-in", "ease-in-out", "ease-out", "linear", "step-end", "step-start":
		return true
	}
	return false
}

func orderTransition(nodes []*vpNode) string {
	return orderArguments(nodes, func(n *vpNode, slots [][]*vpNode) int {
		word := strings.ToLower(n.value)
		_, _, isNumber := vpUnit(n.value)
		switch {
		case vpIsFunction(n, "steps", "cubic-bezier"):
			return 2
		case isNumber && len(slots[1]) == 0:
			return 1
		case isNumber:
			return 3
		case isTimingWord(word):
			return 2
		}
		return 0
	})
}

func orderBoxShadow(nodes []*vpNode) string {
	if slices.ContainsFunc(nodes, func(n *vpNode) bool {
		return n.typ == "function" && isMathName(vendorUnprefixed(strings.ToLower(n.value)))
	}) {
		return vpStringify(nodes)
	}
	return orderArguments(nodes, func(n *vpNode, _ [][]*vpNode) int {
		if _, _, ok := vpUnit(n.value); ok {
			return 1
		}
		if strings.ToLower(n.value) == "inset" {
			return 0
		}
		return 2
	})
}

func orderBorder(nodes []*vpNode) string {
	width, style, color := "", "", ""
	for _, n := range nodes {
		switch word := strings.ToLower(n.value); n.typ {
		case "word":
			_, _, isNumber := vpUnit(word)
			switch word {
			case "none", "auto", "hidden", "dotted", "dashed", "solid", "double", "groove", "ridge", "inset", "outset":
				style = n.value
				continue
			case "thin", "medium", "thick":
				isNumber = true
			}
			switch {
			case !isNumber:
				color = n.value
			case width != "":
				width += " " + n.value
			default:
				width = n.value
			}
		case "function":
			if isMathName(word) {
				width = vpStringifyNode(n)
			} else {
				color = vpStringifyNode(n)
			}
		}
	}
	return jsTrim(width + " " + style + " " + color)
}

func orderColumns(nodes []*vpNode) string {
	var widths, other []string
	vpWalk(nodes, func(n *vpNode, _ int) bool {
		if n.typ == "word" {
			if _, unit, _ := vpUnit(n.value); unit != "" {
				widths = append(widths, n.value)
			} else {
				other = append(other, n.value)
			}
		}
		return true
	})
	if len(widths) == 1 && len(other) == 1 {
		return widths[0] + " " + other[0]
	}
	return vpStringify(nodes)
}

func orderFlexFlow(nodes []*vpNode) string {
	direction, wrap := "", ""
	vpWalk(nodes, func(n *vpNode, _ int) bool {
		switch strings.ToLower(n.value) {
		case "row", "row-reverse", "column", "column-reverse":
			direction = n.value
		case "nowrap", "wrap", "wrap-reverse":
			wrap = n.value
		}
		return true
	})
	return jsTrim(direction + " " + wrap)
}

func orderGridAutoFlow(nodes []*vpNode) string {
	front, back, known := "", "", false
	vpWalk(nodes, func(n *vpNode, _ int) bool {
		word := strings.ToLower(jsTrim(n.value))
		known = n.value == "dense" || word == "row" || word == "column"
		if n.value == "dense" {
			back = n.value
		} else if known {
			front = jsTrim(n.value)
		}
		return true
	})
	if known { // the last one is
		return front + " " + back
	}
	return vpStringify(nodes)
}

func orderGridGap(nodes []*vpNode) string {
	front, back := "", ""
	vpWalk(nodes, func(n *vpNode, _ int) bool {
		if n.value == "normal" {
			front = n.value
		} else {
			back += " " + n.value
		}
		return true
	})
	if front != "" {
		return front + " " + jsTrim(back)
	}
	return vpStringify(nodes)
}

func orderGridLines(nodes []*vpNode) string {
	lines := strings.Split(vpStringify(nodes), "/")
	for i, line := range lines {
		front, back := "", ""
		for _, word := range strings.Split(jsTrim(line), " ") {
			if word == "span" {
				front = word
			} else {
				back += " " + word
			}
		}
		lines[i] = front + " " + jsTrim(back)
	}
	if len(lines) == 1 {
		return lines[0]
	}
	return jsTrim(strings.Join(lines, " / "))
}

func orderListStyle(nodes []*vpNode) string {
	typ, position, image := "", "", ""
	vpWalk(nodes, func(n *vpNode, _ int) bool {
		switch {
		case n.typ == "function":
			image += " " + vpStringifyNode(n)
		case n.typ != "word":
		case n.value == "inside" || n.value == "outside":
			position += " " + n.value
		case n.value == "none" && slices.Contains(strings.Split(typ, " "), "none"):
			image += " " + n.value
		default:
			typ += " " + n.value
		}
		return true
	})
	return jsTrim(jsTrim(typ) + " " + jsTrim(position) + " " + jsTrim(image))
}
