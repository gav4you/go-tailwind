package tailwind

import (
	"strings"

	"github.com/gav4you/go4wind/internal/jsread"
)

// jsQuick finds what a simple regular expression looks for, such as /</g or /\s+/g. In a text
// of ASCII it takes the letters as they are, where a jsRegex needs a list of units.
type jsQuick struct {
	text string   // it is this text,
	set  asciiSet // or one of these letters,
	many bool     // or as many of them as follow each other
}

// quickOf returns nil if n is not that simple.
func quickOf(n *reNode) *jsQuick {
	for n.kind == reSeq && len(n.kids) == 1 {
		n = n.kids[0]
	}
	row := n.kids // of units side by side
	switch {
	case n.kind == reUnit && n.lit == 0:
		return &jsQuick{set: n.unit.ascii}
	case n.kind == reUnit:
		row = []*reNode{n}
	case n.kind == reRepeat && n.min == 1 && n.max < 0 && !n.lazy && n.kids[0].kind == reUnit:
		return &jsQuick{set: n.kids[0].unit.ascii, many: true}
	case n.kind != reSeq || len(row) == 0:
		return nil
	}
	text := make([]byte, len(row))
	for i, k := range row {
		if k.kind != reUnit || k.lit == 0 {
			return nil
		}
		text[i] = byte(k.lit)
	}
	return &jsQuick{text: string(text)}
}

// sureText returns a text of ASCII that every match of n has in it, the longest one that is easy
// to see, or "".
func sureText(n *reNode) (text string) {
	switch n.kind {
	case reUnit:
		if n.lit != 0 {
			return string(rune(n.lit))
		}
	case reGroup:
		return sureText(n.kids[0])
	case reRepeat:
		if n.min > 0 {
			return sureText(n.kids[0])
		}
	case reSeq:
		row := "" // of units side by side
		for _, k := range n.kids {
			in := sureText(k)
			if k.kind == reUnit && in != "" {
				row += in
				in = row
			} else {
				row = ""
			}
			if len(in) > len(text) {
				text = in
			}
		}
	}
	return text
}

// find returns where the first match from a letter on starts and ends, or -1. A config can ask for
// one behind the end of the text. nil finds nothing.
func (q *jsQuick) find(s string, from int) (start, end int) {
	if q == nil || from > len(s) {
		return -1, -1
	}
	if q.text != "" {
		if start = strings.Index(s[from:], q.text); start < 0 {
			return -1, -1
		}
		return from + start, from + start + len(q.text)
	}
	for start = from; start < len(s); start++ {
		if q.set.has(uint16(s[start])) {
			for end = start + 1; q.many && end < len(s) && q.set.has(uint16(s[end])); end++ {
			}
			return start, end
		}
	}
	return -1, -1
}

// replace puts another text in the place of the first match in s, or of all. It reports false if
// there is none.
func (q *jsQuick) replace(m *jsModule, at jsread.Stmt, s, with string, all bool) (string, bool) {
	m.looks(len(s))
	start, end := q.find(s, 0)
	if start < 0 {
		return s, false
	}
	var out strings.Builder
	switch length := len(s) + len(with) - (end - start); {
	case !all:
		out.Grow(length)
	case q.text != "":
		more := int64(strings.Count(s, q.text)) * int64(len(with)-len(q.text))
		length = int(min(int64(len(s))+more, maxJSLength+1))
		m.grow(at, length, 0)
		out.Grow(length)
	default:
		out.Grow(max(len(s), length))
	}
	rest := 0
	for start >= 0 {
		out.WriteString(s[rest:start])
		out.WriteString(with)
		m.grow(at, out.Len(), start-rest+len(with))
		if rest = end; !all {
			break
		}
		start, end = q.find(s, end)
	}
	out.WriteString(s[rest:])
	return out.String(), true
}

// jsSum is the last text that got longer, for code that puts a long one together piece by piece.
type jsSum struct {
	last string
	room *strings.Builder // holds it from the second piece on, with room for more, or nil
}

// add returns a + b.
func (s *jsSum) add(a, b string) string {
	if len(a) < 32 || b == "" { // that is quick to copy
		return a + b
	}
	if len(s.last) != len(a) || s.last != a {
		s.last, s.room = a+b, nil
		return s.last
	}
	if s.room == nil {
		s.room = &strings.Builder{}
		s.room.Grow(len(a) + len(b) + min(len(a), 1<<20))
		s.room.WriteString(a)
	}
	s.room.WriteString(b)
	s.last = s.room.String()
	return s.last
}
