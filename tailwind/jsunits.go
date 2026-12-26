package tailwind

// Texts as JavaScript counts and cuts them. See jstext.go for what it does with them.

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/gav4you/go4wind/internal/jsread"
)

// jsText is a text by its UTF-16 units, by which JavaScript counts and cuts. Those of a text of
// ASCII are its bytes, so nothing has to be made for it.
type jsText struct {
	s     string
	units []uint16 // nil for ASCII
}

// jsLong are the last long texts, for code that goes through one step by step.
type jsLong struct {
	texts [4]jsText
	wide  [4][]uint16 // see wide
	next  int
}

// shortText is up to where it is quicker to look at a text again.
const shortText = 100

// units finds the units of a text.
func (m *jsModule) units(at jsread.Stmt, s string) jsText {
	long := &m.run.long
	if len(s) > shortText {
		for i := range long.texts {
			if t := &long.texts[i]; t.s == s {
				t.s = s // to compare it takes no time when the same one comes again
				return *t
			}
		}
	}
	m.grow(at, len(s), 2*len(s))
	t := jsText{s: s}
	if !isASCII(s) {
		t.units = utf16Encode(s)
	}
	if len(s) > shortText {
		long.texts[long.next], long.wide[long.next] = t, nil
		long.next = (long.next + 1) % len(long.texts)
	}
	return t
}

// wide is a list of the units, as a regular expression needs it. Those of a short text of ASCII
// come into the memory given.
func (m *jsModule) wide(t jsText, memory []uint16) []uint16 {
	if t.units != nil {
		return t.units
	}
	if len(t.s) <= shortText {
		return appendUTF16(memory[:0], t.s)
	}
	long := &m.run.long
	for i := range long.texts {
		if long.texts[i].s == t.s {
			if long.wide[i] == nil {
				long.wide[i] = utf16Encode(t.s)
			}
			return long.wide[i]
		}
	}
	return utf16Encode(t.s)
}

func (t jsText) len() int {
	if t.units == nil {
		return len(t.s)
	}
	return len(t.units)
}

func (t jsText) unit(i int) uint16 {
	if t.units == nil {
		return uint16(t.s[i])
	}
	return t.units[i]
}

// has reports whether another text stands at a unit. It must not be longer than what is left.
func (t jsText) has(sub jsText, at int) bool {
	if t.units == nil {
		return sub.units == nil && t.s[at:at+len(sub.s)] == sub.s
	}
	for i := range sub.len() {
		if t.units[at+i] != sub.unit(i) {
			return false
		}
	}
	return true
}

// index finds another text from a unit on. It returns -1 if it isn't there.
func (m *jsModule) index(at jsread.Stmt, t, sub jsText, from int) int {
	i := -1
	switch {
	case t.units == nil:
		if i = strings.Index(t.s[from:], sub.s); i >= 0 {
			i += from
		}
	case sub.len() > shortText: // a long one can almost be there everywhere, but Go knows a way
		before := t.bytes(from)
		if i = strings.Index(t.s[before:], sub.s); i >= 0 {
			i = t.unitAt(before + i)
		}
		m.looks(t.len() + sub.len())
	default:
		for next := from; next+sub.len() <= len(t.units) && i < 0; next++ {
			if sub.len() == 0 || t.units[next] == sub.unit(0) && t.has(sub, next) {
				i = next
			}
		}
	}
	end := i
	if i < 0 {
		end = t.len()
	}
	m.looks(end - from)
	return i
}

// bytes is how many bytes of the text stand in front of a unit.
func (t jsText) bytes(unit int) (n int) {
	for _, u := range t.units[:unit] {
		n += unitBytes(u)
	}
	return n
}

// unitAt is the opposite of bytes.
func (t jsText) unitAt(bytes int) (unit int) {
	for ; bytes > 0; unit++ {
		bytes -= unitBytes(t.units[unit])
	}
	return unit
}

// unitBytes is how many bytes a unit has in UTF-8. Half of a character has half of its four.
func unitBytes(u uint16) int {
	switch {
	case u < utf8.RuneSelf:
		return 1
	case u < 0x800, utf16.IsSurrogate(rune(u)):
		return 2
	}
	return 3
}

// lastIndex finds the last place of another text that is at a unit or before it. It returns -1 if
// there is none.
func (m *jsModule) lastIndex(t, sub jsText, from int) int {
	i := from
	switch {
	case from < 0 || t.units == nil && sub.units != nil:
		return -1
	case t.units == nil:
		i = strings.LastIndex(t.s[:from+len(sub.s)], sub.s)
	case sub.len() > shortText:
		if i = strings.LastIndex(t.s[:t.bytes(from+sub.len())], sub.s); i >= 0 {
			i = t.unitAt(i)
		}
		m.looks(t.len() + sub.len())
	default:
		for i >= 0 && !t.has(sub, i) {
			i--
		}
	}
	m.looks(4 * (from - i))
	return i
}

// cut is a part of a text as a value.
func (m *jsModule) cut(at jsread.Stmt, t jsText, from, to int) any {
	switch {
	case t.units != nil:
		return m.text(at, t.units[from:to])
	case to == from+1:
		return characters[t.s[from]]
	}
	return t.s[from:to]
}

// text makes a text of units. A text in Go can't have half of a character.
func (m *jsModule) text(at jsread.Stmt, u []uint16) string {
	for i := 0; i < len(u); i++ {
		if !utf16.IsSurrogate(rune(u[i])) {
			continue
		}
		if i+1 == len(u) || utf16.DecodeRune(rune(u[i]), rune(u[i+1])) == unicode.ReplacementChar {
			m.unsupported(at, "half of a character")
		}
		i++
	}
	m.grow(at, len(u), len(u))
	return utf16Decode(u)
}

// characters are the texts of one ASCII character as values.
var characters = func() (values [utf8.RuneSelf]any) {
	for i := range values {
		values[i] = string(rune(i))
	}
	return values
}()

// jsPieces puts a text together out of parts of one text and out of other texts.
type jsPieces struct {
	of    jsText
	bytes strings.Builder // if of is ASCII
	units []uint16        // else: a part can end within a character, where the next one goes on
}

func (p *jsPieces) len() int { return p.bytes.Len() + len(p.units) }

func (p *jsPieces) cut(from, to int) {
	if p.of.units == nil {
		p.bytes.WriteString(p.of.s[from:to])
	} else {
		p.units = append(p.units, p.of.units[from:to]...)
	}
}

func (p *jsPieces) add(s string) {
	if p.of.units == nil {
		p.bytes.WriteString(s)
	} else {
		p.units = appendUTF16(p.units, s)
	}
}

// expand adds a text that replaces a match, in which $1, $& and the like stand for parts of the
// text that the match is in. names has the names of the groups by number, or is nil.
func (p *jsPieces) expand(template string, match []int, names []string) {
	group := func(g int) {
		if match[2*g] >= 0 {
			p.cut(match[2*g], match[2*g+1])
		}
	}
	digit := func(i int) int {
		if i < len(template) && template[i] >= '0' && template[i] <= '9' {
			return int(template[i] - '0')
		}
		return -1
	}
	for p.len() <= maxJSLength {
		i := strings.IndexByte(template, '$')
		if i < 0 || i+1 == len(template) {
			p.add(template)
			return
		}
		p.add(template[:i])
		template = template[i+1:]
		used := 1
		switch next := template[0]; {
		case next == '$':
			p.add("$")
		case next == '&':
			group(0)
		case next == '`':
			p.cut(0, match[0])
		case next == '\'':
			p.cut(match[1], p.of.len())
		case next == '<' && names != nil && strings.Contains(template, ">"):
			used = strings.IndexByte(template, '>') + 1
			if g := slices.Index(names, template[1:used-1]); g >= 0 {
				group(g)
			}
		case digit(0) >= 0:
			g := digit(0)
			if d := digit(1); d >= 0 && 2*(10*g+d) < len(match) {
				g, used = 10*g+d, 2
			}
			if g > 0 && 2*g < len(match) {
				group(g)
				break
			}
			fallthrough
		default:
			p.add("$")
			used = 0
		}
		template = template[used:]
	}
}

// text is all of it.
func (p *jsPieces) text(m *jsModule, at jsread.Stmt) string {
	if p.of.units == nil {
		return p.bytes.String()
	}
	return m.text(at, p.units)
}
