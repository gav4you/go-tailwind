// Package look works out what a browser makes of an element with some classes. It is for
// comparing two stylesheets that say the same in different ways, as those of Tailwind 3 and
// Tailwind 4 do: `padding-left: 1rem; padding-right: 1rem` and `padding-inline:
// calc(var(--spacing) * 4)` are the same look.
package look

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/internal/upgrade"
	"github.com/gav4you/go4wind/tailwind"
)

// Sheet is a stylesheet as Tailwind makes it.
type Sheet struct {
	rules  map[string][]*rule // by class
	others map[string][]*rule // by selector, those for no class or for several
	values map[string]string  // of the custom properties that are set for the whole page
	from   map[string]int     // the layers that these are from
	own    map[string]bool    // custom properties with more than one value, or for some elements only
	layers []string           // the first one loses
	count  int
	tags   map[string][]Class // see OfTag
}

// rule is what a rule says about one of its classes.
type rule struct {
	at    int
	layer int // place in the layers, and one more than all of them without a layer
	spec  [3]int
	where string // its conditions, and which elements it is for, with & for the one with the class
	full  string // the selector as Relation writes it
	text  string // the selector as it is
	decls []declaration
}

type declaration struct {
	prop, value string
	isImportant bool
}

// New reads a stylesheet.
func New(css string) *Sheet {
	s := &Sheet{rules: map[string][]*rule{}, others: map[string][]*rule{}, values: map[string]string{}, from: map[string]int{}, own: map[string]bool{}, tags: map[string][]Class{}}
	root := parse(css)
	s.findLayers(root)
	s.read(root, scope{layer: -1})
	for name := range s.own {
		delete(s.values, name)
	}
	return s
}

var brokenLine = lazyregexp.New(`^<css input>:(\d+):`)

// parse reads CSS without the lines that are none, as a browser does. Tailwind 4 writes some, for
// a class such as `[aria-label^="a:b"]`.
func parse(css string) *tailwind.Node {
	for {
		root, err := tryParse(css)
		if err == nil {
			return root
		}
		m := brokenLine.FindStringSubmatch(err.Error())
		if m == nil {
			panic(err)
		}
		n, _ := strconv.Atoi(m[1])
		lines := strings.Split(css, "\n")
		if n < 1 || n > len(lines) || lines[n-1] == "" {
			panic(err)
		}
		lines[n-1] = ""
		css = strings.Join(lines, "\n")
	}
}

func tryParse(css string) (root *tailwind.Node, err error) {
	defer func() {
		switch e := recover().(type) {
		case nil:
		case *tailwind.BuildError:
			err = e
		default:
			panic(e)
		}
	}()
	return tailwind.ParseCSS(css), nil
}

// Has reports whether the stylesheet has a rule for a class.
func (s *Sheet) Has(class string) bool { return len(s.rules[class]) > 0 }

// Where returns for which elements a class does something, and on which conditions, with & for
// the element that has it. More than one of them are in a line each.
func (s *Sheet) Where(class string) string {
	var all []string
	for _, r := range s.rules[class] {
		if !slices.Contains(all, r.where) {
			all = append(all, r.where)
		}
	}
	slices.Sort(all)
	return strings.Join(all, "\n")
}

var importLayer = lazyregexp.New(`\blayer\(([^)]*)\)`)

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
		if m := importLayer.FindStringSubmatch(n.Params); n.Name == "import" && m != nil {
			add(m[1])
		}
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
	var selectors []string
	for _, selector := range in.selectors {
		selectors = append(selectors, spread(selector)...)
	}
	for _, selector := range selectors {
		r := &rule{at: s.count, layer: layer, spec: specificity(selector), full: Relation(selector), text: selector, decls: decls}
		where := func(selector string) string {
			return strings.Join(append(slices.Clone(in.conditions), Relation(selector)), " | ")
		}
		classes := upgrade.ClassesIn(selector)
		if len(classes) == 0 {
			s.addValues(in, selector, decls)
		}
		class, ok := subject(classes)
		if !ok {
			r.where = where(selector)
			s.others[r.where] = append(s.others[r.where], r)
			continue
		}
		r.where = where(selector[:class.Start] + "&" + selector[class.End:])
		s.rules[class.Name] = append(s.rules[class.Name], r)
	}
}

// spread writes `:is([type="date"], select):focus`, which comes from a rule in another one, as
// two selectors.
func spread(selector string) []string {
	if !strings.HasPrefix(selector, ":is(") {
		return []string{selector}
	}
	end := upgrade.EndOfParentheses(selector, 3)
	if end <= 4 || end == len(selector) {
		return []string{selector}
	}
	all := upgrade.SplitList(selector[4:end-1], ',')
	for i, one := range all {
		all[i] = strings.TrimSpace(one) + selector[end:]
	}
	return all
}

// prefixedMarker is `group` or `peer` with a prefix, as in `.tw\:group:hover .tw\:group-hover\:flex`.
var prefixedMarker = lazyregexp.New(`^[a-z]+:(?:group|peer)(?:/|$)`)

// subject returns the class that a rule is for. In one for `group-hover:flex` or `dark:flex`
// that is the class with the variant and not `group` or `dark`. It is false for a rule about
// how several classes are arranged.
func subject(classes []upgrade.ClassAt) (subject upgrade.ClassAt, ok bool) {
	for _, class := range classes {
		if strings.Contains(class.Name, ":") && !prefixedMarker.MatchString(class.Name) {
			return class, true
		}
	}
	for _, class := range classes {
		if class.Name != classes[0].Name {
			return subject, false
		}
	}
	if len(classes) == 0 {
		return subject, false
	}
	return classes[0], true
}

// addValues reads the custom properties that a rule for all elements sets.
func (s *Sheet) addValues(in scope, selector string, decls []declaration) {
	isForAll := slices.Contains([]string{"*", ":root", ":host", "html", "::before", "::after", ":before", ":after", "::backdrop"}, selector)
	layer := in.layer
	if layer < 0 {
		layer = len(s.layers)
	}
	for _, d := range decls {
		switch {
		case !strings.HasPrefix(d.prop, "--") || strings.HasPrefix(d.prop, "--tw-") && !isForAll:
			// a class with --tw-… sets its own
		case strings.Contains(d.value, "var("+d.prop+")") || strings.Contains(d.value, "var("+d.prop+","):
			// one that names itself has no value
		case !isForAll || len(in.conditions) > 0:
			s.own[d.prop] = true
		case layer >= s.from[d.prop]:
			s.values[d.prop], s.from[d.prop] = d.value, layer
		}
	}
}

var nameAfter = lazyregexp.New(`&[a-zA-Z][\w-]*`)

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
				// &div is an element with a name as well
				text = nameAfter.ReplaceAllStringFunc(text, func(part string) string { return part[1:] + "&" })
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

// TakeValues takes the custom properties of another stylesheet that this one has no values for.
func (s *Sheet) TakeValues(from *Sheet) {
	for name, value := range from.values {
		if _, ok := s.values[name]; !ok {
			s.values[name] = value
		}
	}
}

// Weighs says which of two classes wins in this stylesheet where both set the same: it is
// negative when that is b. The layers are not asked.
func (s *Sheet) Weighs(a, b string) int {
	x, y := s.rules[a], s.rules[b]
	if len(x) == 0 || len(y) == 0 {
		return len(x) - len(y)
	}
	first, second := x[len(x)-1], y[len(y)-1]
	return cmp.Or(slices.Compare(first.spec[:], second.spec[:]), first.at-second.at)
}

// Rules returns the selectors of the rules that Of knows nothing of, with their conditions.
func (s *Sheet) Rules() []string { return slices.Sorted(maps.Keys(s.others)) }

// Rule returns what these rules set.
func (s *Sheet) Rule(where string) map[string]Value {
	rules, lead := s.others[where], ""
	if children, ok := strings.CutSuffix(where, between); ok && len(rules) == 0 {
		// As Tailwind 4 writes it. The names of the properties have the selector then
		rules, lead, where = s.others[children+newBetween], where+" | ", children+newBetween
	} else {
		where = ""
	}
	var sets []set
	for _, r := range rules {
		for _, d := range r.decls {
			for _, d := range expand(d) {
				sets = append(sets, set{d, r, ""})
			}
		}
	}
	values := map[string]Value{}
	s.cascade(sets, where, func(prop string, value Value) { values[strings.TrimPrefix(prop, lead)] = value })
	return values
}

// Beating returns the selectors, as Relation writes them, of the rules that win against one of
// Rules where both are for the same element and set the same property.
func (s *Sheet) Beating(where string) (all []string) {
	sets := map[string]bool{}
	for _, r := range s.others[where] {
		for _, d := range r.decls {
			for _, d := range expand(d) {
				sets[d.prop] = true
			}
		}
	}
	add := func(rules []*rule) {
		for _, r := range rules {
			if !slices.Contains(all, r.full) && slices.ContainsFunc(s.others[where], func(loser *rule) bool {
				return r != loser && r.layer == loser.layer && cmp.Or(slices.Compare(r.spec[:], loser.spec[:]), r.at-loser.at) > 0 && mayMeet(r.full, loser.full)
			}) && slices.ContainsFunc(r.decls, func(d declaration) bool {
				return slices.ContainsFunc(expand(d), func(d declaration) bool { return sets[d.prop] })
			}) {
				all = append(all, r.full)
			}
		}
	}
	for _, rules := range s.others {
		add(rules)
	}
	for _, rules := range s.rules {
		add(rules)
	}
	slices.Sort(all)
	return all
}

var (
	lastCompound = lazyregexp.New(`(?:^|[\s>+~])([^\s>+~]*)$`)
	elementName  = lazyregexp.New(`^[a-zA-Z][\w-]*`)
	fieldType    = lazyregexp.New(`\[type=["']?([\w-]+)["']?\]`)
)

// mayMeet reports whether two selectors can be for the same element, by its name and its type.
func mayMeet(a, b string) bool {
	x, y := lastCompound.FindString(a), lastCompound.FindString(b)
	nameA, nameB := elementName.FindString(strings.TrimLeft(x, " >+~")), elementName.FindString(strings.TrimLeft(y, " >+~"))
	typeA, typeB := fieldType.FindStringSubmatch(x), fieldType.FindStringSubmatch(y)
	return (nameA == "" || nameB == "" || strings.EqualFold(nameA, nameB)) && (typeA == nil || typeB == nil || typeA[1] == typeB[1])
}

type set struct {
	declaration
	*rule
	by string
}

// Of returns what classes set together, by "property" for the element itself and by
// "selector | property" for others.
func (s *Sheet) Of(classes ...Class) map[string]Value { return s.OfAt(nil, classes...) }

// OfTag returns classes that stand for the rules for an element by its name and by its type if it
// is a field, for OfAt. Those with a condition about other elements are not among them.
func (s *Sheet) OfTag(tag, itsType string) (all []Class) {
	name := tag + "[" + itsType + "]"
	if _, ok := s.tags[name]; !ok {
		var rules []*rule
		for _, some := range s.others {
			for _, r := range some {
				if rest, ok := ofElement(r.full, tag, itsType); ok {
					placed := *r
					placed.where = strings.TrimSuffix(r.where, r.full) + "&" + rest
					rules = append(rules, &placed)
				}
			}
		}
		slices.SortFunc(rules, func(a, b *rule) int { return a.at - b.at })
		for _, r := range rules {
			class := "<" + r.full + " " + strconv.Itoa(r.at) + ">" // which nobody writes in a page
			s.rules[class] = append(s.rules[class], r)
			if c := (Class{class, class}); !slices.Contains(s.tags[name], c) {
				s.tags[name] = append(s.tags[name], c)
			}
		}
	}
	return s.tags[name]
}

// Element returns the selector and the declarations of a class from OfTag that set a property.
func (s *Sheet) Element(class, property string) (at int, selector string, decls []string) {
	for _, r := range s.rules[class] {
		at, selector = r.at, r.text
		for _, d := range r.decls {
			if slices.ContainsFunc(expand(d), func(d declaration) bool { return d.prop == property }) {
				decls = append(decls, d.prop+": "+d.value+";")
			}
		}
	}
	return at, selector, decls
}

// ofElement reports whether a selector is for an element by itself, and returns what else it asks
// for, such as `:checked`.
func ofElement(selector, tag, itsType string) (rest string, ok bool) {
	if strings.ContainsAny(selector, " >+~*,.#&") {
		return "", false
	}
	rest = selector
	if name := elementName.FindString(rest); name != "" {
		if !strings.EqualFold(name, tag) {
			return "", false
		}
		rest = rest[len(name):]
	} else if m := fieldType.FindStringSubmatch(rest); m == nil {
		return "", false
	}
	if m := fieldType.FindStringSubmatch(rest); m != nil {
		if m[1] != itsType {
			return "", false
		}
		rest = strings.Replace(rest, m[0], "", 1)
	}
	return rest, !strings.Contains(rest, "[") && !strings.Contains(rest, "::")
}

// Wheres returns the conditions and selectors that classes have rules for, for OfAt.
func (s *Sheet) Wheres(classes ...Class) (all []string) {
	for _, class := range classes {
		for _, r := range s.rules[class.Plain] {
			all = append(all, r.where)
		}
	}
	return all
}

// OfAt is Of that says also what there is at the places of another look, such as `:hover` in a
// wide window, which this one can have no rule for.
func (s *Sheet) OfAt(wheres []string, classes ...Class) map[string]Value {
	groups := s.setsOf(classes)
	look := map[string]Value{}
	// What is there from some width on counts for wider ones too
	narrower := map[string][]float64{}
	for where := range groups {
		if width, rest, ok := fromWidth(where); ok {
			narrower[rest] = append(narrower[rest], width)
		}
	}
	for _, where := range wheres {
		if width, rest, ok := fromWidth(where); ok && (len(groups[rest]) > 0 || len(narrower[rest]) > 0) && !slices.Contains(narrower[rest], width) {
			narrower[rest] = append(narrower[rest], width)
		}
	}
	for rest, widths := range narrower {
		slices.Sort(widths)
		for i, width := range widths {
			where := atWidth(width, rest)
			if i > 0 {
				groups[where] = append(slices.Clone(groups[atWidth(widths[i-1], rest)]), groups[where]...)
			} else {
				groups[where] = append(slices.Clone(groups[rest]), groups[where]...)
			}
		}
	}
	// A state has the custom properties that the element has in any state
	always := func(where string) (sets []set) {
		from := "&"
		if width, _, ok := fromWidth(where); ok {
			for _, w := range narrower["&"] { // which are sorted
				if w <= width {
					from = atWidth(w, "&")
				}
			}
		}
		for _, d := range groups[from] {
			if strings.HasPrefix(d.prop, "--") {
				sets = append(sets, d)
			}
		}
		return sets
	}
	for where, sets := range groups {
		if _, rest, ok := fromWidth(where); where != "&" && !(ok && rest == "&") {
			sets = slices.Concat(always(where), sets)
		}
		s.cascade(sets, where, func(prop string, value Value) { look[prop] = value })
	}
	return look
}

// setsOf returns what classes set, by the conditions and selectors that it is for.
func (s *Sheet) setsOf(classes []Class) map[string][]set {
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
	return groups
}

// InStates returns what an element with some classes looks like in the states that the rules of
// OfTag have, such as `:checked`, where the other classes count too.
func (s *Sheet) InStates(tags, classes []Class) map[string]Value {
	look := map[string]Value{}
	all, states := s.setsOf(append(slices.Clone(tags), classes...)), s.setsOf(tags)
	for where := range states {
		if where != "&" && strings.HasPrefix(where, "&") {
			s.cascade(slices.Concat(all["&"], all[where]), where, func(prop string, value Value) { look[prop] = value })
		}
	}
	return look
}

// cascade finds out which declarations win, and gives them to add. Their names start with
// where, unless that is the element itself.
func (s *Sheet) cascade(sets []set, where string, add func(prop string, value Value)) {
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
	case where != "&" && where != "":
		lead = where + " | "
	}
	for prop, value := range settled {
		if prop == "outline-style" && value == "none" && strings.Contains(where, "(forced-colors: active)") {
			continue // the rest of what `outline-hidden` does is there without the condition
		}
		add(lead+prop, Value{value, setBy(prop)})
	}
}

var fromWidthOn = lazyregexp.New(`^@media \(width >= ([\d.]+)px\) \| (.*)$`)

func fromWidth(where string) (width float64, rest string, ok bool) {
	m := fromWidthOn.FindStringSubmatch(where)
	if m == nil {
		return 0, "", false
	}
	width, err := strconv.ParseFloat(m[1], 64)
	return width, m[2], err == nil
}

func atWidth(width float64, rest string) string {
	return "@media (width >= " + strconv.FormatFloat(width, 'g', -1, 64) + "px) | " + rest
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
		if other := at(now, prop); !isSame(orInitial(prop, value.Text), orInitial(prop, other.Text)) {
			all = append(all, Difference{prop, value, other})
		}
	}
	for prop, value := range now {
		if _, ok := old[prop]; ok {
			continue
		}
		if other := at(old, prop); !isSame(orInitial(prop, value.Text), orInitial(prop, other.Text)) {
			all = append(all, Difference{prop, other, value})
		}
	}
	slices.SortFunc(all, func(a, b Difference) int { return strings.Compare(a.Property, b.Property) })
	return all
}

// orInitial returns what an element has for a property that no class sets, where that is known.
func orInitial(prop, value string) string {
	if value == "" && strings.HasSuffix(prop, "max-width") {
		return "none"
	}
	return value
}

// at returns the value of a property, also of one for a width that the look has no rule for.
func at(look map[string]Value, prop string) Value {
	value, ok := look[prop]
	width, rest, isWidth := fromWidth(prop)
	if ok || !isWidth {
		return value
	}
	most := -1.0
	for name, v := range look {
		if w, other, ok := fromWidth(name); ok && other == rest && w <= width && w > most {
			most, value = w, v
		}
	}
	if most < 0 {
		value = look[rest]
	}
	return value
}

// IsSame reports whether two values of a custom property are the same.
func IsSame(a, b string) bool {
	return isSame(strings.Join(strings.Fields(a), " "), strings.Join(strings.Fields(b), " "))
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
