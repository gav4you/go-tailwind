package intellisense

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind4"
)

// This file reads whole rules of a stylesheet, and finds the variants for their selectors:
// `.btn:hover { … }` is hover:, and `@media (min-width: 768px) { … }` is md:.

// Converted is what [System.FromCSS] finds.
type Converted struct {
	Elements []Element
	Notes    []string // what is not quite the same, and what classes can't do
}

// Element is an element that some CSS is for.
type Element struct {
	// Selector is the one in the CSS without the states that have a variant: ".btn" for
	// .btn:hover. It is "" for declarations that are in no rule.
	Selector string
	Classes  []Found
}

// FromCSS returns the classes that do the same as some CSS: declarations such as "padding: 18px",
// or whole rules. ok is false for a text that is no CSS.
func (s *System) FromCSS(text string) (found Converted, ok bool) {
	nodes, ok := s.readCSS(text)
	if !ok {
		return found, false
	}
	r := &rulesReader{System: s, works: map[string]bool{}}
	r.read(nodes, []string{""}, nil)
	for _, e := range r.elements {
		if classes := r.classes(e); len(classes) > 0 {
			found.Elements = append(found.Elements, Element{e.selector, classes})
		}
	}
	found.Notes = r.notes
	return found, len(found.Elements)+len(found.Notes) > 0
}

// readCSS parses rules and declarations: "padding: 16px; display: flex". The name of a class with a
// variant looks like a declaration too, but nobody means it as one.
func (s *System) readCSS(text string) (nodes []*tailwind4.TreeNode, ok bool) {
	if !strings.Contains(text, "{") {
		property, value, _ := strings.Cut(strings.TrimSpace(text), ":")
		if value = strings.TrimSpace(value); value == "" || !isIdentifier(property) || s.isVariant(property) && !strings.Contains(value, ";") {
			return nil, false
		}
	}
	nodes, err := tailwind4.ParseNodes("a{" + text + "}")
	if err != nil || len(nodes) != 1 {
		return nil, false
	}
	return nodes[0].Nodes, true
}

// rulesReader reads the rules of some CSS.
type rulesReader struct {
	*System
	elements   []*element
	notes      []string
	rules      int
	works      map[string]bool     // see isGood
	byVariants map[string]pagePart // see parts
}

// element is what the rules say about an element.
type element struct {
	selector string
	marks    []string // group or peer, for the variants of others
	states   []*state
}

// state is when an element has some declarations: "md:hover:", or "" for always.
type state struct {
	variants    string
	isImportant bool
	asked       []declaration
	applied     []string // class names in @apply

	// For a part of the page with a theme of its own, see partOf
	isInPart bool
	part     pagePart
	others   string
}

func (r *rulesReader) note(text string) {
	if !slices.Contains(r.notes, text) {
		r.notes = append(r.notes, text)
	}
}

func (r *rulesReader) element(selector string) *element {
	for _, e := range r.elements {
		if e.selector == selector {
			return e
		}
	}
	e := &element{selector: selector}
	r.elements = append(r.elements, e)
	return e
}

func (e *element) state(variants string, isImportant bool) *state {
	for _, st := range e.states {
		if st.variants == variants && st.isImportant == isImportant {
			return st
		}
	}
	st := &state{variants: variants, isImportant: isImportant}
	e.states = append(e.states, st)
	return st
}

// mostRules is how many are read. An answer about more would be too long for anybody.
const mostRules = 500

// read reads rules that are inside of others, or in none.
func (r *rulesReader) read(nodes []*tailwind4.TreeNode, selectors []string, around []*tailwind4.TreeNode) {
	var own []*tailwind4.TreeNode
	flush := func() {
		for _, selector := range selectors {
			if len(own) > 0 {
				r.add(selector, around, own)
			}
		}
		own = nil
	}
	for _, n := range nodes {
		isAtRule := n.Type == "atrule"
		switch {
		case n.Type == "decl", isAtRule && n.Name == "apply":
			own = append(own, n)
			continue
		case n.Type == "comment":
			continue
		}
		flush()
		switch {
		case !isAtRule:
			var inside []string
			for _, outer := range selectors {
				for _, selector := range eachOf(n.Selector) {
					if outer == "" && !strings.Contains(selector, "&") && !hasElement(selector) {
						selector = withElement(selector)
					}
					if len(inside) < mostRules {
						inside = append(inside, within(outer, selector))
					}
				}
			}
			r.read(n.Nodes, inside, around)
		case slices.Contains([]string{"media", "supports", "container", "starting-style"}, n.Name):
			r.read(n.Nodes, selectors, append(slices.Clip(around), n))
		case n.Name == "layer" && len(n.Nodes) > 0:
			r.read(n.Nodes, selectors, around)
		default:
			r.note("left out, because it belongs into a stylesheet: " + strings.TrimSpace("@"+n.Name+" "+n.Params))
		}
	}
	flush()
}

// eachOf returns the selectors of a rule. Those for one of several states, such as
// .btn:is(:hover, :focus), are one for each of them, since there is no class for both.
func eachOf(selector string) (all []string) {
	for _, one := range splitAtCommas(selector) {
		if strings.HasPrefix(one, ":is(") && closing(one, len(":is(")) == len(one)-1 { // as Tailwind 4 writes them
			all = append(all, eachOf(one[len(":is("):len(one)-1])...)
			continue
		}
		one = whereRe.ReplaceAllString(one, "$1")
		m := oneOfRe.FindStringSubmatchIndex(one)
		if m == nil {
			all = append(all, one)
			continue
		}
		for _, state := range splitAtCommas(one[m[2]:m[3]]) {
			all = append(all, one[:m[0]]+state+one[m[1]:])
		}
	}
	return all
}

var whereRe = lazyregexp.New(`:where\((\.[\w-]+)\)`)

var oneOfRe = lazyregexp.New(`:(?:is|where)\(((?:\s*:[a-z-]+\s*,)+\s*:[a-z-]+)\s*\)`)

// add reads the declarations that one selector has.
func (r *rulesReader) add(selector string, around, nodes []*tailwind4.TreeNode) {
	if r.rules++; r.rules > mostRules {
		r.note("only the first rules were read, because there are so many")
		return
	}
	parent, between := r.between(selector, nodes)
	if between != nil {
		selector = parent
	}
	name, variants, ok := r.stateOf(selector, around)
	if between != nil && ok {
		st := r.element(name).state(variants, false)
		st.asked = append(st.asked, between...)
		return
	}
	if !ok {
		r.note("left out, because no variant is for it: " + selector)
		return
	}
	for _, n := range nodes {
		if n.Type == "atrule" { // @apply
			st := r.element(name).state(variants, false)
			st.applied = append(st.applied, strings.Fields(n.Params)...)
			continue
		}
		if strings.TrimSpace(n.Value) == "" {
			continue
		}
		if strings.HasPrefix(n.Prop, "--") && isPage(name) {
			r.note("left out, because variables for the whole page belong into a stylesheet: " + cmp.Or(name, selector) + " { " + n.Prop + " }")
			continue
		}
		d := r.declaration(n.Prop, n.Value)
		if name, start := functionName(n.Value); n.Prop == "background" && name == "var" && closing(n.Value, start) == len(n.Value)-1 { // most likely a color
			d = r.declaration("background-color", n.Value)
		}
		st := r.element(name).state(variants, n.Important)
		st.asked = append(st.asked, d)
	}
}

// childrenRe finds the selectors for all children of an element but the first or the last one.
var childrenRe = lazyregexp.New(`^(.*?)\s*>\s*(?:\*\s*\+\s*\*|:not\(\[hidden\]\)\s*~\s*\*?:not\(\[hidden\]\)|li\s*\+\s*li|(?:\*|li)?:not\(:(first|last)-child\))$`)

// itemsRe is the same for a list, of which everything in it is a child.
var itemsRe = lazyregexp.New(`^((?:.*\s)?(?:ul|ol)(?:[.#[:][^\s>+~]*)?)\s+li(?:\s*\+\s*li|:not\(:(first|last)-child\))$`)

// between returns what a rule puts between the children of an element, which is their parent, as
// if they were properties of that one: space-y-4 is a class of the parent. The result is nil for
// a rule that does anything else.
func (r *rulesReader) between(selector string, nodes []*tailwind4.TreeNode) (parent string, all []declaration) {
	m := childrenRe.FindStringSubmatch(selector)
	if m == nil {
		if m = itemsRe.FindStringSubmatch(selector); m == nil {
			return "", nil
		}
	}
	side := map[string]string{"top": "y", "left": "x"}
	if m[2] == "last" {
		side = map[string]string{"bottom": "y", "right": "x"}
	}
	for _, n := range nodes {
		if n.Type != "decl" || n.Important {
			return "", nil
		}
		d := r.declaration(n.Prop, n.Value)
		for i, set := range d.sets {
			what, rest, _ := strings.Cut(set.property, "-")
			at, last, _ := strings.Cut(rest, "-")
			axis := side[at]
			_, _, isSize := size(set.value)
			switch {
			case axis == "":
				return "", nil
			case what == "margin" && last == "" && isSize:
				d.sets[i].property = "space-" + axis
			case what == "border" && last == "width" && isSize:
				d.sets[i].property = "divide-" + axis
			case what == "border" && (last == "color" || last == "style"):
				if d.sets[i].property = "divide-" + last; set.value == "solid" && len(d.sets) > 1 {
					d.sets[i] = setting{} // as all are
				}
			default:
				return "", nil
			}
		}
		if i := d.sets.at(""); i >= 0 {
			d.sets, d.written = slices.Delete(d.sets, i, i+1), slices.Delete(d.written, i, i+1)
		}
		all = append(all, d)
	}
	return m[1], all
}

// isPage reports whether a selector is for all of a page or for a theme of it.
func isPage(selector string) bool {
	return selector == ":root" || selector == ":host" || selector == "html" || selector == "body" || selector == "*" || isDarkRe.MatchString(selector)
}

// classes returns the classes for an element.
func (r *rulesReader) classes(e *element) (all []Found) {
	for _, mark := range e.marks {
		all = append(all, Found{Name: mark})
	}
	add := func(f Found) {
		if !slices.ContainsFunc(all, func(other Found) bool { return other.Name == f.Name }) {
			all = append(all, f)
		}
	}
	order := func(st *state) int {
		switch {
		case st.variants == "": // what is always so
			return 0
		case !st.isInPart:
			return 1
		}
		return 2
	}
	for _, st := range e.states {
		st.part, st.others, st.isInPart = r.partOf(st.variants)
	}
	slices.SortStableFunc(e.states, func(a, b *state) int { return order(a) - order(b) })
	e.colorAllSides()
	on := ""
	for _, st := range e.states {
		if last := r.last(st.variants); (last == "before" || last == "after") && len(st.asked) > 1 {
			st.asked = slices.DeleteFunc(st.asked, func(d declaration) bool { return d.sets[0] == setting{"content", `""`} }) // which these set themselves
		}
		c := r.classesFor(st.asked, surroundings{on, st.part, e.inParts(st)}, r.note)
		if st.variants == "" {
			on = c.on
		}
		for _, there := range c.there {
			there.leaveOut(c)
		}
		for _, k := range c.classes {
			f := k.Found
			if st.variants != "" || st.isImportant {
				name := r.inState(st, f.Name)
				f = Found{Name: name, Rule: r.Rule(name), Near: f.Near}
				if f.Rule == "" {
					r.note("there is no class for this: " + name)
					continue
				}
			}
			add(f)
		}
		for _, name := range st.applied {
			if name = r.inState(st, name); r.Rule(name) != "" {
				add(Found{Name: name, Rule: r.Rule(name)})
			}
		}
	}
	return all
}

// colorAllSides gives the color and the style of a line that is not on all sides to the others too,
// where they have none: people write border-l-4 border-amber-500, and not border-l-amber-500.
func (e *element) colorAllSides() {
	have, wide := map[string]bool{}, map[string]bool{}
	for _, st := range e.states {
		st.asked = withLines(st.asked)
		for _, d := range st.asked {
			for _, set := range d.sets {
				if side, what := borderOf(set.property); side != "" && (what != "width" || set.value != "0") {
					have[side] = true
					wide[side] = wide[side] || what == "width"
				}
			}
		}
	}
	if len(have) == 0 || len(have) == len(sides) || slices.ContainsFunc(sortedKeys(have), func(side string) bool { return !wide[side] }) {
		return
	}
	for _, st := range e.states {
		for _, what := range []string{"color", "style"} {
			values, last := map[string]bool{}, [2]int{-1, -1}
			n := 0
			for i, d := range st.asked {
				for k, set := range d.sets {
					if side, is := borderOf(set.property); side != "" && is == what {
						values[set.value], last = true, [2]int{i, k}
						n++
					}
				}
			}
			if n != len(have) || len(values) != 1 {
				continue
			}
			d := &st.asked[last[0]]
			value, written := d.sets[last[1]].value, d.written[last[1]]
			for _, side := range sides {
				if !have[side] {
					d.sets, d.written = append(d.sets, setting{"border-" + side + "-" + what, value}), append(d.written, written)
				}
			}
		}
	}
}

// last returns the last one of some variants.
func (r *rulesReader) last(variants string) string {
	variants = strings.TrimSuffix(variants, r.Separator)
	return variants[strings.LastIndex(variants, r.Separator)+1:]
}

// inState returns a class with the variants of a state.
func (r *rulesReader) inState(st *state, name string) string {
	if st.isImportant && r.Version == 3 {
		name = "!" + name
	} else if st.isImportant {
		name += "!"
	}
	if r.isApart() {
		return r.Prefix + st.variants + strings.TrimPrefix(name, r.Prefix)
	}
	return st.variants + name
}

// ---- Selectors ----

// compound is "a.link:hover" in "ul > a.link:hover".
type compound struct {
	combinator string   // what is in front of it: " ", ">", "+" or "~", or "" for the first one
	parts      []string // a, .link and :hover
}

func (c compound) String() string { return cmp.Or(strings.Join(c.parts, ""), "*") }

func compoundsOf(selector string) (all []compound) {
	var next compound
	end := func(combinator string) {
		if len(next.parts) > 0 {
			all = append(all, next)
			next = compound{}
		}
		if combinator != " " || next.combinator == "" {
			next.combinator = combinator
		}
	}
	selector = strings.TrimSpace(selector)
	for i := 0; i < len(selector); {
		switch c := selector[i]; {
		case isSpace(c):
			end(" ")
			i++
		case c == '>' || c == '+' || c == '~':
			end(string(c))
			i++
		default:
			start := i
			if c == '[' {
				for i++; i < len(selector) && selector[i] != ']'; i++ {
					if selector[i] == '"' || selector[i] == '\'' {
						i = skipString(selector, i) - 1
					}
				}
				i = min(i+1, len(selector))
			} else {
				for i++; i < len(selector) && (selector[i] == ':' && c == ':' && i == start+1 || isInName(selector[i])); i++ {
					if selector[i] == '\\' {
						i++
					}
				}
				if i = min(i, len(selector)); i < len(selector) && selector[i] == '(' {
					i = min(closing(selector, i+1)+1, len(selector))
				}
			}
			next.parts = append(next.parts, selector[start:i])
		}
	}
	end("")
	return all
}

func isInName(c byte) bool {
	return isLetterOrDigit(c) || c == '-' || c == '_' || c == '\\' || c >= 0x80
}

func textOf(all []compound) string {
	if len(all) == 1 && (len(all[0].parts) == 0 || slices.Equal(all[0].parts, []string{"&"})) {
		return "" // what the declarations around it are for
	}
	var b strings.Builder
	for i, c := range all {
		if i > 0 {
			if c.combinator != " " {
				b.WriteString(" " + c.combinator)
			}
			b.WriteByte(' ')
		}
		b.WriteString(c.String())
	}
	return b.String()
}

// isState reports whether a part of a selector says how an element is, and not which one it is.
func isState(part string) bool {
	switch {
	case strings.HasPrefix(part, ":"):
		name, inside, _ := strings.Cut(part, "(")
		if name == ":is" || name == ":where" {
			return !slices.ContainsFunc(splitAtCommas(strings.TrimSuffix(inside, ")")), func(one string) bool {
				isAround := strings.HasSuffix(one, " *") // the element is in such a one
				return one == "" || one[0] != '&' && !isAround && !isState(one) && !strings.Contains(inside, one+" *")
			})
		}
		return name != ":root" && name != ":host"
	case strings.HasPrefix(part, "[aria-"):
		return true
	case strings.HasPrefix(part, "[data-"):
		return !strings.HasPrefix(part, "[data-slot") && !strings.HasPrefix(part, "[data-test")
	}
	return slices.Contains([]string{"[disabled]", "[open]", "[hidden]", "[inert]", "[checked]", "[readonly]", "[required]"}, part)
}

// hasElement reports whether a selector says which element it is for.
func hasElement(selector string) bool {
	all := compoundsOf(selector)
	return len(all) > 0 && slices.ContainsFunc(all[len(all)-1].parts, func(part string) bool { return !isState(part) || part[0] == '[' })
}

// withElement returns a selector such as ::selection with the element that it is for, which is any.
func withElement(selector string) string {
	all := compoundsOf(selector)
	if len(all) == 0 {
		return selector
	}
	last := &all[len(all)-1]
	last.parts = append([]string{"*"}, last.parts...)
	return textOf(all)
}

// takeStates takes the states out of a compound. If there is nothing else in it, one attribute
// stays to say what it is for.
func (c *compound) takeStates() (states []string) {
	var others []string
	for _, part := range c.parts {
		if isState(part) {
			states = append(states, part)
		} else {
			others = append(others, part)
		}
	}
	if len(others) == 0 && len(states) > 0 && states[0][0] == '[' {
		others, states = states[:1], states[1:]
	}
	c.parts = others
	return states
}

var isDarkRe = lazyregexp.New(`(?i)^(\.(dark(-mode|-theme)?|theme-dark|is-dark)|\[[\w-]*(theme|mode|scheme)=dark\])$`)

// stateOf splits a selector into the one of the element, and the variants for when a rule is for it.
func (r *rulesReader) stateOf(selector string, around []*tailwind4.TreeNode) (element, variants string, ok bool) {
	var names []string
	for _, n := range around {
		is, ok := r.around(n, selector)
		if !ok {
			return "", "", false
		}
		names = append(names, is...)
	}
	all := compoundsOf(selector)
	v := r.knownFrom()
	for len(all) > 1 && all[1].combinator == " " {
		page := compound{parts: slices.DeleteFunc(slices.Clone(all[0].parts), func(part string) bool {
			return part == "html" || part == "body" || part == ":root"
		})}
		name := v.pages[r.normal(page.String())]
		if name == "" && isDarkRe.MatchString(r.normal(page.String())) && r.isVariant("dark") {
			name = "dark"
			r.note("dark" + r.Separator + " is for " + v.dark + " in this project, and not for " + page.String())
		}
		if name == "" {
			break
		}
		names, all = append(names, name), all[1:]
	}
	if len(all) == 0 {
		return "", r.join(names), true
	}

	// The states of the elements around it, or before it
	last := len(all) - 1
	outer, found := slices.Clone(all[:last]), 0
	var marked, mark, next string
	var its []string
	for i := range all[:last] {
		c := all[i]
		states := c.takeStates()
		if len(states) == 0 {
			continue
		}
		mark, next = "group", all[i+1].combinator
		if next == "+" || next == "~" {
			mark = "peer"
		}
		found++
		all[i] = c
		if len(c.parts) == 0 || mark == "peer" && i+1 != last || slices.ContainsFunc(all[i+1:], func(c compound) bool { return mark == "group" && (c.combinator == "+" || c.combinator == "~") }) {
			found = 2 // more than such a variant can say
			break
		}
		for _, state := range states {
			its = append(its, mark+"-"+r.variant(state))
		}
		if marked = textOf(all[:i+1]); !r.isGood(r.join(its)) {
			found = 2
			break
		}
	}
	if found == 1 {
		names = append(names, its...)
		if next == "+" {
			r.note(its[0] + r.Separator + " is also for the elements after the next one")
		}
		if e := r.element(marked); !slices.Contains(e.marks, mark) {
			e.marks = append(e.marks, mark)
		}
	}
	isItself := last > 0 && len(all[last].parts) > 0 && all[last].parts[0] == "&"
	if found == 0 && isItself { // `.sidebar &`
		found = 2
	}
	if found > 1 { // so the selector stays as it is
		before := inBrackets(strings.TrimSuffix(textOf(append(outer, compound{all[last].combinator, []string{"&"}})), " "))
		names = append(names, "["+strings.NewReplacer("_>_", ">", "_+_", "+", "_~_", "~").Replace(before)+"]")
		for i := range all[:last] {
			all[i].takeStates()
		}
	}

	// Its own
	var first, own, pseudo []string
	for _, state := range all[last].takeStates() {
		name := r.variant(state)
		if name == "" {
			return "", "", false
		}
		if strings.HasPrefix(r.normal(state), "::") {
			pseudo = append(pseudo, name)
		} else {
			own = append(own, name)
		}
	}
	if len(all) > 1 && slices.Equal(all[last].parts, []string{"*"}) { // `.list > *`
		if name := v.children[all[last].combinator]; name != "" {
			first, all = []string{name}, all[:last]
		}
	}
	if r.Version == 3 {
		names = append(append(append(names, own...), first...), pseudo...)
	} else {
		names = append(append(append(names, first...), own...), pseudo...)
	}
	if variants = r.join(names); isItself {
		all = all[len(all)-1:]
	}
	return textOf(all), variants, r.isGood(variants)
}

func (r *rulesReader) join(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return strings.Join(names, r.Separator) + r.Separator
}

// isGood reports whether there are such variants.
func (r *rulesReader) isGood(variants string) bool {
	if variants == "" {
		return true
	}
	good, ok := r.works[variants]
	if !ok {
		name := variants + "[order:1]"
		if r.isApart() {
			name = r.Prefix + name
		}
		good = len(r.CSS(name)) > 0
		r.works[variants] = good
	}
	return good
}

// sameParts are parts of selectors that have a newer form.
var sameParts = map[string]string{
	":before": "::before", ":after": "::after", ":first-letter": "::first-letter", ":first-line": "::first-line",
	":nth-child(2n+1)": ":nth-child(odd)", ":nth-child(2n)": ":nth-child(even)", "::-webkit-file-upload-button": "::file-selector-button",
	"::-webkit-input-placeholder": "::placeholder", ":-ms-input-placeholder": "::placeholder", "::-moz-placeholder": "::placeholder", ":-moz-placeholder": "::placeholder",
	"::-moz-selection": "::selection", ":-webkit-autofill": ":autofill",
}

// normal writes a part of a selector in the same way as others that mean the same.
func (r *rulesReader) normal(part string) string {
	part = strings.NewReplacer(`"`, "", "'", "", " ", "").Replace(part)
	return cmp.Or(sameParts[part], part)
}

// quotedRe finds the values that need no quotes: [data-state="open"].
var quotedRe = lazyregexp.New(`=["']([a-zA-Z][\w-]*)["']\]`)

// variant returns the variant for a state such as :hover or [aria-expanded="true"].
func (r *rulesReader) variant(state string) string {
	if name := r.knownFrom().states[r.normal(state)]; name != "" {
		return name
	}
	state = quotedRe.ReplaceAllString(state, "=$1]")
	var names []string
	if name, value, ok := strings.Cut(state, "-"); ok && (name == "[aria" || name == "[data") {
		names = append(names, name[1:]+"-["+inBrackets(value))
	}
	if inside, ok := strings.CutPrefix(state, ":has("); ok {
		names = append(names, "has-["+inBrackets(strings.TrimSuffix(inside, ")"))+"]")
	}
	for _, name := range append(names, "[&"+inBrackets(state)+"]") {
		if r.shorter != nil {
			name = r.shorter(name)
		}
		if r.isGood(r.join([]string{name})) {
			return name
		}
	}
	return ""
}

// ---- What the variants of a project are for ----

// variantTable has the variants of a project by what they are for.
type variantTable struct {
	states   map[string]string // by a part of a selector, such as :hover
	pages    map[string]string // by what is around: dark for .dark
	children map[string]string // by the combinator
	queries  map[string]string // by the condition of @media or @container, such as "@media width>=768"
	isRem    bool              // the sizes of a page are in rem
	dark     string            // what dark is for
}

// knownFrom returns the variants of the project without a value of their own.
func (r *rulesReader) knownFrom() *variantTable {
	if r.table != nil {
		return r.table
	}
	t := &variantTable{states: map[string]string{}, pages: map[string]string{}, children: map[string]string{}, queries: map[string]string{}}
	r.table = t
	add := func(to map[string]string, key, name string) {
		if to[key] == "" {
			to[key] = name
		}
	}
	for _, v := range r.Variants() {
		if v.Arbitrary {
			continue
		}
		for _, selector := range r.rawSelectors(v) {
			if v.Written == "dark" {
				t.dark = selector
			}
			if rule, inside, ok := strings.Cut(selector, " { "); ok {
				if !strings.HasPrefix(rule, "@media (hover: hover)") {
					continue
				}
				selector = strings.TrimSuffix(inside, " }")
			}
			if name, params, _ := strings.Cut(selector, " "); strings.HasPrefix(selector, "@") {
				t.isRem = t.isRem || strings.Contains(params, "rem")
				var keys []string
				for _, c := range r.conditions(params) {
					keys = append(keys, c.key)
				}
				add(t.queries, strings.TrimSpace(name+" "+strings.Join(keys, " and ")), v.Written)
				continue
			}
			switch strings.TrimSuffix(strings.TrimPrefix(selector, ":is("), ")") {
			case "& > *":
				add(t.children, ">", v.Written)
				continue
			case "& *":
				add(t.children, " ", v.Written)
				continue
			}
			all := compoundsOf(selector)
			switch {
			case len(all) == 2 && all[1].String() == "&" && all[1].combinator == " ": // .dark &
				add(t.pages, r.normal(all[0].String()), v.Written)
			case len(all) == 1 && len(all[0].parts) == 1 && strings.HasSuffix(selector, " &)"): // :is(.dark &)
				add(t.pages, r.normal(selector[strings.IndexByte(selector, '(')+1:len(selector)-len(" &)")]), v.Written)
			case len(all) == 1 && len(all[0].parts) == 2 && all[0].parts[0] == "&":
				part := all[0].parts[1]
				add(t.states, r.normal(part), v.Written)
				if name, start := functionName(strings.TrimPrefix(part, ":")); name == "is" || name == "where" {
					for _, one := range splitAtCommas(part[start+1 : len(part)-1]) {
						if page, ok := strings.CutSuffix(one, " *"); ok {
							add(t.pages, r.normal(page), v.Written)
						} else {
							add(t.states, r.normal(one), v.Written)
						}
					}
				}
			}
		}
	}
	return t
}

// ---- @media and the others ----

// condition is one of a query.
type condition struct {
	key     string // to compare it: width>=768
	written string
}

var rangeRe = lazyregexp.New(`^(?:([\d.]+[a-z]*)(<=?|>=?))?([a-z-]+)(<=?|>=?|=)([\d.]+[a-z]*)$`)

// conditions returns those of a query that have to hold together, such as min-width: 640px. A query
// with "or" or "not" is one condition as a whole.
func (s *System) conditions(params string) (all []condition) {
	whole := []condition{{strings.ToLower(oneSpaced(params)), params}}
	written := oneSpaced(params)
	pixels := func(word string) string {
		n, unit, ok := size(word)
		if ok && (unit == "rem" || unit == "em") {
			n, unit = float64(n*16), "px"
		}
		if !ok || unit != "px" {
			return word
		}
		return jsmath.Format(jsmath.Fixed(n, 3))
	}
	if rest, ok := strings.CutPrefix(written, "not all and "); ok { // as Tailwind 3 has max-md
		if inside := s.conditions(rest); len(inside) == 1 && strings.Contains(inside[0].key, ">=") {
			return []condition{{strings.Replace(inside[0].key, ">=", "<", 1), params}}
		}
		return whole
	}
	for _, one := range strings.Split(written, " and ") {
		key := strings.ToLower(strings.TrimSpace(one))
		switch key {
		case "screen", "only screen", "all", "only all", "":
			continue
		}
		inside, isInside := strings.CutPrefix(key, "(")
		if !isInside {
			if !isIdentifier(key) {
				return whole
			}
			all = append(all, condition{key, one})
			continue
		}
		if closing(inside, 0) != len(inside)-1 {
			return whole
		}
		inside = strings.ReplaceAll(inside[:len(inside)-1], " ", "")
		if feature, value, ok := strings.Cut(inside, ":"); ok {
			inside = feature + ":" + pixels(value)
			for prefix, sign := range map[string]string{"min-": ">=", "max-": "<="} {
				if feature, ok := strings.CutPrefix(feature, prefix); ok {
					inside = strings.Replace(feature, "inline-size", "width", 1) + sign + pixels(value)
				}
			}
			all = append(all, condition{inside, one})
			continue
		}
		if m := rangeRe.FindStringSubmatch(inside); m != nil {
			feature := strings.Replace(m[3], "inline-size", "width", 1)
			if m[1] != "" {
				all = append(all, condition{feature + map[string]string{"<": ">", "<=": ">=", ">": "<", ">=": "<="}[m[2]] + pixels(m[1]), one})
			}
			all = append(all, condition{feature + m[4] + pixels(m[5]), one})
			continue
		}
		if strings.ContainsAny(inside, "()") {
			return whole
		}
		all = append(all, condition{inside, one})
	}
	return all
}

var containerRe = lazyregexp.New(`^([\w-]+) (\(.*)$`)

// around returns the variants for a @media or something like it around a selector.
func (r *rulesReader) around(n *tailwind4.TreeNode, selector string) (names []string, ok bool) {
	rule, params, name := "@"+n.Name, strings.TrimSpace(n.Params), ""
	if m := containerRe.FindStringSubmatch(params); m != nil && n.Name == "container" && m[1] != "not" {
		name, params = "/"+m[1], m[2]
	}
	known := r.knownFrom()
	conditions := r.conditions(params)
	var keys []string
	for _, c := range conditions {
		keys = append(keys, c.key)
	}
	if found := known.queries[strings.TrimSpace(rule+" "+strings.Join(keys, " and "))]; found != "" {
		return []string{found + name}, true
	}
	if n.Name == "media" || n.Name == "container" {
		for _, c := range conditions {
			if c.key == "hover:hover" && r.Version == 4 && strings.Contains(selector, ":hover") { // which hover: has itself
				continue
			}
			found := r.query(rule, c)
			if found == "" {
				names = nil
				break
			}
			names = append(names, found+name)
		}
		if len(names) > 0 || len(conditions) == 0 || len(conditions) == 1 && conditions[0].key == "hover:hover" && r.Version == 4 && strings.Contains(selector, ":hover") {
			return names, true
		}
	}
	var all []string
	params = strings.ReplaceAll(strings.TrimSpace(n.Params), ": ", ":")
	if inside, ok := strings.CutPrefix(params, "("); ok && n.Name == "supports" && closing(inside, 0) == len(inside)-1 {
		all = append(all, "supports-["+inBrackets(inside[:len(inside)-1])+"]")
	}
	if params != "" && params[0] != '(' {
		params = " " + params
	}
	for _, name := range append(all, "["+strings.ReplaceAll(rule+params, " ", "_")+"]") {
		if r.shorter != nil {
			name = r.shorter(name)
		}
		if r.isGood(r.join([]string{name})) {
			return []string{name}, true
		}
	}
	return nil, false
}

var widthRe = lazyregexp.New(`^width(>=|<=|<)([\d.]+)$`)

// query returns the variant for one condition of @media or @container, or "".
func (r *rulesReader) query(rule string, c condition) string {
	known := r.knownFrom()
	if name := known.queries[rule+" "+c.key]; name != "" {
		return name
	}
	if c.key == "prefers-color-scheme:dark" && r.isVariant("dark") {
		r.note("dark" + r.Separator + " is for " + known.dark + " in this project, and not for what the system is set to")
		return "dark"
	}
	m := widthRe.FindStringSubmatch(c.key)
	if m == nil {
		return ""
	}
	at := ""
	if rule == "@container" {
		at = "@"
	}
	pixels := jsmath.Number(m[2])
	prefix := map[string]string{">=": "min-", "<": "max-", "<=": "max-"}[m[1]]
	if m[1] == "<=" { // up to 767px is below 768px
		nearest := math.Inf(1)
		name := ""
		for key, is := range known.queries {
			if end, ok := strings.CutPrefix(key, rule+" width<"); ok && !strings.HasPrefix(end, "=") {
				if far := jsmath.Number(end) - pixels; 0 <= far && far <= 1 && (far < nearest || far == nearest && is < name) {
					nearest, name = far, is
				}
			}
		}
		if name != "" {
			if nearest == 0 {
				r.note(name + r.Separator + " is for less than " + m[2] + "px, and not for " + m[2] + "px itself")
			}
			return name
		}
		r.note(at + prefix + "[…]" + r.Separator + " is for less than the size, and not for the size itself")
	}
	size := m[2] + "px"
	if known.isRem {
		size = jsmath.Format(pixels/16) + "rem"
	}
	name := at + prefix + "[" + size + "]"
	if !r.isGood(r.join([]string{name})) {
		return ""
	}
	return name
}
