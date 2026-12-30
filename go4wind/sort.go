package go4wind

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/edit"
	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind"
)

// This file puts class names in the order that Tailwind recommends, as Tailwind's plugin for
// Prettier does it: names that are not Tailwind's first, then the others as their rules are in
// the stylesheet, and ... last.

// SortOptions are the options of [Sort].
type SortOptions struct {
	// Files are the ones to look at, by default those that Check looks at and all stylesheets
	// of the project with @apply.
	Files []string
	// Wrap is how many characters a line can have, where a tab counts as four. A list in a class
	// attribute or an @apply that makes its line longer is broken into lines, with a new one for
	// each group of names with the same variants. One that is on several lines and fits on one
	// gets there. With 0 the lines stay as they are.
	Wrap int
}

// SortResult is what [Sort] found.
type SortResult struct {
	Version int      // of Tailwind CSS: 3 or 4
	Changes []Change // the lists in another order than Tailwind recommends, by Files, from the top of each
	Kept    []Kept   // the lists that have to stay as they are
	Files   []string // the ones that were looked at

	edits []edit.File
}

// Kept is a list of class names whose order matters, or can matter, so that nobody but you can
// change it.
type Kept struct {
	File   string `json:"file"`
	Line   int    `json:"line"`
	Column int    `json:"column"` // counted in characters, from 1
	Names  string `json:"names"`  // the list
	Why    string `json:"why"`
}

// String returns "file:line:column: message", which editors turn into a link.
func (k Kept) String() string {
	return fmt.Sprintf("%s:%d:%d: %s stays as it is, because %s", k.File, k.Line, k.Column, k.Names, k.Why)
}

// Sort finds the lists of class names in a project that are not in the order that Tailwind
// recommends. It is the one of Tailwind's plugin for Prettier: names that are not Tailwind's
// come first, and the others follow as their rules do in the stylesheet. So hover:p-4 is after
// p-2, which it overrides. A name that is there twice goes.
//
// It looks at class attributes, at texts in Go and JavaScript that are class names, and at
// @apply. It changes no file, that is what [SortResult.Write] does. The page looks the same
// afterwards. A list stays as it is, and is in Kept,
//
//   - when two of its names set the same and a function or component gets it, since these can
//     go by the last one, as tailwind-merge does,
//   - when a selector goes by the start or the end of the list, such as [class^="icon-"],
//   - when something in it is no class name, such as @if($on) from Laravel.
func Sort(o Options, so SortOptions) (res SortResult, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("go4wind: %v", r)
		}
	}()
	s, err := NewSorter(o)
	if err != nil {
		return res, err
	}
	s.Wrap = so.Wrap
	res.Version = s.b.version
	files := so.Files
	if len(files) == 0 {
		if files, err = s.b.toSort(); err != nil {
			return res, err
		}
	}
	var all []unsorted
	seen := map[string]bool{}
	for _, file := range files {
		if real := realSlashPath(file); seen[real] {
			continue // under another name, such as that of a link
		} else {
			seen[real] = true
		}
		text, err := jsmodule.FromDisk(file)
		if err != nil {
			return res, err
		}
		if !isWritten(file, text) {
			continue
		}
		res.Files = append(res.Files, file)
		lists, err := s.unsorted(file, string(text))
		if err != nil {
			return res, err
		}
		if len(lists) > 0 {
			all = append(all, unsorted{file, string(text), lists})
		}
	}
	if err := s.check(all); err != nil {
		return res, err
	}
	for _, f := range all {
		text, changes, kept := f.sorted()
		res.Changes, res.Kept = append(res.Changes, changes...), append(res.Kept, kept...)
		if len(changes) > 0 {
			res.edits = append(res.edits, edit.File{Path: f.name, Old: f.src, New: text})
		}
	}
	return res, nil
}

// isWritten reports whether a person writes a file, and not a program.
func isWritten(file string, text []byte) bool {
	return utf8.Valid(text) && (filekind.IsStylesheet(file) || !filekind.Skip(file, text))
}

// Write changes the files.
func (r SortResult) Write() error { return edit.Write(r.edits) }

// toSort returns the files of the project that have class names, and its stylesheets with
// @apply.
func (b *Builder) toSort() ([]string, error) {
	var err error
	if b.found, err = search(b.find); err != nil {
		return nil, err
	}
	files := slices.DeleteFunc(b.ownFiles(b.found.files), func(file string) bool {
		return filekind.IsDocument(file) && (b.version == 4 || b.all)
	})
	err = b.o.walk(func(file string, copied bool) {
		if copied || !filekind.IsStylesheet(file) {
			return
		}
		if css, err := jsmodule.FromDisk(file); err == nil && strings.Contains(string(css), "@apply") {
			files = append(files, file)
		}
	})
	return files, err
}

// A Sorter puts class names in the order that Tailwind recommends. Several goroutines can use
// it at once.
type Sorter struct {
	// Wrap is for [Sorter.Text], as in [SortOptions].
	Wrap int

	mu      sync.Mutex
	b       *Builder
	order   func(names []string) ([]int, error)
	build   func(names []string) (css string, err error)
	project func() ([]orderSelector, error) // the selectors of the project that go by the order
}

// NewSorter returns a [Sorter] for the config and the stylesheet that o has. Without them it
// is for those of the project in o.Dir, as with [Check]. For Tailwind 3 it goes by the config
// alone: the classes of a stylesheet are not Tailwind's.
func NewSorter(o Options) (s *Sorter, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("go4wind: %v", r)
		}
	}()
	if err := o.check(); err != nil {
		return nil, err
	}
	b := NewBuilder(o)
	if err := b.loadVersion(); err != nil {
		return nil, err
	}
	if !o.hasInput() && o.Version != 3 && !o.isForTailwind3() {
		if o.Input, err = b.o.findInput(b.version); err != nil {
			return nil, err
		}
		b = NewBuilder(o)
		if err := b.loadVersion(); err != nil {
			return nil, err
		}
	}
	if b.version == 4 {
		if o.Content != nil {
			return nil, errors.New("go4wind: Tailwind 4 has no content globs, so name the files in place of them")
		}
		b.input = deps{}
		if err := b.compile(); err != nil {
			return nil, err
		}
		return b.sorter(), nil
	}
	if err := b.loadInput(); err != nil {
		return nil, err
	}
	if _, err := b.loadConfig(); err != nil {
		return nil, err
	}
	return b.sorter(), nil
}

// sorter returns the [Sorter] for a Builder that has loaded its stylesheet and its config.
func (b *Builder) sorter() *Sorter {
	s := &Sorter{b: b}
	s.project = sync.OnceValues(s.selectors)
	if b.version == 4 {
		s.order, s.build = b.compiled().ClassOrder, b.compiled().Build
		return s
	}
	s.order = b.shared().Context().ClassOrder
	s.build = func(names []string) (string, error) {
		if b.css != "" {
			opts := b.o.engineOptions()
			opts.Autoprefixer = false
			if css, err := b.shared().Sheet(b.css, opts).Build(names); err == nil {
				return css, nil
			}
		}
		return b.shared().Sheet("@tailwind components; @tailwind utilities;", tailwind.Options{}).Build(names)
	}
	return s
}

// List returns a list of class names, such as the value of a class attribute, in order, with
// one space between two of them. A list with code in it, such as {{, stays as it is.
func (s *Sorter) List(classes string) string {
	names := strings.FieldsFunc(classes, isSpaceRune)
	if strings.Contains(classes, "{{") || slices.ContainsFunc(names, isPiece) {
		return classes
	}
	return strings.Join(s.Names(names), " ")
}

// Names returns class names in order. A name of Tailwind's that is there twice goes.
func (s *Sorter) Names(names []string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	order, err := s.order(names)
	if err != nil {
		return names
	}
	sorted, _ := inOrder(names, order)
	return sorted
}

// Text returns the text of a file with its class names in order. The name of the file says how
// to read it. It is for editors that sort when they save a file. As with [Sort], a file that a
// program wrote stays as it is, and so do the lists whose order matters.
func (s *Sorter) Text(name, text string) (string, error) {
	if !isWritten(name, []byte(text)) {
		return text, nil
	}
	lists, err := s.lists(name, text)
	if err != nil || len(lists) == 0 {
		return text, err
	}
	text, _, _ = unsorted{name, text, lists}.sorted()
	return text, nil
}

// lists returns the lists in a text that are not in order, but for those that have to stay as
// they are.
func (s *Sorter) lists(name, text string) ([]sorting, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	lists, err := s.unsorted(name, text)
	if err != nil {
		return nil, err
	}
	if err := s.check([]unsorted{{name, text, lists}}); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(lists, func(l sorting) bool { return l.why != "" }), nil
}

// isSpaceRune reports whether r separates two class names. In a browser only these do. Others are
// a part of a name, such as the no-break space in content-['\u00a0'].
func isSpaceRune(r rune) bool { return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' }

// isLast reports whether a name stands for more of them.
func isLast(name string) bool { return name == "..." || name == "…" }

// inOrder returns the names in their order, those with the place -1 first, and ... last. Names
// with a place are only there once: gone has where the others would be.
func inOrder(names []string, order []int) (sorted []string, gone []int) {
	at := make([]int, len(names))
	for i := range at {
		at[i] = i
	}
	slices.SortStableFunc(at, func(a, b int) int {
		if last := isLast(names[a]); last != isLast(names[b]) {
			if last {
				return 1
			}
			return -1
		}
		return order[a] - order[b]
	})
	last := -1
	for i, n := range at {
		if order[n] >= 0 && order[n] == last {
			gone = append(gone, i)
			continue
		}
		last = order[n]
		sorted = append(sorted, names[n])
	}
	return sorted, gone
}

// ---- in files ----

// unsorted is a file with lists of class names that are not in order.
type unsorted struct {
	name, src string
	lists     []sorting
}

// sorting is one of these lists.
type sorting struct {
	start, end int
	first      int // where the first name is
	names      []string
	sorted     []string
	text       string // for what is between start and end
	value      int    // where the value of the attribute starts
	isMerged   bool   // a function or component gets the list
	isApplied  bool   // it is in an @apply
	hasRules   map[string]bool
	why        string // it has to stay as it is

	// These are for Wrap.
	onlyLines bool // no name is Tailwind's, so it is not for sorting
	lines     int  // that the list takes, or 0
	space     newSpace
	old, now  string // the names with what is between them
	ordered   string // the text when only the order changes
}

// newSpace is what comes in place of the space before an attribute.
type newSpace struct {
	start, end int
	text       string
}

// isNew reports whether something changes.
func (l *sorting) isNew(src string) bool { return l.text != src[l.start:l.end] || l.space.end > 0 }

// check finds the lists that have to stay as they are.
func (s *Sorter) check(files []unsorted) error {
	if len(files) == 0 {
		return nil
	}
	project, err := s.project()
	if err != nil {
		return err
	}
	var merged, applied []*sorting
	for _, f := range files {
		selectors := project
		if !filekind.IsStylesheet(f.name) {
			selectors = append(slices.Clone(selectors), goByOrder(orderSelectors(f.src))...)
		}
		for i := range f.lists {
			l := &f.lists[i]
			if l.why != "" {
				continue
			}
			isSorted := slices.Equal(l.names, l.sorted) // only its lines change
			if l.isApplied {
				if !isSorted {
					applied = append(applied, l)
				}
			} else if i := l.dependsOn(selectors, f.src); i >= 0 {
				if l.lines > 0 && l.ordered != f.src[l.start:l.end] { // it can be in order, but not on lines
					l.text, l.lines, l.space = l.ordered, 0, newSpace{}
					i = l.dependsOn(selectors, f.src)
				}
				if i >= 0 {
					l.why = "of the selector " + selectors[i].text
				}
			} else if l.isMerged && !isSorted {
				merged = append(merged, l)
			}
		}
	}
	s.checkApplied(applied)
	return s.checkMerged(merged)
}

// dependsOn returns which of the selectors finds the element before the change and not
// afterwards, or the other way round, or -1.
func (l *sorting) dependsOn(selectors []orderSelector, src string) int {
	return slices.IndexFunc(selectors, func(s orderSelector) bool { return s.depends(l.names, src[l.start:l.end], l.text) })
}

// sorted returns the text of the file with its lists in order.
func (f unsorted) sorted() (text string, changes []Change, kept []Kept) {
	var b strings.Builder
	end := 0
	for _, l := range f.lists {
		line, column := position(f.src, l.first)
		old, now := l.old, l.now
		if old == "" {
			old, now = strings.Join(l.names, " "), strings.Join(l.sorted, " ")
		}
		if l.why != "" {
			kept = append(kept, Kept{File: display(f.name), Line: line, Column: column, Names: old, Why: l.why})
			continue
		}
		c := Change{File: display(f.name), Line: line, Column: column, Old: old, New: now}
		if l.lines > 1 || l.lines == 1 && strings.Contains(f.src[l.start:l.end], "\n") {
			c.Lines = l.lines
		}
		changes = append(changes, c)
		if l.space.end > 0 {
			b.WriteString(f.src[end:l.space.start])
			b.WriteString(l.space.text)
			end = l.space.end
		}
		b.WriteString(f.src[end:l.start])
		b.WriteString(l.text)
		end = l.end
	}
	b.WriteString(f.src[end:])
	return b.String(), changes, kept
}

// unsorted returns the lists in a file that are not in order.
func (s *Sorter) unsorted(name, src string) (all []sorting, err error) {
	type run struct {
		words   []classfind.Word
		piece   string // of some code, in the same list
		kind    classfind.Kind
		value   int
		applied bool
	}
	var runs []run
	var w *wrapper
	if s.Wrap > 0 {
		w = s.wrapper(name, src)
	}
	if !filekind.IsStylesheet(name) {
		for _, l := range classfind.Find(name, src) {
			if l.Kind == classfind.Loose {
				continue
			}
			split, piece := sameRuns(src, l.Words)
			for _, words := range split {
				runs = append(runs, run{words: words, piece: piece, kind: l.Kind, value: l.Value})
			}
			if w != nil && piece == "" { // an attribute with a piece of code stays on its lines
				for _, word := range l.Words {
					w.names[word.Pos] = true
				}
			}
		}
	}
	for _, words := range classfind.Applied(name, src) {
		split, piece := sameRuns(src, words)
		for _, words := range split {
			runs = append(runs, run{words: words, piece: piece, applied: true})
		}
	}
	slices.SortStableFunc(runs, func(a, b run) int { return a.words[0].Pos - b.words[0].Pos })
	var kept []sorting
	end := 0
	for _, r := range runs {
		first, last := r.words[0], r.words[len(r.words)-1]
		l := sorting{start: first.Pos, end: last.Pos + len(last.Text), first: first.Pos}
		if l.start < end {
			continue // it is in a list that was read before
		}
		for _, w := range r.words {
			l.names = append(l.names, w.Text)
		}
		order, err := s.order(l.names)
		if err != nil {
			return nil, err
		}
		if !r.applied && !isForSorting(r.kind, l.names, order) {
			if l.onlyLines = w != nil && r.kind == classfind.Attr; !l.onlyLines {
				continue
			}
		}
		end = l.end
		if r.piece != "" {
			l.why = strconv.Quote(r.piece) + " is no class name"
			if !slices.IsSorted(slices.DeleteFunc(order, func(place int) bool { return place < 0 })) {
				kept = append(kept, l)
			}
			continue
		}
		l.sorted, l.text = sortedText(src, r.words, order)
		if l.isApplied = r.applied; l.isApplied {
			l.hasRules = map[string]bool{}
			for i, name := range l.names {
				l.hasRules[name] = order[i] >= firstWithRules
			}
		} else {
			if r.kind == classfind.Attr {
				l.trim(src)
				l.value = r.value
			}
			l.isMerged = isMergedAt(src, l.start)
		}
		all = append(all, l)
	}
	if w != nil {
		all = w.wrap(all)
	}
	all = append(slices.DeleteFunc(all, func(l sorting) bool { return !l.isNew(src) }), kept...)
	slices.SortStableFunc(all, func(a, b sorting) int { return a.start - b.start })
	return all, nil
}

// isForSorting reports whether words are class names. In an attribute they are. Anything else
// can be a text, and has to have names that can only be Tailwind's.
func isForSorting(kind classfind.Kind, names []string, order []int) bool {
	known, utilities := 0, 0
	for i, name := range names {
		if order[i] < 0 {
			continue
		}
		known++
		if strings.ContainsAny(name, "-:/[") {
			utilities++
		}
	}
	switch kind {
	case classfind.Attr:
		return known > 0
	case classfind.Code:
		return (utilities > 0 || known == len(names)) && !slices.ContainsFunc(names, isProse)
	}
	return utilities > 0 && known == len(names)
}

// isProse reports whether a word in a list says that it is no list of class names, as in
// "text-sm / text-xs".
func isProse(name string) bool {
	return proseRe.MatchString(name) || !isLast(name) && !strings.ContainsFunc(name, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) })
}

// sortedText returns words of a file in order, and with the space between them. Where a line
// ends, it still does. Any other space is one character.
func sortedText(src string, words []classfind.Word, order []int) (sorted []string, text string) {
	var names, spaces []string
	for i, w := range words {
		names = append(names, w.Text)
		if i > 0 {
			before := words[i-1]
			space := src[before.Pos+len(before.Text) : w.Pos]
			if !strings.Contains(space, "\n") {
				space = " "
			}
			spaces = append(spaces, space)
		}
	}
	sorted, gone := inOrder(names, order)
	for _, i := range slices.Backward(gone) {
		if i > 0 {
			spaces = slices.Delete(spaces, i-1, i)
		}
	}
	var b strings.Builder
	for i, name := range sorted {
		if i > 0 {
			b.WriteString(spaces[i-1])
		}
		b.WriteString(name)
	}
	return sorted, b.String()
}

var (
	openedRe = lazyregexp.New(`=(["'])[ \t]*$`)
	closedRe = lazyregexp.New(`^[ \t]*(["'])(?:[/>\s]*$|/?>|\s+[^\s+.,;)&|?])`)
)

// trim takes the space at the start and the end of an attribute's value, if the list is all
// that it has.
func (l *sorting) trim(src string) {
	const most = 100
	before, after := src[max(0, l.start-most):l.start], src[l.end:min(len(src), l.end+most)]
	opened, closed := openedRe.FindStringSubmatchIndex(before), closedRe.FindStringSubmatchIndex(after)
	if opened != nil && closed != nil && before[opened[2]] == after[closed[2]] {
		l.start -= len(before) - opened[3]
		l.end += closed[2]
	}
}

// isMergedAt reports whether a function or component gets the class names at pos, and not only
// an element of HTML.
func isMergedAt(src string, pos int) bool {
	_, tag, _ := tagAt(src, pos)
	if tag == "" {
		return !isAttributeAt(src, pos)
	}
	return strings.ContainsAny(tag, "-.:") || group{value: pos}.isMerged(src, pos)
}

var (
	classNameRe  = lazyregexp.New("\\.className\\s*\\+?=\\s*[\"'`]\\s*$")
	calledRe     = lazyregexp.New(`\w+$`)
	gomponentsRe = lazyregexp.New(`"(?:maragu\.dev|github\.com/maragudk)/gomponents[/"]`)
)

// isAttributeAt reports whether code gives the class names at pos to an element as they are:
// el.className = "…", el.setAttribute("class", "…"), or Class("…") of gomponents.
func isAttributeAt(src string, pos int) bool {
	before := src[max(0, pos-maxTag):pos]
	if classNameRe.MatchString(before) {
		return true
	}
	depth := 0
	for i := len(before) - 1; i >= 0; i-- {
		switch before[i] {
		case ')':
			depth++
		case '(':
			if depth--; depth < 0 {
				name := calledRe.FindString(before[:i])
				return name == "setAttribute" || name == "Class" && gomponentsRe.MatchString(src)
			}
		}
	}
	return false
}

// orderSelector is a selector that goes by where a name is in the attribute class, such as
// [class^="icon-"].
type orderSelector struct {
	text  string
	class string // that the element has too, as in .btn:not([class$="wide"])
	all   []attrTest
}

// attrTest is one of its conditions. With isNot it is in a :not().
type attrTest struct {
	operator, text string
	isNot          bool
}

func (t attrTest) finds(value string) bool {
	switch t.operator {
	case "^=":
		return strings.HasPrefix(value, t.text)
	case "$=":
		return strings.HasSuffix(value, t.text)
	case "*=":
		return strings.Contains(value, t.text)
	case "|=":
		return value == t.text || strings.HasPrefix(value, t.text+"-")
	}
	return value == t.text
}

func (s orderSelector) finds(value string) bool {
	return !slices.ContainsFunc(s.all, func(t attrTest) bool { return t.finds(value) == t.isNot })
}

// depends reports whether the selector finds an element with one list in the attribute, and
// not with the other.
func (s orderSelector) depends(names []string, old, now string) bool {
	return s.finds(old) != s.finds(now) && (s.class == "" || slices.Contains(names, s.class))
}

var (
	attrTestRe = lazyregexp.New(`\[\s*class\s*([*^$|]?=)\s*(?:\\?"([^"\n]*?)\\?"|\\?'([^'\n]*?)\\?'|([^\s"'\]]+))\s*[iIsS]?\s*\]`)
	withClass  = lazyregexp.New(`^[\w-]*\.([\w-]+)`)
)

// orderSelectors returns the selectors in a text that go by the attribute class.
func orderSelectors(text string) (all []orderSelector) {
	const between = " \t\r\n\f,{}>+~\"'`;" // two elements
	start, end := 0, 0                     // of the last one
	for _, m := range attrTestRe.FindAllStringSubmatchIndex(text, -1) {
		t := attrTest{operator: text[m[2]:m[3]]}
		for _, i := range []int{4, 6, 8} {
			if m[i] >= 0 {
				t.text = text[m[i]:m[i+1]]
			}
		}
		before := text[end:m[0]]
		cut := strings.LastIndexAny(before, between)
		before = before[cut+1:]
		t.isNot = strings.HasSuffix(before, "not(") || strings.HasSuffix(before, "not-[")
		if open := strings.LastIndexByte(before, '['); open >= 0 && !strings.Contains(before[open:], "]") { // in a variant, where _ is a space
			before = before[open+1:]
			before = before[strings.LastIndexByte(before, '_')+1:]
		}
		if last := len(all) - 1; cut < 0 && last >= 0 { // for the same element
			all[last].all, all[last].text = append(all[last].all, t), text[start:m[1]]
		} else {
			start = m[0]
			s := orderSelector{text: text[start:m[1]], all: []attrTest{t}}
			if class := withClass.FindStringSubmatch(before); class != nil {
				s.class = class[1]
			}
			all = append(all, s)
		}
		end = m[1]
	}
	return all
}

// goByOrder returns those of the selectors that find another element when the names in its
// attribute change places. A pair such as [class^="icon-"], [class*=" icon-"] doesn't: it finds
// a name that starts so wherever it is. In a variant a space is written as _, as in
// [&_[class*='_icon-']]:p-4.
func goByOrder(selectors []orderSelector) (all []orderSelector) {
	isInside := func(t, first attrTest) bool {
		return t.operator == "*=" && first.operator == "^=" && t.isNot == first.isNot && (t.text == " "+first.text || t.text == "_"+first.text)
	}
	var alone []attrTest // those that are all of a selector
	for _, s := range selectors {
		if len(s.all) == 1 && !s.all[0].isNot {
			alone = append(alone, s.all[0])
		}
	}
	for _, s := range selectors {
		others := s.all
		if len(s.all) == 1 && !s.all[0].isNot {
			others = alone
		}
		s.all = slices.DeleteFunc(slices.Clone(s.all), func(t attrTest) bool {
			return slices.ContainsFunc(others, func(o attrTest) bool { return isInside(t, o) || isInside(o, t) })
		})
		for i, t := range s.all {
			if t.operator == "*=" && strings.Contains(t.text, "_") {
				s.all[i].text = strings.ReplaceAll(t.text, "_", " ")
			}
		}
		if slices.ContainsFunc(s.all, func(t attrTest) bool {
			return !strings.Contains(t.text, "${") && !strings.Contains(t.text, "{{") && t.text != "" &&
				(t.operator != "*=" || strings.ContainsFunc(t.text, isSpaceRune))
		}) {
			all = append(all, s)
		}
	}
	return all
}

// selectors returns those in the project's stylesheets, templates and scripts that go by the
// order of class names.
func (s *Sorter) selectors() ([]orderSelector, error) {
	seen := map[string]bool{}
	var all []orderSelector
	add := func(text string) {
		if !strings.Contains(text, "[class") {
			return
		}
		for _, p := range orderSelectors(text) {
			if key := fmt.Sprint(p); !seen[key] {
				seen[key] = true
				all = append(all, p)
			}
		}
	}
	add(s.b.css)
	for _, file := range slices.Sorted(maps.Keys(s.b.input)) {
		if text, err := jsmodule.FromDisk(file); err == nil {
			add(string(text))
		}
	}
	err := s.b.o.walk(func(file string, _ bool) {
		if filekind.IsStylesheet(file) || filekind.IsCode(file) {
			if text, err := jsmodule.FromDisk(filepath.Clean(file)); err == nil {
				add(string(text))
			}
		}
	})
	return goByOrder(all), err
}
