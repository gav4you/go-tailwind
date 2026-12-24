package tailwind

// Port of autoprefixer's lib/hacks/gradient.js: gradients in the syntax that
// browsers with a prefix know, for the browser lists that have such a browser.

import (
	"math"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

var (
	directionRe = lazyregexp.New(`(?i)top|left|right|bottom`)
	gradRe      = lazyregexp.New(`\d(.\d+)?grad`)
	radRe       = lazyregexp.New(`\d(.\d+)?rad`)
	turnRe      = lazyregexp.New(`\d(.\d+)?turn`)
)

var oppositeDirections = map[string]string{"bottom": "top", "left": "right", "right": "left", "top": "bottom"}

var oldDirections = map[string]string{
	"bottom":       "left top, left bottom",
	"bottom left":  "right top, left bottom",
	"bottom right": "left top, right bottom",
	"left":         "right top, left top",
	"left bottom":  "right top, left bottom",
	"left top":     "right bottom, left top",
	"right":        "left top, right top",
	"right bottom": "left top, right bottom",
	"right top":    "left bottom, right top",
	"top":          "left bottom, left top",
	"top left":     "right bottom, left top",
	"top right":    "left bottom, right top",
}

func word(value string) *vpNode { return &vpNode{typ: "word", value: value} }

// gradients returns a value with its gradients prefixed. ok is false if one of
// them can't be written in the oldest syntax, -webkit-gradient().
func (v *apValue) gradients(value, prefix string) (out string, ok bool) {
	nodes := vpParse(value)
	for _, n := range nodes {
		if n.typ != "function" || n.value != v.name || len(n.nodes) == 0 {
			continue
		}
		n.nodes = normalizeGradient(newDirection(n.nodes), v.name)
		if prefix != "-webkit- old" {
			n.nodes = convertDirection(n.nodes)
			n.value = prefix + n.value
		} else if !oldGradient(n) {
			return "", false
		}
	}
	return vpStringify(nodes), true
}

// newDirection writes the direction "left" as "to right".
func newDirection(nodes []*vpNode) []*vpNode {
	if nodes[0].value == "to" || !directionRe.MatchString(nodes[0].value) {
		return nodes
	}
	turnAround(nodes)
	return append([]*vpNode{word("to"), {typ: "space", value: " "}}, nodes...)
}

// turnAround reverses the direction that the first argument is.
func turnAround(nodes []*vpNode) {
	for _, n := range nodes {
		if n.typ == "div" {
			return
		}
		if d := oppositeDirections[strings.ToLower(n.value)]; d != "" && n.typ == "word" {
			n.value = d
		}
	}
}

// normalizeGradient writes the angle in degrees, or as a direction.
func normalizeGradient(nodes []*vpNode, name string) []*vpNode {
	first := nodes[0]
	degrees := func(full float64) string { return jsmath.Format(jsmath.ParseFloat(first.value)/full*360) + "deg" }
	switch {
	case gradRe.MatchString(first.value):
		first.value = degrees(400)
	case radRe.MatchString(first.value):
		first.value = degrees(2 * math.Pi)
	case turnRe.MatchString(first.value):
		first.value = degrees(1)
	case strings.Contains(first.value, "deg"):
		first.value = jsmath.Format(math.Mod(math.Mod(jsmath.ParseFloat(first.value), 360)+360, 360)) + "deg"
	}
	if strings.HasSuffix(name, "linear-gradient") {
		to := map[string]string{"0deg": "top", "0": "top", "90deg": "right", "180deg": "bottom", "270deg": "left"}[first.value]
		if to != "" {
			return append([]*vpNode{word("to"), {typ: "space", value: " "}, word(to)}, nodes[1:]...)
		}
	}
	return nodes
}

// convertDirection writes the direction as it was before the prefix went:
// where a gradient begins, angles counted from the right and the other way
// round, and the position of a radial one before its shape.
func convertDirection(nodes []*vpNode) []*vpNode {
	first := nodes[0]
	if first.value == "to" {
		nodes = nodes[min(2, len(nodes)):]
		turnAround(nodes)
		return nodes
	}
	if strings.Contains(first.value, "deg") {
		angle := math.Mod(math.Abs(450-jsmath.ParseFloat(first.value)), 360)
		// toFixed(3) rounds up what is halfway
		angle = jsmath.ParseFloat(strconv.FormatFloat(math.Nextafter(angle, 360), 'f', 3, 64))
		first.value = jsmath.Format(angle) + "deg"
		return nodes
	}
	end := len(nodes)
	for i, n := range nodes {
		if n.typ == "div" {
			end = i
			break
		}
	}
	for i := 0; i+2 < end; i++ {
		if nodes[i].typ == "space" && nodes[i+1].value == "at" && nodes[i+2].typ == "space" {
			if end == len(nodes) {
				break
			}
			out := append([]*vpNode{}, nodes[i+3:end]...)
			out = append(append(out, nodes[end]), nodes[:i]...)
			return append(out, nodes[end:]...)
		}
	}
	return nodes
}

// oldGradient writes a linear gradient as -webkit-gradient(), if that can
// express it.
func oldGradient(n *vpNode) bool {
	if n.value != "linear-gradient" || strings.Contains(n.nodes[0].value, "deg") {
		return false
	}
	for _, s := range []string{"px", "-corner", "-side"} {
		if strings.Contains(vpStringify(n.nodes), s) {
			return false
		}
	}
	isComma := func(n *vpNode) bool { return n.typ == "div" && n.value == "," }
	args := [][]*vpNode{nil}
	for _, x := range n.nodes {
		args[len(args)-1] = append(args[len(args)-1], x)
		if isComma(x) {
			args = append(args, nil)
		}
	}
	comma := func(nodes []*vpNode) *vpNode {
		for _, x := range nodes {
			if isComma(x) {
				return x
			}
		}
		return &vpNode{typ: "div", value: ",", after: " "}
	}
	div := comma(args[0])
	if args[0][0].value != "to" {
		args = append([][]*vpNode{{word(oldDirections["bottom"]), div}}, args...)
	} else {
		var words []string
		for _, x := range args[0][min(2, len(args[0])):] {
			if x.typ == "word" {
				words = append(words, strings.ToLower(x.value))
			}
		}
		to := strings.Join(words, " ")
		if old := oldDirections[to]; old != "" {
			to = old
		}
		args[0] = []*vpNode{word(to), div}
	}
	out := []*vpNode{word("linear"), comma(args[0])}
	out = append(out, args[0]...)
	for i, arg := range args[1:] {
		if len(arg) == 0 {
			return false
		}
		color, pos, stop := vpStringify(arg[:1]), "", ""
		if len(arg) > 1 && arg[1].typ == "word" {
			pos = arg[1].value
		} else if len(arg) > 2 && arg[2].typ == "word" {
			pos = arg[2].value
		}
		switch {
		case i == 0 && (pos == "" || pos == "0%"):
			stop = "from(" + color + ")"
		case i == len(args)-2 && (pos == "" || pos == "100%"):
			stop = "to(" + color + ")"
		case pos != "":
			stop = "color-stop(" + pos + ", " + color + ")"
		default:
			stop = "color-stop(" + color + ")"
		}
		out = append(out, word(stop))
		if last := arg[len(arg)-1]; isComma(last) {
			out = append(out, last)
		}
	}
	n.value, n.nodes = "-webkit-gradient", out
	return true
}
