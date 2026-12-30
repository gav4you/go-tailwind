package intellisense

import (
	"cmp"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/tailwind4"
)

// Found is a class or a variant that somebody looked for.
type Found struct {
	Name string // as a page has it. That of a variant ends with the separator
	Rule string // see [System.Rule]; for a variant, what it puts around a class
	File string // with the rules for a class that the project has without Tailwind
	// For FromCSS: others that do the same, at least in the page as it is usually, and those that do
	// nearly the same as a class with a value of its own.
	Same []string
	Near []Found
}

// Findings are the names that fit what somebody looked for, the best first.
type Findings struct {
	Found []Found
	// More is how many others there are, and Rows says what they are: "p-*" for p-0 to p-96. The
	// rows with the most names come first.
	More int
	Rows []string
}

// entry is what is known about a class or a variant that can be found.
type entry struct {
	*name
	score   float32 // how often it is used
	isExtra bool    // Tailwind has no names like it: btn, but not bg-brand
	// ownValue is brand for bg-brand, one of Tailwind's names with a value of the project.
	ownValue string
	*meaning
	inParts map[pagePart]settings // see doneIn
}

// meaning is what the CSS of a class or a variant says. It has only what somebody asked for.
type meaning struct {
	hasText bool
	rule    string // see Found
	text    string // the same in small letters, with a space before each property, and those that it leaves out
	uses    string // the variables in its CSS, in small letters and with a space around each

	hasSets     bool
	sets, usual settings // see settingsOf
}

// everyName returns all classes and variants, without their meanings.
func (s *System) everyName() []entry {
	if s.entries != nil {
		return s.entries
	}
	if s.meanings == nil {
		s.meanings = map[string]*meaning{}
	}
	names, ranking, scorer := s.names(), s.ranking(AfterNothing), s.scorer(AfterNothing)
	all := make([]entry, 0, len(names))
	for i := range names {
		n := &names[i]
		k := entry{name: n, score: ranking.scores[i].alone, meaning: &meaning{}}
		if n.kind == AClass {
			if s.isExcluded(s.written(n)) {
				continue
			}
			if known := s.meanings[n.Name]; known != nil {
				k.meaning = known
			}
			s.meanings[n.Name] = k.meaning
		}
		bare := strings.TrimPrefix(scorer.bare(n.Name), "-")
		if k.isExtra = !scorer.usual.names[bare]; k.isExtra {
			if root := scorer.ownRoot(bare); root != "" {
				k.isExtra, k.ownValue = false, strings.ToLower(bare[len(root)+1:])
			}
		}
		all = append(all, k)
	}
	s.entries = all
	return all
}

// withText returns all classes and variants with the text of their CSS. The first time takes about
// as long as a build.
func (s *System) withText() []entry {
	all := s.everyName()
	values := s.asSet()
	values.plains = map[string]string{}
	s.once(func() {
		for i := range all {
			s.describe(&all[i], &values)
		}
	})
	return all
}

func (s *System) describe(k *entry, values *Values) {
	if k.hasText {
		return
	}
	k.hasText = true
	switch k.kind {
	case AVariant:
		k.rule = strings.Join(s.Selectors(*k.variant), ", ")
		k.text = strings.ToLower(k.rule)
	case AClass:
		if nodes := s.nested(s.written(k.name)); len(nodes) > 0 {
			k.rule = values.oneLine(nodes)
			k.text, k.uses = strings.ToLower(k.rule+leftOut(nodes)), strings.ToLower(variablesIn(nodes))
		}
	}
}

// withSets returns all classes and variants with what they set. The first time takes about as long
// as a build.
func (s *System) withSets() []entry {
	all := s.everyName()
	s.inlined, s.hexes = map[string]string{}, map[string]withHexes{}
	defer func() { s.inlined, s.hexes = nil, nil }()
	s.once(func() {
		for i := range all {
			if k := &all[i]; !k.hasSets {
				if k.hasSets = true; k.kind == AClass {
					if nodes := s.nested(s.written(k.name)); len(nodes) > 0 {
						k.sets, k.usual = s.settingsOf(nodes)
					}
				}
			}
		}
	})
	return all
}

// once calls a function that asks for the CSS of all classes.
func (s *System) once(f func()) {
	if s.four != nil {
		s.four.Once(f)
	} else {
		f()
	}
}

// HasName reports whether there is a class with this name, which has neither variants nor the
// prefix of Tailwind 4. A name with a value of its own, such as p-[3px], is none of them.
func (s *System) HasName(name string) bool {
	if s.all == nil {
		s.names()
	}
	_, isOwn := s.own[name]
	return isOwn || s.listed[name]
}

// written returns a name as a page has it.
func (s *System) written(n *name) string {
	switch {
	case n.kind == AVariant:
		return n.Name + s.Separator
	case n.kind == AClass && s.isApart():
		return s.Prefix + n.Name
	}
	return n.Name
}

func (s *System) found(k *entry) Found {
	values := s.asSet()
	s.describe(k, &values)
	f := Found{Name: s.written(k.name), Rule: k.rule}
	switch {
	case k.kind == OwnClass:
		f.File = s.own[k.Name]
	case k.kind == AClass && strings.Contains(k.rule, "var(--"):
		f.Rule = s.Rule(f.Name)
	}
	return f
}

// Find returns the classes and variants that have some words in their name or in what they do,
// such as "brand", "rounded-t", "scroll-snap-type", "text center" or "--color-brand". It returns
// those with the most of the words, at most a number of them.
func (s *System) Find(words string, most int) Findings {
	all := s.withText()
	asked := strings.FieldsFunc(strings.ToLower(words), func(c rune) bool { return strings.ContainsRune(" \t\r\n,;:*\"'`", c) })
	for i, word := range asked {
		if name, ok := strings.CutPrefix(word, "var("); ok {
			word = strings.TrimSuffix(name, ")")
		}
		if strings.HasPrefix(word, "--") {
			if !slices.ContainsFunc(all, func(k entry) bool { return k.isWith(word) }) { // --tw-shadow can also be Tailwind's own
				word = s.themeName(word)
			}
			asked[i] = s.askedFor(word)
		} else {
			asked[i] = strings.TrimPrefix(strings.TrimPrefix(word, "."), strings.ToLower(s.Prefix))
		}
	}
	asked = slices.DeleteFunc(asked, func(word string) bool { return word == "" })
	if len(asked) > 1 {
		if rest := slices.DeleteFunc(slices.Clone(asked), func(word string) bool { return fillers[word] }); len(rest) > 0 {
			asked = rest
		}
	}
	type match struct {
		*entry
		words, fit, used int
		// late is 1 for one of many that the project has for the numbers, such as
		// pb-safe-offset-4. It comes after those with a name, such as pt-safe.
		late int
	}
	var matches []match
	best := 1
	for i := range all {
		m := match{entry: &all[i]}
		for _, word := range asked {
			if fit := m.fits(word); fit > 0 {
				m.words++
				m.fit += fit
			}
		}
		if m.words > best {
			best, matches = m.words, matches[:0]
		}
		if m.words == best {
			if s.Used != nil {
				m.used = s.Used(m.Name)
			}
			if (m.isExtra || m.ownValue != "") && isAmount(m.Name[strings.LastIndexByte(m.Name, '-')+1:]) {
				m.late = 1
			}
			matches = append(matches, m)
		}
	}
	slices.SortStableFunc(matches, func(a, b match) int {
		return cmp.Or(b.fit-a.fit, b.used-a.used, a.late-b.late, cmp.Compare(b.score, a.score))
	})
	found := make([]*entry, len(matches))
	for i, m := range matches {
		found[i] = m.entry
	}
	return s.findings(found, most)
}

// askedFor returns what to look for if somebody asks for a variable. For one of the theme that no
// CSS has, that is its name there. After @theme inline { --color-brand: #3f3cbb }, bg-brand has only
// the color.
func (s *System) askedFor(variable string) string {
	isIt := func(v tailwind4.Variable) bool { return strings.ToLower(v.Name) == variable }
	sp, name := spaceOf(variable)
	switch {
	case sp == nil || name == "" || s.four == nil || !slices.ContainsFunc(s.four.Variables(), isIt):
		return variable
	case slices.ContainsFunc(s.withText(), func(k entry) bool { return k.isWith(variable) }):
		return variable
	case len(sp.as) == 1: // only classes such as rounded-% have it
		return strings.Replace(sp.as[0], "%", name, 1)
	}
	return name
}

// isWith reports whether the CSS of a class has a variable.
func (k *entry) isWith(variable string) bool { return strings.Contains(k.uses, " "+variable+" ") }

// fillers are words that say nothing about a class.
var fillers = map[string]bool{
	"a": true, "an": true, "the": true, "with": true, "without": true, "of": true, "to": true, "for": true, "and": true, "or": true, "that": true,
	"class": true, "classes": true, "css": true, "tailwind": true, "utility": true, "utilities": true, "element": true, "set": true, "sets": true, "make": true, "variant": true,
}

// fits says how well a word fits a class: 0 if it is not in its name or in what it does.
func (k *entry) fits(word string) (fit int) {
	switch fitOf(k.lower, word) {
	case isSame:
		return 12
	case startsWith:
		return 9
	case hasPart:
		return 8
	case isWithout:
		fit = 5
	case hasInside:
		if len(word) > 2 {
			fit = 2
		}
	}
	if len(word) < 3 {
		return fit
	}
	if strings.HasPrefix(word, "--") && k.isWith(word) {
		return 6
	}
	for at := 0; ; {
		i := strings.Index(k.text[at:], word)
		if i < 0 {
			return fit
		}
		start, end := at+i, at+i+len(word)
		at = end
		isStart := start == 0 || !isLetterOrDigit(k.text[start-1])
		isEnd := end == len(k.text) || !isLetterOrDigit(k.text[end])
		switch {
		case isStart && isEnd && start > 0 && k.text[start-1] == ' ' && strings.HasPrefix(k.text[end:], ":"):
			return max(fit, 7) // all of a property
		case isStart && isEnd:
			fit = max(fit, 6)
		case isStart:
			fit = max(fit, 3)
		}
	}
}

// findings returns the first names, and says what the others are.
func (s *System) findings(found []*entry, most int) (f Findings) {
	n := min(len(found), most)
	for _, k := range found[:n] {
		f.Found = append(f.Found, s.found(k))
	}
	f.More = len(found) - n
	rows := map[string]int{}
	for _, k := range found[n:] {
		row := s.written(k.name)
		if k.kind == AClass && k.root > 0 {
			if row = rootOf(k.Name) + "-*"; s.isApart() {
				row = s.Prefix + row
			}
		}
		if rows[row]++; rows[row] == 1 {
			f.Rows = append(f.Rows, row)
		}
	}
	slices.SortStableFunc(f.Rows, func(a, b string) int { return rows[b] - rows[a] })
	return f
}
