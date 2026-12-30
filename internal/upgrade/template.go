package upgrade

import (
	"cmp"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind4/scanner"
)

// ClassNames finds the new name for a class name.
type ClassNames interface {
	Class(name string) string
	// IsUnmistakable reports whether a word can only be a class name.
	IsUnmistakable(name string) bool
}

// Templates changes the class names in files of a project.
type Templates struct {
	Names ClassNames
	// Loose takes a word for a class name wherever Tailwind's own tool does. Otherwise one
	// that can be another word, such as `outline`, has to be where class names are written.
	Loose bool
	// Keeps are class names that stay, such as those that the project has rules for.
	Keeps func(name string) bool
	// Elements changes the class names of an element that only change together. It can be nil.
	Elements []Element
}

// Element changes the classes of an element.
type Element interface {
	// Upgrade gets all classes of an element, and changes those that need it. What it has to
	// say about a class that needs somebody to look at it goes to note.
	Upgrade(classes []*Class, note func(c *Class, message string))
}

// Class is a class name of an element.
type Class struct {
	Name string
	// Branch is 0 for a class that the element always has. The others are there together when
	// they have the same number.
	Branch int
	// New is what comes in its place: names with spaces between them, or "" for nothing.
	// It is for Tailwind 3 still, and gets its new name after that.
	New     string
	Changed bool
	// Tag is that of the element, or "" when it isn't known.
	Tag string

	pos int
}

// Replace puts other names in the place of a class.
func (c *Class) Replace(names string) { c.New, c.Changed = names, true }

// Rename is a class name of a file that has another name now.
type Rename struct {
	Pos      int
	Old, New string
}

// Note is something about a place in a file that a person has to look at.
type Note struct {
	Pos     int
	Message string
}

// Upgraded is a file with the new class names.
type Upgraded struct {
	Text    string
	Renames []Rename
	Notes   []Note
	// Elements has all classes of each element, also those that keep their names.
	Elements []TagClasses
}

// TagClasses are the classes of an element.
type TagClasses struct {
	Tag   string // its name, or "" when it isn't known
	Type  string // that of a field, such as checkbox, or ""
	Pairs []Pair
	// Children are the classes that the elements in it have, when they can be read.
	Children []Child
}

// Child is an element in another one.
type Child struct {
	Pos      int // of its tag
	Classes  []string
	IsHidden bool // by its attribute, or because nobody sees such an element
}

// Pair is a class of an element, before and after.
type Pair struct {
	Rename
	Branch int // see [Class]
}

// Upgrade returns the text of a file with the new class names.
func (t *Templates) Upgrade(file, text string) (u Upgraded) {
	renames, notes := []Rename(nil), []Note(nil)
	page := newPage(text)
	lists := classfind.Find(file, text)
	at := map[int]string{} // the words in places for class names
	elements := map[int][]*Class{}
	var order []int
	for i, l := range lists {
		if l.Kind == classfind.Loose || l.Kind == classfind.Text && !t.isList(l.Words) {
			continue
		}
		element := l.Value
		if element == 0 {
			element = -1 - i
		}
		if elements[element] == nil {
			order = append(order, element)
		}
		for _, w := range l.Words {
			if !strings.HasPrefix(text[w.Pos:], w.Text) {
				continue // it is written with escapes
			}
			at[w.Pos] = w.Text
			c := &Class{Name: w.Text, Tag: tagOf(text, l.Value), pos: w.Pos}
			if w.When != classfind.Always {
				c.Branch = i + 1
			}
			elements[element] = append(elements[element], c)
		}
	}
	changes := map[int]Rename{}
	for _, element := range order {
		classes := elements[element]
		for _, e := range t.Elements {
			e.Upgrade(classes, func(c *Class, message string) { notes = append(notes, Note{c.pos, message}) })
		}
		for _, c := range classes {
			if c.Changed {
				names := strings.Fields(c.New)
				for i, name := range names {
					names[i] = t.rename(name)
				}
				changes[c.pos] = Rename{c.pos, c.Name, strings.Join(names, " ")}
			}
		}
	}
	for _, c := range scanner.Candidates(text) {
		if _, ok := changes[c.Pos]; ok {
			continue
		}
		now := t.rename(c.Name)
		if now == c.Name {
			continue
		}
		isSure := t.Names.IsUnmistakable(c.Name)
		if page.isStyle(c.Pos, c.Pos+len(c.Name)) {
			continue
		}
		if t.Loose || isSure {
			if !page.isClass(c.Pos, c.Pos+len(c.Name), isSure) {
				continue
			}
		} else if at[c.Pos] != c.Name {
			continue
		}
		changes[c.Pos] = Rename{c.Pos, c.Name, now}
	}

	for _, r := range changes {
		renames = append(renames, r)
	}
	slices.SortFunc(renames, func(a, b Rename) int { return cmp.Or(a.Pos-b.Pos, len(b.Old)-len(a.Old)) })
	var b strings.Builder
	end := 0
	kept := renames[:0]
	for _, r := range renames {
		if r.Pos < end {
			continue
		}
		from, to := r.Pos, r.Pos+len(r.Old)
		if r.New == "" { // with the space before or after it
			for from > end && isSpace(text[from-1]) {
				from--
			}
			if from == r.Pos || to < len(text) && !isSpace(text[to]) && from > 0 && isQuote(text[from-1]) {
				for to < len(text) && isSpace(text[to]) {
					to++
				}
			}
		}
		b.WriteString(text[end:from])
		b.WriteString(r.New)
		end = to
		kept = append(kept, r)
	}
	b.WriteString(text[end:])
	for _, element := range order {
		var e TagClasses
		for _, c := range elements[element] {
			if e.Tag == "" && c.Tag != "" {
				e.Tag, e.Type = c.Tag, typeOf(text, c.pos)
			}
			r, isChanged := changes[c.pos]
			if !isChanged {
				r = Rename{c.pos, c.Name, c.Name}
			}
			e.Pairs = append(e.Pairs, Pair{r, c.Branch})
		}
		if e.Tag != "" && slices.ContainsFunc(e.Pairs, func(p Pair) bool { return spacing.MatchString(p.Old) }) {
			e.Children = children(text, e.Pairs[0].Pos, e.Tag)
		}
		u.Elements = append(u.Elements, e)
	}
	u.Text, u.Renames, u.Notes = b.String(), kept, notes
	return u
}

func isQuote(c byte) bool { return c == '"' || c == '\'' || c == '`' }

func (t *Templates) rename(name string) string {
	if t.Keeps != nil && t.Keeps(name) {
		return name
	}
	return t.Names.Class(name)
}

// isList reports whether the words of a text are plainly class names.
func (t *Templates) isList(words []classfind.Word) bool {
	for _, w := range words {
		if t.Names.IsUnmistakable(w.Text) {
			return true
		}
	}
	return false
}

var tagStart = lazyregexp.New(`^<([a-zA-Z][\w.-]*)[^<>]*$`)

// tagOf returns the name of the tag that an attribute is in.
func tagOf(text string, value int) string {
	from := max(0, value-1000)
	if i := strings.LastIndexByte(text[from:value], '<'); i >= 0 {
		if m := tagStart.FindStringSubmatch(text[from+i : value]); m != nil {
			return m[1]
		}
	}
	return ""
}
