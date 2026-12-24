// Package merge is an experiment: it merges class names that contradict each
// other, as tailwind-merge does, but takes what each class sets from the
// stylesheet that the app serves anyway. So it needs no list of Tailwind's
// classes, and knows those of the project's theme and plugins as well.
//
//	m := merge.New(css)
//	m.Merge("px-2 py-1 bg-red-500", "p-3 bg-brand") // p-3 bg-brand
//
// See question 16.
package merge

import (
	"regexp"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/cssdiff"
)

// A Merger merges the classes of one stylesheet.
type Merger struct {
	classes map[string]*class
	ids     map[string]int
	helper  map[int]bool // the properties that are variables, such as --tw-bg-opacity
	names   map[int]int  // of these without the condition
}

// class is what the rules for a class say. Properties are numbers, see id. One
// that is set under a condition, such as :hover, has another number.
type class struct {
	declarations []declaration
	sets         []int // the properties that are no variables
	uses         []int // the variables that it reads, under any condition
}

type declaration struct {
	property int
	layer    int // the later of two layers wins, whatever the order of the classes
	place    int // in the stylesheet, which decides within a layer
	value    string
}

// wins reports whether a browser takes d rather than e.
func (d declaration) wins(e declaration) bool {
	return d.layer > e.layer || d.layer == e.layer && d.place > e.place
}

// New reads a stylesheet that Tailwind or go4wind wrote, version 3 or 4.
func New(css string) *Merger {
	m := &Merger{classes: map[string]*class{}, ids: map[string]int{}, helper: map[int]bool{}, names: map[int]int{}}
	for place, b := range cssdiff.Flatten(css) {
		name, condition, layer := split(b.Key)
		if name == "" {
			continue
		}
		c := m.classes[name]
		if c == nil {
			c = &class{}
			m.classes[name] = c
		}
		for _, line := range strings.Split(b.Body, ";\n") {
			property, value, ok := strings.Cut(strings.TrimSpace(line), ":")
			if !ok || strings.HasPrefix(property, "/*") {
				continue
			}
			for _, v := range variable.FindAllStringSubmatch(value, -1) {
				c.uses = append(c.uses, m.id(v[1]))
			}
			if strings.HasPrefix(property, "--") {
				id := m.id(condition + " " + property)
				m.helper[id], m.names[id] = true, m.id(property)
				c.declarations = append(c.declarations, declaration{id, layer, place, value})
				continue
			}
			when := condition
			if strings.HasSuffix(value, "!important") {
				when += "!"
			}
			for _, longhand := range longhands(vendor.ReplaceAllString(property, "")) {
				id := m.id(when + " " + longhand)
				c.sets = append(c.sets, id)
				c.declarations = append(c.declarations, declaration{id, layer, place, value})
			}
		}
	}
	return m
}

var (
	variable = regexp.MustCompile(`var\((--[^,)\s]+)`)
	vendor   = regexp.MustCompile(`^-(webkit|moz|ms|o)-`)
)

func (m *Merger) id(property string) int {
	id, ok := m.ids[property]
	if !ok {
		id = len(m.ids)
		m.ids[property] = id
	}
	return id
}

// The layers of Tailwind 4. Its own rules are in these, and a rule outside of
// all layers wins against them. A stylesheet of version 3 has none.
var layers = map[string]int{"theme": -4, "base": -3, "components": -2, "utilities": -1}

// split takes the class out of a rule's selector and at-rules, and returns what
// is left as the condition under which the rule applies.
func split(key string) (name, condition string, layer int) {
	steps := strings.Split(key, " > ")
	if n := strings.LastIndexByte(key, '#'); n > 0 && !strings.ContainsAny(key[n:], " )") {
		steps = strings.Split(key[:n], " > ") // the rule's number, from cssdiff
	}
	var left []string
	for _, step := range steps {
		if l, ok := strings.CutPrefix(step, "@layer "); ok {
			if layer == 0 {
				l, _, _ = strings.Cut(l, ".")
				layer = layers[l]
			}
			continue
		}
		if strings.HasPrefix(step, "@supports") {
			continue // it says nothing about when the page shows the rule
		}
		if name == "" && strings.HasPrefix(step, ".") {
			end := 1
			for end < len(step) && (step[end] == '\\' || step[end] == '-' || step[end] == '_' || step[end] >= 0x80 ||
				'0' <= step[end] && step[end] <= '9' || 'a' <= step[end]|0x20 && step[end]|0x20 <= 'z') {
				if step[end] == '\\' {
					end++
				}
				end++
			}
			end = min(end, len(step))
			if strings.Contains(step[end:], ",") {
				return "", "", 0 // a rule for several classes
			}
			name, step = classfind.Unescape(step[1:end]), "&"+step[end:]
		}
		left = append(left, step)
	}
	return name, strings.Join(left, " "), layer
}

// Merge joins lists of classes and leaves out those that later ones replace. The
// others stay in their order.
//
// A class only replaces those of its own layer and of the ones below: in
// Tailwind, "w-4 card" and "card w-4" are the same, because utilities win against
// components.
func (m *Merger) Merge(lists ...string) string {
	var words []string
	for _, list := range lists {
		words = append(words, strings.Fields(list)...)
	}
	meant := map[int]declaration{} // of each property, by the classes further on
	read := map[int]bool{}         // the variables that these read
	kept := make([]string, 0, len(words))
	for _, word := range slices.Backward(words) {
		c := m.classes[word]
		if c == nil {
			if !slices.Contains(kept, word) {
				kept = append(kept, word)
			}
			continue
		}
		properties, replaced, hides, helps := 0, 0, 0, false
		for _, d := range c.declarations {
			other, ok := meant[d.property]
			ok = ok && other.layer >= d.layer
			if ok && d.wins(other) && d.value != other.value {
				hides++
			}
			if !m.helper[d.property] {
				properties++
				if ok {
					replaced++
				}
			} else if !ok && (read[m.names[d.property]] || len(c.sets) == 0) {
				// It is for a class that stays. One like bg-opacity-50 sets nothing
				// else, and is for the classes before it.
				helps = true
			}
		}
		// It also has to go when its rule comes after that of a later class in the
		// stylesheet and would win, as that of text-xs against text-[13px] does in
		// version 3. But not for a small part of what it sets.
		if !helps && (replaced == properties || 2*hides >= properties && hides > 0) {
			continue
		}
		kept = append(kept, word)
		for _, d := range c.declarations {
			if other, ok := meant[d.property]; !ok || d.layer > other.layer {
				meant[d.property] = d
			}
		}
		for _, v := range c.uses {
			read[v] = true
		}
	}
	slices.Reverse(kept)
	return strings.Join(kept, " ")
}

// longhands says which properties a shorthand sets, as far as Tailwind uses it.
func longhands(property string) []string {
	if all, ok := shorthands[property]; ok {
		return all
	}
	return []string{property}
}

var shorthands = func() map[string][]string {
	out := map[string][]string{
		"overflow":            {"overflow-x", "overflow-y"},
		"overscroll-behavior": {"overscroll-behavior-x", "overscroll-behavior-y"},
		"gap":                 {"row-gap", "column-gap"},
		"flex":                {"flex-grow", "flex-shrink", "flex-basis"},
		"grid-column":         {"grid-column-start", "grid-column-end"},
		"grid-row":            {"grid-row-start", "grid-row-end"},
		"place-content":       {"align-content", "justify-content"},
		"place-items":         {"align-items", "justify-items"},
		"place-self":          {"align-self", "justify-self"},
		"border-radius": {"border-top-left-radius", "border-top-right-radius", "border-bottom-right-radius", "border-bottom-left-radius",
			"border-start-start-radius", "border-start-end-radius", "border-end-end-radius", "border-end-start-radius"},
	}
	// Those with four sides, and the logical ones. A side by its place and one by
	// the direction of writing can be the same or not, so they count apart.
	sides := func(name func(side string) string) {
		inline := []string{name("left"), name("right"), name("inline-start"), name("inline-end")}
		block := []string{name("top"), name("bottom"), name("block-start"), name("block-end")}
		out[name("inline")], out[name("block")] = inline, block
		out[strings.TrimSuffix(strings.Replace(name(""), "--", "-", 1), "-")] = append(slices.Clone(inline), block...)
	}
	for _, p := range []string{"margin", "padding", "scroll-margin", "scroll-padding"} {
		sides(func(side string) string { return p + "-" + side })
	}
	for _, p := range []string{"width", "style", "color"} {
		sides(func(side string) string { return "border-" + side + "-" + p })
	}
	inset := []string{"left", "right", "inset-inline-start", "inset-inline-end"}
	upright := []string{"top", "bottom", "inset-block-start", "inset-block-end"}
	out["inset-inline"], out["inset-block"], out["inset"] = inset, upright, append(slices.Clone(inset), upright...)
	return out
}()

// Known reports whether the stylesheet has rules for a class.
func (m *Merger) Known(name string) bool { return m.classes[name] != nil }

// Shown returns the value that a page shows for each property when an element has
// these classes. Their order makes no difference to a browser.
func (m *Merger) Shown(list string) map[int]string {
	return m.values(list, declaration.wins)
}

// Meant returns the value that somebody expects who writes the later classes to
// replace the earlier ones: that of the last class that sets the property.
func (m *Merger) Meant(list string) map[int]string {
	return m.values(list, func(d, e declaration) bool { return d.layer >= e.layer })
}

func (m *Merger) values(list string, wins func(d, e declaration) bool) map[int]string {
	best, out := map[int]declaration{}, map[int]string{}
	for _, word := range strings.Fields(list) {
		c := m.classes[word]
		if c == nil {
			continue
		}
		own := map[int]declaration{} // a class can set a property twice
		for _, d := range c.declarations {
			if e, ok := own[d.property]; !ok || !e.wins(d) {
				own[d.property] = d
			}
		}
		for p, d := range own {
			if e, ok := best[p]; !ok || wins(d, e) {
				best[p], out[p] = d, d.value
			}
		}
	}
	return out
}
