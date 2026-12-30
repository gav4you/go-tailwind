package go4wind

import (
	"cmp"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/internal/look"
	"github.com/gav4you/go4wind/internal/upgrade"
	"github.com/gav4you/go4wind/tailwind4"
)

// This file compares how a project looks before and after the upgrade, with the CSS that both
// versions of Tailwind make for the classes of each element.

// LookChange is something that looks different after the upgrade.
type LookChange struct {
	// Old are the classes that set the property in Tailwind 3, and New those in Tailwind 4.
	Old string `json:"old,omitempty"`
	New string `json:"new,omitempty"`
	// Selector is that of a rule of the project, when the change is not about a class.
	Selector string `json:"selector,omitempty"`
	// Variants are those of the state that this is about, such as "md:hover:", or "".
	Variants string `json:"variants,omitempty"`
	Property string `json:"property"`
	// Condition says that Before and After are for which elements the variants are and when.
	Condition bool `json:"condition,omitempty"`
	// Between says that the spaces or lines between the children of an element change, which Old
	// sets, and what makes the difference: a class of one of them, or that nobody sees it.
	Between string `json:"between,omitempty"`
	// WasNothing says that the class did nothing in Tailwind 3, which didn't know it.
	WasNothing bool `json:"wasNothing,omitempty"`
	// Before and After are the values of the property. "" is for none.
	Before string `json:"before"`
	After  string `json:"after"`

	File   string `json:"file"` // the first place
	Line   int    `json:"line"`
	Column int    `json:"column"`
	Places int    `json:"places"` // how many there are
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
	if l.Between != "" {
		what := "the spaces"
		if strings.HasPrefix(l.Property, "border") {
			what = "the lines"
		}
		return l.place() + what + " between the elements in " + l.Old + " change, because one of them has " + l.Between + l.places()
	}
	if l.WasNothing {
		text := l.New + " did nothing in Tailwind 3, and"
		if l.Old != l.New {
			text = l.Old + " did nothing in Tailwind 3, and " + l.New
		}
		if l.Property == "" {
			return l.place() + text + " has a rule now" + l.places()
		}
		return l.place() + text + " sets " + l.Property + ": " + l.After + " now" + l.places()
	}
	if l.Condition {
		return l.place() + l.Variants + " was for " + orNothing(l.Before) + " and is for " + orNothing(l.After) + " now" + l.places()
	}
	text := l.Property
	if l.Selector != "" {
		text = l.Selector + ": " + text
	}
	if l.Variants != "" {
		text = l.Variants + " " + text
	}
	return l.place() + text + " was " + from(l.Before, l.Old) + " and is " + from(l.After, l.New) + " now" + l.places()
}

func orNothing(where string) string {
	if where == "" {
		return "nothing"
	}
	return strings.ReplaceAll(where, "\n", " or ")
}

func (l LookChange) place() string { return fmt.Sprintf("%s:%d:%d: ", l.File, l.Line, l.Column) }

func (l LookChange) places() string {
	if l.Places < 2 {
		return ""
	}
	return fmt.Sprintf(", in %d places", l.Places)
}

type fileElements struct {
	file     string
	elements []upgrade.TagClasses
}

// prove finds out which elements look different.
func (u *upgrader) prove(root *upgradeSheet) {
	c := root.config
	if u.uo.likeTailwind || c.before == "" || len(c.elements) == 0 || len(u.broken) > 0 {
		return
	}
	p := &proof{u: u, c: c, seen: map[string]*LookChange{}, places: map[string]bool{}, variants: map[string]bool{}, checked: map[string]bool{}}
	olds, news := map[string]bool{}, map[string]bool{}
	for _, f := range c.elements {
		for _, element := range f.elements {
			for _, pair := range element.Pairs {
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
	if c.daisyUI != nil {
		before.CSS = daisyUIColors(before.CSS)
	}
	if prefix := c.cfg.Prefix; prefix != "" {
		before.CSS = withoutPrefix(before.CSS, prefix, c.rules.Prefix)
	}
	p.old, p.now = look.New(before.CSS), look.New(after)
	p.needsUtility = maps.Clone(u.applied)
	for name := range olds {
		if plain := p.plain(name); plain != name {
			p.needsUtility[plain] = true
		}
	}
	if c.daisyUI != nil {
		p.plainClasses = newOldClasses(cmp.Or(c.others, c.alone))
		p.findAnew()
	}
	p.findTheirs(o.Candidates)
	for _, f := range c.elements {
		for _, element := range f.elements {
			element.Pairs = slices.DeleteFunc(element.Pairs, func(pair upgrade.Pair) bool { return p.isDrawnAnew(pair) || p.isAwake(f.file, pair) })
			p.element(f.file, element)
			p.spaces(f.file, element)
		}
	}
	p.ownRules(root)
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

var marker = lazyregexp.New(`([.\w-]*)(group|peer|not-prose)(\\/|[^\w-])`)

// withoutPrefix gives the classes that others go by the names of Tailwind 4 in the CSS of
// Tailwind 3: tw:group for tw-group.
func withoutPrefix(css, old, now string) string {
	return marker.ReplaceAllStringFunc(css, func(text string) string {
		m := marker.FindStringSubmatch(text)
		switch {
		case m[2] == "not-prose" && m[1] == old:
			return m[2] + m[3]
		case m[2] != "not-prose" && m[1] == "."+old:
			return "." + now + `\:` + m[2] + m[3]
		}
		return text
	})
}

type proof struct {
	u        *upgrader
	c        *upgradeConfig
	old, now *look.Sheet
	theirs   *look.Sheet // without the stylesheet of the project, in Tailwind 3
	checked  map[string]bool
	seen     map[string]*LookChange
	places   map[string]bool // where those are
	variants map[string]bool // that were compared
	all      []*LookChange

	needsUtility map[string]bool // those with variants or in an `@apply`
	plainClasses *oldClasses     // without daisyUI, for a project with it
	anew         []string        // selectors of rules of the project with a class of daisyUI in an @apply
	anewClasses  []string        // those in these selectors
}

// isDrawnAnew reports whether a class is one of daisyUI, whose version 5 has a new look and
// other names for the colors of its themes.
func (p *proof) isDrawnAnew(pair upgrade.Pair) bool {
	name := p.plain(pair.Old)
	return p.isRedrawn(name) || slices.Contains(p.anewClasses, name)
}

// isRedrawn reports whether a class is one of daisyUI and not only a color of its themes, as
// bg-primary is.
func (p *proof) isRedrawn(name string) bool {
	return p.plainClasses != nil && len(p.c.old.of(name)) != len(p.plainClasses.of(name)) && !isThemeColor(strings.TrimPrefix(name, p.c.cfg.Prefix))
}

// findAnew finds the rules that use classes of daisyUI.
func (p *proof) findAnew() {
	for _, s := range p.u.order {
		s.Applying(func(selector string, classes []string) {
			for _, class := range classes {
				if name := p.plain(class); p.isRedrawn(name) && !slices.Contains(p.anew, selector) {
					if len(p.anew) == 0 {
						p.u.note(s.File, 0, 0, "has %s of daisyUI in an @apply. Version 5 draws it in its own way, so look at what has it, such as %s", name, selector)
					}
					p.anew = append(p.anew, selector)
					for _, class := range upgrade.ClassesIn(selector) {
						p.anewClasses = append(p.anewClasses, class.Name)
					}
				}
			}
		})
	}
}

// isAwake reports whether a class did nothing in Tailwind 3 and does something now, such as
// `w-18` without that size in the theme.
func (p *proof) isAwake(file string, pair upgrade.Pair) bool {
	if !p.now.Has(pair.New) || p.c.old.has(pair.Old) || p.old.Has(pair.Old) || p.u.ownNames[pair.Old] {
		return false
	}
	change := &LookChange{Old: pair.Old, New: pair.New, WasNothing: true}
	for _, d := range look.Compare(nil, p.now.Of(look.Class{Name: pair.New, Plain: p.plain4(pair.New)})) {
		if change.Property == "" {
			change.Property, change.After = d.Property, d.New.Text
		}
	}
	p.add(file, change, pair.Pos)
	return true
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
func (p *proof) element(file string, element upgrade.TagClasses) {
	pairs := element.Pairs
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
		key.WriteString(element.Tag + " " + element.Type + " ")
		for _, pair := range pairs {
			if pair.Branch == 0 || pair.Branch == branch {
				some = append(some, pair)
				key.WriteString(pair.Old + ">" + pair.New + " ")
			}
		}
		if !p.checked[key.String()] {
			p.checked[key.String()] = true
			p.compare(file, element, some)
		}
	}
}

// compare compares the look of an element in each state that it has variants for.
func (p *proof) compare(file string, element upgrade.TagClasses, pairs []upgrade.Pair) {
	type state struct {
		text   string
		parts  []string
		target string // the part of the element that it is about, such as "before"
	}
	var states []state
	stateOf := func(class, separator string) state {
		lead, _ := upgrade.CutVariants(class, separator)
		s := state{text: lead}
		for lead != "" {
			var first string
			first, lead = upgrade.CutFirstVariant(lead, separator)
			s.parts = append(s.parts, first)
			if isTarget(first) {
				s.target += first + ":"
			}
		}
		if !slices.ContainsFunc(states, func(t state) bool { return t.text == s.text }) {
			states = append(states, s)
		}
		return s
	}
	of := make([]state, len(pairs))
	more := map[string]state{} // of new classes that are for more than the old one
	for i, pair := range pairs {
		of[i] = stateOf(pair.Old, p.c.cfg.Separator)
		if names := strings.Fields(pair.New); len(names) > 1 {
			for _, name := range names {
				own := name
				if prefix := p.c.rules.Prefix; prefix != "" {
					own = strings.TrimPrefix(name, prefix+":")
				}
				if lead, _ := upgrade.CutVariants(own, ":"); strings.Count(lead, ":") > len(of[i].parts) {
					more[name] = stateOf(own, ":")
				}
			}
		}
	}
	for i, pair := range pairs {
		p.compareVariants(file, of[i].text, pair)
	}
	known := map[LookChange]bool{}
	for _, s := range states {
		var olds, news []look.Class
		var places []upgrade.Pair
		for i, pair := range pairs {
			if of[i].target != s.target || !p.isIn(of[i].parts, s.parts) {
				continue
			}
			places = append(places, pair)
			olds = append(olds, look.Class{Name: pair.Old, Plain: p.plain(pair.Old)})
			for _, name := range strings.Fields(pair.New) {
				if own, ok := more[name]; ok && !p.isIn(own.parts, s.parts) {
					continue
				}
				news = append(news, look.Class{Name: name, Plain: p.plain4(name)})
			}
		}
		differences := look.Compare(p.old.OfAt(p.now.Wheres(news...), olds...), p.now.OfAt(p.old.Wheres(olds...), news...))
		classes := len(differences) // the others are about rules for the element by its name
		if s.target == "" {
			differences = append(differences, p.withTag(element, olds, news, differences)...)
		}
		for i, d := range differences {
			change := &LookChange{
				Old: d.Old.By, New: d.New.By, Variants: s.text,
				Property: d.Property, Before: d.Old.Text, After: d.New.Text,
			}
			if state, property, ok := strings.Cut(d.Property, " | "); i >= classes && ok {
				change.Variants, change.Property = strings.TrimSpace(s.text+" "+strings.TrimPrefix(state, "&")), property
			}
			same := *change
			same.Variants = ""
			if known[same] {
				continue // in a wider window it is no news
			}
			known[same] = true
			pos := pairs[0].Pos
			for _, pair := range places {
				if pair.Old == change.Old || slices.Contains(strings.Fields(pair.New), change.New) {
					pos = pair.Pos
					break
				}
			}
			p.add(file, change, pos)
			for _, class := range []string{change.Old, change.New} {
				if p.u.ownNames[class] && !p.needsUtility[class] {
					p.u.losing.classes[class] = true
				}
			}
		}
	}
}

// withTag finds what is different because of rules for elements by their names, such as `h1` or
// `[type="checkbox"]:checked`. In Tailwind 3 one with a selector that counts more wins against a
// class, and in Tailwind 4 none does.
func (p *proof) withTag(element upgrade.TagClasses, olds, news []look.Class, known []look.Difference) (more []look.Difference) {
	if element.Tag == "" || len(olds) == 0 {
		return nil
	}
	before, after := p.old.OfTag(element.Tag, element.Type), p.now.OfTag(element.Tag, element.Type)
	if len(before) == 0 {
		return nil
	}
	isClass := func(classes []look.Class, by string) bool {
		return slices.ContainsFunc(classes, func(c look.Class) bool { return c.Name == by })
	}
	all := look.Compare(p.old.OfAt(nil, slices.Concat(before, olds)...), p.now.OfAt(nil, slices.Concat(after, news)...))
	all = append(all, look.Compare(p.old.InStates(before, olds), p.now.InStates(after, news))...)
	isKnown := map[look.Difference]bool{}
	for _, d := range all {
		if slices.ContainsFunc(known, func(k look.Difference) bool { return k.Property == d.Property }) || d.Old.Text == "" || d.New.Text == "" || !isClass(olds, d.Old.By) && !isClass(news, d.New.By) {
			continue
		}
		if state, property, ok := strings.Cut(d.Property, " | "); ok && isClass(before, d.Old.By) {
			at, selector, decls := p.old.Element(d.Old.By, property)
			isOwn := p.theirs == nil || !slices.ContainsFunc(p.theirs.OfTag(element.Tag, element.Type), func(c look.Class) bool { return nameOf(c.Name) == nameOf(d.Old.By) })
			// It has to count less than a class for the same state, which came later in Tailwind 3
			selector = leadingType.ReplaceAllString(selector, strings.ToLower(element.Tag)+":where($0)")
			for _, decl := range decls {
				if !isOwn && state != "&" {
					p.u.losing.states[fmt.Sprintf("%06d\x00%s\x00%s", at, selector, decl)] = true
				}
			}
		}
		d.Property = borderSide.ReplaceAllString(d.Property, "border-$1") // all four are the same
		d.Old.By, d.New.By = nameOf(d.Old.By), nameOf(d.New.By)
		same := d // in another state, such as `:checked:hover` beside `:checked`
		_, same.Property, _ = strings.Cut(d.Property, " | ")
		same.Property, same.Old.By = cmp.Or(same.Property, d.Property), ""
		if !isKnown[same] {
			isKnown[same] = true
			more = append(more, d)
		}
	}
	return more
}

var leadingType = lazyregexp.New(`^\[type=[^\]]*\]`)

var borderSide = lazyregexp.New(`border-(?:top|right|bottom|left)-(color|width|style)$`)

// nameOf returns the selector of a rule for an element, and other names as they are.
func nameOf(by string) string {
	if strings.HasPrefix(by, "<") {
		by = by[1:strings.LastIndexByte(by, ' ')]
	}
	return by
}

// spaces finds out whether the spaces or lines between the children of an element change. In
// Tailwind 3 each child but the first one has a margin before it, whatever its classes say. In
// Tailwind 4 each but the last one has it after it, and a class of the child wins against that.
func (p *proof) spaces(file string, element upgrade.TagClasses) {
	if len(element.Children) < 2 {
		return
	}
	for _, pair := range element.Pairs {
		_, name := upgrade.CutVariants(pair.Old, p.c.cfg.Separator)
		m := betweenClass.FindStringSubmatch(strings.TrimPrefix(strings.Trim(name, "!-"), p.c.cfg.Prefix))
		if m == nil || m[3] == "0" || m[3] == "reverse" {
			continue
		}
		sides := [2]string{"top", "bottom"}
		if m[2] == "x" {
			sides = [2]string{"left", "right"}
		}
		lead, trail := "margin-", ""
		if m[1] == "divide" {
			lead, trail = "border-", "-width"
		}
		sets := func(class, side string) string {
			return cmp.Or(p.c.old.gives(class, lead+side+trail), p.c.old.gives(class, strings.TrimSuffix(lead, "-")+trail))
		}
		last := len(element.Children) - 1
		for i, child := range element.Children {
			why := ""
			for _, class := range child.Classes {
				before, after := sets(class, sides[0]), sets(class, sides[1])
				isZero := func(v string) bool { return v == "" || strings.Trim(v, "0px") == "" }
				switch {
				case p.c.old.gives(class, "display") == "none" && !strings.Contains(class, p.c.cfg.Separator) && (i == 0 || i == last):
					why = class
				case !isZero(before) && i > 0, !isZero(after), after != "" && i < last:
					why = class
				}
				if why != "" {
					break
				}
			}
			if why == "" && child.IsHidden && i == last {
				why = "no place on the page"
			}
			if why != "" {
				p.add(file, &LookChange{Old: pair.Old, New: pair.New, Property: lead + sides[0] + trail, Between: why}, pair.Pos)
				return
			}
		}
	}
}

var betweenClass = lazyregexp.New(`^(space|divide)-([xy])(?:-(.+))?$`)

// compareVariants finds out whether variants are for the same elements in both versions.
func (p *proof) compareVariants(file, variants string, pair upgrade.Pair) {
	if variants == "" || p.variants[variants] || p.old.Where(p.plain(pair.Old)) != "&" {
		return
	}
	names := strings.Fields(pair.New)
	if len(names) != 1 || p.now.Where(p.plain4(names[0])) != "&" {
		return // another class can tell
	}
	p.variants[variants] = true
	if before, after := p.old.Where(pair.Old), p.now.Where(names[0]); before != after {
		p.add(file, &LookChange{Variants: variants, Condition: true, Before: before, After: after}, pair.Pos)
	}
}

// add adds a change, or a place to one that is there.
func (p *proof) add(file string, change *LookChange, pos int) {
	key := strings.Join([]string{change.Old, change.New, change.Property, map[bool]string{true: change.Variants}[change.Condition], change.Between, change.Before, change.After}, "\x00")
	place := key + "\x00" + file + "\x00" + strconv.Itoa(pos)
	if known := p.seen[key]; known != nil {
		if !p.places[place] {
			known.Places++
			p.places[place] = true
		}
		return
	}
	p.places[place] = true
	change.File, change.Places = display(file), 1
	change.Line, change.Column = position(p.u.texts[file].Old, pos)
	p.all = append(p.all, change)
	p.seen[key] = change
}

// findTheirs builds what Tailwind 3 and the plugins make without the stylesheet of the project.
func (p *proof) findTheirs(classes []string) {
	o := p.u.o
	o.Version, o.Input, o.InputCSS, o.ConfigPath, o.NoAutoprefixer = 3, "", "@tailwind base; @tailwind components; @tailwind utilities;", p.c.file, true
	o.Candidates = classes
	alone, err := Build(o)
	if err != nil {
		return
	}
	if p.c.daisyUI != nil {
		alone.CSS = daisyUIColors(alone.CSS)
	}
	p.theirs = look.New(alone.CSS)
	p.theirs.TakeValues(p.old)
}

var borderColor = lazyregexp.New(`^border-.*color$`)

// ownRules compares the rules of the project that are for no class or for several, which are
// those that Tailwind and plugins don't make by themselves for the classes.
func (p *proof) ownRules(root *upgradeSheet) {
	if p.theirs == nil {
		return
	}
	for _, where := range p.old.Rules() {
		old := p.old.Rule(where)
		if slices.ContainsFunc(p.anew, func(selector string) bool { return strings.Contains(where, selector) }) {
			continue
		}
		now, base := p.now.Rule(where), p.theirs.Rule(where)
		for _, d := range look.Compare(old, now) {
			if len(base) > 0 && d.Old.Text == base[d.Property].Text && (where != "*" || !borderColor.MatchString(d.Property)) {
				continue // the base styles of Tailwind, which have other values in version 4
			}
			if d.Old.Text == "" {
				continue // the base styles have the same selector
			}
			if !p.u.losing.rules[where] {
				// Those that win against it have to go with it, such as `.dark input` against `input`
				for all := []string{where}; len(all) > 0; all = all[1:] {
					if !p.u.losing.rules[all[0]] {
						p.u.losing.rules[all[0]] = true
						all = append(all, p.old.Beating(all[0])...)
					}
				}
			}
			p.add(root.File, &LookChange{Selector: where, Property: d.Property, Before: d.Old.Text, After: d.New.Text}, 0)
		}
	}
}

// isIn reports whether an element has the classes with some variants when it has those with
// others: always, or because `lg:` is for a wider window than `md:`.
func (p *proof) isIn(some, others []string) bool {
	return !slices.ContainsFunc(some, func(name string) bool {
		return !slices.Contains(others, name) && !slices.ContainsFunc(others, func(other string) bool {
			return p.isScreen(name) && p.isScreen(other) && p.c.old.compare(name, other) < 0
		})
	})
}

func (p *proof) isScreen(variant string) bool {
	return p.c.names4 != nil && p.c.names4.Theme("--breakpoint-"+variant) != ""
}

// isTarget reports whether a variant is for something else than the element with the class.
func isTarget(variant string) bool {
	name, _, _ := strings.Cut(variant, "/")
	return slices.Contains([]string{"before", "after", "placeholder", "file", "marker", "selection", "first-line", "first-letter", "backdrop", "*", "**"}, name) ||
		strings.HasPrefix(variant, "[&") && strings.ContainsAny(variant, "_>+~") || strings.HasPrefix(variant, "prose-")
}
