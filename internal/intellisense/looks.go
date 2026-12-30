package intellisense

import (
	"cmp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/gav4you/go4wind/internal/classfind"
)

// This file has what changes how an editor shows class names: lists that it can hide, and the
// parts of a name, which can have colors of their own.

// Fold is a list of class names that an editor can hide.
type Fold struct{ Start, End int }

// Folds returns the lists of class names that have at least so many characters, one after the
// other. Each is in one string, so that no code is hidden, and in an attribute or an @apply, or
// most of its names are known. When it has lines of its own, the ends of the lines around it are
// part of it.
func (s *System) Folds(d *Document, shortest int) (folds []Fold) {
	for _, l := range d.Lists() {
		for _, words := range inStrings(d.Text, l.Words) {
			start, end := words[0].Start, words[len(words)-1].End
			if utf8.RuneCountInString(d.Text[start:end]) < shortest || (l.InCode || l.Unsure) && !s.knowsMost(words) {
				continue
			}
			const space = " \t\r\n"
			if before := strings.TrimRight(d.Text[:start], space); strings.Contains(d.Text[len(before):start], "\n") {
				start = len(before)
			}
			if after := strings.TrimLeft(d.Text[end:], space); strings.Contains(d.Text[end:len(d.Text)-len(after)], "\n") {
				end = len(d.Text) - len(after)
			}
			folds = append(folds, Fold{start, end})
		}
	}
	// One can be in another, as in class="p-4 {{ cn "flex" }}", but no editor can hide two that
	// cross. The patterns in the settings can find such lists.
	slices.SortFunc(folds, func(a, b Fold) int {
		return cmp.Or(cmp.Compare(a.Start, b.Start), cmp.Compare(b.End, a.End))
	})
	var around []Fold
	return slices.DeleteFunc(folds, func(f Fold) bool {
		for len(around) > 0 && around[len(around)-1].End <= f.Start {
			around = around[:len(around)-1]
		}
		if n := len(around); n > 0 && (f.End > around[n-1].End || f == around[n-1]) {
			return true
		}
		around = append(around, f)
		return false
	})
}

// knowsMost reports whether most words are classes of Tailwind or of the project, and one can
// be nothing else, unlike "static" and "block".
func (s *System) knowsMost(words []Word) bool {
	known, sure := 0, false
	for _, w := range words {
		if s.CSS(w.Text) != nil || s.Own(w.Text) != "" || s.IsMark(w.Text) {
			known++
			sure = sure || strings.ContainsAny(w.Text, "-:/[")
		}
	}
	return sure && known*2 > len(words)
}

// inStrings splits the words of a list that is in several strings, as in
// clsx("flex gap-2", isOpen && "p-4"). It leaves out words that hold code.
func inStrings(text string, words []Word) (all [][]Word) {
	first := 0
	add := func(end int) {
		if first < end {
			all = append(all, words[first:end])
		}
		first = end
	}
	for i, w := range words {
		if i > first && !classfind.AreTogether(text, words[i-1].End, w.Start) {
			add(i)
		}
		if holdsCode(w.Text) {
			add(i)
			first++
		}
	}
	add(len(words))
	return all
}

// holdsCode reports whether a word in a text can't be a class name, because of what is outside
// of its brackets. The text of a string isn't always found right: x-1`),y("
func holdsCode(word string) bool {
	depth := 0
	for _, c := range []byte(word) {
		switch c {
		case '[':
			depth++
		case ']':
			depth--
		case '"', '\'', '`', '{', '}', '<', '>', ';', '=', '$', '|', '\\':
			if depth == 0 {
				return true
			}
		}
	}
	return false
}

// PieceKind says what a part of a class name is.
type PieceKind int

const (
	VariantPiece   PieceKind = iota // hover: and md:
	NamePiece                       // bg-brand
	ValuePiece                      // what is in brackets, as in w-[20px], or after a slash, as in bg-brand/50
	ImportantPiece                  // the exclamation mark
	OwnPiece                        // a class that the project has without Tailwind
)

// Piece is a part of a class name in a document. It is in one line.
type Piece struct {
	Start, End int
	Kind       PieceKind
}

// Pieces returns the parts of the class names in a document, one after the other. A name that
// neither Tailwind nor the project has is not among them.
func (s *System) Pieces(d *Document) (pieces []Piece) {
	known := map[string][]Piece{}
	for _, l := range d.Lists() {
		if l.Unsure && !s.isKnownList(l) {
			continue
		}
		for _, w := range l.Words {
			parts, ok := known[w.Text]
			if !ok {
				parts = s.piecesOf(w.Text)
				known[w.Text] = parts
			}
			for _, p := range parts {
				pieces = append(pieces, Piece{w.Start + p.Start, w.Start + p.End, p.Kind})
			}
		}
	}
	// A list can be in another one, as in class="p-4 {{ cn "flex" }}"
	slices.SortStableFunc(pieces, func(a, b Piece) int { return cmp.Compare(a.Start, b.Start) })
	end := 0
	return slices.DeleteFunc(pieces, func(p Piece) bool {
		if p.Start < end {
			return true
		}
		end = p.End
		return false
	})
}

func (s *System) piecesOf(class string) (pieces []Piece) {
	at := 0
	add := func(end int, kind PieceKind) {
		if at < end {
			pieces = append(pieces, Piece{at, end, kind})
			at = end
		}
	}
	if s.CSS(class) == nil {
		if s.Own(class) != "" || s.IsMark(class) {
			add(len(class), OwnPiece)
		}
		return pieces
	}
	_, rest := s.splitVariants(class)
	add(len(class)-len(rest), VariantPiece)
	if strings.HasPrefix(rest, "!") {
		add(at+1, ImportantPiece)
	}
	end := len(class)
	if strings.HasSuffix(rest, "!") && at < end {
		end--
	}
	name := class[at:end]
	value := strings.IndexAny(name, "[(")
	if before := partsOf(name, "/"); len(before) > 1 && (value < 0 || len(before[0]) < value) {
		if last := before[0][strings.LastIndexByte(before[0], '-')+1:]; !isAmount(last) || s.isColor(class) {
			value = len(before[0]) // w-1/2 has none, but text-sm/6 and bg-red-500/50
		}
	}
	if value < 0 {
		value = len(name)
	}
	add(at+value, NamePiece)
	add(end, ValuePiece)
	add(len(class), ImportantPiece)
	return pieces
}

func (s *System) isColor(class string) bool {
	color, ok := s.Color(class)
	return ok && (color.Keyword != "" || color.Color.Space != "")
}

// IsMark reports whether a class is only there for the variants of other elements, such as group
// and group/menu for group-hover:flex and group-hover/menu:flex. It has the project's prefix too.
func (s *System) IsMark(class string) bool {
	name, ok := strings.CutPrefix(class, s.Prefix)
	name, _, _ = strings.Cut(name, "/")
	return ok && (name == "group" || name == "peer")
}
