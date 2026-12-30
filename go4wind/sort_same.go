package go4wind

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/go4windmerge"
	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind"
)

// In an @apply of Tailwind 3 the order of the list decides between classes that Tailwind has
// from one plugin, such as px-2 and px-4, or rounded-t-lg and rounded-r-sm. This file finds the
// lists that would make another style in another order. Tailwind 4 doesn't go by it.

// firstWithRules is the first place of a class with rules. Those before it are for dark, group
// and peer, and can't be in an @apply.
const firstWithRules = 3

// checkApplied finds the lists that have to stay as they are.
func (s *Sorter) checkApplied(all []*sorting) {
	if s.b.version != 3 || len(all) == 0 {
		return
	}
	if s.applier == nil {
		s.applier = tailwind.NewBuilder(s.b.cfg, "", tailwind.Options{})
	}
	if err := s.compareApplied(all); err != nil { // which one is it?
		for i := range all {
			if err := s.compareApplied(all[i : i+1]); err != nil {
				all[i].why = "of an error: " + err.Error()
			}
		}
	}
}

func (s *Sorter) compareApplied(all []*sorting) error {
	old, err := s.apply(all, func(l *sorting) []string { return l.names })
	if err != nil {
		return err
	}
	now, err := s.apply(all, func(l *sorting) []string { return l.sorted })
	if err != nil {
		return err
	}
	for i, l := range all {
		l.why = otherStyle(old[i], now[i])
	}
	return nil
}

// apply returns the rules that Tailwind makes of an @apply with each of the lists.
func (s *Sorter) apply(all []*sorting, names func(*sorting) []string) ([][]*tailwind.Node, error) {
	var css strings.Builder
	for _, l := range all {
		var known []string
		for _, name := range names(l) {
			if l.hasRules[name] {
				known = append(known, name)
			}
		}
		css.WriteString(".x{")
		if len(known) > 0 {
			css.WriteString("@apply " + strings.Join(known, " ") + ";")
		}
		css.WriteString("}\n@list-ends;\n")
	}
	out, err := s.applier.Sheet(css.String(), tailwind.Options{}).Build(nil)
	if err != nil {
		return nil, err
	}
	lists := make([][]*tailwind.Node, 1)
	for _, n := range tailwind.ParseCSS(out).Nodes {
		if n.Type == tailwind.AtRuleNode && n.Name == "list-ends" {
			lists = append(lists, nil)
		} else {
			lists[len(lists)-1] = append(lists[len(lists)-1], n)
		}
	}
	return lists, nil
}

// applied is what a rule sets, by its selector and the at-rules around it.
type applied struct {
	name string
	sets []*tailwind.Node
}

func stylesOf(nodes []*tailwind.Node, around string, all []applied) []applied {
	for _, n := range nodes {
		switch n.Type {
		case tailwind.RuleNode:
			all = stylesOf(n.Nodes, around+n.Selector+"{", all)
		case tailwind.AtRuleNode:
			all = stylesOf(n.Nodes, around+"@"+n.Name+" "+n.Params+"{", all)
		case tailwind.DeclNode:
			if i := slices.IndexFunc(all, func(s applied) bool { return s.name == around }); i >= 0 {
				all[i].sets = append(all[i].sets, n)
			} else {
				all = append(all, applied{around, []*tailwind.Node{n}})
			}
		}
	}
	return all
}

// otherStyle says why two lists of rules don't make the same style, or "".
func otherStyle(old, now []*tailwind.Node) string {
	a, b := stylesOf(old, "", nil), stylesOf(now, "", nil)
	if len(a) != len(b) {
		return "it would make other rules"
	}
	place := func(sets []*tailwind.Node, d *tailwind.Node) int {
		return slices.IndexFunc(sets, func(o *tailwind.Node) bool {
			return o.Prop == d.Prop && o.Value == d.Value && o.Important == d.Important
		})
	}
	for i := range a {
		if a[i].name != b[i].name || len(a[i].sets) != len(b[i].sets) {
			return "it would make other rules"
		}
		for j, d := range a[i].sets {
			at := place(b[i].sets, d)
			if at < 0 {
				return "it would make other rules"
			}
			for _, before := range a[i].sets[:j] {
				if place(b[i].sets, before) > at && overlap(before.Prop, d.Prop) && place(a[i].sets, d) == j {
					prop := d.Prop
					if len(before.Prop) > len(prop) {
						prop = before.Prop
					}
					return fmt.Sprintf("it sets %s twice, and the last one wins in an @apply", prop)
				}
			}
		}
	}
	return ""
}

// overlap reports whether one declaration can take back what another one sets, on a page whose
// lines go from left to right or from right to left.
func overlap(a, b string) bool {
	switch {
	case a == b:
		return true
	case strings.HasPrefix(a, "--") || strings.HasPrefix(b, "--"):
		return false
	case strings.HasPrefix(a, b+"-") || strings.HasPrefix(b, a+"-"):
		return true
	}
	ofA, sidesA := sidesOf(a)
	ofB, sidesB := sidesOf(b)
	switch {
	case ofA != ofB:
		return false
	case len(sidesA) == 0 || len(sidesB) == 0:
		return true
	case strings.HasSuffix(ofA, "radius"): // the start can be on the left or on the right
		return isLogical(sidesA) != isLogical(sidesB)
	case isLogical(sidesA) && isLogical(sidesB):
		return sidesA[0] == sidesB[0] && len(sidesA) != len(sidesB) // inline and inline-start
	}
	return isLogical(sidesA) != isLogical(sidesB) && isAcross(sidesA) == isAcross(sidesB)
}

// sidesOf returns a property without the sides that it is for, and these.
func sidesOf(property string) (of string, sides []string) {
	var rest []string
	for _, word := range strings.Split(property, "-") {
		switch word {
		case "top", "right", "bottom", "left", "start", "end", "inline", "block", "row", "column", "align", "justify":
			sides = append(sides, word)
		case "place": // align-content and justify-content together
		default:
			rest = append(rest, word)
		}
	}
	if len(rest) == 0 {
		return "inset", sides
	}
	return strings.Join(rest, "-"), sides
}

func isLogical(sides []string) bool {
	return slices.ContainsFunc(sides, func(s string) bool { return s == "inline" || s == "block" || s == "start" || s == "end" })
}

// isAcross reports whether these are sides on the left and on the right.
func isAcross(sides []string) bool {
	return slices.ContainsFunc(sides, func(s string) bool { return s == "inline" || s == "left" || s == "right" })
}

// merging is what functions and components that leave class names out do with lists.
type merging struct {
	*go4windmerge.Merger
	css   string
	names map[string]bool
	sets  []declared // what the names are for, once it is needed
}

// declared is one line of a stylesheet, for a class.
type declared struct {
	class       string
	what        string // the property, and where: the at-rules and the rest of the selector
	value       string
	isImportant bool
}

// checkMerged finds the lists that have to stay as they are.
func (s *Sorter) checkMerged(all []*sorting) (err error) {
	if len(all) == 0 {
		return nil
	}
	m := &merging{names: map[string]bool{}}
	for _, l := range all {
		for _, name := range l.names {
			m.names[name] = true
		}
	}
	if m.css, err = s.build(slices.Sorted(maps.Keys(m.names))); err != nil {
		return err
	}
	m.Merger = go4windmerge.New(m.css)
	for _, l := range all {
		l.why = m.otherwise(l.names, l.sorted)
	}
	return nil
}

// otherwise says why a function that merges class names makes something else of these lists, or
// "" if it doesn't.
func (m *merging) otherwise(old, now []string) string {
	left := func(names []string) []string {
		names = strings.Fields(m.Merge(names...))
		slices.Sort(names)
		return slices.Compact(names)
	}
	before, after := left(old), left(now)
	if slices.Equal(before, after) || maps.Equal(m.look(before), m.look(after)) {
		return ""
	}
	for _, all := range []struct{ names, left []string }{{old, after}, {now, before}} {
		for _, r := range m.Explain(all.names...) {
			if slices.Contains(all.left, r.Class) {
				var others []string
				for _, class := range r.By {
					others = append(others, strconv.Quote(class))
				}
				return strconv.Quote(r.Class) + " and " + strings.Join(others, ", ") + " are for the same, and the last one can win here"
			}
		}
	}
	return "its order can decide here"
}

// look returns what an element with these classes gets. In "overflow-hidden truncate" the
// second one replaces the first one, and in "truncate overflow-hidden" both stay. That looks
// the same.
func (m *merging) look(names []string) map[string]declared {
	if m.sets == nil {
		m.read(tailwind.ParseCSS(m.css).Nodes, "", "")
	}
	all := map[string]declared{}
	for _, d := range m.sets {
		if slices.Contains(names, d.class) && (d.isImportant || !all[d.what].isImportant) {
			d.class = ""
			all[d.what] = d
		}
	}
	return all
}

var ruleClassRe = lazyregexp.New(`\.((?:` + escape + `|[\w-]|[^\x00-\x7f])+)`)

func (m *merging) read(nodes []*tailwind.Node, around, selector string) {
	for _, n := range nodes {
		switch {
		case n.Type == tailwind.RuleNode:
			m.read(n.Nodes, around, nested(selector, n.Selector))
		case n.Type == tailwind.AtRuleNode && n.Name == "layer":
			m.read(n.Nodes, around, selector)
		case n.Type == tailwind.AtRuleNode:
			m.read(n.Nodes, around+"@"+n.Name+" "+n.Params+" ", selector)
		case n.Type == tailwind.DeclNode && selector != "":
			for _, one := range splitOutside(selector, ",") {
				for _, at := range ruleClassRe.FindAllStringSubmatchIndex(one, -1) {
					if class := classfind.Unescape(one[at[2]:at[3]]); m.names[class] {
						what := around + one[:at[0]] + "&" + one[at[1]:] + " " + n.Prop
						m.sets = append(m.sets, declared{class, what, n.Value, n.Important})
					}
				}
			}
		}
	}
}
