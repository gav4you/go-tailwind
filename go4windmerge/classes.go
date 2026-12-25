package go4windmerge

import (
	"fmt"
	"slices"
	"strings"
)

// class is what the stylesheet says about a class, as far as it matters to
// others. Texts are numbers here, so that Merge has little to do.
type class struct {
	name  string
	sets  settings
	vars  settings // variables that only count while a class that stays reads them
	reads []int32  // the variables that it reads
	takes []int32  // those of them that it doesn't set
	stays bool     // it never goes, since no other class sets the same
	like  int32    // the same number for all components that set the same, or 0
}

// setting is what a class sets of one group of properties under one condition.
type setting struct {
	what   int32 // the number of the group under the condition, or 0 if no other class sets it
	name   int32 // the number of the variable, for one
	value  int32 // the number of the value
	depth  int32 // of the layer: one inside of another loses against that
	needs  sides // later classes have to set these before this one can go
	gives  sides // earlier classes have these replaced
	fills  sides // so do they, but only if they set them beside something else
	beside bool  // it goes with something else that the class sets, as the line height with the font size
	open   bool  // the value has variables of other classes in it
}

type settings []setting

func (s settings) has(what int32) bool {
	return slices.ContainsFunc(s, func(p setting) bool { return p.what == what })
}

// numbers gives each text a number, from 1 on.
type numbers map[string]int32

func (n numbers) of(s string) int32 {
	number, ok := n[s]
	if !ok {
		number = int32(len(n) + 1)
		n[s] = number
	}
	return number
}

// none is the number of that value.
const none = 1

// sheet is a stylesheet while its classes are made.
type sheet struct {
	theme                       map[string]bool // the variables that are the same for the whole page
	layered                     bool            // the utilities have a layer, as in Tailwind 4
	whats, names, values, likes numbers
}

// draft is a class while it is made.
type draft struct {
	class
	parts []*part
	at    map[[2]string]*part // by condition and group
	own   []string            // the variables that it sets
	used  []string            // those that it reads
}

type part struct {
	setting
	condition, group, text string
}

// compile reads a stylesheet and returns its classes, and how many numbers there
// are for what they set, with 0.
func compile(css string) (map[string]*class, int) {
	s := sheet{whats: numbers{}, names: numbers{}, values: numbers{"none": none}, likes: numbers{}}
	rules := map[string][]declaration{}
	n := 0
	s.theme = read(css, func(d declaration) {
		d.at, n = n, n+1
		rules[d.class] = append(rules[d.class], d)
		s.layered = s.layered || d.depth >= 0
	})
	if !s.layered {
		components(rules)
	}
	drafts := map[string]*draft{}
	for name, all := range rules {
		elsewhere := false
		if s.layered {
			// A class with a rule outside of the layer for utilities is the app's own.
			// It wins against all utilities, or loses against all, so it never goes.
			elsewhere = slices.ContainsFunc(all, func(l declaration) bool { return l.depth < 0 && l.alone })
			all = slices.DeleteFunc(all, func(l declaration) bool { return l.depth < 0 })
		}
		d := &draft{at: map[[2]string]*part{}}
		if d.collect(all); d.parts == nil {
			continue
		}
		if s.settle(d); elsewhere {
			d.stays, d.like = true, 0
		}
		drafts[name] = d
	}
	return s.link(drafts)
}

// components finds the classes in the components layer of Tailwind 3, which has no
// layers in its stylesheets. That one comes first, so its classes lose against all
// utilities, as if they were in a layer inside of theirs. The utilities start with
// sr-only, or else where one of them has the name of what it sets, such as flex or
// relative. Without any like that there is no telling.
func components(rules map[string][]declaration) {
	first := -1
	for name, all := range rules {
		if (len(all) == 1 && all[0].value == name || strings.HasSuffix(name, "sr-only")) && (first < 0 || all[0].at < first) {
			first = all[0].at
		}
	}
	for _, all := range rules {
		if all[len(all)-1].at < first {
			for i := range all {
				all[i].depth = 1
			}
		}
	}
}

// collect puts together what the declarations for a class set.
func (d *draft) collect(all []declaration) {
	for _, l := range all {
		if variable(l.property) {
			d.own = append(d.own, l.property)
		}
	}
	for _, supports := range [...]bool{false, true} {
		for _, l := range all {
			if supports != (l.supports != "") {
				continue
			}
			groups := longhands(l.property)
			if l.property == "--tw-gradient-stops" {
				// The classes for all three colors of a gradient set it. That for the
				// middle one says with it that there are three.
				if l.value == "var(--tw-gradient-via-stops)" {
					continue
				}
				if strings.HasPrefix(l.value, "var(--tw-gradient-from)") && !slices.Contains(d.own, "--tw-gradient-from") {
					groups = longhands("--tw-gradient-via-stops")
				}
			}
			d.used = append(d.used, variables(l.value)...)
			condition := l.condition
			if l.important {
				condition += "!"
			}
			for _, g := range groups {
				if supports && d.at[[2]string{condition, g.group}] != nil {
					continue // it is the same for browsers that know more
				}
				key := [2]string{condition + l.supports, g.group}
				p := d.at[key]
				if p == nil {
					p = &part{condition: key[0], group: g.group}
					d.at[key] = p
					d.parts = append(d.parts, p)
				}
				p.needs |= g.sides
				p.text, p.depth = l.value, max(l.depth, 0)
			}
		}
	}
}

// next returns another part of the class, under the same condition.
func (d *draft) next(p *part, group string) *part { return d.at[[2]string{p.condition, group}] }

// settle decides what the parts of a class do to those of others.
func (s *sheet) settle(d *draft) {
	var alone []string // the conditions under which it sets a property that isn't a slot
	for _, p := range d.parts {
		if p.beside = s.slot(d, p); !p.beside && !variable(p.group) {
			alone = append(alone, p.condition)
		}
	}
	var kinds []string
	hides := false
	for _, p := range d.parts {
		p.what, p.value = s.whats.of(p.condition+"\x00"+p.group), s.values.of(p.text)
		p.open = slices.ContainsFunc(variables(p.text), func(name string) bool { return !s.theme[name] && !slices.Contains(d.own, name) })
		p.gives = p.needs.with()
		if variable(p.group) {
			p.name = s.names.of(p.group)
			if s.passed(p.group) {
				used := slices.Contains(d.used, p.group)
				if used {
					p.gives = 0 // it is there for other classes to change
				}
				if used || alone != nil {
					d.vars = append(d.vars, p.setting)
					continue
				}
			}
		}
		p.beside = p.beside && slices.Contains(alone, p.condition)
		switch p.group {
		case "transition-duration", "transition-timing-function":
			p.beside = p.beside || d.next(p, "transition-property") != nil
		case "mask-composite":
			p.beside = d.next(p, "mask-image") != nil
		}
		if p.beside {
			p.gives, p.fills = 0, p.gives
		}
		switch p.group {
		case "line-height", "letter-spacing", "font-weight":
			if d.next(p, "font-size") != nil {
				p.beside, p.needs = true, 0 // it is for that size, and goes with it
			}
		case "outline-width", "outline-color", "outline-offset":
			if color := d.next(p, "outline-color"); color != nil && (strings.HasSuffix(color.text, " transparent") || strings.HasSuffix(color.text, " #0000")) {
				p.needs = 0 // outline-none of Tailwind 3 only has it so that there is nothing to see
			}
		case "clip", "clip-path":
			position, size := d.next(p, "position"), d.next(p, "size")
			hides = position != nil && position.text == "absolute" && size != nil && size.text == "1px"
		}
		if k := d.kind(p); !p.beside && !slices.Contains(kinds, k) && (!s.passed(p.group) || !variable(p.group)) {
			kinds = append(kinds, k)
		}
		d.sets = append(d.sets, p.setting)
	}
	if d.sets == nil {
		d.sets, d.vars = d.vars, nil // it only has variables that it reads itself
	}
	switch {
	case hides:
		// sr-only replaces all that shows an element, except for a border. That is for
		// the time when the element shows, as for a link with the focus.
		for i := range d.sets {
			if d.sets[i].what == s.whats.of(d.parts[i].condition+"\x00border-width") {
				d.sets[i].gives = 0
			}
		}
	case len(kinds) > 1:
		// A component replaces no utilities, wherever it stands: they are there to
		// change it. It only replaces another one of its kind, as btn-secondary does
		// with btn-primary.
		var all []string
		for i := range d.sets {
			p := &d.sets[i]
			if p.gives, p.fills = 0, 0; !p.beside {
				all = append(all, fmt.Sprint(p.what, p.needs))
			}
		}
		slices.Sort(all)
		d.like = s.likes.of(strings.Join(all, " "))
	}
}

// variable reports whether a property is one.
func variable(property string) bool { return strings.HasPrefix(property, "--") }

// passed reports whether a variable is one with which Tailwind's classes pass
// something to each other, rather than one of the theme.
func (s *sheet) passed(name string) bool { return strings.HasPrefix(name, "--tw-") && !s.theme[name] }

// slot reports whether a part has nothing but a variable that other classes set,
// as border-2 has "border-style: var(--tw-border-style)".
func (s *sheet) slot(d *draft, p *part) bool {
	if variable(p.group) || !strings.HasPrefix(p.text, "var(--tw-") {
		return false
	}
	depth := 0
	for i := 0; i < len(p.text); i = after(p.text, i) {
		switch p.text[i] {
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				name := variables(p.text)[0]
				return i == len(p.text)-1 && s.passed(name) && !slices.Contains(d.own, name)
			}
		}
	}
	return false
}

// variables returns the names of the variables that a value reads.
func variables(value string) (names []string) {
	for {
		_, rest, ok := strings.Cut(value, "var(")
		if !ok {
			return names
		}
		value = strings.TrimSpace(rest)
		if n := strings.IndexAny(value, ",) \t\n"); n > 0 {
			names = append(names, value[:n])
		}
	}
}

// kind says what sort of thing a part of a class is. A utility only sets one kind,
// though it can take several properties.
func (d *draft) kind(p *part) string {
	switch p.group {
	case "overflow", "white-space", "display":
		if d.next(p, "text-overflow") != nil {
			return "text" // truncate
		}
		if d.next(p, "line-clamp") != nil {
			return "line" // line-clamp-3
		}
	case "line-height", "letter-spacing":
		return "font"
	case "word-break", "overflow-wrap":
		return "break"
	}
	if variable(p.group) {
		return p.group
	}
	first, _, _ := strings.Cut(p.group, "-")
	return first
}

// link finishes the classes. A setting that only one of them has doesn't matter to
// the others, so it loses its number.
func (s *sheet) link(drafts map[string]*draft) (map[string]*class, int) {
	needed, given, likes := make([]int, len(s.whats)+1), make([]int, len(s.whats)+1), make([]int, len(s.likes)+1)
	for _, d := range drafts {
		likes[d.like]++
		for _, p := range d.sets {
			needed[p.what]++
			if p.gives|p.fills != 0 {
				given[p.what]++
			}
		}
		for _, p := range d.vars {
			needed[p.what]++
			given[p.what]++
		}
	}
	whats := numbering{}
	classes := make(map[string]*class, len(drafts))
	for name, d := range drafts {
		if likes[d.like] < 2 {
			d.like = 0
		}
		for _, p := range d.sets {
			others := given[p.what]
			if p.gives|p.fills != 0 {
				others--
			}
			d.stays = d.stays || others == 0 && !p.beside && p.needs != 0
		}
		for _, list := range []settings{d.sets, d.vars} {
			for i, p := range list {
				if needed[p.what] < 2 || given[p.what] == 0 {
					p.what = 0
				}
				list[i].what = whats.of(p.what)
			}
		}
		if d.stays {
			d.sets = slices.DeleteFunc(d.sets, func(p setting) bool { return p.what == 0 })
		}
		for _, v := range d.used {
			if n, ok := s.names[v]; ok && !slices.Contains(d.reads, n) {
				d.reads = append(d.reads, n)
				if !slices.Contains(d.own, v) {
					d.takes = append(d.takes, n)
				}
			}
		}
		d.name = name
		classes[name] = &d.class
	}
	return classes, len(whats) + 1
}

// numbering gives new numbers, without gaps, to those that are still in use.
type numbering map[int32]int32

func (n numbering) of(old int32) int32 {
	if _, ok := n[old]; !ok && old != 0 {
		n[old] = int32(len(n) + 1)
	}
	return n[old]
}
