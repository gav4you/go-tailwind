package scanner

import (
	"iter"
	"slices"
	"strings"
)

// This file is a port of the "extractor" of Tailwind's scanner
// (crates/oxide/src/extractor). Tailwind has a state machine for each part of
// a class name. Here each one is a function that takes the text and the
// position to read from, and returns the position it stopped at and whether it
// found its part. When it did, the part runs from the position given up to and
// including the position returned. The position is also used when nothing was
// found, because it decides where the search goes on.

// A span is a part of a text. Both ends are included.
type span struct{ start, end int }

// namesIn goes through what looks like a class name or a CSS variable in a
// text. It comes to a name each time that it is there. No name goes on from one
// line to the next.
func namesIn(text string) iter.Seq[string] {
	return func(yield func(string) bool) {
		for s := range variables(text) {
			if !yield(text[s.start : s.end+1]) {
				return
			}
		}
		var spans []span
		for line := range strings.SplitSeq(text, "\n") {
			spans = candidates(line, spans[:0])
			for _, s := range spans {
				if !yield(line[s.start : s.end+1]) {
					return
				}
			}
		}
	}
}

// usedVariables goes through the CSS variables that a stylesheet reads with
// var().
func usedVariables(css string) iter.Seq[string] {
	return func(yield func(string) bool) {
		for s := range variables(css) {
			if strings.HasSuffix(css[:s.start], "var(") && !yield(css[s.start:s.end+1]) {
				return
			}
		}
	}
}

// variables goes through the CSS variables in a text.
func variables(text string) iter.Seq[span] {
	return func(yield func(span) bool) {
		for pos := 0; pos < len(text); {
			next := strings.Index(text[pos:], "--")
			if next < 0 {
				return
			}
			start := pos + next
			end, ok := cssVariable(text, start)
			if ok && !yield(span{start, end}) {
				return
			}
			pos = end + 1
		}
	}
}

// candidates appends to spans the parts of a line that look like class names.
func candidates(line string, spans []span) []span {
	last := len(line) - 1
	for last >= 0 && !canStandBefore(line[last]) {
		last--
	}
	brackets := strings.IndexByte(line, '[') >= 0
	for pos := 0; pos < len(line); pos++ {
		if isSpace(line[pos]) {
			continue
		}
		start := pos
		found, end, ok := nextCandidate(line, pos, last)
		stop := min(end, len(line))
		if ok {
			spans = append(spans, found)
			stop = found.start
		}
		if brackets {
			spans = candidatesInBrackets(line, start, stop, last, spans)
		}
		pos = end
	}
	if !brackets {
		return spans
	}
	return dropCovered(spans)
}

// candidatesInBrackets looks for class names after each `[` between start and
// end, where nothing was found from the `[` itself. For example
// `[ClassPrefix('gap-y-4')]` is not a class name, but it has one inside.
func candidatesInBrackets(line string, start, end, last int, spans []span) []span {
	for i := start; i < end; i++ {
		if line[i] != '[' {
			continue
		}
		for pos := i + 1; pos < end; pos++ {
			found, stop, ok := nextCandidate(line, pos, last)
			if ok {
				spans = append(spans, found)
			}
			pos = stop
		}
	}
	return spans
}

// dropCovered removes each span that lies in another one.
func dropCovered(spans []span) []span {
	if len(spans) <= 1 {
		return spans
	}
	slices.SortFunc(spans, func(a, b span) int {
		if a.start != b.start {
			return a.start - b.start
		}
		return b.end - a.end
	})
	kept := spans[:0]
	last := -1
	for _, s := range spans {
		if s.end > last {
			kept = append(kept, s)
			last = s.end
		}
	}
	return kept
}

// nextCandidate finds the next class name, with its variants, from pos on. It
// also returns the position it stopped at. last is the position of the last
// character that can stand before a class name, or -1.
func nextCandidate(in string, pos, last int) (found span, end int, ok bool) {
	// Where the class name starts, once one of its variants was read.
	start := -1

	for pos < len(in) {
		var variantEnd, utilityEnd int
		var isVariant, isUtility bool

		switch c := in[pos]; {
		// Class names mostly start with these.
		case isLower(c) || isDigit(c):
			var plain bool
			if variantEnd, isVariant, isUtility, plain = plainName(in, pos); plain {
				utilityEnd = variantEnd - 1
			} else {
				variantEnd, isVariant = variant(in, pos)
				utilityEnd, isUtility = utility(in, pos)
			}

		// They can also start with these.
		case c == '[' || c == '@' || c == '*' || c == '!' || c == '-' && isLower(at(in, pos+1)):
			variantEnd, isVariant = variant(in, pos)
			utilityEnd, isUtility = utility(in, pos)

		// After these the search goes on after the next character that can stand
		// before a class name. In `<div class="">` that skips `div`, and in
		// `Some Class` it skips `ome`.
		case c == '<' || isUpper(c):
			if pos > last {
				return span{}, pos, false
			}
			for !canStandBefore(in[pos]) {
				pos++
			}
			start = -1
			pos++
			continue

		default:
			start = -1
			pos++
			continue
		}

		switch {
		case isVariant:
			// The key of a JavaScript object, as in `{ underline: true }`, counts
			// as a utility: it has no variant before it, and a space or the end of
			// the line after the colon.
			if isUtility && start < 0 {
				if after := at(in, utilityEnd+2); isSpace(after) || after == 0 {
					return span{pos, utilityEnd}, utilityEnd + 2, true
				}
			}
			if start < 0 {
				start = pos
			}
			pos = variantEnd + 1

		case isUtility:
			if start < 0 {
				start = pos
			}
			found = span{start, utilityEnd}
			return found, utilityEnd + 1, hasBoundaries(in, found)

		default:
			// Neither found anything up to where they stopped.
			start = -1
			pos = max(pos, variantEnd, utilityEnd) + 1
		}
	}

	return span{}, pos, false
}

// plainName does what variant and utility do from a lower case letter or a digit
// on, in less time, for most names in a text: those with nothing but letters,
// digits, dashes and underscores. The variant ends at end, with its colon, and
// the utility just before. ok is false when variant and utility have to look.
func plainName(in string, pos int) (end int, isVariant, isUtility, ok bool) {
	for end = pos + 1; end < len(in) && isPlain[in[end]]; end++ {
		if c, next := in[end], at(in, end+1); c == '_' && next == '-' || c == '-' && next == '_' {
			return 0, false, false, false
		}
	}
	before, after := in[end-1], at(in, end)
	switch after {
	case '[', '/', '!', '%', '*':
		return 0, false, false, false
	case '.':
		if isDigit(before) && isDigit(at(in, end+1)) {
			return 0, false, false, false
		}
	}
	switch {
	case before == '-' || before == '_':
		return 0, false, false, false
	case isDigit(in[pos]):
	case end == pos+1:
		isUtility = isSpace(after) || isQuote(after) || after == 0
	case isDigit(before):
		isUtility = after != '.'
	default:
		isUtility = endsUtility(after)
	}
	return end, after == ':', isUtility, true
}

var isPlain = func() (t [256]bool) {
	for c := range t {
		t[c] = isAlphanumeric(byte(c)) || c == '-' || c == '_'
	}
	return t
}()

// hasBoundaries reports whether the characters around a class name can stand
// there.
func hasBoundaries(in string, s span) bool {
	return (s.start == 0 || canStandBefore(in[s.start-1])) && canStandAfter(at(in, s.end+1))
}

// canStandBefore reports whether a class name can follow a character.
func canStandBefore(c byte) bool {
	switch c {
	case '\t', '\n', '\f', '\r', ' ', '"', '\'', '`', 0,
		'.', // [class.foo] in Angular
		'}', // {% if true %}flex{% endif %} in Twig
		'>': // <f:case value="0">from-blue-900 to-cyan-200</f:case>
		return true
	}
	return false
}

// canStandAfter reports whether a character can follow a class name.
func canStandAfter(c byte) bool {
	switch c {
	case '\t', '\n', '\f', '\r', ' ', '"', '\'', '`', 0,
		']',  // [:div.p-2] in Clojure, [class.foo] in Angular
		'{',  // {% if true %}flex{% endif %} in Twig
		'=',  // <div class:flex="bool"></div> in Svelte
		'\\', // 'add(\'flex\')', a quote in a string
		'<':  // <f:case value="0">from-blue-900 to-cyan-200</f:case>
		return true
	}
	return false
}

// utility reads a utility, such as `flex`, `bg-red-500/20`, `[color:red]` or
// `flex!`. It has no variants.
func utility(in string, pos int) (end int, ok bool) {
	// The old place of the important mark.
	important := at(in, pos) == '!'
	if important {
		pos++
	}

	if at(in, pos) == '[' {
		end, ok = arbitraryProperty(in, pos)
	} else {
		end, ok = namedUtility(in, pos)
	}
	if !ok {
		return end, false
	}

	if at(in, end+1) == '/' {
		end, ok = modifier(in, end+1)
		if !ok || at(in, end+1) == '/' {
			return end, false
		}
	}

	if at(in, end+1) == '!' {
		// Only one important mark is allowed.
		return end + 1, !important
	}
	return end, true
}

// namedUtility reads a utility with a name, such as `flex` or `bg-[#0088cc]`,
// without its modifier.
func namedUtility(in string, pos int) (end int, ok bool) {
	switch c, next := at(in, pos), at(in, pos+1); {
	case isLower(c):
		if isSpace(next) || isQuote(next) || next == 0 {
			return pos, true
		}
	case c == '@':
	case c == '-' && isLower(next):
	default:
		return pos, false
	}

	for pos++; pos < len(in); pos++ {
		switch c, next := in[pos], at(in, pos+1); {
		case isAlpha(c):
			if endsUtility(next) {
				return pos, true
			}

		case c == '-':
			switch {
			case next == '[':
				return arbitraryValue(in, pos+1)
			case next == '(':
				return arbitraryVariable(in, pos+1)
			case !isAlphanumeric(next) && next != '-':
				return pos, false
			}

		case c == '_':
			if !isAlphanumeric(next) && next != '_' {
				return pos, endsUtility(next)
			}

		case c == '.':
			if !isDigit(in[pos-1]) || !isDigit(next) {
				return pos, false
			}

		case isDigit(c):
			if prev := in[pos-1]; !isAlphanumeric(prev) && prev != '-' && prev != '_' && prev != '.' {
				return pos, false
			}
			if !isAlphanumeric(next) && next != '-' && next != '_' && next != '.' && next != '%' {
				return pos, true
			}

		case c == '%':
			return pos, isDigit(in[pos-1])

		default:
			return pos, false
		}
	}
	return pos, false
}

// endsUtility reports whether a character after a letter ends the name of a
// utility.
func endsUtility(c byte) bool {
	// A colon follows the key of a JavaScript object.
	return canStandAfter(c) || c == ':' || c == '/' || c == '!'
}

// variant reads one variant with its colon, such as `hover:`,
// `group-hover/name:` or `[&:hover]:`.
func variant(in string, pos int) (end int, ok bool) {
	c := at(in, pos)
	if c == '[' {
		end, ok = arbitraryValue(in, pos)
		if !ok || at(in, end+1) != ':' {
			return end, false
		}
		return end + 1, true
	}

	switch {
	case isLower(c) || c == '*':
		if at(in, pos+1) == ':' {
			return pos + 1, true
		}
	case isDigit(c) || c == '@':
	default:
		return pos, false
	}

	for pos++; pos < len(in); pos++ {
		switch c, next := in[pos], at(in, pos+1); {
		case c == '-' && next == '[', c == '[':
			if c == '-' {
				pos++
			}
			end, ok = arbitraryValue(in, pos)
			if !ok {
				return end, false
			}
			return endOfVariant(in, end)

		case c == '-' && next == '(':
			end, ok = arbitraryVariable(in, pos+1)
			if !ok {
				return end, false
			}
			return endOfVariant(in, end)

		case c == '-', c == '_':
			if !isAlphanumeric(next) && next != '-' && next != '_' {
				return pos, false
			}

		case isAlphanumeric(c), c == '*':

		case c == '/':
			return endOfVariant(in, pos-1)

		case c == ':':
			return pos, true

		case c == '.':
			if !isDigit(in[pos-1]) || !isDigit(next) {
				return pos, false
			}

		default:
			return pos, false
		}
	}
	return pos, false
}

// endOfVariant reads what is left of a variant after pos: an optional modifier
// and the colon.
func endOfVariant(in string, pos int) (end int, ok bool) {
	if at(in, pos+1) == '/' {
		pos, ok = modifier(in, pos+1)
		if !ok {
			return pos, false
		}
	}
	if at(in, pos+1) != ':' {
		return pos, false
	}
	return pos + 1, true
}

// modifier reads a modifier with its slash, such as `/20`, `/[20%]` or
// `/(--my-opacity)`.
func modifier(in string, pos int) (end int, ok bool) {
	pos++
	switch c := at(in, pos); {
	case c == '[':
		return arbitraryValue(in, pos)
	case c == '(':
		return arbitraryVariable(in, pos)
	case !isAlphanumeric(c):
		return pos, false
	}
	for {
		next := at(in, pos+1)
		if !isAlphanumeric(next) && next != '-' && next != '_' && next != '.' {
			return pos, true
		}
		pos++
	}
}

// arbitraryValue reads a value in square brackets, such as `[#0088cc]`.
func arbitraryValue(in string, pos int) (end int, ok bool) {
	start := pos
	var open brackets
	for pos++; pos < len(in); pos++ {
		switch c := in[pos]; c {
		case '\\':
			pos++
			if isSpace(at(in, pos)) {
				return pos + 1, false
			}
		case '(', '[', '{':
			if !open.push(c) {
				return pos, false
			}
		case ')', ']', '}':
			if !open.empty() {
				if !open.pop(c) {
					return pos, false
				}
			} else if c == ']' && pos != start+1 {
				return pos, true
			}
		case '"', '\'', '`':
			if pos, ok = quoted(in, pos); !ok {
				return pos, false
			}
		case '$':
			// Not `[${x}]`, which puts a value into a string.
			if at(in, pos+1) == '{' {
				return pos, false
			}
		case ' ', '\t', '\n', '\r', '\f':
			return pos, false
		}
	}
	return pos, false
}

// arbitraryProperty reads a property with its value in square brackets, such
// as `[color:red]` or `[--my-color:red]`.
func arbitraryProperty(in string, pos int) (end int, ok bool) {
	start := pos
	for pos++; ; pos++ {
		c := at(in, pos)
		if c == '-' && at(in, pos+1) == '-' {
			if pos, ok = cssVariable(in, pos); !ok || at(in, pos+1) != ':' {
				return pos, false
			}
			pos++
			break
		}
		if c == ':' && pos > start+1 {
			break
		}
		if !isLower(c) && c != '-' {
			return pos, false
		}
	}

	var open brackets
	valueStart := pos + 1
	for pos++; pos < len(in); pos++ {
		switch c := in[pos]; c {
		case '\\':
			if isSpace(at(in, pos+1)) {
				return pos, false
			}
			pos++
		case '(', '[', '{':
			if !open.push(c) {
				return pos, false
			}
		case ')', ']', '}':
			if !open.empty() {
				if !open.pop(c) {
					return pos, false
				}
			} else if c == ']' {
				return pos, true
			}
		case '"', '\'', '`':
			if pos, ok = quoted(in, pos); !ok {
				return pos, false
			}
			// In Tailwind the value starts again after each string.
			valueStart = pos + 1
		case ':', '!':
			// Only allowed in brackets and strings.
			if open.empty() {
				return pos, false
			}
		case '/':
			// A URL, such as `[https://example.com]`, is not a property.
			if pos == valueStart {
				return pos, false
			}
		case '$':
			if at(in, pos+1) == '{' {
				return pos, false
			}
		case ' ', '\t', '\n', '\r', '\f':
			return pos, false
		}
	}
	return pos, false
}

// arbitraryVariable reads a CSS variable in parentheses, such as
// `(--my-color)`, `(--my-color,red)` or `(length:--my-size)`.
func arbitraryVariable(in string, pos int) (end int, ok bool) {
	switch next := at(in, pos+1); {
	case next == '-':
		pos++
	case isLower(next):
		// The type of the value.
		for pos++; ; pos++ {
			c := at(in, pos)
			if c == ':' && at(in, pos+1) == '-' {
				pos++
				break
			}
			if !isLower(c) && c != '-' {
				return pos, false
			}
		}
	default:
		return pos, false
	}

	if pos, ok = cssVariable(in, pos); !ok {
		return pos, false
	}
	pos++
	if at(in, pos) != ',' {
		return pos, at(in, pos) == ')'
	}

	// The value to use when the variable is not set.
	var open brackets
	for pos++; pos < len(in); pos++ {
		switch c := in[pos]; c {
		case '\\':
			if isSpace(at(in, pos+1)) {
				return pos, false
			}
			pos++
		case '(', '[', '{':
			if !open.push(c) {
				return pos, false
			}
		case ')', ']', '}':
			if !open.empty() {
				if !open.pop(c) {
					return pos, false
				}
			} else if c == ')' {
				return pos, true
			}
		case '"', '\'', '`':
			if pos, ok = quoted(in, pos); !ok {
				return pos, false
			}
		case ':':
			if open.empty() {
				return pos, false
			}
		case '$':
			if at(in, pos+1) == '{' {
				return pos, false
			}
		case ' ', '\t', '\n', '\r', '\f':
			return pos, false
		}
	}
	return pos, false
}

// cssVariable reads a CSS variable, such as `--my-color`.
func cssVariable(in string, pos int) (end int, ok bool) {
	if at(in, pos) != '-' || at(in, pos+1) != '-' {
		return pos, false
	}
	for pos += 2; pos < len(in); pos++ {
		next := at(in, pos+1)
		switch c := in[pos]; {
		case isVariableCharacter(c):
			if !isVariableCharacter(next) && next != '\\' {
				return pos, true
			}
		case c == '\\':
			if isSpace(next) || next == 0 {
				return pos, false
			}
			pos++
		default:
			return pos, false
		}
	}
	return pos, false
}

// isVariableCharacter reports whether a character can be part of the name of a
// CSS variable without a backslash.
func isVariableCharacter(c byte) bool {
	return isAlphanumeric(c) || c == '-' || c == '_' || c >= 0x80
}

// quoted reads a string with its quotes. Spaces are not allowed in it.
func quoted(in string, pos int) (end int, ok bool) {
	quote := in[pos]
	for pos++; pos < len(in); pos++ {
		switch c := in[pos]; {
		case c == '\\':
			if isSpace(at(in, pos+1)) {
				return pos, false
			}
			pos++
		case c == quote:
			return pos, true
		case isSpace(c):
			return pos, false
		}
	}
	return pos, false
}

// brackets keeps the brackets that are open, at most 32 of them.
type brackets struct {
	closing [32]byte
	depth   int
}

func (b *brackets) empty() bool { return b.depth == 0 }

// push opens a bracket. It returns false when too many are open.
func (b *brackets) push(c byte) bool {
	if b.depth == len(b.closing) {
		return false
	}
	switch c {
	case '(':
		c = ')'
	case '[':
		c = ']'
	case '{':
		c = '}'
	case '<':
		c = '>'
	}
	b.closing[b.depth] = c
	b.depth++
	return true
}

// pop closes the last bracket that is open. It returns false when that is one of
// another kind.
func (b *brackets) pop(c byte) bool {
	b.depth--
	return b.closing[b.depth] == c
}

// at returns the character at a position, or 0 outside of the text.
func at[T string | []byte](in T, pos int) byte {
	if uint(pos) < uint(len(in)) {
		return in[pos]
	}
	return 0
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
}

func isQuote(c byte) bool { return c == '"' || c == '\'' || c == '`' }

func isLower(c byte) bool { return 'a' <= c && c <= 'z' }

func isUpper(c byte) bool { return 'A' <= c && c <= 'Z' }

func isAlpha(c byte) bool { return isLower(c | 0x20) }

func isDigit(c byte) bool { return '0' <= c && c <= '9' }

func isAlphanumeric(c byte) bool { return isAlpha(c) || isDigit(c) }
