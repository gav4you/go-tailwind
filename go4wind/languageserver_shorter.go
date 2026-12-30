package go4wind

import (
	"slices"
	"strconv"
	"strings"

	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/intellisense"
)

// This file finds the class names in a document that have a shorter form, one by one. For whole
// files [Canonicalize] does that.

// shorterName is a class name with a shorter form, or several that are one together.
type shorterName struct {
	words []classfind.Word
	now   string // "" if it is there too
}

// shorterNames returns the names in the lists of a text that have a shorter form, in order.
// isApplied says that they are those of @apply rules.
func (s *shortener) shorterNames(src string, lists []classfind.List, isApplied bool) (all []shorterName) {
	others := map[int][]string{} // the classes of an element, by where the value starts
	for _, l := range lists {
		if l.Value != 0 {
			for _, w := range l.Words {
				others[l.Value] = append(others[l.Value], w.Text)
			}
		}
	}
	seen := map[int]bool{} // the places in lists that were read before
	for _, l := range lists {
		if l.Kind == classfind.Loose || l.Kind == classfind.Text && !s.isList(l.Words) {
			continue
		}
		runs, piece := sameRuns(src, l.Words)
		if piece != "" {
			continue
		}
		for _, words := range runs {
			if seen[words[0].Pos] {
				continue
			}
			for _, w := range words {
				seen[w.Pos] = true
			}
			start, end := words[0].Pos, words[len(words)-1].Pos+len(words[len(words)-1].Text)
			all = append(all, s.shorterIn(src[start:end], words, others[l.Value], isApplied || l.Kind == classfind.Attr && isWhole(src, start, end))...)
		}
	}
	slices.SortStableFunc(all, func(a, b shorterName) int { return a.words[0].Pos - b.words[0].Pos })
	return all
}

// shorterIn returns those in words that are next to each other. isAll says that the element has
// no other classes, so that several can be one.
func (s *shortener) shorterIn(text string, words []classfind.Word, others []string, isAll bool) (all []shorterName) {
	var names []string // those that can change
	keeps := map[string]bool{}
	for _, w := range words {
		if s.own.has(w.Text) {
			keeps[w.Text] = true
		} else {
			names = append(names, w.Text)
		}
	}
	known := map[string]bool{}
	for _, w := range words {
		if keeps[w.Text] {
			continue
		}
		one := s.Canonical(w.Text)
		if known[one] = true; one == w.Text || !s.isSafe(text, names, replaced(names, w.Text, one), keeps, others) {
			continue
		}
		if slices.Contains(names, one) {
			one = ""
		}
		all = append(all, shorterName{[]classfind.Word{w}, one})
	}
	if !isAll || len(names) < 2 {
		return all
	}
	for _, name := range s.Classes(names) {
		if known[name] {
			continue
		}
		// It is for the fewest names that still give it
		some := slices.Clone(names)
		for i := 0; i < len(some); {
			if less := slices.Delete(slices.Clone(some), i, i+1); slices.Contains(s.Classes(less), name) {
				some = less
			} else {
				i++
			}
		}
		isPart := func(class string) bool { return slices.Contains(some, class) }
		now := append(slices.DeleteFunc(slices.Clone(names), isPart), name)
		if len(some) < 2 || !s.isSafe(text, names, now, keeps, others) {
			continue
		}
		one := shorterName{now: name}
		for _, w := range words {
			if isPart(w.Text) {
				one.words = append(one.words, w)
			}
		}
		all = append(all, one)
	}
	return all
}

// problem returns what an editor shows for the name.
func (n shorterName) problem(src string) intellisense.Problem {
	first := n.words[0]
	p := intellisense.Problem{Start: first.Pos, End: first.Pos + len(first.Text), Code: shorterClass}
	if n.now == "" {
		p.Message = strconv.Quote(first.Text) + " is there twice, also in its shorter form"
		p.HasNoEffect, p.Repairs = true, []intellisense.Repair{deleting(src, first)}
		return p
	}
	if len(n.words) > 1 {
		p.Code = fewerClasses
	}
	var names []string
	r := intellisense.Repair{Title: "Replace with '" + n.now + "'", IsSafe: true, Edits: []intellisense.Edit{{Start: p.Start, End: p.End, Text: n.now}}}
	for i, w := range n.words {
		names = append(names, w.Text)
		if i > 0 {
			r.Edits = append(r.Edits, deleting(src, w).Edits...)
			p.Related = append(p.Related, intellisense.Note{Start: w.Pos, End: w.Pos + len(w.Text), Message: strconv.Quote(w.Text) + " goes"})
		}
	}
	p.Message = strconv.Quote(strings.Join(names, " ")) + " can be written as " + strconv.Quote(n.now)
	p.Repairs = []intellisense.Repair{r}
	return p
}
