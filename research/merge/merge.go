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
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/cssdiff"
)

// A Merger merges the classes of one stylesheet.
type Merger struct {
	// sets has what each class sets: numbers of properties under conditions,
	// sorted.
	sets map[string][]int
	ids  map[string]int
}

// New reads a stylesheet that Tailwind or go4wind wrote, version 3 or 4.
func New(css string) *Merger {
	m := &Merger{sets: map[string][]int{}, ids: map[string]int{}}
	for _, b := range cssdiff.Flatten(css) {
		class, condition := split(b.Key)
		if class == "" {
			continue
		}
		for _, line := range strings.Split(b.Body, ";\n") {
			name, value, ok := strings.Cut(strings.TrimSpace(line), ":")
			if !ok || strings.HasPrefix(name, "/*") {
				continue
			}
			if strings.HasSuffix(value, "!important") {
				condition += "!"
			}
			for _, longhand := range longhands(strings.TrimPrefix(name, "-webkit-")) {
				m.sets[class] = append(m.sets[class], m.id(condition+" "+longhand))
			}
			condition = strings.TrimSuffix(condition, "!")
		}
	}
	for class, set := range m.sets {
		slices.Sort(set)
		m.sets[class] = slices.Compact(set)
	}
	return m
}

func (m *Merger) id(property string) int {
	id, ok := m.ids[property]
	if !ok {
		id = len(m.ids)
		m.ids[property] = id
	}
	return id
}

// split takes the class out of a rule's selector and at-rules, and returns what
// is left as the condition under which the rule applies.
func split(key string) (class, condition string) {
	steps := strings.Split(key, " > ")
	if n := strings.LastIndexByte(key, '#'); n > 0 && !strings.ContainsAny(key[n:], " )") {
		steps = strings.Split(key[:n], " > ") // the rule's number, from cssdiff
	}
	var left []string
	for _, step := range steps {
		if strings.HasPrefix(step, "@layer") || strings.HasPrefix(step, "@supports") {
			continue // it says nothing about when the page shows the rule
		}
		if class == "" && strings.HasPrefix(step, ".") {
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
				return "", "" // a rule for several classes
			}
			class, step = classfind.Unescape(step[1:end]), "&"+step[end:]
		}
		left = append(left, step)
	}
	return class, strings.Join(left, " ")
}

// Merge joins lists of classes and leaves out those that later ones make
// useless. The others stay in their order.
func (m *Merger) Merge(lists ...string) string {
	var words []string
	for _, list := range lists {
		words = append(words, strings.Fields(list)...)
	}
	covered := map[int]bool{}
	keep := words[len(words):]
	kept := make([]string, 0, len(words))
	for i := len(words) - 1; i >= 0; i-- {
		set, known := m.sets[words[i]]
		if known {
			useless := true
			for _, p := range set {
				if !covered[p] {
					useless = false
					covered[p] = true
				}
			}
			if useless {
				continue
			}
		} else if slices.Contains(kept, words[i]) {
			continue
		}
		kept = append(kept, words[i])
	}
	slices.Reverse(kept)
	return strings.Join(append(keep, kept...), " ")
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
func (m *Merger) Known(class string) bool { _, ok := m.sets[class]; return ok }
