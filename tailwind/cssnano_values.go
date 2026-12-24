package tailwind

// The plugins of cssnano that change the values of declarations, but for
// postcss-merge-longhand, postcss-calc and postcss-svgo. The original remembers
// what it made of each value; only postcss-ordered-values depends on it.

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// ---- postcss-value-parser: unit.js, walk.js and cssnano-utils ----

// vpUnit splits a word that starts with a number.
func vpUnit(s string) (number, unit string, ok bool) {
	digit := func(i int) bool { return i < len(s) && '0' <= s[i] && s[i] <= '9' }
	is := func(i int, set string) bool { return i < len(s) && strings.IndexByte(set, s[i]) >= 0 }
	i := 0
	digits := func() {
		for digit(i) {
			i++
		}
	}
	if is(0, "+-") {
		i = 1
	}
	if !digit(i) && !(is(i, ".") && digit(i+1)) {
		return "", "", false
	}
	digits()
	if is(i, ".") && digit(i+1) {
		i++
		digits()
	}
	if is(i, "eE") {
		if digit(i + 1) {
			i++
			digits()
		} else if is(i+1, "+-") && digit(i+2) {
			i += 2
			digits()
		}
	}
	return s[:i], s[i:], true
}

// vpWalk calls f for the nodes and for those in functions, unless f returned
// false for the function.
func vpWalk(nodes []*vpNode, f func(n *vpNode, i int) bool) {
	for i, n := range nodes {
		if f(n, i) && n.typ == "function" {
			vpWalk(n.nodes, f)
		}
	}
}

// vpWalkUp is vpWalk that calls f for a function after those in it.
func vpWalkUp(nodes []*vpNode, f func(n *vpNode, i int)) {
	for i, n := range nodes {
		if n.typ == "function" {
			vpWalkUp(n.nodes, f)
		}
		f(n, i)
	}
}

// vpArguments splits nodes at commas, slashes and colons.
func vpArguments(nodes []*vpNode) [][]*vpNode {
	list := make([][]*vpNode, 1)
	for _, n := range nodes {
		if n.typ == "div" {
			list = append(list, nil)
		} else {
			list[len(list)-1] = append(list[len(list)-1], n)
		}
	}
	return list
}

func vpSpace() *vpNode { return &vpNode{typ: "space", value: " "} }

func isVariableFunction(n *vpNode) bool {
	return vpIsFunction(n, "var", "env", "constant")
}

func isMathFunction(n *vpNode) bool {
	return n.typ == "function" && isMathName(strings.ToLower(n.value))
}

func isMathName(name string) bool {
	return name == "calc" || name == "min" || name == "max" || name == "clamp"
}

func vpIsFunction(n *vpNode, names ...string) bool {
	return n.typ == "function" && slices.Contains(names, strings.ToLower(n.value))
}

// eachValue gives the declarations that have a value the one that f returns
// for it. prop is in lower case.
func eachValue(root *Node, f func(prop, value string) string) {
	root.eachDecl(func(d *Node) {
		if d.Value != "" {
			d.Value = f(strings.ToLower(d.Prop), d.Value)
		}
	})
}

// ---- postcss-minify-gradients ----

var gradientAngles = map[string]string{"top": "0deg", "right": "90deg", "bottom": "180deg", "left": "270deg"}

// colorStop is the last word of a color stop as a number and its unit.
type colorStop struct {
	number, unit string
	ok           bool
}

func newColorStop(s string) (c colorStop) {
	c.number, c.unit, c.ok = vpUnit(s)
	c.unit = strings.ToLower(c.unit)
	return c
}

// covers reports whether the next stop is not further on than this one, so that
// 0 does for it.
func (c colorStop) covers(next colorStop) bool {
	return c.ok && next.ok && c.unit == next.unit && jsmath.ParseFloat(c.number) >= jsmath.ParseFloat(next.number)
}

func (m *cssnano) minifyGradients(root *Node) {
	eachValue(root, func(_, value string) string {
		if s := strings.ToLower(value); !strings.Contains(s, "gradient") || strings.Contains(s, "var(") || strings.Contains(s, "env(") {
			return value
		}
		nodes := vpParse(value)
		vpWalk(nodes, func(n *vpNode, _ int) bool {
			if n.typ != "function" || len(n.nodes) == 0 {
				return false
			}
			switch strings.ToLower(n.value) {
			case "linear-gradient", "repeating-linear-gradient", "-webkit-linear-gradient", "-webkit-repeating-linear-gradient":
				minifyLinearGradient(n)
				return false
			case "radial-gradient", "repeating-radial-gradient":
				args := vpArguments(n.nodes)
				hasAt := slices.ContainsFunc(args[0], func(n *vpNode) bool { return strings.ToLower(n.value) == "at" })
				if hasAt {
					args = args[1:]
				}
				minifyStops(args)
				return false
			case "-webkit-radial-gradient", "-webkit-repeating-radial-gradient":
				minifyStops(slices.DeleteFunc(vpArguments(n.nodes), func(arg []*vpNode) bool {
					return len(arg) < 3 || !isColorStop(functionText(arg[0]), functionText(arg[2]))
				}))
				return false
			}
			return true
		})
		return vpStringify(nodes)
	})
}

func minifyLinearGradient(n *vpNode) {
	args := vpArguments(n.nodes)
	if len(args[0]) == 3 && strings.ToLower(n.nodes[0].value) == "to" {
		if angle := gradientAngles[strings.ToLower(n.nodes[2].value)]; angle != "" {
			n.nodes = n.nodes[2:]
			n.nodes[0].value = angle
		}
	}
	first := true
	var last colorStop
	for i, arg := range args {
		if len(arg) != 3 {
			continue
		}
		stop, isLast := newColorStop(arg[2].value), i == len(args)-1
		if first {
			if !isLast && stop.number == "0" && stop.unit != "deg" {
				arg[1].value, arg[2].value = "", ""
			}
		} else {
			if last.covers(stop) {
				arg[2].value = "0"
			}
			if isLast && arg[2].value == "100%" {
				arg[1].value, arg[2].value = "", ""
			}
		}
		first, last = false, stop
	}
}

func minifyStops(args [][]*vpNode) {
	var last colorStop
	for _, arg := range args {
		if len(arg) < 3 {
			continue
		}
		stop := newColorStop(arg[2].value)
		if last.covers(stop) {
			arg[2].value = "0"
		}
		last = stop
	}
}

// functionText is a node as is-color-stop gets it, in lower case.
func functionText(n *vpNode) string {
	if n.typ == "function" {
		return strings.ToLower(n.value + "(" + vpStringify(n.nodes) + ")")
	}
	return strings.ToLower(n.value)
}

var calcOnlyRe = lazyregexp.New(jsRe(`^calc\([^\s]+\)$`))

func isColorStop(color, stop string) bool {
	if _, ok := parseColord(color); !ok {
		return false
	}
	number, unit, ok := vpUnit(stop)
	if !ok {
		return stop == "" || calcOnlyRe.MatchString(stop)
	}
	switch unit {
	case "px", "in", "cm", "mm", "em", "rem", "points", "pc", "ex", "ch", "vw", "vh", "vmin", "vmax", "%":
		return true
	}
	return jsmath.ParseFloat(number) == 0
}

// ---- postcss-reduce-initial ----

func (m *cssnano) reduceInitial(root *Node) {
	eachValue(root, func(prop, value string) string {
		if prop == "writing-mode" || prop == "transform-box" {
			return value
		}
		lower := strings.ToLower(value)
		if long, ok := m.ToInitial[prop]; ok && lower == long && m.hasInitial {
			return "initial"
		}
		if short := m.FromInitial[prop]; short != "" && lower == "initial" {
			return short
		}
		return value
	})
}

// ---- postcss-normalize-display-values ----

var displayValues = map[string]string{
	"block,flow": "block", "block,flow-root": "flow-root", "inline,flow": "inline",
	"inline,flow-root": "inline-block", "run-in,flow": "run-in",
	"list-item,block,flow": "list-item", "inline,flow,list-item": "inline list-item",
	"block,flex": "flex", "inline,flex": "inline-flex", "block,grid": "grid",
	"inline,grid": "inline-grid", "inline,ruby": "ruby", "block,table": "table",
	"inline,table": "inline-table", "table-cell,flow": "table-cell",
	"table-caption,flow": "table-caption", "ruby-base,flow": "ruby-base",
	"ruby-text,flow": "ruby-text",
}

func (m *cssnano) normalizeDisplayValues(root *Node) {
	eachValue(root, func(prop, value string) string {
		if prop != "display" {
			return value
		}
		var words []string
		for i, n := range vpParse(value) {
			if i%2 == 0 && n.typ == "word" {
				words = append(words, strings.ToLower(n.value))
			}
		}
		if short := displayValues[strings.Join(words, ",")]; short != "" {
			return short
		}
		return value
	})
}

// ---- postcss-reduce-transforms ----

// transformArgument is an argument of a transform function: a number, the name
// of a variable, or NaN.
type transformArgument struct {
	number   float64
	variable string
}

func (m *cssnano) reduceTransforms(root *Node) {
	eachValue(root, func(prop, value string) string {
		if !strings.HasSuffix(prop, "transform") {
			return value
		}
		nodes := vpParse(value)
		for _, n := range nodes {
			if n.typ == "function" {
				reduceTransform(n)
			}
		}
		return vpStringify(nodes)
	})
}

func reduceTransform(n *vpNode) {
	var args []transformArgument
	for i := 0; i < len(n.nodes); i += 2 {
		arg := transformArgument{number: math.NaN()}
		if c := n.nodes[i]; c.typ == "word" {
			arg.number = jsmath.ParseFloat(c.value)
		} else if c.typ == "function" && (c.value == "var" || c.value == "env") && len(c.nodes) == 1 {
			arg.variable = vpStringify(c.nodes)
		}
		args = append(args, arg)
	}
	is := func(number float64, at ...int) bool {
		return !slices.ContainsFunc(at, func(i int) bool { return args[i].number != number })
	}
	set := func(name string, keep ...int) {
		nodes := n.nodes
		n.value, n.nodes = name, nil
		for _, i := range keep {
			n.nodes = append(n.nodes, nodes[i])
		}
	}
	switch name := strings.ToLower(n.value); {
	case name == "matrix3d" && len(args) == 16:
		if is(0, 2, 3, 6, 7, 8, 9, 11, 14) && is(1, 10, 15) {
			set("matrix", 0, 1, 2, 3, 8, 9, 10, 11, 24, 25, 26)
		}
	case name == "rotate3d" && len(args) == 4:
		switch {
		case is(1, 0) && is(0, 1, 2):
			set("rotateX", 6)
		case is(1, 1) && is(0, 0, 2):
			set("rotateY", 6)
		case is(1, 2) && is(0, 0, 1):
			set("rotate", 6)
		}
	case name == "rotatez" && len(args) == 1:
		n.value = "rotate"
	case name == "scale" && len(args) == 2:
		switch {
		case args[0].variable == args[1].variable && (args[0].variable != "" || is(args[0].number, 1)):
			set(n.value, 0)
		case is(1, 1):
			set("scaleX", 0)
		case is(1, 0):
			set("scaleY", 2)
		}
	case name == "scale3d" && len(args) == 3:
		switch {
		case is(1, 1, 2):
			set("scaleX", 0)
		case is(1, 0, 2):
			set("scaleY", 2)
		case is(1, 0, 1):
			set("scaleZ", 4)
		}
	case name == "translate" && len(args) == 2:
		switch {
		case is(0, 1):
			set(n.value, 0)
		case is(0, 0):
			set("translateY", 2)
		}
	case name == "translate3d" && len(args) == 3:
		if is(0, 0, 1) {
			set("translateZ", 4)
		}
	}
}

// ---- postcss-colormin ----

var noColorRe = lazyregexp.New(`^(composes|font|src$|filter|-webkit-tap-highlight-color)`)

func (m *cssnano) minifyColors(root *Node) {
	eachValue(root, func(prop, value string) string {
		if noColorRe.MatchString(prop) {
			return value
		}
		top := &vpNode{nodes: vpParse(value)}
		m.minifyColorsIn(top)
		return vpStringify(top.nodes)
	})
}

func (m *cssnano) minifyColorsIn(parent *vpNode) {
	// The original doesn't get to the last ones when it added spaces.
	for i := range len(parent.nodes) {
		switch n := parent.nodes[i]; {
		case n.typ == "word":
			n.value = m.minifyColor(n.value)
		case vpIsFunction(n, "rgb", "rgba", "hsl", "hsla"):
			n.typ, n.value = "word", m.minifyColor(vpStringifyNode(n))
			if next := i + 1; next < len(parent.nodes) && (parent.nodes[next].typ == "word" || parent.nodes[next].typ == "function") {
				parent.nodes = slices.Insert(parent.nodes, next, vpSpace())
			}
		case n.typ == "function" && !isMathFunction(n):
			m.minifyColorsIn(n)
		}
	}
}

// ---- postcss-normalize-timing-functions ----

var (
	timingPropRe  = lazyregexp.New(`^(-\w+-)?(animation|transition)(-timing-function)?$`)
	bezierCurves  = map[[4]float64]string{{.25, .1, .25, 1}: "ease", {0, 0, 1, 1}: "linear", {.42, 0, 1, 1}: "ease-in", {0, 0, .58, 1}: "ease-out", {.42, 0, .58, 1}: "ease-in-out"}
	stepPositions = map[string]string{"start": "step-start", "jump-start": "step-start", "end": "step-end", "jump-end": "step-end"}
)

func (m *cssnano) normalizeTimingFunctions(root *Node) {
	eachValue(root, func(prop, value string) string {
		if !timingPropRe.MatchString(prop) {
			return value
		}
		nodes := vpParse(value)
		vpWalk(nodes, func(n *vpNode, _ int) bool {
			if n.typ != "function" {
				return false
			}
			switch strings.ToLower(n.value) {
			case "steps":
				if len(n.nodes) < 3 || n.nodes[2].typ != "word" {
					return false
				}
				position := stepPositions[strings.ToLower(n.nodes[2].value)]
				if position != "" && n.nodes[0].typ == "word" && jsmath.ParseFloat(n.nodes[0].value) == 1 {
					*n = vpNode{typ: "word", value: position}
				} else if position == "step-end" {
					n.nodes = n.nodes[:1]
				} else {
					return false
				}
			case "cubic-bezier":
				var curve [4]float64
				if len(n.nodes) != 7 && len(n.nodes) != 8 {
					return true
				}
				for i := range curve {
					curve[i] = jsmath.ParseFloat(n.nodes[2*i].value)
				}
				if name := bezierCurves[curve]; name != "" {
					*n = vpNode{typ: "word", value: name}
				}
			}
			return true
		})
		return vpStringify(nodes)
	})
}

// ---- postcss-convert-values ----

func (m *cssnano) convertValues(root *Node) {
	root.eachDecl(func(d *Node) {
		prop := strings.ToLower(d.Prop)
		if d.Value == "" || strings.Contains(prop, "flex") || strings.HasPrefix(prop, "--") {
			return
		}
		switch prop {
		case "descent-override", "ascent-override", "font-stretch", "size-adjust", "line-gap-override":
			return
		}
		nodes := vpParse(d.Value)
		keepUnit := m.keepsZeroUnit(d, prop)
		vpWalk(nodes, func(n *vpNode, _ int) bool {
			if n.typ == "word" {
				n.value = convertNumber(n.value, keepUnit)
				if prop == "opacity" || prop == "shape-image-threshold" {
					n.value = clampOpacity(n.value)
				}
			} else if isMathFunction(n) || vpIsFunction(n, "hsl", "hsla") {
				vpWalk(n.nodes, func(n *vpNode, _ int) bool {
					if n.typ == "word" {
						n.value = convertNumber(n.value, true)
					}
					return true
				})
				return false
			}
			return !vpIsFunction(n, "url")
		})
		d.Value = vpStringify(nodes)
	})
}

// keepsZeroUnit reports whether a 0 needs its unit in a declaration.
func (m *cssnano) keepsZeroUnit(d *Node, prop string) bool {
	parent := d.Parent
	switch prop {
	case "stroke-dashoffset", "stroke-width", "line-height":
		return true
	case "max-height", "height", "min-width":
		return m.hasIE11 && strings.Contains(d.Value, "%")
	case "stroke-dasharray":
		return parent != nil && parent.Parent != nil && strings.ToLower(parent.Parent.Name) == "keyframes"
	case "initial-value":
		return parent != nil && parent.Name == "property" && slices.ContainsFunc(parent.Nodes, func(n *Node) bool {
			return n.Type == DeclNode && strings.ToLower(n.Prop) == "syntax" && n.Value == "'<percentage>'"
		})
	}
	return false
}

func convertNumber(word string, keepUnit bool) string {
	number, unit, ok := vpUnit(word)
	if !ok {
		return word
	}
	f := jsmath.ParseFloat(number)
	unit = strings.TrimPrefix(unit, ".")
	lower := strings.ToLower(unit)
	if f == 0 {
		if !keepUnit {
			switch lower {
			case "em", "ex", "ch", "rem", "vw", "vh", "vmin", "vmax", "cm", "mm", "q", "in", "pt", "pc", "px", "%":
				return "0"
			}
		}
		return "0" + unit
	}
	word = shortNumber(f) + unit
	other := word
	switch lower {
	case "s":
		other = shortNumber(f*1000) + "ms"
	case "ms":
		other = shortNumber(f/1000) + "s"
	case "turn":
		other = shortNumber(f*360) + "deg"
	case "deg":
		other = shortNumber(f/360) + "turn"
	}
	if len(other) < len(word) {
		return other
	}
	return word
}

// shortNumber writes a number without the 0 in front of the dot.
func shortNumber(f float64) string {
	s := jsmath.Format(f)
	if after, ok := strings.CutPrefix(s, "0."); ok {
		return "." + after
	}
	if after, ok := strings.CutPrefix(s, "-0."); ok {
		return "-." + after
	}
	return s
}

func clampOpacity(word string) string {
	number, unit, _ := vpUnit(word)
	switch f := jsmath.ParseFloat(number); {
	case f > 1 && unit == "%":
		return jsmath.Format(f) + unit
	case f > 1:
		return "1" + unit
	case f < 0:
		return "0" + unit
	}
	return word
}

// ---- postcss-normalize-string ----

func (m *cssnano) normalizeStrings(root *Node) {
	root.walkLive(func(n *Node) bool {
		switch n.Type {
		case RuleNode:
			n.Selector = normalizeStringsIn(n.Selector)
		case AtRuleNode:
			n.Params = normalizeStringsIn(n.Params)
		case DeclNode:
			n.Value = normalizeStringsIn(n.Value)
		}
		return true
	})
}

func normalizeStringsIn(text string) string {
	if !strings.ContainsAny(text, `"'`) && !strings.Contains(text, "/*/") {
		return text // the parser changes nothing else
	}
	nodes := vpParse(text)
	vpWalk(nodes, func(n *vpNode, _ int) bool {
		if n.typ == "string" {
			normalizeString(n)
		}
		return true
	})
	return vpStringify(nodes)
}

// normalizeString puts a string in double quotes, or in those that it has no
// need to escape in it.
func normalizeString(n *vpNode) {
	parts, plain, single, double := splitString(n.value)
	switch {
	case !plain && !single && !double:
		n.quote = `"`
	case plain:
	case n.quote == "'" && single && !double:
		n.quote = `"`
	case n.quote == `"` && double && !single:
		n.quote = "'"
	}
	var b strings.Builder
	for _, part := range parts {
		switch {
		case part == "\\\n":
		case !plain && (part == `\"` && n.quote == "'" || part == `\'` && n.quote == `"`):
			b.WriteString(part[1:])
		default:
			b.WriteString(part)
		}
	}
	n.value = b.String()
}

// splitString splits the text of a string into escaped line breaks, quotation
// marks, those that are escaped, and what is between them. plain, single and
// double report whether there are quotation marks that aren't escaped, and
// escaped ones.
func splitString(s string) (parts []string, plain, single, double bool) {
	for s != "" {
		size := 1
		switch {
		case s[0] == '\'' || s[0] == '"':
			plain = true
		case strings.HasPrefix(s, `\'`):
			size, single = 2, true
		case strings.HasPrefix(s, `\"`):
			size, double = 2, true
		case strings.HasPrefix(s, "\\\n"):
			size = 2
		default:
			// "\\\"" is a backslash and an escaped quotation mark here.
			if size = strings.IndexAny(s[1:], " \n\t\r\f'\"\\") + 1; size == 0 {
				size = len(s)
			}
		}
		parts = append(parts, s[:size])
		s = s[size:]
	}
	return parts, plain, single, double
}

// ---- postcss-normalize-unicode ----

func (m *cssnano) normalizeUnicode(root *Node) {
	eachValue(root, func(prop, value string) string {
		if prop != "unicode-range" {
			return value
		}
		nodes := vpParse(value)
		for _, n := range nodes {
			if n.typ == "unicode-range" {
				n.value = shortUnicodeRange(strings.ToLower(n.value))
				if m.hasUnicodeBug && strings.HasPrefix(n.value, "u+") {
					n.value = "U" + n.value[1:]
				}
			}
		}
		return vpStringify(nodes)
	})
}

// shortUnicodeRange writes u+2600-26ff as u+26??.
func shortUnicodeRange(text string) string {
	parts := strings.Split(text[2:], "-")
	if len(parts) < 2 || len(parts[0]) != len(parts[1]) {
		return text
	}
	short, marks := "u+", 0
	for i := range len(parts[0]) {
		switch from, to := parts[0][i], parts[1][i]; {
		case from == to && marks == 0:
			short += string(from)
		case from == '0' && to == 'f':
			short += "?"
			marks++
		default:
			return text
		}
	}
	if marks >= 6 {
		return text
	}
	return short
}

// ---- postcss-normalize-repeat-style and postcss-normalize-positions ----

// valueRanges finds in each layer of a background the nodes from the first to
// the last one that match, before a "/" or a variable. wanted gets the words
// and functions.
func valueRanges(nodes []*vpNode, wanted func(n *vpNode) bool) (ranges [][]*vpNode) {
	start, end, done := -1, 0, false
	add := func() {
		if start >= 0 {
			ranges = append(ranges, nodes[start:end+1])
		}
		start, done = -1, false
	}
	for i, n := range nodes {
		switch {
		case n.typ == "div" && n.value == ",":
			add()
		case done:
		case n.typ == "div" && n.value == "/":
			done = true
		case isVariableFunction(n):
			start, done = -1, true
		case wanted(n):
			if start < 0 {
				start = i
			}
			end = i
		}
	}
	add()
	return ranges
}

var repeatStyles = map[string]string{
	"repeat,no-repeat": "repeat-x", "no-repeat,repeat": "repeat-y", "repeat,repeat": "repeat",
	"space,space": "space", "round,round": "round", "no-repeat,no-repeat": "no-repeat",
}

var maskRepeatRe = lazyregexp.New(`^(background(-repeat)?|(-\w+-)?mask-repeat)$`)

func (m *cssnano) normalizeRepeatStyle(root *Node) {
	eachValue(root, func(prop, value string) string {
		if !maskRepeatRe.MatchString(prop) {
			return value
		}
		nodes := vpParse(value)
		for _, r := range valueRanges(nodes, func(n *vpNode) bool {
			switch strings.ToLower(n.value) {
			case "repeat-x", "repeat-y", "repeat", "space", "round", "no-repeat":
				return n.typ == "word"
			}
			return false
		}) {
			if len(r) != 3 {
				continue
			}
			if short := repeatStyles[strings.ToLower(r[0].value)+","+strings.ToLower(r[2].value)]; short != "" {
				r[0].value, r[1].value, r[2].value = short, "", ""
			}
		}
		return vpStringify(nodes)
	})
}

var positionPropRe = lazyregexp.New(`^(background(-position)?|(-\w+-)?perspective-origin)$`)

func (m *cssnano) normalizePositions(root *Node) {
	horizontal := map[string]string{"right": "100%", "left": "0"}
	vertical := map[string]string{"bottom": "100%", "top": "0"}
	eachValue(root, func(prop, value string) string {
		if !positionPropRe.MatchString(prop) {
			return value
		}
		nodes := vpParse(value)
		for _, r := range valueRanges(nodes, func(n *vpNode) bool {
			if n.typ != "word" {
				return isMathFunction(n)
			}
			word := strings.ToLower(n.value)
			return word == "center" || horizontal[word] != "" || vertical[word] != "" || !math.IsNaN(jsmath.ParseFloat(n.value))
		}) {
			if len(r) > 3 {
				continue
			}
			first, second := strings.ToLower(r[0].value), ""
			if len(r) == 3 {
				second = strings.ToLower(r[2].value)
			}
			if len(r) == 1 || second == "center" {
				if second != "" {
					r[1].value, r[2].value = "", ""
				}
				if first == "center" {
					r[0].value = "50%"
				} else if short := horizontal[first]; short != "" {
					r[0].value = short
				}
				continue
			}
			switch {
			case first == "center" && horizontal[second] != "":
				r[0].value, r[1].value, r[2].value = "", "", horizontal[second]
			case first == "center" && vertical[second] != "":
				r[0].value, r[1].value = "", ""
			case horizontal[first] != "" && vertical[second] != "":
				r[0].value, r[2].value = horizontal[first], vertical[second]
			case vertical[first] != "" && horizontal[second] != "":
				r[0].value, r[2].value = horizontal[second], vertical[first]
			}
		}
		return vpStringify(nodes)
	})
}

// ---- postcss-minify-font-values ----

func (m *cssnano) minifyFontValues(root *Node) {
	eachValue(root, func(prop, value string) string {
		lower := strings.ToLower(value)
		hasVariable := strings.Contains(lower, "var(") || strings.Contains(lower, "env(")
		switch {
		case prop == "font":
			return minifyFont(value)
		case prop == "font-weight" && !hasVariable:
			return minifyFontWeight(value)
		case prop == "font-family" && !hasVariable:
			return minifyFontFamily(vpParse(value))
		}
		return value
	})
}

func minifyFontWeight(value string) string {
	switch strings.ToLower(value) {
	case "normal":
		return "400"
	case "bold":
		return "700"
	}
	return value
}

// minifyFont finds where the families start in a font shorthand.
func minifyFont(value string) string {
	nodes := vpParse(value)
	start := -2 // where nothing is known, all of it is families
	hasSize := false
	var spaces []int
loop:
	for i, n := range nodes {
		switch n.typ {
		case "string":
			if i > 0 && nodes[i-1].typ != "space" {
				spaces = append(spaces, i)
			}
		case "word":
			if hasSize {
				continue
			}
			word := strings.ToLower(n.value)
			switch word {
			case "normal", "inherit", "initial", "unset", "italic", "oblique", "small-caps",
				"ultra-condensed", "extra-condensed", "condensed", "semi-condensed",
				"semi-expanded", "expanded", "extra-expanded", "ultra-expanded":
				start = i
			case "bold", "lighter", "bolder":
				n.value = minifyFontWeight(word)
				start = i
			case "xx-small", "x-small", "small", "medium", "large", "x-large", "xx-large", "larger", "smaller":
				start, hasSize = i, true
			default:
				if _, _, ok := vpUnit(word); ok {
					start = i
				}
			}
		case "function":
			if i+1 < len(nodes) && nodes[i+1].typ == "space" {
				start = i
			}
		case "div":
			if n.value == "/" {
				start = i + 1
				break loop
			}
		}
	}
	for _, i := range spaces {
		nodes = slices.Insert(nodes, i, vpSpace())
	}
	start = min(start+2, len(nodes))
	return vpStringify(nodes[:start]) + minifyFontFamily(nodes[start:])
}

var fontKeywordRe = lazyregexp.New(`(?i)sans-serif|serif|fantasy|cursive|monospace|system-ui|inherit|initial|unset`)

func minifyFontFamily(nodes []*vpNode) string {
	var families []*vpNode
	var last *vpNode
	for i, n := range nodes {
		switch n.typ {
		case "string", "function":
			families = append(families, n)
		case "word":
			if last == nil {
				last = &vpNode{typ: "word"}
				families = append(families, last)
			}
			last.value += n.value
		case "space":
			if last != nil && i != len(nodes)-1 {
				last.value += " "
			}
		default:
			last = nil
		}
	}
	var list []string
	for _, n := range families {
		family := vpStringifyNode(n)
		if n.typ == "string" && !fontKeywordRe.MatchString(n.value) && !(n.value != "" && '0' <= n.value[0] && n.value[0] <= '9') {
			if escaped := escapeFontFamily(n.value); utf16Len(escaped) < utf16Len(n.value)+2 {
				family = escaped
			}
		}
		if strings.ToLower(family) == "monospace" || !slices.Contains(list, family) {
			list = append(list, family)
		}
	}
	return strings.Join(list, ",")
}

var (
	fontSpaceRe         = lazyregexp.New(`[\t\n\f\r ]`)
	fontIdentifierRe    = lazyregexp.New(`^[a-zA-Z\d\x{a0}-\x{10ffff}_-]+$`)
	fontDigitRe         = lazyregexp.New(`^(-?\d|--)`)
	consecutiveSpacesRe = lazyregexp.New(`(\\(?:[a-fA-F0-9]{1,6} | ))?( {2,})`)
	trailingEscapeRe    = lazyregexp.New(`\\[a-fA-F0-9]{0,6} $`)
)

// escapeFontFamily writes the name of a font without quotation marks.
func escapeFontFamily(name string) string {
	words := fontSpaceRe.Split(name, -1)
	for i, word := range words {
		switch {
		case word == "":
		case i > 0 && fontIdentifierRe.MatchString(word) && fontDigitRe.MatchString(word):
			words[i-1] += `\` // escape the space in place of the digit
		default:
			words[i] = escapeFontWord(word)
		}
	}
	out := replaceSubmatches(consecutiveSpacesRe, strings.Join(words, " "), func(m []string) string {
		// Every other space is escaped.
		n := len(m[2]) / 2
		escaped := make([]string, n)
		for i := range escaped {
			escaped[i] = `\ `
		}
		if len(m[2])%2 == 1 {
			escaped[n-1] += `\ `
		}
		return m[1] + " " + strings.Join(escaped, " ")
	})
	if strings.HasSuffix(out, " ") && !trailingEscapeRe.MatchString(out) {
		out = out[:len(out)-1] + `\ `
	}
	if strings.HasPrefix(out, " ") {
		out = `\ ` + out[1:]
	}
	return out
}

func escapeFontWord(word string) string {
	var b strings.Builder
	for _, r := range word {
		switch {
		case strings.ContainsRune("\t\n\v\f:", r):
			b.WriteString(`\` + strconv.FormatInt(int64(r), 16) + " ")
		case strings.ContainsRune(" !\"#$%&'()*+,./;<=>?@[\\]^`{|}~", r):
			b.WriteByte('\\')
			fallthrough
		default:
			b.WriteRune(r)
		}
	}
	out := b.String()
	if len(out) > 1 && out[0] == '-' && (out[1] == '-' || '0' <= out[1] && out[1] <= '9') {
		out = `\-` + out[1:]
	}
	if '0' <= word[0] && word[0] <= '9' {
		out = `\3` + word[:1] + " " + out[1:]
	}
	return out
}

func replaceSubmatches(re *lazyregexp.Regexp, s string, f func(m []string) string) string {
	var b strings.Builder
	last := 0
	for _, at := range re.FindAllStringSubmatchIndex(s, -1) {
		m := make([]string, len(at)/2)
		for i := range m {
			if at[2*i] >= 0 {
				m[i] = s[at[2*i]:at[2*i+1]]
			}
		}
		b.WriteString(s[last:at[0]] + f(m))
		last = at[1]
	}
	return b.String() + s[last:]
}
