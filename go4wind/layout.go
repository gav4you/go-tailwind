package go4wind

import (
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind4"
)

// This file reads from stylesheets what they say about an element, as far as it decides
// about one topic, such as how wide the element gets with a long text in it.

type layout struct {
	topic
	hasLayers bool                    // as Tailwind 4 has, where these decide which rule wins
	names     map[string]bool         // the classes of Tailwind that this is about
	own       map[string][]setting    // what they set
	rules     map[string][]otherRule  // those that go by something else, by what the element has: ".card", "li", "[data-open" or "*"
	marks     []string                // of these, the texts behind a bracket
	reached   map[reach]bool          // what isReached found out
	pages     []string                // those with a <style> element that says something about it
	styled    map[*doc]string         // which of these a text is from
	known     map[string][][]compound // selectors that some layout had already
	count     int                     // of the settings
	tries     int                     // to fit a rule to an element
}

// topic is what a layout is read for.
type topic struct {
	props   map[string]bool              // the properties that decide about it, or nil for all
	matters func(setting, compound) bool // whether a rule for this that isn't for a class of Tailwind can change it
	applied func(text string) []setting  // what "@apply flex hidden" sets, roughly
	inStyle *lazyregexp.Regexp           // the names of properties in a style attribute that isUnsure doesn't go by
}

// isAbout reports whether a property decides about the topic.
func (t topic) isAbout(prop string) bool { return t.props == nil || t.props[prop] }

// setting is a declaration for the elements that have a class.
type setting struct {
	prop, value string
	from, to    float64 // the widths of the screens that it is for, in pixels
	isUnsure    bool    // it goes by something else as well, such as hover
	needsMouse  bool    // it is in @media (hover: hover)
	needsFocus  bool    // it is for :focus or the like
	isAround    bool    // as :focus-within, for what is around the element with the focus
	isImportant bool
	isWeak      bool // it loses against Tailwind's classes, because of its layer or its selector
	rank        int  // of two for the same the higher one wins
}

// otherRule is one that classes of Tailwind don't tell about. With one an element can be
// laid out in any way.
type otherRule struct {
	parts       []compound
	sets        []setting
	isElsewhere bool   // it is in a stylesheet that a page need not load
	page        string // if it is in a <style> element there
}

// widths is about how wide an element gets with a long text.
var widths = topic{
	props: setOf(`display position float inset inset-inline inset-inline-start inset-inline-end left right
		width min-width max-width inline-size min-inline-size max-inline-size overflow overflow-x overflow-y overflow-inline overflow-block
		margin margin-inline margin-inline-start margin-inline-end margin-left margin-right
		flex flex-grow flex-shrink flex-basis flex-flow flex-direction flex-wrap align-items align-self justify-items justify-self place-items place-self
		grid grid-template grid-template-columns grid-auto-columns grid-auto-flow grid-column grid-column-end grid-area
		table-layout columns column-count
		white-space text-wrap text-wrap-mode text-overflow container container-type contain writing-mode zoom`),
	matters: func(s setting, _ compound) bool { return s.isWide() },
	applied: func(text string) []setting {
		if applyRe.MatchString(text) {
			return []setting{{prop: "display"}}
		}
		return nil
	},
}

func setOf(words string) map[string]bool {
	all := map[string]bool{}
	for _, word := range strings.Fields(words) {
		all[word] = true
	}
	return all
}

// layout reads what the CSS of these classes says about a topic, and the project's own
// rules in the stylesheet.
func (c *checker) layout(names map[string]bool, about topic) (*layout, error) {
	css, err := c.build(slices.Sorted(maps.Keys(names)))
	if err != nil {
		return nil, err
	}
	l := &layout{topic: about, hasLayers: c.missing.version == 4, names: names, own: map[string][]setting{}, rules: map[string][]otherRule{}, known: c.selectors, reached: map[reach]bool{}, styled: map[*doc]string{}}
	in := at{to: math.Inf(1), isTailwinds: true}
	if c.missing.version == 3 {
		in.depth = 1 // it has no layers
	}
	if err := l.read(css, in); err != nil {
		return nil, err
	}
	return l, l.readWhole(c, c.sheet)
}

// readWhole is read for a stylesheet that several rules need.
func (l *layout) readWhole(c *checker, css string) error {
	nodes, err := c.tree(css)
	if err == nil {
		l.readNodes(nodes, at{to: math.Inf(1), depth: 1})
	}
	return err
}

// tree is nodesOf for a stylesheet that several rules need.
func (c *checker) tree(css string) (nodes []*tailwind4.TreeNode, err error) {
	nodes, ok := c.trees[css]
	if !ok {
		if nodes, err = nodesOf(css); err != nil {
			return nil, err
		}
		if c.trees == nil {
			c.trees = map[string][]*tailwind4.TreeNode{}
		}
		c.trees[css] = nodes
	}
	return nodes, nil
}

// addAll adds what there is to know about the layout in the whole project: the rules for
// the classes of all pages, and other stylesheets. It isn't known which of these a page
// loads.
func (l *layout) addAll(c *checker) error {
	if c.missing.build() {
		_ = l.readWhole(c, c.missing.sheet) // when it can't be read, it is as if there was none
	}
	if c.styles == nil {
		if err := c.readStyles(); err != nil {
			return err
		}
	}
	clear(l.reached)
	clear(l.styled)
	for _, s := range c.styles {
		l.readRoughly(s.page, s.css)
	}
	return nil
}

// style is a stylesheet of the project, or a <style> element in a page.
type style struct{ page, css string }

// readStyles reads all of them. Each topic needs them, and to go through a whole project
// takes a while.
func (c *checker) readStyles() error {
	c.styles = []style{}
	visit := func(file string, _ bool) {
		isSheet := filekind.IsStylesheet(file)
		if !isSheet && !filekind.IsCode(file) {
			return
		}
		text, err := os.ReadFile(file)
		switch {
		case err != nil:
		case filepath.Ext(file) == ".css":
			c.styles = append(c.styles, style{"", string(text)})
		case isSheet:
			c.styles = append(c.styles, style{"", lineCommentRe.ReplaceAllString(string(text), "")})
		default:
			for _, m := range styleRe.FindAllStringSubmatch(string(text), -1) {
				c.styles = append(c.styles, style{filepath.ToSlash(file), m[1]})
			}
		}
	}
	for _, file := range c.missing.scanned {
		if _, ok := c.missing.rel(realSlashPath(file)); !ok {
			visit(file, false)
		}
	}
	return c.missing.o.walk(visit)
}

// ---- reading rules ----

// at is where a rule is in a stylesheet.
type at struct {
	selector    string
	from, to    float64
	isUnsure    bool
	needsMouse  bool
	isWeak      bool
	depth       int  // of the layers in the one for utilities
	hasLayer    bool // components have a layer of their own, see hasComponents
	isTailwinds bool // the stylesheet is for the classes in names
	isElsewhere bool
	page        string
}

// with returns a setting with what it takes from the place.
func (in at) with(s setting) setting {
	s.from, s.to, s.isUnsure, s.needsMouse, s.isWeak = in.from, in.to, in.isUnsure, in.needsMouse, in.isWeak
	return s
}

// nodesOf returns the rules of a finished stylesheet. Both versions of Tailwind have CSS that nothing can
// read for a few class names that nobody means, such as [a(b:c]. Those rules are left out.
func nodesOf(css string) ([]*tailwind4.TreeNode, error) {
	nodes, err := tailwind4.ParseNodes(css)
	if err == nil {
		return nodes, nil
	}
	if nodes, err := tailwind4.ParseNodes(readable(css)); err == nil {
		return nodes, nil
	}
	return nil, err
}

// readable returns a finished stylesheet without the rules that can't be read. What Tailwind writes ends a
// line with each {, and the } for it is alone in a line that starts in the same place.
func readable(css string) string {
	var out strings.Builder
	lines := strings.SplitAfter(css, "\n")
	for i := 0; i < len(lines); i++ {
		start, rule := i, lines[i]
		if text := strings.TrimRight(rule, "\r\n"); strings.HasSuffix(text, "{") {
			closing := text[:len(text)-len(strings.TrimLeft(text, " \t"))] + "}"
			for j := i + 1; j < len(lines); j++ {
				if strings.TrimRight(lines[j], "\r\n") == closing {
					i = j
					break
				}
			}
			if rule = strings.Join(lines[start:i+1], ""); i > start && !canRead(rule) {
				if rule = lines[start] + readable(strings.Join(lines[start+1:i], "")) + lines[i]; !canRead(rule) {
					continue
				}
			}
		}
		out.WriteString(rule)
	}
	return out.String()
}

func canRead(css string) bool {
	_, err := tailwind4.ParseNodes(css)
	return err == nil
}

func (l *layout) read(css string, in at) error {
	nodes, err := nodesOf(css)
	if err != nil {
		return err
	}
	in.hasLayer = hasComponents(nodes)
	l.readNodes(nodes, in)
	return nil
}

func (l *layout) readNodes(nodes []*tailwind4.TreeNode, in at) {
	var sets []setting
	for _, n := range nodes {
		now := in
		switch {
		case n.Type == "decl" && in.depth > 0 && in.from < in.to && l.isAbout(n.Prop): // else it is for printing
			l.count++
			s := in.with(setting{prop: n.Prop, value: n.Value, rank: l.count})
			if n.Important {
				s.rank, s.isImportant, s.isWeak = s.rank+1<<30, true, false
			}
			if in.depth > 1 {
				s.rank -= 1 << 29 // rules in no layer of their own win
			}
			sets = append(sets, s)
		case n.Type == "atrule" && n.Name == "layer":
			if in.depth == 0 && n.Params != "utilities" && !(in.hasLayer && n.Params == "components") {
				continue
			}
			now.depth++
			now.isWeak = in.isWeak || n.Params != "utilities"
		case n.Type == "atrule" && n.Name == "media":
			from, to, ok := screens(n.Params)
			now.from, now.to, now.isUnsure = max(in.from, from), min(in.to, to), in.isUnsure || !ok
			now.needsMouse = in.needsMouse || mouseRe.MatchString(n.Params)
		case n.Type == "atrule" && (n.Name == "supports" || n.Name == "container" || n.Name == "starting-style"):
			now.isUnsure = true
		case n.Type == "atrule":
			continue
		case n.Type == "rule":
			now.selector = nested(in.selector, n.Selector)
		}
		l.readNodes(n.Nodes, now)
	}
	l.add(sets, in)
}

// add notes what a rule sets.
func (l *layout) add(sets []setting, in at) {
	if len(sets) == 0 {
		return
	}
	all, ok := l.known[in.selector]
	if !ok {
		all = selectors(in.selector)
		if l.known != nil {
			l.known[in.selector] = all
		}
	}
	for _, parts := range all {
		last := parts[len(parts)-1]
		isPlain := len(parts) == 1 && last.isPlain && last.tag == "" && len(last.classes) == 1
		class := ""
		if i := slices.IndexFunc(last.classes, func(name string) bool { return l.names[name] }); i >= 0 {
			class = last.classes[i]
		}
		needsFocus := slices.ContainsFunc(parts, compound.needsFocus)
		isAround := needsFocus && !slices.ContainsFunc(parts, compound.isAtFocus)
		isWeak := (!l.hasLayers || in.isTailwinds || in.depth > 1) && isWeaker(in.selector, parts)
		var others []setting
		for _, s := range sets {
			s.isUnsure, s.isWeak = s.isUnsure || !isPlain, s.isWeak || isWeak && !s.isImportant
			s.needsFocus, s.isAround = needsFocus, isAround
			switch {
			case class != "" && in.isTailwinds && (len(parts) == 1 || strings.Contains(class, ":")):
				l.own[class] = append(l.own[class], s)
			case class != "" && (in.isElsewhere || slices.ContainsFunc(l.own[class], s.isLike)): // the same again
			case l.matters(s, last):
				others = append(others, s)
			}
		}
		if len(others) == 0 {
			continue
		}
		key := "*"
		switch {
		case len(last.classes) > 0:
			key = "." + last.classes[0]
		case last.tag != "":
			key = last.tag
		case last.id != "" || len(last.words) > 0 || len(last.attrs) > 0:
			mark := slices.Concat([]string{last.id}, last.words, last.attrs)
			mark = slices.DeleteFunc(mark, func(text string) bool { return text == "" })
			if key = "[" + mark[0]; l.rules[key] == nil {
				l.marks = append(l.marks, mark[0])
			}
		}
		l.rules[key] = append(l.rules[key], otherRule{parts, others, in.isElsewhere, in.page})
		if in.page != "" && !slices.Contains(l.pages, in.page) {
			l.pages = append(l.pages, in.page)
		}
	}
}

// isWeaker reports whether a rule loses against any class in the same layer, because its
// selector has only the names of elements or is one :where(…).
func isWeaker(selector string, parts []compound) bool {
	const where = ":where"
	return strings.HasPrefix(selector, where+"(") && closing(selector, len(where), true) == len(selector)-1 ||
		!slices.ContainsFunc(parts, func(p compound) bool { return !p.isPlain || len(p.classes) > 0 })
}

// isLike reports whether two settings say the same.
func (s setting) isLike(other setting) bool {
	s.rank = other.rank
	return s == other
}

// isWide reports whether a rule that is not for a class of Tailwind can change with this
// how wide something gets.
func (s setting) isWide() bool {
	if strings.HasPrefix(s.value, "-moz-") {
		return false // the same follows for the other browsers
	}
	switch s.prop {
	case "position":
		return s.value == "absolute" || s.value == "fixed"
	case "display":
		return s.value != "none" && s.value != "list-item"
	case "overflow", "overflow-x", "overflow-y", "white-space", "text-wrap", "text-wrap-mode", "table-layout":
		return s.value != "visible" && s.value != "nowrap" && s.value != "auto"
	}
	return true
}

// isPlace reports whether it says where something is that is placed with "absolute". That
// decides how wide it gets, and does nothing for others.
func (s setting) isPlace() bool {
	return slices.Contains([]string{"left", "right", "top", "bottom"}, s.prop) || strings.HasPrefix(s.prop, "inset")
}

// isMargin reports whether it is a margin that isn't "auto". It does nothing for how wide
// something gets either, unless it wins against a class that makes the margin "auto".
func (s setting) isMargin() bool {
	return strings.HasPrefix(s.prop, "margin") && !strings.Contains(s.value, "auto")
}

// lineCommentRe matches the comments that Sass and Less have as well.
var lineCommentRe = lazyregexp.New(`(?m)(?:^|\s)//.*$`)

// readRoughly notes the rules of a stylesheet that a page need not load, and that can be
// one for Sass or for another version of Tailwind.
func (l *layout) readRoughly(page, css string) {
	css = cssCommentRe.ReplaceAllString(css, "")
	type block struct {
		at
		sets []setting
	}
	open := []block{{at: at{to: math.Inf(1), isElsewhere: true, page: page}}}
	start := 0
	for i := 0; i < len(css); i++ {
		if css[i] != ';' && css[i] != '{' && css[i] != '}' {
			continue
		}
		text, in := strings.TrimSpace(css[start:i]), &open[len(open)-1]
		start = i + 1
		if css[i] == '{' {
			b := block{at: in.at}
			name, params, _ := strings.Cut(text, " ")
			switch {
			case name == "@utility":
				b.selector = "." + params
			case strings.HasPrefix(text, "@media print") || strings.HasPrefix(name, "@") && strings.Contains(name, "keyframes"):
				b.selector = "::" // it is for no element on a screen
			case name == "@media":
				from, to, ok := screens(params)
				if !ok && strings.ContainsAny(params, "$@") {
					to = phone + 1 // a variable of Sass or Less, which can be the width of a phone
				}
				b.from, b.to, b.needsMouse = max(in.from, from), min(in.to, to), in.needsMouse || mouseRe.MatchString(params)
			case name == "@layer":
				b.isWeak = in.isWeak || params != "utilities"
			case !strings.HasPrefix(name, "@"):
				b.selector = nested(in.selector, text)
			}
			open = append(open, b)
			continue
		}
		prop, value, _ := strings.Cut(text, ":")
		switch prop = strings.ToLower(strings.TrimSpace(prop)); {
		case strings.HasPrefix(prop, "@apply"):
			for _, s := range l.applied(text) {
				in.sets = append(in.sets, in.at.with(s))
			}
		case prop != "" && l.isAbout(prop):
			value, _, isImportant := strings.Cut(strings.ToLower(value), "!")
			s := in.at.with(setting{prop: prop, value: strings.TrimSpace(value), isImportant: isImportant})
			s.isWeak = s.isWeak && !isImportant
			in.sets = append(in.sets, s)
		}
		if css[i] == '}' && len(open) > 1 {
			l.add(in.sets, in.at)
			open = open[:len(open)-1]
		}
	}
}

// applyRe matches the utilities that can change how wide something gets.
var applyRe = lazyregexp.New(`[\s:!](?:block|contents|flow-root|truncate|absolute|fixed|(?:inline|flex|grid|table|float|w|min-w|max-w|size|basis|shrink|grow|overflow|items|justify-items|self|justify-self|place|auto-cols|columns|m[xselr]?-auto)(?:-[^\s;]*)?)(?:[\s!]|$)`)

// screens returns the widths of the screens that a media query is for, from the first up
// to the last. ok is false if it is also about something else.
func screens(query string) (from, to float64, ok bool) {
	to = math.Inf(1)
	query, isNot := strings.CutPrefix(strings.TrimSpace(query), "not all and ")
	for _, part := range strings.Split(query, " and ") {
		switch part = strings.TrimSpace(part); part {
		case "all", "screen", "only screen":
			continue
		case "print", "(forced-colors: active)":
			return 0, 0, true
		}
		m := screenRe.FindStringSubmatch(part)
		if m == nil {
			return 0, math.Inf(1), false
		}
		width, _ := strconv.ParseFloat(m[3], 64)
		if m[4] != "px" {
			width *= 16
		}
		switch m[1] + m[2] {
		case "min", ">=":
			from = max(from, width)
		case ">":
			from = max(from, math.Floor(width)+1)
		case "<":
			to = min(to, width)
		default:
			to = min(to, math.Floor(width)+1)
		}
	}
	if isNot {
		return 0, from, math.IsInf(to, 1)
	}
	return from, to, true
}

// mouseRe matches the media query that Tailwind 4 has for hover. No phone matches it.
var mouseRe = lazyregexp.New(`\(\s*hover\s*:\s*hover\s*\)`)

var screenRe = lazyregexp.New(`^\(\s*(?:(min|max)-width\s*:|width\s*(>=|>|<=|<))\s*(\d*\.?\d+)(px|r?em)\s*\)$`)

// ---- which elements a rule is for ----

// compound is the part of a selector that is about one element. "ul > li.on" has two.
type compound struct {
	by      byte // how the element is placed to the one before: ' ', '>', '+' or '~'
	tag     string
	classes []string
	id      string
	attrs   []string // the names of attributes
	typeIs  string   // the value of the one for the type
	words   []string // these are in its start tag as well, such as the values of others
	states  []string // hover, disabled
	isPlain bool     // there is nothing more to it
}

// needsFocus reports whether the keyboard has to be at an element, or in it.
func (p compound) needsFocus() bool {
	return slices.ContainsFunc(slices.Concat(p.states, p.attrs), func(name string) bool {
		return strings.Contains(name, "focus") && name != "-moz-focusring" // which is there for the browser's outline
	})
}

// isAtFocus reports whether it has to be at the element itself.
func (p compound) isAtFocus() bool {
	return slices.Contains(p.states, "focus") || slices.Contains(p.states, "focus-visible")
}

// nested returns the selector of a rule in another one.
func nested(parent, selector string) string {
	switch {
	case parent == "":
		return selector
	case strings.Contains(parent, ","):
		parent = ":is(" + parent + ")"
	}
	var all []string
	for _, one := range splitOutside(selector, ",") {
		if strings.Contains(one, "&") {
			one = strings.ReplaceAll(one, "&", parent)
		} else {
			one = parent + " " + one
		}
		all = append(all, one)
	}
	return strings.Join(all, ",")
}

var (
	listRe   = lazyregexp.New(`(?:^|[\s>+~]):(?:is|where)\(`)
	pseudoRe = lazyregexp.New(`::|:(?:before|after|first-l)`)
	nameRe   = lazyregexp.New(`^(?:` + escape + `|[\w-]|[^\x00-\x7f])+`)
)

// maxSelectors is how many selectors a list can stand for. The lists in later ones are not
// taken apart.
const maxSelectors = 1 << 9

// selectors takes the selectors in a list apart. Those for pseudo-elements are left out.
func selectors(list string) (all [][]compound) {
	var add func(list string)
	add = func(list string) {
		for _, one := range splitOutside(list, ",") {
			if one = strings.TrimSpace(one); one == "" || pseudoRe.MatchString(one) {
				continue
			}
			at := listRe.FindStringIndex(one)
			if at == nil || len(all) >= maxSelectors {
				if parts := compounds(one); parts != nil { // else it is no more than ">"
					all = append(all, parts)
				}
				continue
			}
			before := one[:at[0]+strings.IndexByte(one[at[0]:], ':')] // :is(.a, .b) > p
			end := closing(one, at[1]-1, true)
			for _, inner := range splitOutside(one[at[1]:end], ",") {
				inner = strings.TrimSpace(inner)
				if strings.HasSuffix(strings.TrimSpace(before), ">") { // of a longer one only the last part is surely in it
					words := splitOutside(inner, " >+~")
					inner = words[len(words)-1]
				}
				add(before + inner + one[min(end+1, len(one)):])
			}
		}
	}
	add(list)
	return all
}

// compounds returns the parts of a selector.
func compounds(selector string) (parts []compound) {
	by, start, depth := byte(' '), 0, 0
	for i := 0; i <= len(selector); i++ {
		switch {
		case i < len(selector) && selector[i] == '\\':
			i += max(1, len(escapeRe.FindString(selector[i:min(i+8, len(selector))]))-1)
		case i < len(selector) && (selector[i] == '(' || selector[i] == '['):
			depth++
		case i < len(selector) && (selector[i] == ')' || selector[i] == ']'):
			depth--
		case i == len(selector) || depth == 0 && strings.IndexByte(" \n\t>+~", selector[i]) >= 0:
			if start < i {
				p := compoundOf(selector[start:i])
				p.by, by = by, ' '
				parts = append(parts, p)
			}
			if i < len(selector) && strings.IndexByte(">+~", selector[i]) >= 0 {
				by = selector[i]
			}
			start = i + 1
		}
	}
	return parts
}

func compoundOf(text string) compound {
	p := compound{isPlain: true}
	for i := 0; i < len(text); {
		c, name := text[i], ""
		if c == '.' || c == '#' || c == ':' {
			i++
		}
		if i < len(text) {
			name = nameRe.FindString(text[i:])
		}
		switch {
		case c == '.':
			p.classes = append(p.classes, classfind.Unescape(name))
		case c == '[' || c == '(':
			end := closing(text, i, true)
			p.isPlain = false
			switch is, n := typeIsRe.FindStringSubmatch(text[i:end]), len(p.states); {
			case c == '(' && n > 0 && p.states[n-1] == "has":
				p.states[n-1] += text[i:end] + ")" // :has(:focus)
			case c == '(':
			case is != nil:
				p.attrs, p.typeIs = append(p.attrs, "type"), is[1]
			default:
				words := strings.FieldsFunc(text[i:end], func(r rune) bool { return strings.ContainsRune(`[]="'~|^$*`, r) })
				p.attrs, p.words = append(p.attrs, words[:min(1, len(words))]...), append(p.words, words[min(1, len(words)):]...)
			}
			i = end + 1
			continue
		case c == '#':
			p.id, p.isPlain = name, false
		case c == ':':
			p.isPlain, p.states = false, append(p.states, name)
			if name == "root" {
				p.tag = "html"
			}
		case i == 0 && name != "":
			p.tag = strings.ToLower(name)
		}
		i += max(1, len(name))
	}
	return p
}

var (
	elementRe = lazyregexp.New(`^[a-z][a-z0-9]*$`)
	idRe      = lazyregexp.New(`\sid\s*=[\s{]*["'` + "`" + `]([\w-]+)["'` + "`" + `]`)
)

// fits reports whether an element can be the one that a part of a selector is about. If
// isSure is set, it has to be known.
func (p compound) fits(b *box, isSure bool) bool {
	if p.tag != "" && p.tag != b.tag && (isSure || elementRe.MatchString(b.tag)) {
		return false
	}
	if p.id != "" {
		if !strings.Contains(b.text, p.id) { // this is much faster
			return false
		}
		if is := idRe.FindStringSubmatch(b.text); is == nil || is[1] != p.id {
			return false
		}
	}
	if p.typeIs != "" {
		if is := fieldTypeRe.FindStringSubmatch(b.text); is != nil && is[1] != "" && is[1] != p.typeIs {
			return false
		}
	}
	return !slices.ContainsFunc(p.classes, func(name string) bool {
		if b.isUnsure {
			return isSure || !strings.Contains(b.text, name)
		}
		return !slices.ContainsFunc(b.classes, func(w classfind.Word) bool { return w.Text == name })
	}) && !slices.ContainsFunc(p.words, func(word string) bool { return !strings.Contains(b.text, word) }) &&
		!slices.ContainsFunc(p.attrs, func(name string) bool { return !b.hasAttr(name) })
}

// hasAttr reports whether an element has an attribute, or one like :hidden that can set it.
func (b *box) hasAttr(name string) bool { return b.attrAt(name) >= 0 }

// attrAt returns where that is in the start tag, or -1.
func (b *box) attrAt(name string) int {
	if !strings.Contains(b.text, name) {
		return -1
	}
	isPart := func(text string) bool { return nameRe.MatchString(text) }
	blank := func(quoted string) string { return strings.Repeat(" ", len(quoted)) } // hidden is a class as well
	text := quotesRe.ReplaceAllStringFunc(b.text, blank)
	for at := 0; ; at += len(name) {
		i := strings.Index(text[at:], name)
		if i < 0 {
			return -1
		}
		if at += i; at > 0 && !isPart(text[at-1:]) && !isPart(text[at+len(name):]) {
			return at
		}
	}
}

// maxTries is how often to try to fit a rule to an element. One such as "div div div div"
// can fit in very many ways.
const maxTries = 1 << 12

// isFor reports whether a rule can be for an element, by the parts up to i of its selector.
func (l *layout) isFor(b *box, r otherRule, i int) bool {
	if !r.parts[i].fits(b, r.isElsewhere) {
		return false
	}
	if l.tries++; l.tries > maxTries {
		return true
	}
	for i > 0 && (r.parts[i].by == '+' || r.parts[i].by == '~') {
		i-- // it isn't known what is next to an element
	}
	if i == 0 {
		return true
	}
	by, outer := r.parts[i].by, b
	for up := b.around; up != nil; up = up.around {
		if up.text == "" { // a component has more in it
			if by == '>' {
				break
			}
			continue
		}
		if l.isFor(up, r, i-1) {
			return true
		}
		if by == '>' {
			return false
		}
		outer = up
	}
	if outer.tag == "html" || outer.tag == "body" {
		return false
	}
	// The rest can be in another file. That is likely if more than a tag speaks for it.
	last := r.parts[len(r.parts)-1]
	if last.id != "" || len(last.words) > 0 || slices.ContainsFunc(last.classes, func(name string) bool { return !l.names[name] }) {
		return true
	}
	return !r.isElsewhere && (b.isStray() ||
		i < len(r.parts)-1 && !slices.ContainsFunc(r.parts[i-1].classes, func(name string) bool { return strings.Contains(name, ":") }))
}

// isStray reports whether an element is a part of a list or a table that is not in the
// same file.
func (b *box) isStray() bool {
	lists := "ul ol menu"
	if b.tag != "li" {
		if lists = "table"; displayOf[b.tag] == "" || !strings.HasPrefix(displayOf[b.tag], "table-") {
			return false
		}
	}
	for up := b.around; up != nil; up = up.around {
		if slices.Contains(strings.Fields(lists), up.tag) {
			return false
		}
	}
	return true
}

// isReached reports whether a rule can be for an element that its classes don't tell of.
func (l *layout) isReached(b *box) bool {
	key := reach{b.sum(), l.stylesOf(b.doc)}
	is, ok := l.reached[key]
	if !ok {
		is = l.canSet(b, func(s setting) bool { return !s.isPlace() && !s.isMargin() })
		l.reached[key] = is
	}
	return is
}

// reach is an element for isReached. The same one is in many pages.
type reach struct {
	sum    uint64
	styles string
}

// stylesOf returns a text that only those have in common that are from the same pages with a
// style of their own.
func (l *layout) stylesOf(d *doc) string {
	if len(l.pages) == 0 || d == nil {
		return ""
	}
	all, ok := l.styled[d]
	if !ok {
		for i, page := range l.pages {
			if d.isFrom(page) {
				all += strconv.Itoa(i) + " "
			}
		}
		l.styled[d] = all
	}
	return all
}

// mayChange reports whether a class that an element has under a condition says something
// about the topic.
func (l *layout) mayChange(b *box) bool {
	return slices.ContainsFunc(b.perhaps, func(w classfind.Word) bool {
		return len(l.own[w.Text]) > 0 || len(l.rules["."+w.Text]) > 0
	})
}

// canSet reports whether such a rule can set something of this kind.
func (l *layout) canSet(b *box, isOne func(setting) bool) bool {
	keys := []string{"*", b.tag}
	for _, w := range b.classes {
		keys = append(keys, "."+w.Text)
	}
	for _, text := range l.marks {
		if strings.Contains(b.text, text) {
			keys = append(keys, "["+text)
		}
	}
	return slices.ContainsFunc(keys, func(key string) bool {
		return slices.ContainsFunc(l.rules[key], func(r otherRule) bool {
			last := len(r.parts) - 1
			if r.page != "" && (b.doc == nil || !b.isFrom(r.page)) && len(r.parts[last].classes) == 0 {
				return false // that page has its own look
			}
			l.tries = 0
			return slices.ContainsFunc(r.sets, isOne) && l.isFor(b, r, last)
		})
	})
}

// showsElsewhere reports whether a rule for the focus of an element can show something in it
// or next to it, as input:focus + .knob does.
func (l *layout) showsElsewhere(b *box) bool {
	for _, rules := range l.rules {
		for _, r := range rules {
			last := len(r.parts) - 1
			at := slices.IndexFunc(r.parts[:last], compound.isAtFocus)
			if at < 0 || !slices.ContainsFunc(r.sets, setting.isSeen) || slices.ContainsFunc(r.parts[last].classes, func(name string) bool {
				return strings.Contains(name, ":") || !strings.Contains(b.src, name) // the first is one of Tailwind's, such as in-focus:underline
			}) {
				continue
			}
			if l.tries = 0; l.isFor(b, r, at) {
				return true
			}
		}
	}
	return false
}

// ---- how an element is laid out ----

// shape is how an element is laid out on a screen: the values of the properties, and which
// class each is from as "display by".
type shape map[string]string

// set sets a property. One for several sets those that matter here.
func (s shape) set(prop, value, class string) {
	words := splitOutside(value, " ")
	switch prop {
	case "inline-size", "min-inline-size", "max-inline-size":
		prop = strings.Replace(prop, "inline-size", "width", 1)
	case "block-size", "min-block-size", "max-block-size":
		prop = strings.Replace(prop, "block-size", "height", 1)
	case "overflow":
		s["overflow-y"], s["overflow-y by"] = words[len(words)-1], class
		prop, value = "overflow-x", words[0]
	case "overflow-inline":
		prop = "overflow-x"
	case "overflow-block":
		prop = "overflow-y"
	case "inset":
		s["top"], s["right"], s["bottom"], value = sides(words)
		prop = "left"
	case "inset-block":
		s["bottom"] = words[len(words)-1]
		prop, value = "top", words[0]
	case "inset-block-start":
		prop = "top"
	case "inset-block-end":
		prop = "bottom"
	case "inset-inline":
		s["right"] = words[len(words)-1]
		prop, value = "left", words[0]
	case "inset-inline-start":
		prop = "left"
	case "inset-inline-end":
		prop = "right"
	case "margin":
		_, s["margin-right"], _, value = sides(words)
		prop = "margin-left"
	case "margin-inline":
		s["margin-left"] = words[0]
		prop, value = "margin-right", words[len(words)-1]
	case "margin-inline-start":
		prop = "margin-left"
	case "margin-inline-end":
		prop = "margin-right"
	case "place-items":
		s["align-items"] = words[0]
		prop, value = "justify-items", words[len(words)-1]
	case "place-self":
		s["align-self"] = words[0]
		prop, value = "justify-self", words[len(words)-1]
	case "flex-flow":
		s["flex-direction"], s["flex-wrap"] = "row", "nowrap"
		for _, word := range words {
			if strings.Contains(word, "wrap") {
				s["flex-wrap"] = word
			} else {
				s["flex-direction"] = word
			}
		}
		return
	case "flex": // none, 1, auto, 1 1 0%, 0 auto
		s["flex-grow"], s["flex-shrink"], s["flex-basis"], s["flex-shrink by"] = "1", "1", "auto", class
		numbers := 0
		for _, word := range words {
			if _, err := strconv.ParseFloat(word, 64); err != nil {
				s["flex-basis"] = word
				continue
			}
			switch numbers++; numbers {
			case 1:
				s["flex-grow"], s["flex-basis"] = word, "0" // which is 0% for a browser
			case 2:
				s["flex-shrink"] = word
			default:
				s["flex-basis"] = "0px" // the only one without a unit
			}
		}
		switch words[0] {
		case "none":
			s["flex-grow"], s["flex-shrink"], s["flex-basis"] = "0", "0", "auto"
		case "initial":
			s["flex-grow"], s["flex-basis"] = "0", "auto"
		}
		return
	case "text-wrap", "text-wrap-mode":
		if value != "nowrap" {
			value = "normal"
		}
		prop = "white-space"
	}
	s[prop], s[prop+" by"] = value, class
}

// sides returns the values for the four sides in one such as "0 auto".
func sides(words []string) (top, right, bottom, left string) {
	at := func(is ...int) string {
		for _, i := range is {
			if i < len(words) {
				return words[i]
			}
		}
		return words[0]
	}
	return words[0], at(1), at(2), at(3, 1)
}

// The kinds of widths
const (
	widthAuto    = iota // nothing says it
	widthContent        // it goes by what is in the element
	widthPart           // it goes by the element around it
	widthFixed          // it is the same with any text
)

func widthKind(value string) int {
	switch value = strings.TrimSpace(value); {
	case value == "" || value == "auto" || value == "none" || value == "initial" || value == "unset":
		return widthAuto
	case strings.HasSuffix(value, "-content") || strings.HasPrefix(value, "fit-content"):
		return widthContent
	case strings.Contains(value, "%") || strings.HasSuffix(value, "stretch") || strings.HasSuffix(value, "available"):
		return widthPart
	}
	return widthFixed
}

// shape returns how an element is laid out on a screen of this width. ok is false if that
// also goes by something else, such as hover.
func (l *layout) shape(b *box, width float64) (s shape, ok bool) {
	if b.isUnsure || l.mayChange(b) || l.inStyle != nil && hasStyle(b.text, l.inStyle) || l.isReached(b) {
		return nil, false
	}
	type wordSetting struct {
		setting
		class string
	}
	var all []wordSetting
	for _, w := range b.classes {
		for _, one := range l.own[w.Text] {
			switch {
			case width < one.from || width >= one.to:
			case !one.isUnsure:
				all = append(all, wordSetting{one, w.Text})
			case one.prop != "display" || one.value != "none":
				return nil, false
			}
		}
	}
	slices.SortStableFunc(all, func(a, b wordSetting) int { return a.rank - b.rank })
	s = shape{"display": displayOf[b.tag]}
	if b.tag == "fieldset" {
		s["min-width"] = "min-content"
	}
	for _, one := range all {
		s.set(one.prop, one.value, one.class)
	}
	if b.tag == "button" || b.tag == "fieldset" { // browsers lay them out in their own way
		switch display := s["display"]; {
		case s.isFlex() || s.isGrid() || display == "none" || display == "contents":
		case strings.HasPrefix(display, "inline"):
			s["display"] = "inline-block"
		default:
			s["display"] = "block"
		}
	}
	return s, s["writing-mode"] == "" && s["zoom"] == "" && s["columns"] == "" && s["column-count"] == ""
}

// laid is an element and how it is laid out.
type laid struct {
	*box
	shape
}

// chain returns an element and what is around it, from the inside outwards. The last one
// has no shape if that also goes by something else. isHidden is true if one of them isn't
// there.
func (l *layout) chain(b *box, width float64) (all []laid, isHidden bool) {
	isKnown := true
	for ; b != nil; b = b.around {
		switch s, ok := l.shape(b, width); {
		case ok && s.is("display", "none"):
			return nil, true
		case !isKnown || ok && s.is("display", "contents"): // that has no box
		default:
			if isKnown = ok; !ok {
				s = nil
			}
			all = append(all, laid{b, s})
		}
	}
	for i := len(all) - 1; i >= 0; i-- { // items and what stands apart are no parts of a line or a table
		e := all[i]
		if i+1 < len(all) && (all[i+1].isFlex() || all[i+1].isGrid()) || e.is("position", "absolute", "fixed") || !e.is("float", "", "none") {
			switch display := e.shape["display"]; {
			case display == "inline" || display == "inline-block" || e.isInTable():
				e.shape["display"] = "block"
			default:
				e.shape["display"] = strings.TrimPrefix(display, "inline-")
			}
		}
	}
	return all, false
}

func (s shape) is(prop string, values ...string) bool { return slices.Contains(values, s[prop]) }

func (s shape) isFlex() bool    { return s.is("display", "flex", "inline-flex") }
func (s shape) isRow() bool     { return s.isFlex() && !strings.HasPrefix(s["flex-direction"], "column") }
func (s shape) isGrid() bool    { return s.is("display", "grid", "inline-grid") }
func (s shape) isTable() bool   { return s.is("display", "table", "inline-table") }
func (s shape) isInTable() bool { return strings.HasPrefix(s["display"], "table-") }

// width returns what kind of width a property says.
func (s shape) width(prop string) int { return widthKind(s[prop]) }

// isPart reports whether an element is no wider than its place.
func (s shape) isPart() bool {
	return s.width("width") == widthPart || s.width("max-width") == widthPart
}

// isLimited reports whether an element is no wider with a long text in it than with a
// short one.
func (s shape) isLimited() bool {
	return s.width("width") == widthFixed && !s.is("display", "table-cell") || s.width("max-width") == widthFixed || s.isContained()
}

// cuts reports whether an element has what truncate sets.
func (s shape) cuts() bool {
	return s.is("text-overflow", "ellipsis") && s.is("overflow-x", "hidden", "clip") && s.is("white-space", "nowrap", "pre")
}

// canShrink reports whether an element in a flex row or a grid can be narrower than what is
// in it. If it scrolls one way, it does so the other way too.
func (s shape) canShrink() bool {
	least := s.width("min-width")
	scrolls := func(prop string) bool { return !s.is(prop, "", "visible", "clip") }
	return least == widthFixed || least == widthPart || scrolls("overflow-x") || scrolls("overflow-y")
}

// hasBasis reports whether an item of a flex row has the same width with any text, unless
// that is too wide for the row.
func (s shape) hasBasis() bool {
	return s.width("flex-basis") == widthFixed && s.is("flex-grow", "", "0")
}

// isStiff reports whether an item of a flex row is always as wide as what is in it.
func (s shape) isStiff() bool {
	return s.is("flex-shrink", "0") && s.is("flex-basis", "", "auto") && !s.isPart() && !s.isLimited()
}

// isContained reports whether nothing around an element goes by what is in it. Parts of a
// line and tables can't do that.
func (s shape) isContained() bool {
	return !s.is("display", "inline") && !s.isTable() && !s.isInTable() &&
		(!s.is("container-type", "", "normal") || strings.Contains(s["contain"], "size") || s.is("contain", "strict"))
}

// plainColumnRe matches the columns that are at least as wide as what is in them.
var plainColumnRe = lazyregexp.New(`^(?:auto|\d*\.?\d+fr|repeat\(\s*\d+\s*,\s*(?:auto|\d*\.?\d+fr)\s*\))$`)

// hasShares reports whether a grid has columns that share the place, with fr. An element that
// spans two or more columns doesn't make these any wider.
func (s shape) hasShares() bool { return strings.Contains(s["grid-template-columns"], "fr") }

// openColumnRe matches the columns that get as wide as what is in them, if there is room.
var openColumnRe = lazyregexp.New(`^$|fr\b|auto|max-content|none|subgrid`)

// hasFixedColumn reports whether a grid has a column with a width of its own, or with the
// least that is possible.
func (s shape) hasFixedColumn() bool {
	columns := s["grid-template-columns"]
	if s.is("grid-template-columns", "", "none") {
		columns = s["grid-auto-columns"]
	}
	return slices.ContainsFunc(splitOutside(columns, " "), func(column string) bool { return !openColumnRe.MatchString(column) })
}

// spans reports whether an item of a grid can be in two or more columns.
func (s shape) spans() bool {
	return s["grid-column"] != "" || s["grid-column-end"] != "" || s["grid-area"] != ""
}

// columns reports whether each column of a grid is at least as wide as what is in it, as
// those are that a grid makes on its own. isGiven is false for these.
func (s shape) columns() (isPlain, isGiven bool) {
	given := s["grid-template-columns"]
	if isGiven = given != "" && given != "none"; isGiven {
		isPlain = !slices.ContainsFunc(splitOutside(given, " "), func(column string) bool { return !plainColumnRe.MatchString(column) })
	} else {
		isPlain = s.is("grid-auto-columns", "", "auto")
	}
	return isPlain && s["grid"] == "" && s["grid-template"] == "", isGiven
}
