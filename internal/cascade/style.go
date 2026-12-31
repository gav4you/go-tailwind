package cascade

import (
	"cmp"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// This file finds out which value a property has for an element.

// Any stands in the value of an attribute for a part of it that isn't known.
const Any = "\x00"

// Style is what a stylesheet says about an element of a page on a screen.
type Style struct {
	*Element
	Around *Style // of the element around it, or nil

	sheet *Sheet
	on    Screen
	hits  map[string][]hit // what can be said about each property. The first one wins if it is sure
	got   map[string]Value
	busy  []string // the properties that it is about to find out, the last one for the one before it
	// isStyled is set if the style attribute can have anything.
	isStyled bool
}

// hit is a declaration that is for the element, or can be.
type hit struct {
	*Declaration
	is       Is
	weight   weight
	selector *selector // nil in a style attribute
}

// Value is that of a property.
type Value struct {
	Text      string // with the values of variables in place of them
	IsSet     bool
	IsUnknown bool
	By        *Declaration // that says so, or nil
	Of        *Style       // the element that it says so for. One around it has given the value
	selector  *selector
}

// strength orders the declarations for the same property.
func (h hit) strength() (from, layer int) {
	switch {
	case h.IsBrowsers:
		return 0, 0
	case h.IsOnElement && h.IsImportant:
		return 4, 0
	case h.IsOnElement:
		return 2, 0
	case h.IsImportant:
		return 3, -h.layer.place
	}
	return 1, h.layer.place
}

func stronger(a, b hit) int {
	from, layer := a.strength()
	from2, layer2 := b.strength()
	return cmp.Or(cmp.Compare(from2, from), cmp.Compare(layer2, layer), slices.Compare(b.weight[:], a.weight[:]), cmp.Compare(b.order, a.order))
}

// Style returns what the stylesheet says about an element. around is that for the one around it.
func (s *Sheet) Style(e *Element, around *Style, on Screen) *Style {
	st := &Style{Element: e, Around: around, sheet: s, on: on, hits: map[string][]hit{}, got: map[string]Value{}}
	keys := []string{"*", e.Tag}
	for _, names := range [][]string{e.Classes, e.Perhaps} {
		for _, name := range names {
			keys = append(keys, "."+name)
		}
	}
	for name := range e.Attrs {
		keys = append(keys, "["+name)
	}
	if id := e.attr("id"); id.IsOpen {
		keys = append(keys, s.ids...)
	} else if id.Is != No {
		keys = append(keys, "#"+id.Value)
	}
	slices.Sort(keys)
	seen := map[*rule]bool{}
	for _, key := range slices.Compact(keys) {
		for _, r := range s.rules[key] {
			if seen[r] {
				continue
			}
			seen[r] = true
			is := Yes
			for _, c := range r.when {
				is = min(is, c.is(on))
			}
			if is == No {
				continue
			}
			if is = min(is, (&matcher{}).isFor(r.selector, e)); is == No {
				continue
			}
			for _, d := range r.sets {
				st.hits[d.Prop] = append(st.hits[d.Prop], hit{d, is, r.selector.weight, r.selector})
			}
		}
	}
	if a := e.attr("style"); a.Is != No {
		st.readAttr(a)
	}
	for _, all := range st.hits {
		slices.SortStableFunc(all, stronger)
	}
	return st
}

// readAttr reads the style attribute.
func (s *Style) readAttr(a Attr) {
	if a.IsOpen {
		s.isStyled = true
		return
	}
	for i, one := range split(a.Value, ";") {
		prop, value, ok := strings.Cut(one, ":")
		if prop = strings.TrimSpace(prop); !ok || strings.Contains(prop, Any) {
			s.isStyled = s.isStyled || strings.Contains(one, Any)
			continue
		}
		value, isImportant := cutImportant(value)
		in := place{layer: &s.sheet.all}
		for _, d := range (&Sheet{props: s.sheet.props, order: i * 100}).declarations(prop, value, isImportant, in) {
			d.IsOnElement = true
			s.hits[d.Prop] = append(s.hits[d.Prop], hit{Declaration: d, is: a.Is})
		}
	}
}

func cutImportant(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if rest, ok := strings.CutSuffix(strings.ToLower(value), "important"); ok {
		if rest, ok = strings.CutSuffix(strings.TrimSpace(rest), "!"); ok {
			return strings.TrimSpace(value[:len(rest)]), true
		}
	}
	return value, false
}

// inherited has the properties that an element takes from the one around it.
var inherited = map[string]bool{"color": true, "color-scheme": true, "visibility": true, "font-size": true, "-webkit-text-fill-color": true}

func (s *Sheet) inherits(prop string) bool {
	if strings.HasPrefix(prop, "--") {
		r, ok := s.registered[prop]
		return !ok || r.inherits
	}
	return inherited[prop]
}

// Get returns the value of a property.
func (s *Style) Get(prop string) Value {
	v, ok := s.got[prop]
	if !ok {
		if v = unknown; s.sheet.props[prop] { // it wasn't read for another one
			s.busy = append(s.busy, prop)
			v = s.find(prop)
			s.busy = s.busy[:len(s.busy)-1]
		}
		s.got[prop] = v
	}
	return v
}

var unknown = Value{IsUnknown: true}

func (s *Style) find(prop string) Value {
	if s.Tag == "" || s.isStyled || s.IsOpen && s.mayHave(prop) {
		return unknown
	}
	return s.first(prop, s.hits[prop])
}

// mayHave reports whether an element with other classes than those that are known can have one
// that says something about a property.
func (s *Style) mayHave(prop string) bool {
	for name := range s.sheet.needs[prop] {
		if !s.Without[name] {
			return true
		}
	}
	return false
}

// first returns the value from the first of these that is sure to be for the element, if none
// before it can change that.
func (s *Style) first(prop string, hits []hit) Value {
	var others []Value
	v, isSure := Value{}, false
	for i, h := range hits {
		v = s.valueOf(prop, h, hits[i+1:])
		if isSure = h.is == Yes; isSure {
			break
		}
		others = append(others, v)
	}
	if !isSure {
		v = s.unset(prop)
	}
	for _, o := range others {
		if o.IsUnknown || v.IsUnknown || o.Text != v.Text || o.IsSet != v.IsSet || o.Of != v.Of && dependsRe.MatchString(v.Text) {
			return unknown
		}
	}
	return v
}

// dependsRe is for values that are something else for another element.
var dependsRe = lazyregexp.New(`(?i)light-dark|currentcolor|canvas|text\b|button|field|mark`)

// unset returns the value of a property that nothing says anything about.
func (s *Style) unset(prop string) Value {
	if s.sheet.inherits(prop) && s.Around != nil {
		return s.Around.Get(prop)
	}
	return s.initial(prop)
}

func (s *Style) initial(prop string) Value {
	if r := s.sheet.registered[prop]; r.hasOne {
		return Value{Text: r.initial, IsSet: true, Of: s}
	}
	return Value{Of: s}
}

// valueOf returns what a declaration says. weaker has those that come next.
func (s *Style) valueOf(prop string, h hit, weaker []hit) Value {
	v := s.said(prop, h, weaker)
	if v.By == nil {
		v.By, v.selector = h.Declaration, h.selector
	}
	return v
}

func (s *Style) said(prop string, h hit, weaker []hit) Value {
	text, is := s.filled(h.Value)
	switch is {
	case Maybe:
		return unknown
	case No:
		if strings.HasPrefix(prop, "--") && (!s.sheet.registered[prop].hasSyntax || text == itself) {
			return Value{Of: s}
		}
		return s.unset(prop)
	}
	switch text = strings.TrimSpace(text); strings.ToLower(text) {
	case "inherit":
		if s.Around == nil {
			return s.initial(prop)
		}
		v := s.Around.Get(prop)
		if prop != "color" && !strings.HasPrefix(prop, "--") && strings.Contains(strings.ToLower(v.Text), "currentcolor") {
			if v.Of = s; !strings.EqualFold(v.Text, "currentcolor") {
				return unknown // that word is about this element then, and what is around it may be about the other one
			}
		}
		return v
	case "initial":
		return s.initial(prop)
	case "unset":
		return s.unset(prop)
	case "revert":
		return s.first(prop, slices.DeleteFunc(slices.Clone(weaker), func(o hit) bool { return !o.IsBrowsers }))
	case "revert-layer":
		return s.first(prop, slices.DeleteFunc(slices.Clone(weaker), func(o hit) bool {
			isLower := !o.IsOnElement && (h.IsOnElement || o.layer.place < h.layer.place)
			return !isLower && !o.IsBrowsers
		}))
	case "currentcolor":
		if prop == "color" {
			return s.unset(prop)
		}
	}
	v := Value{Text: text, IsSet: true, By: h.Declaration, Of: s, selector: h.selector}
	if h.of == "background" {
		color, picture, _ := partsOf(text)
		if v.Text = color; prop == "background-image" {
			v.Text = picture
		}
		v.IsSet = v.Text != ""
	}
	return v
}

// itself is what filled returns for a variable that has itself in its value.
const itself = "itself"

// filled returns a value with those of the variables in place of them. It returns No if one has no
// value, and Maybe if that isn't known.
func (s *Style) filled(text string) (string, Is) {
	if strings.Contains(text, Any) {
		return "", Maybe
	}
	var out strings.Builder
	for {
		at := variableRe.FindStringIndex(text)
		if at == nil {
			out.WriteString(text)
			return out.String(), Yes
		}
		out.WriteString(text[:at[0]])
		open := at[0] + strings.IndexByte(text[at[0]:], '(')
		end := closing(text, open)
		name, other, hasOther := strings.Cut(text[open+1:min(end, len(text))], ",")
		text = text[min(end+1, len(text)):]
		name = strings.TrimSpace(name)
		if i := slices.Index(s.busy, name); i >= 0 {
			if i == len(s.busy)-1 {
				return itself, No
			}
			return "", Maybe
		}
		v := s.Get(name)
		switch {
		case v.IsUnknown:
			return "", Maybe
		case v.IsSet:
			out.WriteString(v.Text)
		case !hasOther:
			return "", No
		default:
			other, is := s.filled(other)
			if is != Yes {
				return other, is
			}
			out.WriteString(other)
		}
	}
}

// Class returns the class of the element by which a rule is for it, or "" if it is by something
// else.
func (v Value) Class() string {
	if v.selector == nil || v.Of == nil {
		return ""
	}
	var find func(p part) string
	find = func(p part) string {
		for _, one := range p.all {
			switch one.kind {
			case aClass:
				if v.Of.class(one.name) == Yes {
					return one.name
				}
			case anyOf:
				for _, s := range one.lists {
					if name := find(s.parts[len(s.parts)-1]); name != "" {
						return name
					}
				}
			}
		}
		return ""
	}
	return find(v.selector.parts[len(v.selector.parts)-1])
}
