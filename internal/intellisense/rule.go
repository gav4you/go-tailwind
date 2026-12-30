package intellisense

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind4"
)

// Rule returns what a class does in one line, as in "{ &:hover { padding: 1rem /* 16px */; } }",
// where & stands for the class. It is "" for a class that Tailwind makes no CSS for.
func (s *System) Rule(class string) string {
	nodes := s.nested(class)
	if len(nodes) == 0 {
		return ""
	}
	return s.shown().oneLine(nodes)
}

// nested returns what a class does in the way of Tailwind 4: its declarations, and the rules for
// its variants with & for the class. What is only there for older browsers is left out.
func (s *System) nested(class string) []*tailwind4.TreeNode {
	css := s.CSS(class)
	return s.inside(class, s.unprefixed(s.Rules(css), css), false)
}

// OwnRule is Rule for a class that the project has without Tailwind. It is about the stylesheet that
// Tailwind makes, where @apply is the CSS that it stands for. If that one has nothing for the class,
// it goes by the rules of another one.
func (s *System) OwnRule(class string, others func() []*tailwind4.TreeNode) string {
	rules := rulesFor(class, s.built())
	if rules = rules[:min(len(rules), maxRules)]; len(Declarations(rules)) == 0 { // as with a mistake in its @apply
		rules = others()
	}
	if len(rules) == 0 {
		return ""
	}
	return s.shown().oneLine(s.inside(class, s.unprefixed(rules, s.built()), false))
}

// unprefixed returns rules with the names that the variables of the theme have there, --spacing for
// --tw-spacing. With the prefix tw these look like the ones that Tailwind's classes set for each
// other, such as --tw-shadow. Those are registered in the sheet that the rules are from.
func (s *System) unprefixed(rules, sheet []*tailwind4.TreeNode) []*tailwind4.TreeNode {
	if !s.isApart() {
		return rules
	}
	registered := map[string]bool{}
	for _, n := range sheet {
		if n.Type == "atrule" && n.Name == "property" {
			registered[n.Params] = true
		}
	}
	var in func(nodes []*tailwind4.TreeNode) []*tailwind4.TreeNode
	in = func(nodes []*tailwind4.TreeNode) []*tailwind4.TreeNode {
		out := make([]*tailwind4.TreeNode, len(nodes))
		for i, n := range nodes {
			changed := *n
			changed.Nodes = in(n.Nodes)
			changed.Value = variableRe.ReplaceAllStringFunc(n.Value, func(name string) string {
				if name = strings.TrimPrefix(name, "var("); !registered[name] {
					name = s.themeName(name)
				}
				return "var(" + name
			})
			out[i] = &changed
		}
		return out
	}
	return in(rules)
}

// variableRe finds the name of the variable that a value uses.
var variableRe = lazyregexp.New(`var\(--(?:[\w-]|\\.|[^\x00-\x7f])+`)

// themeName returns the name that a variable has in the theme, or the name as it is if it isn't one
// of the theme.
func (s *System) themeName(variable string) string {
	rest, ok := strings.CutPrefix(variable, "--"+strings.TrimSuffix(s.Prefix, ":")+"-")
	if !ok || !s.isApart() {
		return variable
	}
	if s.inTheme == nil {
		s.inTheme = map[string]bool{}
		for _, v := range s.four.Variables() {
			s.inTheme[strings.ToLower(v.Name)] = true
		}
	}
	if name := "--" + rest; s.inTheme[strings.ToLower(strings.ReplaceAll(name, `\.`, "."))] || s.inTheme[strings.ToLower(name)] {
		return name
	}
	return variable
}

// built returns the project's stylesheet without the classes that pages use.
func (s *System) built() []*tailwind4.TreeNode {
	if s.Sheet != nil && s.sheet == nil {
		s.sheet, _ = tailwind4.ParseNodes(s.Sheet())
	}
	return s.sheet
}

// inside writes & for the class in rules. isInside is for those in a rule for it.
func (s *System) inside(class string, nodes []*tailwind4.TreeNode, isInside bool) (out []*tailwind4.TreeNode) {
	for _, n := range nodes {
		switch {
		case n.Type == "decl", n.Type == "comment": // in place of something with a mistake
			out = append(out, n)
		case n.Type == "rule":
			selector, isIn := withAmpersand(n.Selector, class), isInside
			if !isInside && strings.Contains(selector, "&") {
				isIn = true
				if others := splitAtCommas(selector); len(others) > 1 { // which the rule is for too
					selector = strings.Join(slices.DeleteFunc(others, func(other string) bool { return !strings.Contains(other, "&") }), ", ")
				}
			}
			if selector == "&" {
				out = append(out, s.inside(class, n.Nodes, isIn)...)
				continue
			}
			out = append(out, &tailwind4.TreeNode{Type: "rule", Selector: selector, Nodes: s.inside(class, n.Nodes, isIn)})
		case n.Type == "atrule" && n.Name == "supports" && slices.Contains(newer, n.Params):
			for _, d := range n.Nodes { // the others are for browsers without it
				out = slices.DeleteFunc(out, func(o *tailwind4.TreeNode) bool { return o.Type == "decl" && o.Prop == d.Prop })
			}
			out = append(out, n.Nodes...)
		case n.Type == "atrule" && !setUp(n):
			out = append(out, &tailwind4.TreeNode{Type: "atrule", Name: n.Name, Params: n.Params, Nodes: s.inside(class, n.Nodes, isInside)})
		}
	}
	return out
}

// newer are the conditions of @supports around what Tailwind 4 has for all but older browsers.
var newer = []string{"(color: color-mix(in lab, red, red))", "(background-image: linear-gradient(in lab, red, red))"}

// withAmpersand returns a selector with & in place of a class.
func withAmpersand(selector, class string) string {
	var b strings.Builder
	for i := 0; i < len(selector); i++ {
		switch c := selector[i]; c {
		case '\\':
			b.WriteString(selector[i:min(i+2, len(selector))])
			i++
		case '.':
			end := endOfName(selector, i+1)
			if classfind.Unescape(selector[i+1:end]) == class {
				b.WriteByte('&')
			} else {
				b.WriteString(selector[i:end])
			}
			i = end - 1
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// endOfName returns where the name of a class ends that starts at start. It can have characters as
// numbers, with a space after them: "\\2c " is a comma.
func endOfName(selector string, start int) int {
	i := start
	for i < len(selector) {
		c := selector[i]
		if c == '\\' {
			digits := 0
			for digits < 6 && i+1+digits < len(selector) && strings.IndexByte("0123456789abcdefABCDEF", selector[i+1+digits]) >= 0 {
				digits++
			}
			if i += 1 + max(digits, 1); digits > 0 && i < len(selector) && isSpace(selector[i]) {
				i++
			}
			continue
		}
		if !isLetterOrDigit(c) && c != '-' && c != '_' && c < 0x80 {
			break
		}
		i++
	}
	return min(i, len(selector))
}

// oneLine writes the inside of a rule in one line, with the values of the theme in place of its
// variables.
func (v *Values) oneLine(nodes []*tailwind4.TreeNode) string {
	var b strings.Builder
	var write func(nodes []*tailwind4.TreeNode)
	write = func(nodes []*tailwind4.TreeNode) {
		b.WriteString("{ ")
		for _, n := range withoutNoise(nodes) {
			switch n.Type {
			case "decl":
				value := v.plain(n.Value)
				if value == "" { // transform only puts together what other classes have in variables
					value = strings.TrimSpace(n.Value)
				}
				b.WriteString(n.Prop + ": " + value)
				if n.Important {
					b.WriteString(" !important")
				}
				b.WriteString("; ")
				continue
			case "comment":
				b.WriteString("/*" + n.Text + "*/ ")
				continue
			case "rule":
				b.WriteString(n.Selector + " ")
			case "atrule":
				if len(n.Nodes) == 0 { // @apply or @layer
					b.WriteString(strings.TrimSpace("@"+n.Name+" "+n.Params) + "; ")
					continue
				}
				b.WriteString("@" + n.Name + " ")
				if n.Name == "media" || n.Name == "container" {
					b.WriteString(v.AnnotatedQuery(n.Params) + " ")
				} else if n.Params != "" {
					b.WriteString(n.Params + " ")
				}
			}
			write(n.Nodes)
			b.WriteByte(' ')
		}
		b.WriteByte('}')
	}
	write(nodes)
	return b.String()
}

// plain is Inlined with calc() worked out in the values of the theme too, and with comments that
// say all colors as #ff0000, the way in which designs have them.
func (v *Values) plain(value string) string {
	return remembered(v.plains, value, func() string {
		withoutPixels := *v
		withoutPixels.Pixels = false
		value := strings.ReplaceAll(value, ")var(", ") var(") // which is the same in CSS
		value = withoutPixels.Inlined(oneSpaced(withoutPixels.Inlined(value)))
		comments := colors(value, nearly)
		if v.Pixels {
			comments = append(comments, v.pixels(value)...)
		}
		if v.inUse != nil {
			if is := v.inUse(value); is != "" {
				comments = append(comments, comment{len(value), is})
			}
		}
		return withComments(value, comments)
	})
}

// remembered returns what a function makes of a value. If known is not nil, it asks only once.
func remembered[T any](known map[string]T, value string, make func() T) T {
	is, ok := known[value]
	if !ok {
		if is = make(); known != nil {
			known[value] = is
		}
	}
	return is
}

// oneSpaced returns a value with one space in place of several, but not in strings.
func oneSpaced(value string) string {
	var b strings.Builder
	for i := 0; i < len(value); i++ {
		switch c := value[i]; {
		case c == '"' || c == '\'':
			end := skipString(value, i)
			b.WriteString(value[i:end])
			i = end - 1
		case !isSpace(c):
			b.WriteByte(c)
		case i > 0 && !isSpace(value[i-1]):
			b.WriteByte(' ')
		}
	}
	return b.String()
}

// combinesOthers reports whether a declaration only puts together what several classes have in
// variables: box-shadow: var(--tw-ring-shadow), var(--tw-shadow).
func combinesOthers(n *tailwind4.TreeNode) bool {
	if n.Prop == "--tw-shadow-colored" || slices.Contains(combined, n.Value) {
		return true
	}
	if strings.HasPrefix(n.Prop, "--") || strings.Count(n.Value, "var(--tw-") < 2 {
		return false
	}
	rest := replaceVariables(n.Value, false, func(r reference) (string, bool) { return "", strings.HasPrefix(r.name, "--tw-") })
	return !strings.ContainsFunc(emptyRe.ReplaceAllString(rest, ""), func(c rune) bool { return c != ' ' && c != ',' })
}

// emptyRe finds a function for which nothing is left, such as translate(, ).
var emptyRe = lazyregexp.New(`\w+\([ ,]*\)`)

// leftOut returns the properties that oneLine leaves out for this, so that they can be found.
func leftOut(nodes []*tailwind4.TreeNode) (properties string) {
	for _, n := range nodes {
		if n.Type == "decl" && combinesOthers(n) {
			properties += " " + n.Prop + ":"
		}
		properties += leftOut(n.Nodes)
	}
	return properties
}

// variablesIn returns the variables in the values of some CSS, with a space around each. In its
// place, oneLine has the values of those in the theme.
func variablesIn(nodes []*tailwind4.TreeNode) (names string) {
	for _, n := range nodes {
		replaceVariables(n.Value, false, func(r reference) (string, bool) {
			if name := strings.TrimSpace(r.name); !strings.Contains(names, " "+name+" ") {
				names += " " + name + " "
			}
			return "", false
		})
		names += variablesIn(n.Nodes)
	}
	return names
}

// withoutNoise leaves out the declarations that only matter to other classes, as in Line. The
// colors of Tailwind 3 have a variable for how opaque they are, which is 1 in the class itself.
func withoutNoise(nodes []*tailwind4.TreeNode) (out []*tailwind4.TreeNode) {
	isOpaque := func(n *tailwind4.TreeNode) bool {
		return n.Type == "decl" && n.Value == "1" && strings.HasPrefix(n.Prop, "--tw-") && strings.HasSuffix(n.Prop, "-opacity")
	}
	isNoise := func(n *tailwind4.TreeNode) bool {
		return isOpaque(n) || n.Type == "decl" && (combinesOthers(n) || slices.Contains(forOthers, n.Prop) || n.Value == "0" && slices.Contains(reversed, n.Prop))
	}
	for _, n := range nodes {
		if isNoise(n) {
			continue
		}
		if n.Type == "decl" && strings.Contains(n.Value, "-opacity") {
			changed := *n
			for _, o := range nodes {
				if isOpaque(o) {
					changed.Value = strings.ReplaceAll(changed.Value, " / var("+o.Prop+", 1)", "")
				}
			}
			changed.Value = known(changed.Value)
			n = &changed
		}
		out = append(out, n)
	}
	if len(out) == 0 {
		return nodes
	}
	return out
}
