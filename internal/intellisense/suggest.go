package intellisense

import (
	"cmp"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
)

// Kind is what a suggestion is. Its numbers are those of the protocol for language servers.
type Kind int

const (
	AFunction Kind = 3
	AVariable Kind = 6
	OwnClass  Kind = 7 // that the project has without Tailwind
	AVariant  Kind = 9 // and other names that more follows, such as that of a group of values
	AValue    Kind = 12
	ARule     Kind = 14
	AColor    Kind = 16
	AFile     Kind = 17
	AFolder   Kind = 19
	AClass    Kind = 21 // and other fixed names
)

// Suggestion is one for what somebody is writing.
type Suggestion struct {
	Label string
	Kind  Kind
	// Insert is what goes into the text, where that is not the label. In a Snippet, $1 is
	// where the cursor goes first.
	Insert  string
	Snippet bool
	// Filter is what an editor compares with what is written, where that is not the label.
	Filter string
	Detail string // a line
	Text   string // in Markdown
	Color  string // such as #ff0000
	// Class is the whole name of a class, with its variants. [System.Describe] knows more
	// about it.
	Class string
	More  bool // more can follow, for which there are suggestions too
	// Bracket says that a [ goes in the place of the dot before it: spacing[0.5]
	Bracket bool
}

// Suggestions are those for a place in a document.
type Suggestions struct {
	// Start and End are what a suggestion takes the place of: what is written up to the
	// cursor. The word goes on to After.
	Start, End, After int
	Items             []Suggestion
	// IsPart says that there are more for others letters after the ones that are written.
	IsPart bool
	// AreClasses says that they are class names and variants, the ones that fit best first. In
	// a stylesheet, the program for CSS that an editor has suggests something too.
	AreClasses bool
}

// SuggestOptions says what [System.Suggest] goes by.
type SuggestOptions struct {
	Snippets bool // whether the editor knows them
	Most     int  // how many to return at most, 500 if it is 0
	// ReadDir lists a folder, by its name relative to that of the document.
	ReadDir func(name string) []fs.DirEntry
	// Plugins are the packages to suggest for @plugin.
	Plugins []string
}

// Suggest returns the suggestions for a place in a document. ok is false when there are
// none, so that another program can have some.
func (s *System) Suggest(d *Document, offset int, o SuggestOptions) (found Suggestions, ok bool) {
	o.Most = cmp.Or(o.Most, 500)
	if t, ok := d.TypedAt(offset); ok {
		if t.List.Unsure && !s.isKnownList(t.List) {
			return found, false
		}
		found = s.suggestClasses(d, t, o)
		return found, len(found.Items) > 0
	}
	if sheet, ok := d.SheetAt(offset); ok {
		found = s.suggestInSheet(sheet, offset, o)
	}
	return found, len(found.Items) > 0
}

// isKnownList reports whether a text that can be a list of class names is one: two of them
// are Tailwind's, and so are most.
func (s *System) isKnownList(l List) bool {
	known := 0
	for _, w := range l.Words {
		if s.CSS(w.Text) != nil {
			known++
		}
	}
	return known >= 2 && known*2 > len(l.Words)
}

// partsOf splits a class name at the separators outside of brackets.
func partsOf(name, separator string) (parts []string) {
	depth, start := 0, 0
	for i := 0; i < len(name); i++ {
		switch c := name[i]; {
		case c == '\\':
			i++
		case c == '[' || c == '(' || c == '{':
			depth++
		case (c == ']' || c == ')' || c == '}') && depth > 0:
			depth--
		case (c == '"' || c == '\'') && depth > 0:
			if end := strings.IndexByte(name[i+1:], c); end >= 0 {
				i += end + 1
			}
		case depth == 0 && strings.HasPrefix(name[i:], separator):
			parts = append(parts, name[start:i])
			i += len(separator) - 1
			start = i + 1
		}
	}
	return append(parts, name[start:])
}

// splitVariants returns the variants that a class name starts with, and the rest of it. The
// first can be the prefix of Tailwind 4. A part that is no variant is in the rest.
func (s *System) splitVariants(name string) (variants []string, rest string) {
	parts := partsOf(name, s.Separator)
	rest = name
	for _, part := range parts[:len(parts)-1] {
		if !s.isVariant(part) && !(len(variants) == 0 && s.Version == 4 && part+":" == s.Prefix) {
			break
		}
		variants = append(variants, part)
		rest = rest[len(part)+len(s.Separator):]
	}
	return variants, rest
}

// isVariant reports whether a name is that of a variant, such as hover or data-[open].
func (s *System) isVariant(name string) bool {
	is, ok := s.knownVariants[name]
	if !ok && name != "" {
		class := name + s.Separator + "[color:red]"
		if s.Version == 4 {
			class = s.Prefix + class
		}
		is = s.CSS(class) != nil
		if len(s.knownVariants) > 5000 || s.knownVariants == nil {
			s.knownVariants = map[string]bool{}
		}
		s.knownVariants[name] = is
	}
	return is
}

// suggestClasses returns the class names and variants for a word.
func (s *System) suggestClasses(d *Document, t Typed, o SuggestOptions) Suggestions {
	variants, rest := s.splitVariants(t.Text)
	found := Suggestions{Start: t.End - len(rest), End: t.End, After: t.After, AreClasses: true}
	b := begun{variants: variants, start: t.Text[:len(t.Text)-len(rest)], isApplied: t.List.Applied}
	four := s.Version == 4
	before, after := "", "" // what each of Tailwind's names gets
	if name, ok := strings.CutPrefix(rest, "!"); ok {
		rest, b.isImportant = name, true
		found.Start++
	} else if name, ok := strings.CutSuffix(rest, "!"); ok && four {
		rest, b.isImportant, after = name, true, "!"
	}
	if four && s.Prefix != "" {
		if len(variants) == 0 {
			before, b.start = s.Prefix, s.Prefix
		} else if variants[0]+":" != s.Prefix {
			return found // the prefix comes first
		}
	}

	isStart := before != "" && strings.HasPrefix(before, rest)
	add := func(x Suggestion) {
		if (before != "" || after != "") && x.Kind != OwnClass {
			x.Insert = before + cmp.Or(x.Insert, x.Label) + after
			x.Filter = x.Label + after
			if x.Label = before + x.Label; isStart {
				x.Filter = before + x.Filter
			}
		}
		found.Items = append(found.Items, x)
	}
	class := func(name string) Suggestion {
		x := Suggestion{Label: name, Kind: AClass, Class: b.start + name}
		if color, ok := s.colorOf(name); ok {
			x.Kind, x.Color = AColor, color
		}
		return x
	}

	if i := slashIn(rest); i >= 0 {
		name, isVariant := rest[:i], s.isVariant(rest[:i])
		for _, m := range fitting(s.modifiersOf(d, name), strings.ToLower(rest[i+1:])) {
			if isVariant {
				add(Suggestion{Label: name + "/" + m + s.Separator, Kind: AVariant, More: true})
			} else {
				add(class(name + "/" + m))
			}
		}
		if len(found.Items) > 0 {
			return found
		}
	}

	if isStart {
		found.Items = append(found.Items, Suggestion{Label: s.Prefix, Kind: AVariant, More: true})
		rest = ""
	}
	if rest == "" {
		for _, x := range s.firstSuggestions(d, t, &b, class, o) {
			add(x)
		}
		found.IsPart = true
		return found
	}

	matches, isPart := s.match(d, rest, &b, o.Most)
	found.IsPart = isPart
	for _, n := range matches {
		add(s.nameSuggestion(n, class, o))
	}
	return found
}

// firstSuggestions are those for when nothing is written yet: the classes that the document
// has already, and then the most used ones.
func (s *System) firstSuggestions(d *Document, t Typed, b *begun, class func(name string) Suggestion, o SuggestOptions) (items []Suggestion) {
	seen := map[string]bool{}
	for _, w := range t.List.Words {
		seen[strings.TrimPrefix(w.Text, b.start)] = true
	}
	for _, used := range s.usedIn(d) {
		if seen[used.name] || used.isOwn && !b.allowsOwn() {
			continue
		}
		seen[used.name] = true
		if used.isOwn {
			items = append(items, s.ownSuggestion(used.name))
		} else {
			items = append(items, class(used.name))
		}
	}
	names := s.names()
	for _, i := range s.ranking(s.after(b.variants)).order {
		switch n := &names[i]; {
		case len(items) >= o.Most:
			return items
		case !seen[n.Name] && n.Name[0] != '-' && s.allows(b, n):
			items = append(items, s.nameSuggestion(n, class, o))
		}
	}
	return items
}

// nameSuggestion is the one for a name.
func (s *System) nameSuggestion(n *name, class func(name string) Suggestion, o SuggestOptions) Suggestion {
	switch n.kind {
	case AVariant:
		return s.variantSuggestion(*n.variant, o.Snippets)
	case OwnClass:
		return s.ownSuggestion(n.Name)
	}
	return class(n.Name)
}

// ownSuggestion is the one for a class that the project has without Tailwind.
func (s *System) ownSuggestion(name string) Suggestion {
	return Suggestion{Label: name, Kind: OwnClass, Class: name, Detail: filepath.Base(s.own[name])}
}

// usedName is a class name that a document has.
type usedName struct {
	name  string // without variants
	isOwn bool   // of the project, without Tailwind
}

// usedIn returns the class names in a document, the most used first.
func (s *System) usedIn(d *Document) (names []usedName) {
	count := map[usedName]int{}
	for _, l := range d.Lists() {
		for _, w := range l.Words {
			variants, name := s.splitVariants(w.Text)
			u := usedName{strings.Trim(name, "!"), len(variants) == 0 && s.Own(w.Text) != ""}
			if !u.isOwn && (strings.Contains(name, "[") || !s.isClass(u.name) || s.isApart() && len(variants) == 0) {
				continue
			}
			if count[u]++; count[u] == 1 {
				names = append(names, u)
			}
		}
	}
	slices.SortStableFunc(names, func(a, b usedName) int { return count[b] - count[a] })
	return names[:min(len(names), 50)]
}

// variantSuggestion is the one for a variant.
func (s *System) variantSuggestion(v Variant, snippets bool) Suggestion {
	x := Suggestion{Label: v.Written + s.Separator, Kind: AVariant, More: true, Detail: strings.Join(s.Selectors(v), ", ")}
	if v.Arbitrary {
		start := strings.TrimSuffix(v.Written, "[]")
		x.More = false
		if x.Insert = start + "["; snippets {
			x.Insert, x.Snippet = snippetText(start)+"[$1]"+snippetText(s.Separator)+"$0", true
		}
	}
	return x
}

var snippetEscapes = strings.NewReplacer(`\`, `\\`, `$`, `\$`, `}`, `\}`)

func snippetText(s string) string { return snippetEscapes.Replace(s) }

// modifiersOf returns what can follow a name and a slash: the opacity of a color, or the
// name of a group in the document for group-hover.
func (s *System) modifiersOf(d *Document, name string) (modifiers []string) {
	if s.isVariant(name) {
		return namesOfGroups(d, name)
	}
	var ofColor []string
	names := s.names()
	for i := range names {
		n := &names[i]
		if n.kind == AClass && n.Name == name {
			return n.Modifiers
		}
		if ofColor == nil && strings.HasPrefix(n.Name, strings.TrimSuffix(s.Prefix, ":")+"bg-") {
			ofColor = n.Modifiers
		}
	}
	if _, ok := s.colorOf(name); ok { // bg-[#ff0000]
		return ofColor
	}
	return nil
}

// namesOfGroups returns the names of the groups in a document that a variant can be about:
// sidebar for group/sidebar, peer/sidebar or @container/sidebar.
func namesOfGroups(d *Document, variant string) (names []string) {
	marker := "@container"
	switch {
	case strings.HasPrefix(variant, "group-"):
		marker = "group"
	case strings.HasPrefix(variant, "peer-"):
		marker = "peer"
	case !strings.HasPrefix(variant, "@"):
		return nil
	}
	for _, l := range d.Lists() {
		for _, w := range l.Words {
			start, name, ok := strings.Cut(w.Text[strings.LastIndexByte(w.Text, ':')+1:], "/")
			if ok && strings.HasPrefix(start, marker) && name != "" && !strings.Contains(name, cursor) && !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	return names
}

// colorOf returns the color of a class without variants and the prefix of Tailwind 4, or ""
// for transparent and the like. ok is false if it has none.
func (s *System) colorOf(name string) (hex string, ok bool) {
	hex, ok = s.colors[name]
	if ok {
		return hex, hex != "-"
	}
	full := name
	if s.Version == 4 {
		full = s.Prefix + name
	}
	color, ok := s.Color(full)
	switch {
	case !ok:
		hex = "-"
	case color.Keyword == "" && !(color.Color.HasAlpha && color.Color.Alpha == 0):
		hex = color.Color.Hex()
	}
	if s.colors == nil || len(s.colors) > 100_000 {
		s.colors = map[string]string{}
	}
	s.colors[name] = hex
	return hex, ok
}

// isClass reports whether a name is one of those to suggest.
func (s *System) isClass(name string) bool {
	s.names()
	return s.listed[name]
}

// isExcluded reports whether the project excludes a class.
// IsExcluded reports whether the project excludes a class of Tailwind's.
func (s *System) IsExcluded(class string) bool { return s.isExcluded(class) }

func (s *System) isExcluded(class string) bool { return s.excludes != nil && s.excludes(class) }

// Describe returns what an editor shows next to a suggestion for a class: its declarations
// in a line, without those of its variants, and its CSS.
func (s *System) Describe(class string) (detail, css string) {
	rules := s.Rules(s.CSS(class))
	if len(rules) == 0 {
		return "", ""
	}
	variants, name := s.splitVariants(class)
	if s.Version == 4 && s.Prefix != "" && len(variants) > 0 {
		name = s.Prefix + name
	}
	return s.Detail(s.Rules(s.CSS(name))), s.Values.CSS(rules, s.Indent)
}
