// Package look works out what a browser makes of an element with some classes. It is for
// comparing two stylesheets that say the same in different ways, as those of Tailwind 3 and
// Tailwind 4 do: `padding-left: 1rem; padding-right: 1rem` and `padding-inline:
// calc(var(--spacing) * 4)` are the same look.
package look

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/upgrade"
	"github.com/gav4you/go4wind/tailwind"
)

// Sheet is a stylesheet as Tailwind makes it.
type Sheet struct {
	rules  map[string][]*rule // by class
	values map[string]string  // of the custom properties that Tailwind sets for the whole page
	own    map[string]bool    // custom properties with more than one value, or for some elements only
	layers []string           // the first one loses
	count  int
}

// rule is what a rule says about one of its classes.
type rule struct {
	at    int
	layer int // place in the layers, and one more than all of them without a layer
	spec  [3]int
	where string // its conditions, and which elements it is for, with & for the one with the class
	decls []declaration
}

type declaration struct {
	prop, value string
	isImportant bool
}

// New reads a stylesheet.
func New(css string) *Sheet {
	s := &Sheet{rules: map[string][]*rule{}, values: map[string]string{}, own: map[string]bool{}}
	root := tailwind.ParseCSS(css)
	s.findLayers(root)
	s.read(root, scope{layer: -1})
	for name := range s.own {
		delete(s.values, name)
	}
	return s
}

// Has reports whether the stylesheet has a rule for a class.
func (s *Sheet) Has(class string) bool { return len(s.rules[class]) > 0 }

type scope struct {
	conditions []string
	selectors  []string
	layer      int
	isIgnored  bool // it has nothing for a class
}

func (s *Sheet) findLayers(root *tailwind.Node) {
	add := func(name string) {
		if name = strings.TrimSpace(name); name != "" && !slices.Contains(s.layers, name) {
			s.layers = append(s.layers, name)
		}
	}
	root.WalkAtRules(func(n *tailwind.Node) {
		if n.Name == "layer" {
			for _, name := range strings.Split(n.Params, ",") {
				add(name)
			}
		}
	})
}

func (s *Sheet) read(n *tailwind.Node, in scope) {
	var decls []declaration
	flush := func() {
		if len(decls) > 0 && len(in.selectors) > 0 {
			s.add(in, decls)
		}
		decls = nil
	}
	for _, child := range n.Nodes {
		switch child.Type {
		case tailwind.DeclNode:
			decls = append(decls, declaration{child.Prop, child.Value, child.Important})
			continue
		case tailwind.RuleNode:
			inner := in
			inner.selectors = nest(in.selectors, child.Selector)
			flush()
			s.read(child, inner)
		case tailwind.AtRuleNode:
			inner := in
			switch child.Name {
			case "layer":
				inner.layer = slices.Index(s.layers, child.Params)
				if child.Params == "properties" {
					continue
				}
			case "property":
				child.WalkDecls(func(d *tailwind.Node) {
					if d.Prop == "initial-value" {
						s.values[child.Params] = d.Value
					}
				})
				continue
			case "supports":
				// All browsers of today can do what Tailwind asks for
				if !strings.Contains(child.Params, "color-mix") && !strings.Contains(child.Params, "-moz-orient") {
					inner.conditions = append(slices.Clone(in.conditions), "@supports "+condition(child.Params))
				}
			case "media", "container", "starting-style", "scope":
				inner.conditions = append(slices.Clone(in.conditions), "@"+child.Name+" "+condition(child.Params))
			default:
				continue
			}
			if child.HasBody {
				flush()
				s.read(child, inner)
			}
		}
	}
	flush()
}

func (s *Sheet) add(in scope, decls []declaration) {
	s.count++
	layer := in.layer
	if layer < 0 {
		layer = len(s.layers)
	}
	for _, selector := range in.selectors {
		classes := upgrade.ClassesIn(selector)
		if len(classes) == 0 {
			s.addValues(in, selector, decls)
			continue
		}
		var names []string
		for _, class := range classes {
			if slices.Contains(names, class.Name) {
				continue
			}
			names = append(names, class.Name)
			r := &rule{at: s.count, layer: layer, spec: specificity(selector), decls: decls}
			relative := selector[:class.Start] + "&" + selector[class.End:]
			r.where = strings.Join(append(slices.Clone(in.conditions), relation(relative)), " | ")
			s.rules[class.Name] = append(s.rules[class.Name], r)
		}
	}
}

// addValues reads the custom properties that a rule for all elements sets.
func (s *Sheet) addValues(in scope, selector string, decls []declaration) {
	isForAll := slices.Contains([]string{"*", ":root", ":host", "::before", "::after", ":before", ":after", "::backdrop"}, selector)
	for _, d := range decls {
		if !strings.HasPrefix(d.prop, "--") {
			continue
		}
		old, isThere := s.values[d.prop]
		if strings.HasPrefix(d.prop, "--tw-") && !isForAll {
			continue // the class that it is for sets its own
		}
		if !isForAll || len(in.conditions) > 0 || isThere && old != d.value {
			s.own[d.prop] = true
		} else if strings.HasPrefix(d.prop, "--tw-") || in.layer >= 0 && s.layers[in.layer] == "theme" {
			s.values[d.prop] = d.value
		}
	}
}

// nest returns the selectors of a nested rule as they are without nesting.
func nest(outer []string, selector string) (all []string) {
	inner := upgrade.SplitList(selector, ',')
	for i := range inner {
		inner[i] = strings.TrimSpace(inner[i])
	}
	if len(outer) == 0 {
		return inner
	}
	for _, parent := range outer {
		for _, text := range inner {
			if strings.Contains(text, "&") {
				all = append(all, strings.ReplaceAll(text, "&", parent))
			} else {
				all = append(all, parent+" "+text)
			}
		}
	}
	return all
}

// Class is a class of an element.
type Class struct {
	Name string
	// Plain is the class without its variants, for what it does. Name says when it wins
	// against other classes.
	Plain string
}

// Value is what a property is set to.
type Value struct {
	Text string // "" when it is not set
	By   string // the class that sets it
}

// Of returns what classes set together, by "property" for the element itself and by
// "selector | property" for others.
func (s *Sheet) Of(classes ...Class) map[string]Value {
	type set struct {
		declaration
		*rule
		by string
	}
	groups := map[string][]set{}
	for _, class := range classes {
		full := s.rules[class.Name]
		for i, r := range s.rules[class.Plain] {
			if len(full) == 0 {
				break
			}
			placed := *r
			from := full[min(i, len(full)-1)]
			placed.at, placed.layer, placed.spec = from.at, from.layer, from.spec
			for _, d := range r.decls {
				for _, d := range expand(d) {
					groups[r.where] = append(groups[r.where], set{d, &placed, class.Name})
				}
			}
		}
	}
	look := map[string]Value{}
	for where, sets := range groups {
		slices.SortStableFunc(sets, func(a, b set) int {
			if a.isImportant != b.isImportant {
				return boolInt(a.isImportant) - boolInt(b.isImportant)
			}
			layers := a.layer - b.layer
			if a.isImportant {
				layers = -layers
			}
			return cmp.Or(layers, slices.Compare(a.spec[:], b.spec[:]), a.at-b.at)
		})
		local := map[string]string{}
		for _, d := range sets {
			if strings.HasPrefix(d.prop, "--") {
				local[d.prop] = d.value
			}
		}
		props, by := map[string]string{}, map[string]string{}
		for _, d := range sets {
			if strings.HasPrefix(d.prop, "--") {
				continue
			}
			if value, ok := s.resolve(d.value, local, 0); ok {
				props[d.prop], by[d.prop] = value, d.by
			}
		}
		settled := settle(props)
		setBy := func(prop string) string {
			switch {
			case by[prop] != "":
				return by[prop]
			case strings.HasPrefix(prop, "translate") || strings.HasPrefix(prop, "scale") || strings.HasPrefix(prop, "rotate") || strings.HasPrefix(prop, "skew"):
				name, _, _ := strings.Cut(prop, "-")
				return cmp.Or(by[name], by["transform"])
			}
			return ""
		}
		lead := ""
		switch {
		case strings.HasSuffix(where, newBetween):
			// The space is on the other side of each element there
			settled, by = swapSides(settled), swapSides(by)
			lead = strings.TrimSuffix(where, newBetween) + between + " | "
		case strings.HasSuffix(where, "| &"):
			lead = strings.TrimSuffix(where, "&")
		case where != "&":
			lead = where + " | "
		}
		for prop, value := range settled {
			if prop == "outline-style" && value == "none" && strings.Contains(where, "(forced-colors: active)") {
				continue // the rest of what `outline-hidden` does is there without the condition
			}
			look[lead+prop] = Value{value, setBy(prop)}
		}
	}
	return look
}

// Sets returns the custom properties that a class sets, when it sets nothing else.
func (s *Sheet) Sets(class string) (names []string) {
	for _, r := range s.rules[class] {
		for _, d := range r.decls {
			if !strings.HasPrefix(d.prop, "--") {
				return nil
			}
			names = append(names, d.prop)
		}
	}
	return names
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// resolve puts the values of custom properties into a value. It is false for one that a
// browser passes over.
func (s *Sheet) resolve(value string, local map[string]string, depth int) (string, bool) {
	if depth > 20 {
		return value, false
	}
	var b strings.Builder
	for {
		at := strings.Index(value, "var(")
		if at < 0 || at > 0 && isWord(value[at-1]) {
			b.WriteString(value)
			return b.String(), true
		}
		end := upgrade.EndOfParentheses(value, at+3)
		b.WriteString(value[:at])
		inner := value[at+4 : max(at+4, end-1)]
		name, fallback, hasFallback := strings.Cut(inner, ",")
		name = strings.TrimSpace(name)
		text, ok := local[name]
		if !ok {
			text, ok = s.values[name]
		}
		text = strings.TrimSpace(text)
		if ok && text == "initial" {
			ok = false
		}
		switch {
		case ok:
			if text, ok = s.resolve(text, local, depth+1); !ok {
				return "", false
			}
			b.WriteString(text)
		case hasFallback:
			if text, ok = s.resolve(strings.TrimSpace(fallback), local, depth+1); !ok {
				return "", false
			}
			if strings.HasPrefix(name, "--tw-") {
				b.WriteString(text)
			} else {
				b.WriteString("var(" + name + "," + text + ")")
			}
		case strings.HasPrefix(name, "--tw-"):
			return "", false
		default:
			b.WriteString("var(" + name + ")")
		}
		value = value[end:]
	}
}

func isWord(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_'
}

// Difference is a property that has another value.
type Difference struct {
	Property string
	Old, New Value
}

// Compare lists what is different in two looks.
func Compare(old, now map[string]Value) (all []Difference) {
	for prop, value := range old {
		if other := now[prop]; !isSame(value.Text, other.Text) {
			all = append(all, Difference{prop, value, other})
		}
	}
	for prop, value := range now {
		if _, ok := old[prop]; !ok {
			all = append(all, Difference{prop, Value{}, value})
		}
	}
	slices.SortFunc(all, func(a, b Difference) int { return strings.Compare(a.Property, b.Property) })
	return all
}

// isSame reports whether two values are the same to the eye: the shares of red, green and
// blue in a color can be one apart, from the way they were worked out.
func isSame(a, b string) bool {
	if x, unit := number(a); unit == "px" || unit == "rem" {
		if y, other := number(b); other != unit && (other == "px" || other == "rem") {
			return unit == "px" && x == 16*y || unit == "rem" && 16*x == y // 1024px is 64rem now
		}
	}
	for a != b {
		i := 0
		for i < len(a) && i < len(b) && a[i] == b[i] {
			i++
		}
		i = max(strings.LastIndexByte(a[:i], '#'), 0)
		x, lenX, okX := hexColor(a[i:])
		y, lenY, okY := hexColor(b[i:])
		if !okX || !okY {
			return false
		}
		for j := range x {
			if d := x[j] - y[j]; d < -1 || d > 1 {
				return false
			}
		}
		a, b = a[i+lenX:], b[i+lenY:]
	}
	return true
}

// hexColor reads a color such as #fff at the start of a text.
func hexColor(text string) (rgba [4]int, length int, ok bool) {
	if text == "" || text[0] != '#' {
		return rgba, 0, false
	}
	digits := text[1:]
	for i := range len(digits) {
		if strings.IndexByte("0123456789abcdef", digits[i]) < 0 {
			digits = digits[:i]
			break
		}
	}
	length = len(digits) + 1
	switch len(digits) {
	case 3, 4:
		var long []byte
		for i := range len(digits) {
			long = append(long, digits[i], digits[i])
		}
		digits = string(long)
	case 6, 8:
	default:
		return rgba, 0, false
	}
	if len(digits) == 6 {
		digits += "ff"
	}
	for i := range rgba {
		n, _ := strconv.ParseInt(digits[2*i:2*i+2], 16, 32)
		rgba[i] = int(n)
	}
	return rgba, length, true
}
