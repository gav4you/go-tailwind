package go4wind

import (
	"maps"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/gav4you/go4wind/internal/classfind"
	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind"
	"github.com/gav4you/go4wind/tailwind4/scanner"
)

// This file finds out where the classes in a stylesheet come from.

// place is where a class comes from.
type place struct {
	kind         int
	file         string // as it is shown
	line, column int
}

// The kinds of places. The first ones are the likeliest to be what somebody who
// uses the app sees.
const (
	inList  = iota // of classes
	inText         // elsewhere in a page
	inInput        // CSS, or in the config
	inOther        // file, which is no page, or in a component library
	nowhere        // in full: a pattern in a safelist matches it, or a component library has it
)

// places returns the place of each class after a build. If it is in several, that
// is one of the first kind among them, and the first one of these.
func (b *Builder) places(classes map[string]bool) map[string]place {
	places := map[string]place{}
	words := wordIndex{}
	for class := range classes {
		places[class] = place{kind: nowhere}
		words.add(class)
	}
	shown := map[string]string{} // files
	note := func(class string, kind int, file, text string, pos int) {
		if kind < places[class].kind {
			if shown[file] == "" {
				shown[file] = display(file)
			}
			line, column := position(text, pos)
			places[class] = place{kind, shown[file], line, column}
		}
	}

	var found content = foundNames{scanner.NewContent()} // what Tailwind takes for classes in a line
	if b.version == 3 {
		found = tailwind.NewContent(b.cfg)
	}
	look := func(file, text string, kind int) (hasSome bool) {
		var names []string // in the line that starts at
		at := -1
		words.find(text, func(class string, pos int) {
			hasSome = true
			if places[class].kind <= kind {
				return
			}
			if start := strings.LastIndexByte(text[:pos], '\n') + 1; start != at {
				line, _, _ := strings.Cut(text[start:], "\n")
				if found.Set(file, line) != nil {
					return
				}
				at, names = start, found.Candidates()
				found.Remove(file)
			}
			if slices.Contains(names, class) {
				note(class, kind, file, text, pos)
			}
		})
		return hasSome
	}

	var pages []string
	if b.found != nil {
		pages = slices.DeleteFunc(b.ownFiles(b.found.files), filekind.IsDocument)
	}
	others := slices.DeleteFunc(slices.Clone(b.res.Files), func(file string) bool {
		_, isPage := slices.BinarySearch(pages, file)
		return isPage
	})
	for _, file := range pages {
		data, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		if filekind.Skip(file, data) {
			others = append(others, file)
			continue
		}
		text := string(data)
		if !look(file, text, inText) {
			continue
		}
		for _, l := range classfind.Find(file, text) {
			for _, w := range l.Words {
				if classes[w.Text] {
					note(w.Text, inList, file, text, w.Pos)
				}
			}
		}
	}
	for _, loaded := range []deps{b.input, b.config} {
		for _, file := range slices.Sorted(maps.Keys(loaded)) {
			data, err := os.ReadFile(file)
			if err != nil || filekind.HasLongLine(data) {
				continue
			}
			text := string(data)
			words.find(text, func(class string, pos int) {
				if isDefined(text, pos, pos+len(class)) {
					note(class, inInput, file, text, pos)
				}
			})
		}
	}
	for _, file := range others {
		if text, err := os.ReadFile(file); err == nil {
			look(file, string(text), inOther)
		}
	}
	return places
}

// isDefined reports whether a class in the input CSS or the config has a rule there,
// or is in a list of classes to include. It is not when it is a part of another one,
// or in an @apply.
func isDefined(text string, start, end int) bool {
	before := text[strings.LastIndexByte(text[:start], '\n')+1 : start]
	if strings.HasSuffix(before, ".") {
		return !strings.HasPrefix(text[end:], `\`) // .w-1\/2
	}
	return listedRe.MatchString(before) && end < len(text) && strings.IndexByte("\"'` \t\r\n", text[end]) >= 0
}

var listedRe = lazyregexp.New(`["'\x60]$|@source\b.*\s$`)

// wordIndex finds words in a text in one go, where they are not a part of a longer
// one. It has them by their first run of letters, digits, "-" and "_".
type wordIndex map[string][]string

func (ix wordIndex) add(word string) {
	start, end := run(word, 0)
	ix[word[start:end]] = append(ix[word[start:end]], word)
}

func (ix wordIndex) find(text string, found func(word string, pos int)) {
	for start, end := run(text, 0); start < end; start, end = run(text, end) {
		for _, word := range ix[text[start:end]] {
			before, _ := run(word, 0)
			pos := start - before
			if pos < 0 || !strings.HasPrefix(text[pos:], word) {
				continue
			}
			if after := pos + len(word); after == len(text) || !isInRun(text[after]) || !isInRun(text[after-1]) {
				found(word, pos)
			}
		}
	}
}

// run returns the first run from an offset, which is empty at the end of the text.
func run(text string, from int) (start, end int) {
	for start = from; start < len(text) && !isInRun(text[start]); start++ {
	}
	for end = start; end < len(text) && isInRun(text[end]); end++ {
	}
	return start, end
}

func isInRun(c byte) bool {
	return c >= utf8.RuneSelf || c == '-' || c == '_' || '0' <= c && c <= '9' || 'a' <= c|0x20 && c|0x20 <= 'z'
}
