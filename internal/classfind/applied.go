package classfind

import (
	"path"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/filekind"
	"github.com/gav4you/go4wind/internal/lazyregexp"
)

var (
	styleTagRe = lazyregexp.New(`(?is)<style\b([^>]*)>(.*?)</style>`)
	indentedRe = lazyregexp.New(`(?i)\blang\s*=\s*["']?(?:sass|styl)`)
)

// Applied returns the classes of each @apply rule in a stylesheet, or in the <style> elements
// of a page or component. An !important at the end is none of them.
func Applied(name, src string) (all [][]Word) {
	if !strings.Contains(src, "@apply") {
		return nil
	}
	if filekind.IsStylesheet(name) {
		ext := path.Ext(name)
		return applied(src, 0, len(src), ext == ".sass" || ext == ".styl")
	}
	for _, s := range StyleElements(src) {
		all = append(all, applied(src, s.Start, s.End, s.Indented)...)
	}
	return all
}

// StyleElement is the stylesheet in a <style> element.
type StyleElement struct {
	Start, End int
	Indented   bool // it is in Sass or Stylus, where a rule ends with its line
}

// StyleElements returns the stylesheets in a page or component.
func StyleElements(src string) (all []StyleElement) {
	for _, m := range styleTagRe.FindAllStringSubmatchIndex(src, -1) {
		all = append(all, StyleElement{m[4], m[5], indentedRe.MatchString(src[m[2]:m[3]])})
	}
	return all
}

// applied is Applied for the stylesheet between start and end. In an indented one a rule ends
// with its line.
func applied(src string, start, end int, indented bool) (all [][]Word) {
	src = src[:end]
	for i := start; i < end; {
		switch {
		case src[i] == '\\':
			i += 2
		case src[i] == '"' || src[i] == '\'':
			i = stringEnd(src, i)
		case isCommentAt(src, i, start):
			i = commentEnd(src, i)
		case strings.HasPrefix(src[i:], "@apply") && i+6 < end && isSpace(src[i+6]):
			var words []Word
			words, i = appliedAt(src, i+6, indented)
			if len(words) > 0 {
				all = append(all, words)
			}
		default:
			i++
		}
	}
	return all
}

// stringEnd returns where the string that starts at pos ends, or the line if it has no end.
func stringEnd(src string, pos int) int {
	for i := pos + 1; i < len(src); i++ {
		switch src[i] {
		case '\\':
			i++
		case src[pos]:
			return i + 1
		case '\n':
			return i
		}
	}
	return len(src)
}

// isCommentAt reports whether a comment starts at pos. In Sass and Less that can be with //,
// but not in https://
func isCommentAt(src string, pos, start int) bool {
	return strings.HasPrefix(src[pos:], "/*") || strings.HasPrefix(src[pos:], "//") && (pos == start || isSpace(src[pos-1]))
}

func commentEnd(src string, pos int) int {
	mark := "*/"
	if src[pos+1] == '/' {
		mark = "\n"
	}
	if n := strings.Index(src[pos+2:], mark); n >= 0 {
		return pos + 2 + n + len(mark)
	}
	return len(src)
}

// appliedAt returns the words from pos to the end of the rule, and where that is. A ; can also
// be in a class: content-[";"].
func appliedAt(src string, pos int, indented bool) (words []Word, end int) {
	var open []byte // the brackets that are to be closed
	word := -1
	done := func(end int) {
		if word < 0 {
			return
		}
		text := src[word:end]
		if text != "!important" && text != "#{!important}" && !strings.Contains(text, "#{") && !strings.Contains(text, "@{") {
			words = append(words, Word{Text: text, Pos: word})
		}
		word = -1
	}
	i := pos
	for ; i < len(src); i++ {
		c := src[i]
		switch {
		case isSpace(c) && !slices.Contains(open, '}'): // not in what Sass or Less fills in
			if done(i); indented && c == '\n' {
				return words, i
			}
			continue
		case len(open) == 0 && (c == ';' || c == '}' || c == '{'):
			done(i)
			return words, i
		case word < 0 && isCommentAt(src, i, pos):
			i = commentEnd(src, i) - 1
			continue
		case len(open) > 0 && c == open[len(open)-1]:
			open = open[:len(open)-1]
		case c == '[':
			open = append(open, ']')
		case c == '(':
			open = append(open, ')')
		case c == '{':
			open = append(open, '}')
		}
		if word < 0 {
			word = i
		}
		switch c {
		case '\\':
			i++
		case '#', '@': // a value that Sass or Less fills in
			if strings.HasPrefix(src[i+1:], "{") {
				i++
				open = append(open, '}')
			}
		case '"', '\'':
			i = stringEnd(src, i) - 1
		}
	}
	done(len(src))
	return words, len(src)
}
