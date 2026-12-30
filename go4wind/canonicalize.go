package go4wind

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/gav4you/go4wind/internal/classcheck"
	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/edit"
	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/jsmodule"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind4"
)

// This file writes the class names of a project in their shortest form.
// tailwind4/canonicalize_candidates.go says what that is.

// CanonicalizeOptions are the options of [Canonicalize].
type CanonicalizeOptions struct {
	// Files are the ones to look at, by default those that Check looks at.
	Files []string
	// Rem is how many pixels a rem has on the pages, usually 16. With it `mt-[16px]` can be
	// `mt-4`.
	Rem float64
}

// CanonicalizeResult is what [Canonicalize] found.
type CanonicalizeResult struct {
	Changes []Change // in the order of Files, from the top of each
	Files   []string // the ones that were looked at

	edits []edit.File
}

// Change is class names next to each other that have a shorter form.
type Change struct {
	File   string `json:"file"`
	Line   int    `json:"line"`
	Column int    `json:"column"`          // counted in characters, from 1
	Old    string `json:"old"`             // only those that go, with spaces between them
	New    string `json:"new"`             // what comes in their place
	Lines  int    `json:"lines,omitempty"` // that the list goes over now, or 0 where it stays on its line, for [Sort] with Wrap
}

// String returns "file:line:column: message", which editors turn into a link.
func (c Change) String() string {
	if c.New == "" {
		return fmt.Sprintf("%s:%d:%d: %s is not needed", c.File, c.Line, c.Column, c.Old)
	}
	return fmt.Sprintf("%s:%d:%d: %s can be %s", c.File, c.Line, c.Column, c.Old, c.New)
}

// Canonicalize finds the class names of a project that have a shorter or more modern form,
// such as mt-2 mb-2 for my-2 and flex-shrink-0 for shrink-0. It is for Tailwind 4. An
// element looks the same with the new ones, and the stylesheet has fewer rules.
//
// It changes no file, that is what [CanonicalizeResult.Write] does. These stay as they are:
//
//   - A class that a stylesheet of the project has a rule for, or that a script looks up.
//   - What a selector such as [class*="size-"] goes by, so w-4 h-4 is not size-4 then.
//   - Class names that could look different together with others on the same element. Where
//     some of these are only known at run time, no two classes are put together.
//   - A list with code in it that isn't known, such as @if($on) from Laravel.
func Canonicalize(o Options, co CanonicalizeOptions) (res CanonicalizeResult, err error) {
	defer caught(&err)
	b, err := o.tailwind4()
	if err != nil {
		return res, err
	}
	files := co.Files
	if len(files) == 0 {
		b.found, err = search(b.find)
		if err != nil {
			return res, err
		}
		files = slices.DeleteFunc(b.ownFiles(b.found.files), filekind.IsDocument)
	}
	s, err := b.newShortener(co, files)
	if err != nil {
		return res, err
	}
	for _, file := range files {
		text, err := jsmodule.FromDisk(file)
		if err != nil {
			return res, err
		}
		if filekind.Skip(file, text) || !utf8.Valid(text) {
			continue
		}
		res.Files = append(res.Files, file)
		changes, short := s.file(file, string(text))
		if len(changes) > 0 {
			res.Changes = append(res.Changes, changes...)
			res.edits = append(res.edits, edit.File{Path: file, Old: string(text), New: short})
		}
	}
	return res, nil
}

// Write changes the files. Before that it makes sure that git can bring all of them back
// as they are now. If it can't, nothing is changed, and the error names the files. With
// force they are changed all the same.
func (r CanonicalizeResult) Write(force bool) error { return write(r.edits, force) }

// write is Write for any files.
func write(files []edit.File, force bool) error {
	if !force {
		if lost := edit.Lost(files); len(lost) > 0 {
			var names []string
			for _, f := range files {
				if why := lost[f.Path]; why != "" {
					names = append(names, display(f.Path)+": "+why)
				}
			}
			return &UnsafeError{names}
		}
	}
	return edit.Write(files)
}

// UnsafeError says which files git could not bring back if they were changed. Nothing was
// changed then.
type UnsafeError struct {
	Files []string // each with the reason
}

func (e *UnsafeError) Error() string {
	const most = 10
	files, more := e.Files, ""
	if n := len(files) - most; n > 0 {
		files, more = files[:most], fmt.Sprintf("\n  and %d more", n)
	}
	return "go4wind: nothing was changed, because git could not bring these files back as they are now:\n  " + strings.Join(files, "\n  ") + more
}

// NewCanonicalizer returns what writes class names in their shortest form, for the
// stylesheet that o has. It is for Tailwind 4. Without a stylesheet it is the one of the
// project that loads Tailwind, as with [Check].
func NewCanonicalizer(o Options, co tailwind4.CanonicalizeOptions) (*tailwind4.Canonicalizer, error) {
	b, err := o.tailwind4()
	if err != nil {
		return nil, err
	}
	return b.compiled().Canonicalizer(co), nil
}

// tailwind4 returns a builder with the stylesheet of a project with Tailwind 4.
func (o Options) tailwind4() (*Builder, error) {
	if err := o.check(); err != nil {
		return nil, err
	}
	b := NewBuilder(o)
	if err := b.loadVersion(); err != nil {
		return nil, err
	}
	if !o.hasInput() && !o.isForTailwind3() && o.Version != 3 {
		var err error
		if o.Input, err = b.o.findInput(b.version); err != nil {
			return nil, err
		}
		b = NewBuilder(o)
		if err := b.loadVersion(); err != nil {
			return nil, err
		}
	}
	if b.version != 4 {
		return nil, fmt.Errorf("go4wind: this is only for Tailwind 4, and the project has version %d, because %s", b.version, cmp.Or(b.res.VersionReason, "the options say so"))
	}
	if o.Content != nil {
		return nil, errors.New("go4wind: Tailwind 4 has no content globs, so name the files in place of them")
	}
	b.input = deps{}
	if err := b.compile(); err != nil {
		return nil, err
	}
	return b, nil
}

// shortener shortens the class names in files.
type shortener struct {
	*tailwind4.Canonicalizer
	own      *ownClasses
	tailwind *classcheck.Checker
	looks    []*lookup
	defined  []*regexp.Regexp // what matches the names that the project has a @utility for
}

// lookup is a selector that goes by a part of the class attribute, such as [class*="size-"].
type lookup struct{ operator, text string }

var lookupRe = lazyregexp.New(`\[\s*class\s*([*^$~|]?=)\s*\\?["']?([^\s"'\\\]]+)`)

func (b *Builder) newShortener(co CanonicalizeOptions, files []string) (*shortener, error) {
	c := b.compiled()
	s := &shortener{Canonicalizer: c.Canonicalizer(tailwind4.CanonicalizeOptions{Rem: co.Rem, Collapse: true, LogicalToPhysical: true})}

	prefix := c.Prefix()
	if prefix != "" {
		prefix += ":"
	}
	var sheets []string
	for file := range b.input {
		if file == b.o.Input || filekind.IsStylesheet(file) {
			sheets = append(sheets, file)
		}
	}
	slices.Sort(sheets)
	s.own = &ownClasses{names: map[string]bool{}, prefix: prefix, skipsBuilt: true}
	s.tailwind = classcheck.Tailwind4(c, s.own.has)
	s.own.tailwind = s.tailwind
	if err := s.own.find(b.o, CheckOptions{Files: files}, sheets); err != nil {
		return nil, err
	}

	seen := map[lookup]bool{}
	for _, file := range append(sheets, files...) {
		text, err := jsmodule.FromDisk(file)
		if err != nil {
			return nil, err
		}
		for _, m := range lookupRe.FindAllStringSubmatch(string(text), -1) {
			if l := (lookup{m[1], m[2]}); !seen[l] {
				seen[l] = true
				s.looks = append(s.looks, &l)
			}
		}
		if filekind.IsStylesheet(file) {
			s.defined = append(s.defined, definedIn(string(text))...)
		}
	}
	return s, nil
}

// isDefined reports whether a class comes from a @utility of the project, also with variants.
func (s *shortener) isDefined(class string) bool { return isOneOf(s.defined, class) }

func (l *lookup) finds(class string) bool {
	switch l.operator {
	case "*=":
		return strings.Contains(class, l.text)
	case "$=":
		return strings.HasSuffix(class, l.text)
	case "^=", "|=":
		return strings.HasPrefix(class, l.text)
	}
	return class == l.text
}

// file returns the text of a file with shorter class names, and what differs.
func (s *shortener) file(name, src string) (changes []Change, short string) {
	lists := classfind.Find(name, src)
	others := map[int][]string{} // the classes of an element, by where the value starts
	for _, l := range lists {
		if l.Value != 0 {
			for _, w := range l.Words {
				others[l.Value] = append(others[l.Value], w.Text)
			}
		}
	}
	var b strings.Builder
	end := 0
	for _, l := range lists {
		if l.Kind == classfind.Loose || l.Kind == classfind.Text && !s.isList(l.Words) {
			continue
		}
		runs, piece := sameRuns(src, l.Words)
		if piece != "" {
			continue
		}
		for _, run := range runs {
			start, stop := run[0].Pos, run[len(run)-1].Pos+len(run[len(run)-1].Text)
			if start < end {
				continue // it is in a list that was read before
			}
			text, old, now := s.run(src, l.Kind, run, others[l.Value])
			if len(old) == 0 {
				continue
			}
			line, column := position(src, start)
			changes = append(changes, Change{File: display(name), Line: line, Column: column, Old: strings.Join(old, " "), New: strings.Join(now, " ")})
			b.WriteString(src[end:start])
			b.WriteString(text)
			end = stop
		}
	}
	b.WriteString(src[end:])
	return changes, b.String()
}

// isList reports whether the words of a text are plainly class names of Tailwind's.
func (s *shortener) isList(words []classfind.Word) bool {
	dash := false
	for _, w := range words {
		if !s.tailwind.Has(w.Text) {
			return false
		}
		dash = dash || strings.ContainsAny(w.Text, "-:")
	}
	return dash && len(words) > 1
}

// sameRuns splits a list where there is something else than space between two words, or where
// one is there under another condition. piece is the first word that is no class name but a
// piece of some code, if there is one. Then no word may move, because it isn't known what
// belongs to the code.
func sameRuns(src string, words []classfind.Word) (all [][]classfind.Word, piece string) {
	var run []classfind.Word
	end := 0
	for _, w := range words {
		if piece == "" && isPiece(w.Text) {
			piece = w.Text
		}
		if !strings.HasPrefix(src[w.Pos:], w.Text) { // with escapes, it is written in another way
			continue
		}
		if len(run) > 0 && (w.Pos < end || w.When != run[0].When || strings.TrimSpace(src[end:w.Pos]) != "") {
			all = append(all, run)
			run = nil
		}
		run = append(run, w)
		end = w.Pos + len(w.Text)
	}
	if len(run) > 0 {
		all = append(all, run)
	}
	return all, piece
}

// isPiece reports whether a word in a list is no class name but a piece of code, or of something
// else with spaces in it: @if($on, ==, "a", @endif, }, or h-[calc(100vh in h-[calc(100vh - 1rem)].
// It can also be the start of a name, such as text- in ('flex text-') . $color.
func isPiece(word string) bool {
	if isLast(word) {
		return false
	}
	if strings.HasSuffix(word, "-") {
		return true
	}
	depth, hasColon, hasLetter := 0, false, false
	for i := 0; i < len(word); i++ {
		switch c := word[i]; c {
		case '\\':
			i++
		case '[', '(':
			depth++
		case ']', ')':
			if depth--; depth < 0 {
				return true
			}
		case '"', '\'', '`':
			n := strings.IndexByte(word[i+1:], c)
			if depth == 0 || n < 0 {
				return true
			}
			i += n + 1
		case '{', '}', '<', '>':
			if depth == 0 {
				return true
			}
		case ':':
			hasColon = hasColon || depth == 0
		default:
			hasLetter = hasLetter || c >= 0x80 || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
		}
	}
	return depth > 0 || !hasLetter || word[0] == '@' && !hasColon && !strings.HasPrefix(word, "@container")
}

var (
	beforeRe = lazyregexp.New(`(?:=|\{)\s*["']\s*$`)
	afterRe  = lazyregexp.New(`^\s*["']`)
)

// isWhole reports whether a run is all of an attribute's value, so that the element has no
// other classes.
func isWhole(src string, start, end int) bool {
	before := beforeRe.FindString(src[max(0, start-200):start])
	after := afterRe.FindString(src[end:min(len(src), end+200)])
	if before == "" || after == "" {
		return false
	}
	quote := after[len(after)-1:]
	if !strings.HasSuffix(strings.TrimSpace(before), quote) {
		return false
	}
	rest := strings.TrimLeft(src[end+len(after):], " \t\r\n")
	return before[0] == '=' || strings.HasPrefix(rest, "}")
}

// run shortens class names next to each other. It returns the new text, and which names
// went and came. others are all that the element has.
func (s *shortener) run(src string, kind classfind.Kind, words []classfind.Word, others []string) (text string, old, now []string) {
	var names []string // those that can change
	keeps := map[string]bool{}
	for _, w := range words {
		if s.own.has(w.Text) {
			keeps[w.Text] = true
		} else {
			names = append(names, w.Text)
		}
	}
	start, end := words[0].Pos, words[len(words)-1].Pos+len(words[len(words)-1].Text)
	var short []string
	if kind == classfind.Attr && isWhole(src, start, end) {
		short = s.Classes(names)
	}
	if short == nil || !s.isSafe(src[start:end], names, short, keeps, others) {
		// Only one by one
		var some []string
		for _, name := range names {
			if one := s.Canonical(name); one != name && s.isSafe(src[start:end], names, replaced(names, name, one), keeps, others) {
				name = one
			}
			if !slices.Contains(some, name) {
				some = append(some, name)
			}
		}
		if !s.isSafe(src[start:end], names, some, keeps, others) {
			return "", nil, nil
		}
		short = some
	}

	// Each name goes where the one was that it replaces
	places := make([]string, len(words))
	left := slices.Clone(short)
	take := func(name string) bool {
		i := slices.Index(left, name)
		if i >= 0 {
			left = slices.Delete(left, i, i+1)
		}
		return i >= 0
	}
	for i, w := range words {
		if keeps[w.Text] || take(w.Text) {
			places[i] = w.Text
		}
	}
	for i, w := range words {
		if one := s.Canonical(w.Text); places[i] == "" && take(one) {
			places[i] = one
		}
	}
	for _, name := range left { // it is in the place of several
		variants := name[:strings.LastIndexByte(name, ':')+1]
		free := -1
		for i, w := range words {
			if places[i] == "" && (free < 0 || strings.HasPrefix(w.Text, variants) && !strings.HasPrefix(words[free].Text, variants)) {
				free = i
			}
		}
		if free < 0 {
			return "", nil, nil // it can't be
		}
		places[free] = name
	}
	var b strings.Builder
	for i, w := range words {
		if places[i] != w.Text {
			old = append(old, w.Text)
			if places[i] != "" {
				now = append(now, places[i])
			}
		}
		if places[i] == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteString(src[words[i-1].Pos+len(words[i-1].Text) : w.Pos])
		}
		b.WriteString(places[i])
	}
	return b.String(), old, now
}

func replaced(names []string, old, now string) []string {
	names = slices.Clone(names)
	for i, name := range names {
		if name == old {
			names[i] = now
		}
	}
	return names
}

// isSafe reports whether class names can take the place of others in a file.
func (s *shortener) isSafe(text string, old, now []string, keeps map[string]bool, others []string) bool {
	for _, name := range now {
		if slices.Contains(old, name) {
			continue
		}
		if s.own.has(name) {
			return false
		}
		// A character that the text doesn't have may need an escape there
		if strings.ContainsFunc(name, func(r rune) bool {
			return strings.ContainsRune("\"'`\\<>&{}$", r) && !strings.ContainsRune(text, r)
		}) {
			return false
		}
	}
	for _, l := range s.looks {
		if slices.ContainsFunc(old, l.finds) != slices.ContainsFunc(now, l.finds) {
			return false
		}
	}
	if !s.LooksSame(old, now) {
		return false
	}
	// With each of the others, since some can be there under a condition
	seen := map[string]bool{}
	for _, name := range others {
		if seen[name] || slices.Contains(old, name) && !keeps[name] {
			continue
		}
		seen[name] = true
		if s.tailwind.Has(name) && !s.LooksSame(append(slices.Clone(old), name), append(slices.Clone(now), name)) {
			return false
		}
	}
	return true
}
