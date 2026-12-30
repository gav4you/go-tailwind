package go4wind

import (
	"bytes"
	"cmp"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/go4windmerge"
	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind4"
)

// This file finds rules of the project that switch classes of Tailwind 4 off. All of
// Tailwind's classes are in a layer there, and a rule that is in none wins against
// every rule that is in one, whatever its selector is and wherever it stands:
//
//	@import "tailwindcss";
//	* { margin: 0; padding: 0 } /* no p-4 and no m-4 has an effect */
//
// Browsers say nothing about it, and with Tailwind 3 the classes won.

// unlayered has the rules of the project that are in no layer, and the classes of
// Tailwind that are on the same elements.
type unlayered struct {
	files   []*tailwind4.File
	rules   []*looseRule     // of two for the same element, the later one wins
	byClass map[string][]int // their places in rules, by the first of their classes
	byTag   map[string][]int // those without a class: "h1", or "*"
	uses    []*use
	seen    map[string]*use // nil for a class that is none of Tailwind's
}

// looseRule is a rule in no layer that is for all elements with a name or with some
// classes: h1, .card, a.btn. One with several such selectors is there for each.
type looseRule struct {
	node    *tailwind4.TreeNode
	tag     string // "" for any
	classes []string
	sets    []*tailwind4.TreeNode // its declarations, without the important ones
}

// use is a class of Tailwind on elements that the same rules are for.
type use struct {
	class string
	rules []int
	file  string // where it is first, or "" when that is not known
	line  int
	count int

	by        int // the rule that wins against it, or -1, once losses has looked
	isSettled bool
}

// plainRe matches the selectors that only ask for the name and the classes of an
// element.
var plainRe = lazyregexp.New(`^(\*|[a-zA-Z][\w-]*)?((?:\.(?:` + escape + `|[\w-]|[^\x00-\x7f])+)*)$`)

var oneClassRe = lazyregexp.New(`\.((?:` + escape + `|[\w-]|[^\x00-\x7f])+)`)

// findUnlayered returns the project's rules in no layer of a stylesheet.
func findUnlayered(sheet *tailwind4.Tree) *unlayered {
	u := &unlayered{files: sheet.Files, byClass: map[string][]int{}, byTag: map[string][]int{}, seen: map[string]*use{}}
	for _, n := range sheet.Nodes {
		if n.Type != "rule" || n.Source == nil || sheet.Files[n.Source[0]].IsBuiltIn() {
			continue
		}
		var sets []*tailwind4.TreeNode
		for _, d := range n.Nodes {
			if d.Type == "decl" && !d.Important && !strings.HasPrefix(d.Prop, "--") {
				sets = append(sets, d)
			}
		}
		for _, selector := range splitOutside(n.Selector, ",") {
			parts := plainRe.FindStringSubmatch(strings.TrimSpace(selector))
			if parts == nil {
				continue
			}
			r := &looseRule{node: n, tag: strings.ToLower(parts[1]), sets: sets}
			for _, class := range oneClassRe.FindAllStringSubmatch(parts[2], -1) {
				r.classes = append(r.classes, classfind.Unescape(class[1]))
			}
			u.rules = append(u.rules, r)
		}
	}
	slices.SortStableFunc(u.rules, func(a, b *looseRule) int {
		return cmp.Or(len(a.classes)-len(b.classes), a.tags()-b.tags())
	})
	for i, r := range u.rules {
		if r.classes == nil {
			u.byTag[r.tag] = append(u.byTag[r.tag], i)
		} else {
			u.byClass[r.classes[0]] = append(u.byClass[r.classes[0]], i)
		}
	}
	return u
}

// tags returns how many names of elements the selector has.
func (r *looseRule) tags() int {
	if r.tag == "" || r.tag == "*" {
		return 0
	}
	return 1
}

// look notes the classes in a file that are on elements with rules in no layer.
func (u *unlayered) look(c *checker, d *doc, lists []list) {
	if u == nil || len(u.rules) == 0 || d.isApart {
		return
	}
	src := d.src
	line, at := 1, 0
	for _, l := range lists {
		for _, words := range runs(src, l.Words) {
			rules := u.rulesFor(l.Kind, src, words)
			if rules == nil {
				continue
			}
			key := fmt.Sprint(rules)
			for _, w := range words {
				one, ok := u.seen[key+w.Text]
				if !ok && c.Has(w.Text) && !c.isIgnored(w.Text) {
					if w.Pos < at { // two lists can have the same place
						line, at = 1, 0
					}
					line += strings.Count(src[at:w.Pos], "\n")
					at = w.Pos
					one = &use{class: w.Text, rules: rules, file: d.file, line: line}
					u.uses = append(u.uses, one)
				}
				u.seen[key+w.Text] = one
				if one != nil {
					one.count++
				}
			}
		}
	}
}

// isApart reports whether a page is in a folder such as docs, where pages can have a
// stylesheet of their own. name is what realSlashPath returns.
func (m *missing) isApart(name string) bool {
	is := func(name string) bool {
		rel, ok := m.rel(name)
		return ok && (filekind.IsTest(rel) || spareRe.MatchString(rel))
	}
	return is(name) && !is(realSlashPath(m.o.Input))
}

// runs returns the words of a list in groups that are always on an element together.
// There can be code between two of them, so that not all of the words are there each
// time: class="p-4 {{if .Active}}active{{end}}".
func runs(src string, words []classfind.Word) (groups [][]classfind.Word) {
	start, end := 0, 0
	for i, w := range words {
		if i > 0 && (w.Pos < end || strings.TrimSpace(src[end:w.Pos]) != "") {
			groups = append(groups, words[start:i])
			start = i
		}
		end = w.Pos + len(w.Text)
	}
	return append(groups, words[start:])
}

// rulesFor returns the rules that are for an element with these classes.
func (u *unlayered) rulesFor(kind classfind.Kind, src string, words []classfind.Word) (rules []int) {
	if len(words) == 0 {
		return nil
	}
	tag, isKnown := "", kind != classfind.Attr
	is := func(name string) bool {
		if !isKnown {
			tag, isKnown = elementAt(src, words[0].Pos), true
		}
		return tag == name
	}
	has := func(class string) bool {
		return slices.ContainsFunc(words, func(w classfind.Word) bool { return w.Text == class })
	}
	for _, w := range words {
		for _, i := range u.byClass[w.Text] {
			r := u.rules[i]
			if !slices.ContainsFunc(r.classes, func(class string) bool { return !has(class) }) && (r.tags() == 0 || is(r.tag)) {
				rules = append(rules, i)
			}
		}
	}
	for name, all := range u.byTag {
		if name == "*" || is(name) {
			rules = append(rules, all...)
		}
	}
	slices.Sort(rules)
	return slices.Compact(rules)
}

const maxTag = 1 << 12 // how much of a tag can come before its class attribute

var tagRe = lazyregexp.New(`^<([a-zA-Z][\w.:-]*)`)

// elementAt returns the name of the element whose tag pos is in, or "" when that is not
// certain.
func elementAt(src string, pos int) string {
	_, name, _ := tagAt(src, pos)
	return name
}

// tagAt returns where the tag starts that pos is in, its name, and how many braces are
// open there: one in the class of <p if on { class="flex" }>. The name is "" when that
// is not certain.
func tagAt(src string, pos int) (start int, name string, depth int) {
	start = max(0, pos-maxTag)
	src = src[start:pos]
	open := len(src)
	var tag []string
	for tag == nil {
		if open = strings.LastIndexByte(src[:open], '<'); open < 0 {
			return 0, "", 0
		}
		tag = tagRe.FindStringSubmatch(src[open:])
	}
	for i := open + len(tag[0]); i < len(src); i++ {
		switch src[i] {
		case '{':
			depth++
		case '}':
			depth--
		case '"', '\'', '`':
			if n := strings.IndexByte(src[i+1:], src[i]); n >= 0 && depth == 0 {
				i += n + 1
			}
		case '>':
			if depth == 0 {
				return 0, "", 0 // the tag ends before it
			}
		}
	}
	return start + open, tag[1], depth
}

// problems returns one problem for each rule in no layer that wins against a class
// that says something else.
func (u *unlayered) problems(c *checker, compiled *tailwind4.Compiler) (out []Problem, err error) {
	if len(u.uses) == 0 {
		return nil, nil
	}
	var names []string
	for _, use := range u.uses {
		names = append(names, use.class)
	}
	if _, err := compiled.Build(names); err != nil {
		return nil, err
	}
	for _, l := range u.losses(compiled.Tree()) {
		if slices.ContainsFunc(l.rule.classes, c.isIgnored) || c.missing.isElsewhere(l.rule) {
			continue
		}
		place := u.place(l.rule)
		line, column := place.Position()
		out = append(out, Problem{File: display(place.File.Path), Line: line, Column: column, Class: l.first.class, Message: l.String()})
	}
	slices.SortStableFunc(out, func(a, b Problem) int {
		return cmp.Or(strings.Compare(a.File, b.File), a.Line-b.Line, a.Column-b.Column)
	})
	return out, nil
}

func (u *unlayered) place(r *looseRule) *tailwind4.Place {
	source := r.node.Source
	return &tailwind4.Place{File: u.files[source[0]], Start: source[1], End: source[2]}
}

// withoutEffect returns a warning for each rule in no layer that is for all elements, and
// wins against classes in the stylesheet that c built last. These have no effect on any
// page. known has the classes of earlier builds of the same stylesheet, for which it doesn't
// look again.
func withoutEffect(c *tailwind4.Compiler, css string, names []string, known map[string]*use) (warnings []string) {
	if !strings.Contains(css, "\n*") { // it takes much longer to look for it in the tree
		return nil
	}
	sheet := c.Tree()
	u := findUnlayered(sheet)
	u.rules = slices.DeleteFunc(u.rules, func(r *looseRule) bool { return r.tag != "*" || r.classes != nil })
	if len(u.rules) == 0 {
		return nil
	}
	var all []int // their places are the same in each build
	for i := range u.rules {
		all = append(all, i)
	}
	for _, name := range names {
		if known[name] == nil {
			known[name] = &use{class: name, rules: all, count: 1}
		}
		u.uses = append(u.uses, known[name])
	}
	for _, l := range u.losses(sheet) {
		warning := tailwind4.Error{Message: l.String(), Place: u.place(l.rule)}
		warnings = append(warnings, warning.Error())
	}
	return warnings
}

// shortSelector returns a selector for a message, or the first of many.
func shortSelector(selector string) string {
	selector = strings.ReplaceAll(oneLine(selector), `"`, "'")
	if all := splitOutside(selector, ","); len(selector) > 60 && len(all) > 1 {
		selector = all[0] + ", …"
	}
	return selector
}

// isElsewhere reports whether the pages with elements that a rule is for can have
// another stylesheet than the one that has it.
func (m *missing) isElsewhere(r *looseRule) bool {
	if r.classes == nil {
		return m.hasOther()
	}
	if m.others == nil {
		m.others = &ownClasses{names: map[string]bool{}}
		m.walk(func(name string) {
			if m.inputs[name] || !filekind.IsStylesheet(name) {
				return
			}
			text, err := os.ReadFile(filepath.FromSlash(name))
			if err != nil || !bytes.Contains(text, []byte("tailwind")) {
				return
			}
			if s, _ := filekind.FindSign(string(text)); s.Kind == filekind.Loads3 || s.Kind == filekind.Loads4 {
				m.others.stylesheet(name, maps.Clone(m.inputs)) // without those that both have
			}
		})
	}
	return slices.ContainsFunc(r.classes, func(class string) bool { return m.others.names[class] })
}

// loss is what a rule in no layer wins against.
type loss struct {
	rule  *looseRule
	first *use
	count int
	layer string // where the rule would lose against these, and only these
}

func (l *loss) String() string {
	class := strconv.Quote(l.first.class)
	if l.first.file != "" {
		class += fmt.Sprintf(" in %s:%d", display(l.first.file), l.first.line)
	}
	what, them := "has no effect", "it"
	if n := l.count - 1; n > 0 {
		what, them = fmt.Sprintf("and %d more of Tailwind's classes have no effect", n), "them"
	}
	message := fmt.Sprintf("%q is in no layer, so %s %s", shortSelector(l.rule.node.Selector), class, what)
	if l.layer != "" {
		message += fmt.Sprintf(". To let %s win, put the rule into @layer %s", them, l.layer)
	}
	return message
}

// losses returns the rules that win against classes that say something else. sheet has
// the CSS of these.
func (u *unlayered) losses(sheet *tailwind4.Tree) (all []*loss) {
	var names []string
	for _, use := range u.uses {
		if !use.isSettled {
			names = append(names, use.class)
		}
	}
	v := newValues(names)
	if names != nil {
		v.readSheet(sheet.Nodes)
	}

	// A class has no effect when the rules set all that it is for, and go4windmerge
	// knows what that is. So each declaration of the rules is a class that comes later.
	var css strings.Builder
	css.WriteString(":root{")
	for name := range v.theme {
		if strings.HasPrefix(name, "--tw-") { // with the prefix tw. go4windmerge takes others for Tailwind's own
			css.WriteString(name + ":0;")
		}
	}
	css.WriteString("}@layer utilities{")
	write := func(name string, sets ...*tailwind4.TreeNode) {
		css.WriteString("." + name + "{")
		for _, d := range sets {
			css.WriteString(d.Prop + ":" + d.Value + ";")
		}
		css.WriteString("}")
	}
	for _, class := range v.classes {
		if class.settle(v.theme); !class.isImportant {
			write(class.number, class.sets...)
		}
	}
	for i, r := range u.rules {
		for j, d := range r.sets {
			sets := []*tailwind4.TreeNode{d}
			if d.Prop == "animation" { // it sets the others, too
				for _, name := range []string{"delay", "duration", "timing-function", "iteration-count"} {
					sets = append(sets, &tailwind4.TreeNode{Prop: "animation-" + name, Value: d.Value})
				}
			}
			write(fmt.Sprintf("r%d-%d", i, j), sets...)
		}
		for _, name := range r.classes {
			if class := v.classes[name]; class != nil {
				for j, d := range class.sets {
					write(fmt.Sprintf("%s-%d", class.number, j), d)
				}
			}
		}
	}
	css.WriteString("}")
	merger := go4windmerge.New(css.String())
	// replaces returns those of the names in a list that take the effect from the first
	replaces := func(list string) []string {
		replaced := merger.Explain(list)
		if len(replaced) == 0 || !strings.HasPrefix(list, replaced[0].Class+" ") {
			return nil
		}
		return replaced[0].By
	}

	// layerFor returns the layer in which a rule only loses against the classes on a page,
	// or "" when there is none.
	layerFor := func(i int) string {
		r := u.rules[i]
		if r.classes == nil {
			return "base"
		}
		layer := "components"
		for _, name := range r.classes {
			class := v.classes[name]
			if class == nil {
				continue
			}
			for k := range class.sets {
				for j := range r.sets {
					a, b := fmt.Sprintf("r%d-%d", i, j), fmt.Sprintf("%s-%d", class.number, k)
					switch {
					case replaces(a+" "+b) == nil && replaces(b+" "+a) == nil:
					case class.isComponent: // the rule comes later in the same layer
					case class.isNested:
						layer = "utilities.own" // the rule changes a class of daisyUI
					default:
						return ""
					}
				}
			}
		}
		return layer
	}

	// winner returns the rule that wins against a class, or -1.
	winner := func(use *use) int {
		class := v.classes[use.class]
		if class.sets == nil || class.isForMore {
			return -1
		}
		// A rule can be for a class that Tailwind has too: .flex-col, .card.hidden. Then
		// "flex-col flex-row" is a contradiction in any case, but "flex-col md:flex-row" is
		// not, and in the other the project says itself what hidden does.
		isNamed := func(i int) bool {
			return slices.ContainsFunc(u.rules[i].classes, func(name string) bool {
				other := v.classes[name]
				return other != nil && replaces(class.number+" "+other.number) != nil
			})
		}
		if class.isPlain && slices.ContainsFunc(use.rules, isNamed) {
			return -1
		}
		list := class.number
		for _, i := range use.rules {
			for j, d := range u.rules[i].sets {
				if !class.isPlain || !hides(d) { // else a script or another rule shows it
					list += fmt.Sprintf(" r%d-%d", i, j)
				}
			}
		}
		by := -1
		for _, name := range replaces(list) {
			var i, j int
			fmt.Sscanf(name, "r%d-%d", &i, &j)
			if !v.isSame(class, u.rules[i].sets[j]) {
				by = i
			}
		}
		return by
	}

	for _, use := range u.uses {
		if !use.isSettled {
			use.by, use.isSettled = winner(use), true
		}
		if use.by < 0 {
			continue
		}
		rule := u.rules[use.by]
		i := slices.IndexFunc(all, func(l *loss) bool { return l.rule.node == rule.node })
		if i < 0 {
			i = len(all)
			all = append(all, &loss{rule: rule, first: use, layer: layerFor(use.by)})
		}
		all[i].count += use.count
	}
	return all
}

// hides reports whether a declaration keeps an element out of sight.
func hides(d *tailwind4.TreeNode) bool {
	switch d.Prop + ":" + d.Value {
	case "display:none", "visibility:hidden", "opacity:0", "opacity:0%", "pointer-events:none":
		return true
	}
	return false
}
