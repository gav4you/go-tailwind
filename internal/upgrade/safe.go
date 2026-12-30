package upgrade

import (
	"strings"
	"unicode/utf8"

	"github.com/gav4you/go4wind/internal/jsmath"
	"github.com/gav4you/go4wind/internal/lazyregexp"
	"github.com/gav4you/go4wind/tailwind4"
)

// Port of codemods/template/is-safe-migration.ts: whether what looks like a class name in
// a file is one. Names such as `flex`, `border` and `blur` are words of other languages too.
//
// The tool goes through all of a line again for each name. In a script with everything on
// one line that takes minutes, so what is here remembers what it knows about a line.

// span is a part of a text, without its end.
type span struct{ start, end int }

// place is a text in which class names are changed.
type place struct {
	text   string
	styles []span // the `<style>` blocks
	inline []span // the values of `style` attributes
	line   *line  // the one of the last name
}

func newPlace(text string) *place {
	return &place{text: text, styles: styleBlocks(text), inline: styleAttributes(text)}
}

// isSafe is isSafeMigration: whether the name from start to end can be changed. from3 says
// that the project has Tailwind 3.
func (p *place) isSafe(u *tailwind4.Upgrader, name string, start, end int, from3 bool) bool {
	in := func(spans []span) bool {
		for _, s := range spans {
			if start >= s.start && end <= s.end {
				return true
			}
		}
		return false
	}

	// A property in a stylesheet, such as `flex-shrink: 0`
	if after := p.text[end:]; strings.HasPrefix(after, ":") && startsWithSpace(after[1:]) && endsWithSpace(p.text[:start]) && in(p.styles) {
		return false
	}
	if in(p.inline) {
		return false
	}

	plain, known := u.IsPlainWord(name)
	switch {
	case !known && !from3:
		return false
	case known && !plain:
		return true
	}

	// Any other name has to be in quotes, and not where a script compares something
	if p.line == nil || start < p.line.start || start > p.line.end {
		p.line = newLine(p.text, start)
	}
	l := p.line
	if !l.isInString(start) || !l.isStringAfter(end) {
		return false
	}
	before, after := p.text[l.start:start], p.text[end:l.end]
	if strings.HasPrefix(after, ".") {
		return false
	}
	after = strings.TrimLeftFunc(after, jsmath.IsSpace)
	if strings.HasPrefix(after, "(") {
		return false
	}
	trimmed := strings.TrimRightFunc(before, jsmath.IsSpace)
	for _, operator := range []string{"&&", "||", "?", "==", "!=", ">", "<", "<=", ">="} {
		if strings.HasPrefix(after, operator) || strings.HasSuffix(trimmed, operator) {
			return false
		}
	}
	return !l.isInOtherAttribute(before) && !l.isVariantValue(start)
}

func startsWithSpace(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return s != "" && jsmath.IsSpace(r)
}

func endsWithSpace(s string) bool {
	r, _ := utf8.DecodeLastRuneInString(s)
	return s != "" && jsmath.IsSpace(r)
}

// ---- lines ----

// line is a line of a text.
type line struct {
	text       string // the whole one
	start, end int

	// The state of isInString: the quote that is open before pos, or 0
	pos   int
	quote byte

	after    map[int]bool // results of isStringAfter
	hasWire  bool
	variants []variantValue
}

func newLine(text string, at int) *line {
	l := &line{text: text, start: strings.LastIndexByte(text[:at], '\n') + 1, end: len(text), after: map[int]bool{}}
	if i := strings.IndexByte(text[at:], '\n'); i >= 0 {
		l.end = at + i
	}
	l.pos = l.start
	l.hasWire = strings.Contains(text[l.start:l.end], "wire:")
	l.findVariants()
	return l
}

func isQuote(c byte) bool { return c == '"' || c == '\'' || c == '`' }

// isInString is isMiddleOfString for what is before a position. It must not be before the
// one of the last call.
func (l *line) isInString(at int) bool {
	if at < l.pos-1 {
		l.pos, l.quote = l.start, 0
	}
	for ; l.pos < at; l.pos++ {
		switch c := l.text[l.pos]; {
		case c == '\\':
			l.pos++
		case !isQuote(c):
		case l.quote == 0:
			l.quote = c
		case l.quote == c:
			l.quote = 0
		}
	}
	return l.quote != 0
}

// isStringAfter is isMiddleOfString for what comes after a position.
func (l *line) isStringAfter(at int) bool {
	var open bool
	var ends []int // where the search went on after a string
	for {
		start := l.next(at, 0)
		if start == l.end {
			open = false
			break
		}
		end := l.next(start+1, l.text[start])
		if end == l.end {
			open = true
			break
		}
		at = end + 1
		known, ok := l.after[at]
		ends = append(ends, at)
		if ok {
			open = known
			break
		}
	}
	for _, end := range ends {
		l.after[end] = open
	}
	return open
}

// next returns the position of the next quote that isn't escaped, or of the end. A quote
// other than 0 is the only one that counts.
func (l *line) next(at int, quote byte) int {
	for ; at < l.end; at++ {
		switch c := l.text[at]; {
		case c == '\\':
			at++
		case isQuote(c) && (quote == 0 || quote == c):
			return at
		}
	}
	return l.end
}

// ---- what is not a list of class names ----

const space = `\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}`

var (
	attributeRe  = lazyregexp.New(`(?i)(class|className)?=['"]$`)
	listenerRe   = lazyregexp.New("addEventListener\\(['\"`]$")
	wireRe       = lazyregexp.New(`wire:[^` + space + `]*$`)
	variantRe    = lazyregexp.New("variant[" + space + "]*[:=][" + space + "]*\\{?['\"`]$")
	comparisonRe = lazyregexp.New(`\bvariant[` + space + `]*[!=]==?[` + space + "]*['\"`]$")
	placeRe      = lazyregexp.New("placeholder=\\{?['\"`]$")
	emitRe       = lazyregexp.New("\\bemit\\(['\"`]$")
)

// isInOtherAttribute reports whether a text ends where something else than a class name
// comes: another attribute than `class`, the name of an event, or the one of a variant.
func (l *line) isInOtherAttribute(before string) bool {
	if before == "" || !isQuote(before[len(before)-1]) {
		return l.hasWire && wireRe.MatchString(before)
	}
	// The expressions only look at the end
	end := before[max(0, len(before)-200):]
	if m := attributeRe.FindStringSubmatchIndex(end); m != nil && m[2] < 0 {
		return true
	}
	return listenerRe.MatchString(end) || variantRe.MatchString(end) || comparisonRe.MatchString(end) ||
		placeRe.MatchString(end) || emitRe.MatchString(end) || l.hasWire && wireRe.MatchString(before)
}

// variantValue is the value of `variant` in a line. The names of variants, such as
// `outline`, are often those of classes too.
type variantValue struct {
	start  int
	isPair bool // `variant: …`, not `variant=…`
	object int  // where the braces around it end, for those that start with one
	end    int  // where it ends without them
}

// findVariants looks for all of them. Each form ends in another place: `variant={…}` at its
// brace, `variant="…"` at its quote, and `{ variant: … }` or `const variant = …` at a
// separator or at the brace around it.
func (l *line) findVariants() {
	const name = "variant"
	for at := l.start; ; {
		i := strings.Index(l.text[at:l.end], name)
		if i < 0 {
			return
		}
		found := at + i
		at = found + len(name)
		if found > l.start && isWordCharacter(l.text[found-1]) {
			continue // as in `invariant`
		}
		start := l.skipSpace(at)
		if start == l.end || l.text[start] != ':' && l.text[start] != '=' {
			continue
		}
		v := variantValue{isPair: l.text[start] == ':'}
		if next := start + 1; !v.isPair && next < l.end && (l.text[next] == '=' || l.text[next] == '>') {
			continue
		}
		start = l.skipSpace(start + 1)
		at, v.start = start, start
		if l.isInString(found) {
			continue // it is only mentioned
		}
		var c byte
		if start < l.end {
			c = l.text[start]
		}
		switch {
		case v.isPair:
			if c == '{' {
				v.object = l.endOfValue(start+1, false)
			}
			v.end = l.endOfValue(start, true)
		case c == '{':
			v.end = l.endOfValue(start+1, false)
		case isQuote(c):
			v.end = l.end
			if i := strings.IndexByte(l.text[start+1:l.end], c); i >= 0 {
				v.end = start + 1 + i
			}
		default:
			v.end = l.endOfValue(start, true)
		}
		l.variants = append(l.variants, v)
	}
}

func isWordCharacter(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c == '_'
}

func (l *line) skipSpace(at int) int {
	rest := l.text[at:l.end]
	return at + len(rest) - len(strings.TrimLeftFunc(rest, jsmath.IsSpace))
}

// endOfValue returns the position at which isOpenValue finds the end of a value, or the end
// of the line. Without separators only a bracket ends it.
func (l *line) endOfValue(at int, separators bool) int {
	depth := 0
	var quote byte
	for ; at < l.end; at++ {
		c := l.text[at]
		switch {
		case quote != 0:
			if c == '\\' {
				at++
			} else if c == quote {
				quote = 0
			}
		case isQuote(c):
			quote = c
		case c == '(' || c == '[' || c == '{':
			depth++
		case c == ')' || c == ']' || c == '}':
			if depth == 0 {
				return at
			}
			depth--
		case !separators || depth > 0:
		case c == ',' || c == ';':
			return at
		case c == '=' && l.isAssignment(at):
			// The next attribute, such as `class=` in `<div data-variant=outline class="…">`
			return at
		}
	}
	return l.end
}

// isAssignment reports whether a `=` is not a part of `==`, `!=`, `<=`, `>=` or `=>`.
func (l *line) isAssignment(at int) bool {
	return at+1 < l.end && l.text[at+1] != '=' && l.text[at+1] != '>' &&
		(at == l.start || !strings.ContainsRune("=!<>", rune(l.text[at-1])))
}

// isVariantValue is isInsideVariantValue: whether a position is in the value of `variant`.
func (l *line) isVariantValue(at int) bool {
	for _, v := range l.variants {
		if v.start > at {
			break
		}
		// In a `variant: { … }` for cva are class names, not the names of variants
		if v.object >= at {
			continue
		}
		// The `=` right before a name says nothing yet
		if v.end >= at || v.end == at-1 && l.text[v.end] == '=' {
			return true
		}
	}
	return false
}

// ---- styles ----

// styleBlocks finds the `<style>` elements of a text.
func styleBlocks(text string) (blocks []span) {
	for at := 0; ; {
		i := strings.Index(text[at:], "<style")
		if i < 0 {
			return blocks
		}
		start := at + i
		at = start + 1
		if after := text[start+len("<style"):]; !strings.HasPrefix(after, ">") && !startsWithSpace(after) {
			continue
		}
		i = strings.Index(text[at:], "</style>")
		if i < 0 {
			return blocks
		}
		blocks = append(blocks, span{start, at + i})
		at += i + 1
	}
}

// styleAttributes finds the values of `style="…"` and `:style="…"`. They have the names of
// CSS properties, some of which are class names too, such as `flex-grow`.
func styleAttributes(text string) (values []span) {
	isSpace := func(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' }
	for at := 0; ; {
		i := strings.IndexByte(text[at:], '<')
		if i < 0 {
			return values
		}
		start := at + i
		i = strings.IndexByte(text[start+1:], '>')
		if i < 0 {
			return values
		}
		end := start + 1 + i
		at = end + 1

		for i := start + 1; i < end; i++ {
			if isSpace(text[i]) {
				continue
			}
			from := i
			for i < end && !isSpace(text[i]) && text[i] != '=' && text[i] != '/' {
				i++
			}
			if name := strings.ToLower(text[from:i]); name != "style" && name != ":style" {
				continue
			}
			for i < end && isSpace(text[i]) {
				i++
			}
			if text[i] != '=' {
				continue
			}
			i++
			for i < end && isSpace(text[i]) {
				i++
			}
			quote := text[i]
			if quote != '"' && quote != '\'' {
				continue
			}
			length := strings.IndexByte(text[i+1:], quote)
			if length < 0 || i+1+length > end {
				break
			}
			values = append(values, span{i + 1, i + 1 + length})
			i += 1 + length
		}
	}
}
