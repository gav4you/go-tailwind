package go4wind

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gav4you/go4wind/go4windmerge"
	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/intellisense"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind4"
)

// This file finds classes that have no effect because of others in the same list. Of two
// classes for the same, the one that comes later in the stylesheet wins, wherever they
// are in the list:
//
//	<h1 class="text-white bg-clip-text text-transparent">It is white</h1>
//
// With "text-transparent text-white" the page looks as its author wrote it. So a class is
// only reported when it loses against one before it.
//
// A class that is there under a condition has to win against those that are always there:
//
//	<a class={ "border-transparent", templ.KV("border-blue-600", isActive) }>It never shows</a>

// contrary has the classes that are on an element together, in groups.
type contrary struct {
	files map[string][]string // that have a group, by its words
	names map[string]bool     // all of the classes
	mixed []*mixed            // the groups of classes from several places
	seen  map[string]bool     // those of them that are the same in other pages
}

// group are classes that are on an element together.
type group struct {
	words []classfind.Word
	value int // of the list that the first one is in
	// isOptional says that the first class is there under a condition, and the others
	// always.
	isOptional bool
	isPlain    bool // it is all in one class attribute
}

// key returns the words of the group, for looking it up.
func (g group) key() string {
	var all strings.Builder
	if g.isOptional {
		all.WriteString(optional)
	}
	for _, w := range g.words {
		all.WriteString(w.Text + " ")
	}
	return all.String()
}

const optional = "? " // is no class

// lost is a class that has no effect.
type lost struct {
	place int      // in its group
	by    []string // the classes that win
}

func (l lost) reason(isOptional bool) string {
	var by []string
	for _, class := range l.by {
		by = append(by, strconv.Quote(class))
	}
	is, come := "is", "comes"
	if len(by) > 1 {
		is, come = "are", "come"
	}
	if isOptional {
		come = is + " always there and " + come
	}
	return fmt.Sprintf("next to %s, which %s later in Tailwind's CSS", strings.Join(by, " and "), come)
}

// look notes the groups in a file.
func (t *contrary) look(c *checker, file, src string, lists []list) {
	for _, g := range c.groups(src, lists) {
		key := g.key()
		files, ok := t.files[key]
		if !ok {
			for _, w := range g.words {
				t.names[w.Text] = true
			}
		}
		if len(files) == 0 || files[len(files)-1] != file {
			t.files[key] = append(files, file)
		}
	}
}

// groups returns the classes that are on an element together.
func (c *checker) groups(src string, lists []list) (all []group) {
	for _, l := range lists {
		for _, words := range c.together(src, l) {
			all = append(all, group{words: words, value: l.Value, isPlain: l.Kind == classfind.Attr})
		}
	}
	return append(all, c.optional(src, lists)...)
}

// element has the classes of an element.
type element struct {
	value             int
	always, sometimes []classfind.Word
	attribute         int // where the value of its class attribute starts
	isUnsure          bool
}

var (
	classAttrRe = lazyregexp.New(`(?:^|[\s"'}])(?:class|className)\s*=\s*$`)
	// boundAttrRe matches the attributes that add classes to those in class.
	boundAttrRe = lazyregexp.New(`[\s"'}](?:class:|(?::class|x-bind:class|v-bind:class|\[ngClass\]|ng-class|data-class)\s*=\s*)$`)
)

// optional returns a group for each class that is on its element under a condition, with
// all that are always there.
func (c *checker) optional(src string, lists []list) (groups []group) {
	var near []int // where there is a class with a condition
	for _, l := range lists {
		if l.Value != 0 && slices.ContainsFunc(l.Words, func(w classfind.Word) bool { return w.When == classfind.Sometimes }) {
			near = append(near, l.Value)
		}
	}
	slices.Sort(near)
	elements := map[int]*element{}
	var order []*element
	for _, l := range lists {
		if i, _ := slices.BinarySearch(near, l.Value-maxTag); l.Value == 0 || i == len(near) || near[i] > l.Value+maxTag {
			continue
		}
		before := src[max(0, l.Value-50):l.Value]
		start, tag, depth := tagAt(src, l.Value)
		isAttribute := classAttrRe.MatchString(before)
		switch {
		case tag == "":
			if start = l.Value; !isUsed(src, l.Value) {
				continue
			}
		case !isAttribute && !boundAttrRe.MatchString(before) || depth > 0:
			continue // it is for something else
		}
		e := elements[start]
		if e == nil {
			e = &element{value: l.Value}
			elements[start] = e
			order = append(order, e)
		}
		if isAttribute {
			if e.attribute != 0 && e.attribute != l.Value {
				e.isUnsure = true // of two attributes only the first one counts
			}
			e.attribute = l.Value
		}
		for _, w := range l.Words {
			switch {
			case !c.Has(w.Text) || !c.Exists(w.Text) || c.isIgnored(w.Text):
			case w.When == classfind.Always:
				e.always = append(e.always, w)
			case w.When == classfind.Sometimes:
				e.sometimes = append(e.sometimes, w)
			}
		}
	}
	for _, e := range order {
		if e.isUnsure || len(e.sometimes) == 0 {
			continue
		}
		// { "bg-white": !on } can also take the class away
		always := slices.DeleteFunc(e.always, func(w classfind.Word) bool {
			return slices.ContainsFunc(e.sometimes, func(s classfind.Word) bool { return s.Text == w.Text })
		})
		if len(always) == 0 {
			continue
		}
		for _, w := range e.sometimes {
			groups = append(groups, group{words: append([]classfind.Word{w}, always...), value: e.value, isOptional: true})
		}
	}
	return groups
}

var variableRe = lazyregexp.New(`(\w+)\s*:?=\s*$`)

// isUsed reports whether the variable whose value starts at pos is the class of an
// element, without a function that merges it with others.
func isUsed(src string, pos int) bool {
	name := variableRe.FindStringSubmatch(src[max(0, pos-50):pos])
	if name == nil {
		return false
	}
	rest, _, _ := strings.Cut(src[pos:min(len(src), pos+1<<14)], "\n}")
	return regexp.MustCompile(`(?:\bclass(?:Name)?\s*=\s*\{\s*|[cC]lass\()` + name[1] + `(?:\.\.\.)?\s*[,)}]`).MatchString(rest)
}

// together returns the classes of Tailwind in a list that are always on an element
// together, in groups of two or more.
func (c *checker) together(src string, l list) (groups [][]classfind.Word) {
	if l.Kind == classfind.Loose || l.Kind == classfind.Text && l.exist < len(l.Words) {
		return nil // it can be anything, such as the path of an SVG: "h12 v-50 h-10"
	}
	for _, words := range runs(src, l.Words) {
		if len(words) > 1 {
			words = slices.DeleteFunc(slices.Clone(words), func(w classfind.Word) bool {
				return !c.Has(w.Text) || !c.Exists(w.Text) || c.isIgnored(w.Text)
			})
		}
		if len(words) > 1 {
			groups = append(groups, words)
		}
	}
	return groups
}

var (
	mergeRe = lazyregexp.New(`(?i)(?:merge\w*|\b(?:cn|cx|tw))$`)
	fieldRe = lazyregexp.New(`\w["']?\s*:\s*$`)
)

// isMerged reports whether a function merges the class at pos with others, as
// tailwind-merge does. There the order in the list decides. A component can do that too
// with a class that it gets.
func (g group) isMerged(src string, pos int) bool {
	if fieldRe.MatchString(src[max(0, g.value-20):g.value]) {
		return true
	}
	if _, tag, _ := tagAt(src, pos); strings.ToLower(tag) != tag {
		return true
	}
	start := max(0, pos-maxTag)
	depth := 0
	for i := pos - 1; i >= start; i-- {
		switch src[i] {
		case ')':
			depth++
		case '(':
			if depth--; depth < 0 {
				if depth = 0; mergeRe.MatchString(src[max(start, i-40):i]) {
					return true
				}
			}
		}
	}
	return false
}

// problems returns the problems in each file.
func (t *contrary) problems(c *checker) (findings, error) {
	groups, err := t.losses(c, false)
	if len(groups) == 0 || err != nil {
		return nil, err
	}
	all := findings{}
	for group := range groups {
		for _, file := range t.files[group] {
			all[file] = nil
		}
	}
	for file := range all {
		text, err := jsmodule.FromDisk(file)
		if err != nil {
			return nil, err
		}
		src := string(text)
		known := map[int]bool{} // the places that have a problem
		for _, g := range c.groups(src, c.lists(file, src)) {
			lost := groups[g.key()]
			if len(lost) > mostLosses {
				continue
			}
			for _, lost := range lost {
				w := g.words[lost.place]
				if known[w.Pos] || g.isMerged(src, w.Pos) {
					continue
				}
				known[w.Pos] = true
				before := src[:w.Pos]
				line := before[strings.LastIndexByte(before, '\n')+1:]
				all[file] = append(all[file], Problem{
					File: display(file), Line: strings.Count(before, "\n") + 1, Column: utf8.RuneCountInString(line) + 1,
					Class: w.Text, Message: strconv.Quote(w.Text) + " has no effect " + lost.reason(g.isOptional),
				})
			}
		}
	}
	for _, m := range t.mixed {
		m.problems(c, groups[m.key()], all)
	}
	return all, nil
}

// mostLosses is how many classes of a list can have no effect. More are what a script can
// choose from.
const mostLosses = 2

// lossesIn returns the classes in a text that have no effect, for an editor. Those that were
// written before the ones that win are there too.
func (t *contrary) lossesIn(c *checker, src string, lists []list) (all []intellisense.Problem, err error) {
	groups, err := t.losses(c, true)
	if len(groups) == 0 || err != nil {
		return nil, err
	}
	known := map[int]bool{} // the places that have a problem
	for _, g := range c.groups(src, lists) {
		lost := groups[g.key()]
		if len(lost) > mostLosses && !g.isPlain {
			continue
		}
		for _, lost := range lost {
			w := g.words[lost.place]
			if known[w.Pos] || g.isMerged(src, w.Pos) {
				continue
			}
			known[w.Pos] = true
			p := intellisense.Problem{
				Start: w.Pos, End: w.Pos + len(w.Text), Code: noEffect, HasNoEffect: true,
				Message: strconv.Quote(w.Text) + " has no effect " + lost.reason(g.isOptional), Repairs: []intellisense.Repair{deleting(src, w)},
			}
			for _, class := range lost.by {
				i := slices.IndexFunc(g.words, func(w classfind.Word) bool { return w.Text == class })
				if i < 0 {
					continue
				}
				winner := g.words[i]
				p.Related = append(p.Related, intellisense.Note{Start: winner.Pos, End: winner.Pos + len(class), Message: strconv.Quote(class) + " wins"})
				if len(lost.by) == 1 {
					p.Repairs = append(p.Repairs, deleting(src, winner))
				}
			}
			all = append(all, p)
		}
	}
	return all, nil
}

// deleting is the repair that takes a class out of its list, with the space next to it.
func deleting(src string, w classfind.Word) intellisense.Repair {
	start, end := w.Pos, w.Pos+len(w.Text)
	isSpace := func(i int) bool { return i >= 0 && i < len(src) && strings.IndexByte(" \t\r\n\f", src[i]) >= 0 }
	switch {
	case isSpace(start - 1):
		for isSpace(start - 1) {
			start--
		}
	case isSpace(end):
		for isSpace(end) {
			end++
		}
	}
	return intellisense.Repair{Title: "Delete '" + w.Text + "'", Edits: []intellisense.Edit{{Start: start, End: end}}}
}

// losses returns the groups with classes that have no effect. Without isAll they are only
// those that somebody would not expect, because they were written after the ones that win.
func (t *contrary) losses(c *checker, isAll bool) (map[string][]lost, error) {
	if len(t.names) == 0 {
		return nil, nil
	}
	var names []string
	for name := range t.names {
		names = append(names, name)
	}
	slices.Sort(names)
	css, err := c.build(names)
	if err != nil {
		return nil, err
	}
	order := map[string]int{} // in the stylesheet
	for i, class := range classfind.Styled("", css).Classes {
		if order[class] == 0 {
			order[class] = i + 1
		}
	}
	merger := go4windmerge.New(css)
	var v *values
	all := map[string][]lost{}
	for group := range t.files {
		classes, isOptional := strings.CutPrefix(group, optional)
		words := strings.FieldsFunc(classes, isSpaceRune)
		first := words[0]
		place := map[string]int{} // the last one, for a class that is there twice
		for i, word := range words {
			place[word] = i
		}
		slices.SortFunc(words, func(a, b string) int { return order[a] - order[b] })
		words = slices.Compact(words)
		var found []lost
		replaced := merger.Explain(words...)
		var left []string // the classes that others do not win against
		if len(replaced) > 0 {
			loses := map[string]bool{}
			for _, r := range replaced {
				loses[r.Class] = true
			}
			left = slices.DeleteFunc(slices.Clone(words), func(class string) bool { return loses[class] })
		}
		for _, r := range replaced {
			if isOptional && r.Class != first {
				continue
			}
			if v == nil {
				if v, err = c.values(css, names); err != nil {
					return nil, err
				}
			}
			isLater := isAll || isOptional || !slices.ContainsFunc(r.By, func(class string) bool { return place[class] > place[r.Class] })
			// In [&.hidden]:hidden the class has a use of its own
			isNamed := slices.ContainsFunc(words, func(class string) bool { return strings.Contains(class, "."+r.Class+"]") })
			if (isLater || v.sets(r.Class, "display", "none")) && !isNamed && v.isLoss(r.Class, r.By) && !v.isUsed(r.Class, r.By, left) {
				slices.SortFunc(r.By, func(a, b string) int { return place[a] - place[b] })
				found = append(found, lost{place[r.Class], r.By})
			}
		}
		if len(found) > 0 {
			all[group] = found
		}
	}
	return all, nil
}

// values returns what the classes set.
func (c *checker) values(css string, names []string) (*values, error) {
	v := &values{page: map[string]string{}, theme: map[string]bool{}, classes: map[string]*classRule{}}
	for _, name := range names {
		v.classes[name] = &classRule{isPlain: true}
	}
	nodes, err := nodesOf(css)
	if err != nil {
		return nil, err
	}
	if c.missing.version == 3 {
		v.read(nodes, 1, true) // it has no layers
	} else {
		v.readSheet(nodes)
	}
	for _, class := range v.classes {
		class.findVariables()
	}
	return v, nil
}

func (v *values) sets(class, property, value string) bool {
	return slices.ContainsFunc(v.classes[class].sets, func(d *tailwind4.TreeNode) bool { return d.Prop == property && d.Value == value })
}

// isLoss reports whether nothing is left of what a class sets when others win against it,
// and whether that makes a difference.
func (v *values) isLoss(class string, by []string) bool {
	c := v.classes[class]
	differs, isKnown := false, false
	for _, a := range c.sets {
		if strings.HasPrefix(a.Prop, "--") {
			continue
		}
		isKnown = true
		isSet := false
		for _, name := range by {
			if slices.ContainsFunc(v.classes[name].sets, hides) {
				return false // until a script shows the element
			}
			for _, b := range v.classes[name].sets {
				if a.Prop != b.Prop && !strings.HasPrefix(a.Prop, b.Prop+"-") && !strings.HasPrefix(b.Prop, a.Prop+"-") {
					continue
				}
				if isLike(a.Value, b.Value) {
					return false
				}
				if b.Value == "plus-darker" || b.Value == "all" && strings.HasPrefix(b.Prop, "break-") {
					return false // most browsers do not know that, and go by the first class
				}
				isSet = true
				differs = differs || !v.isSame(&classRule{sets: []*tailwind4.TreeNode{a}, variables: c.variables}, b)
			}
		}
		if !isSet {
			return false // such as the line height of text-sm next to text-[13px]
		}
	}
	return differs || !isKnown // as with space-x-4, which is for the elements in it
}

// isUsed reports whether a class that others win against has a variable that shows. With
// "blur-sm filter-none hover:grayscale" the element is blurred while the mouse is on it,
// because grayscale sets all of the filter again. left are the element's classes without all
// those that others win against, in the order of the stylesheet.
func (v *values) isUsed(class string, by, left []string) bool {
	winner := slices.IndexFunc(left, func(c string) bool { return slices.Contains(by, c) })
	for i, name := range left {
		if i < winner && !v.classes[name].isImportant {
			continue // it loses too
		}
		first := append(append([]string{name}, by...), class) // the first one with a variable sets it
		seen := map[string]bool{}
		var uses func(value string) bool
		uses = func(value string) bool {
			return slices.ContainsFunc(varRe.FindAllStringSubmatch(value, -1), func(m []string) bool {
				if seen[m[1]] {
					return false
				}
				seen[m[1]] = true
				from := left
				if i := slices.IndexFunc(first, func(c string) bool { _, ok := v.classes[c].variables[m[1]]; return ok }); i >= 0 {
					if from = first[i : i+1]; first[i] == class {
						return true
					}
				}
				return slices.ContainsFunc(from, func(c string) bool { return uses(v.classes[c].variables[m[1]]) })
			})
		}
		if slices.ContainsFunc(v.classes[name].sets, func(d *tailwind4.TreeNode) bool { return !strings.HasPrefix(d.Prop, "--") && uses(d.Value) }) {
			return true
		}
	}
	return false
}

var varRe = lazyregexp.New(`var\(\s*(--[^\s,()]+)`)

// isLike reports whether an element with the second value of position or display is all
// that the first one makes of it. One that is sticky is a frame for others too, and one
// with flex takes the whole width too.
func isLike(a, b string) bool {
	switch a {
	case "relative":
		return b == "absolute" || b == "fixed" || b == "sticky"
	case "block":
		return b == "flex" || b == "grid" || b == "table" || b == "flow-root"
	case "inline-block":
		return b == "inline-flex" || b == "inline-grid" || b == "inline-table"
	}
	return false
}
