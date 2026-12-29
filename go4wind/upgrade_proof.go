package go4wind

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/look"
	"github.com/gav4you/go4wind/internal/upgrade"
	"github.com/gav4you/go4wind/tailwind4"
)

// This file compares how a project looks before and after the upgrade, with the CSS that both
// versions of Tailwind make for the classes of each element.

// LookChange is something that looks different after the upgrade.
type LookChange struct {
	// Old are the classes that set the property in Tailwind 3, and New those in Tailwind 4.
	Old, New string
	// Variants are those of the state that this is about, such as "md:hover:", or "".
	Variants string
	Property string
	// Before and After are the values of the property. "" is for none.
	Before, After string

	File         string // the first place
	Line, Column int
	Places       int // how many there are
}

// String returns "file:line:column: message".
func (l LookChange) String() string {
	from := func(value, class string) string {
		switch {
		case value == "":
			return "nothing"
		case class == "":
			return value
		}
		return value + " from " + class
	}
	text := l.Property
	if l.Variants != "" {
		text = l.Variants + " " + text
	}
	text = fmt.Sprintf("%s:%d:%d: %s was %s and is %s now", l.File, l.Line, l.Column, text, from(l.Before, l.Old), from(l.After, l.New))
	if l.Places > 1 {
		text += fmt.Sprintf(", in %d places", l.Places)
	}
	return text
}

type fileElements struct {
	file     string
	elements [][]upgrade.Pair
}

// prove finds out which elements look different.
func (u *upgrader) prove(root *upgradeSheet) {
	c := root.config
	if u.uo.likeTailwind || c.before == "" || len(c.elements) == 0 {
		return
	}
	p := &proof{u: u, c: c, seen: map[string]*LookChange{}, checked: map[string]bool{}}
	olds, news := map[string]bool{}, map[string]bool{}
	for _, f := range c.elements {
		for _, element := range f.elements {
			for _, pair := range element {
				olds[pair.Old], olds[p.plain(pair.Old)] = true, true
				for _, name := range strings.Fields(pair.New) {
					news[name], news[p.plain4(name)] = true, true
				}
			}
		}
	}
	for name := range ruledClasses(c.before) {
		if name = p.now4(name); name != "" {
			news[name] = true
		}
	}
	o := u.o
	o.Version, o.Input, o.ConfigPath, o.NoAutoprefixer = 3, root.File, c.file, true
	o.Candidates = slices.Sorted(maps.Keys(olds))
	before, err := Build(o)
	if err != nil { // a word that is no class can make CSS that nobody can read
		o.Candidates = slices.DeleteFunc(o.Candidates, func(name string) bool { return !c.old.has(name) })
		before, err = Build(o)
	}
	var after string
	if err == nil {
		var compiler *tailwind4.Compiler
		if compiler, err = u.compile(root); err == nil {
			after, err = compiler.Build(slices.Sorted(maps.Keys(news)))
		}
		if err == nil && u.keepValues(root, c.names4, after) {
			if compiler, err = u.compile(root); err == nil {
				after, err = compiler.Build(slices.Sorted(maps.Keys(news)))
			}
		}
	}
	if err != nil {
		u.note(root.File, 0, 0, "the look before and after can't be compared: %v", err)
		return
	}
	p.old, p.now = look.New(before.CSS), look.New(after)
	if c.daisyUI != nil {
		p.plainClasses = newOldClasses(c.alone)
	}
	for _, f := range c.elements {
		for _, element := range f.elements {
			p.element(f.file, slices.DeleteFunc(element, func(pair upgrade.Pair) bool { return p.isMark(pair) || p.isDrawnAnew(pair) }))
		}
	}
	for _, change := range p.all {
		u.looks = append(u.looks, *change)
	}
	u.compared += len(p.checked)
}

func (u *upgrader) compile(root *upgradeSheet) (*tailwind4.Compiler, error) {
	options := u.options(filepath.Dir(root.File))
	options.From = root.File
	return tailwind4.Compile(u.texts[root.File].New, options)
}

type proof struct {
	u        *upgrader
	c        *upgradeConfig
	old, now *look.Sheet
	checked  map[string]bool
	seen     map[string]*LookChange
	all      []*LookChange

	plainClasses *oldClasses // without plugins, for a project with daisyUI
}

// isDrawnAnew reports whether a class is one of daisyUI, whose version 5 has a new look and
// other names for the colors of its themes.
func (p *proof) isDrawnAnew(pair upgrade.Pair) bool {
	name := p.plain(pair.Old)
	return p.plainClasses != nil && len(p.c.old.of(name)) != len(p.plainClasses.of(name))
}

// isMark reports whether a class is only for the elements in or next to the one with it, which
// have a class of their own for what that does.
func (p *proof) isMark(pair upgrade.Pair) bool {
	name, _, _ := strings.Cut(strings.TrimPrefix(pair.Old, p.c.cfg.Prefix), "/")
	return name == "group" || name == "peer"
}

// now4 returns the new name of a class that Tailwind 3 found somewhere in the project.
func (p *proof) now4(class string) string {
	if p.c.names4 == nil {
		return ""
	}
	return p.c.names4.Class(class)
}

// plain returns a class of Tailwind 3 without its variants.
func (p *proof) plain(class string) string {
	_, name := upgrade.CutVariants(class, p.c.cfg.Separator)
	return name
}

// plain4 is plain for a class of Tailwind 4, which has the prefix in front of the variants.
func (p *proof) plain4(class string) string {
	_, name := upgrade.CutVariants(class, ":")
	if prefix := p.c.rules.Prefix; prefix != "" && strings.HasPrefix(class, prefix+":") {
		name = prefix + ":" + name
	}
	return name
}

// element compares the classes of an element: those that it always has, and those with each
// of the others.
func (p *proof) element(file string, pairs []upgrade.Pair) {
	var branches []int
	for _, pair := range pairs {
		if !slices.Contains(branches, pair.Branch) {
			branches = append(branches, pair.Branch)
		}
	}
	slices.Sort(branches)
	for _, branch := range branches {
		var some []upgrade.Pair
		var key strings.Builder
		for _, pair := range pairs {
			if pair.Branch == 0 || pair.Branch == branch {
				some = append(some, pair)
				key.WriteString(pair.Old + ">" + pair.New + " ")
			}
		}
		if !p.checked[key.String()] {
			p.checked[key.String()] = true
			p.compare(file, some)
		}
	}
}

// compare compares the look of an element in each state that it has variants for.
func (p *proof) compare(file string, pairs []upgrade.Pair) {
	type state struct {
		text   string
		parts  []string
		target string // the part of the element that it is about, such as "before"
	}
	var states []state
	of := make([]state, len(pairs))
	for i, pair := range pairs {
		lead, _ := upgrade.CutVariants(pair.Old, p.c.cfg.Separator)
		s := state{text: lead}
		for lead != "" {
			var first string
			first, lead = upgrade.CutFirstVariant(lead, p.c.cfg.Separator)
			s.parts = append(s.parts, first)
			if isTarget(first) {
				s.target += first + ":"
			}
		}
		of[i] = s
		if !slices.ContainsFunc(states, func(t state) bool { return t.text == s.text }) {
			states = append(states, s)
		}
	}
	for _, s := range states {
		var olds, news []look.Class
		var places []upgrade.Pair
		for i, pair := range pairs {
			if of[i].target != s.target || !isPart(of[i].parts, s.parts) {
				continue
			}
			places = append(places, pair)
			olds = append(olds, look.Class{Name: pair.Old, Plain: p.plain(pair.Old)})
			for _, name := range strings.Fields(pair.New) {
				news = append(news, look.Class{Name: name, Plain: p.plain4(name)})
			}
		}
		for _, d := range look.Compare(p.old.Of(olds...), p.now.Of(news...)) {
			change := &LookChange{
				Old: d.Old.By, New: d.New.By, Variants: s.text,
				Property: d.Property, Before: d.Old.Text, After: d.New.Text,
			}
			key := strings.Join([]string{change.Old, change.New, change.Property, change.Before, change.After}, "\x00")
			if known := p.seen[key]; known != nil {
				known.Places++
				continue
			}
			change.File, change.Places = display(file), 1
			for _, pair := range places {
				if pair.Old == change.Old || slices.Contains(strings.Fields(pair.New), change.New) {
					change.Line, change.Column = position(p.u.texts[file].Old, pair.Pos)
					break
				}
			}
			p.all = append(p.all, change)
			p.seen[key] = change
		}
	}
}

func isPart(some, all []string) bool {
	return !slices.ContainsFunc(some, func(name string) bool { return !slices.Contains(all, name) })
}

// isTarget reports whether a variant is for something else than the element with the class.
func isTarget(variant string) bool {
	name, _, _ := strings.Cut(variant, "/")
	return slices.Contains([]string{"before", "after", "placeholder", "file", "marker", "selection", "first-line", "first-letter", "backdrop", "*", "**"}, name) ||
		strings.HasPrefix(variant, "[&") && strings.ContainsAny(variant, "_>+~") || strings.HasPrefix(variant, "prose-")
}
