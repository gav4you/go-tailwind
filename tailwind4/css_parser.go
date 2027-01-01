package tailwind4

import (
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Port of css-parser.ts.

// cssText is a stylesheet that is being read.
type cssText struct {
	string
	file *File // nil when its nodes do not need to know where they are from
	fixes
	// units has for each byte how many UTF-16 code units come before it. It is nil
	// when those are as many as the bytes.
	units []int32
	// noComments is set when no comment ends in the rest of the text
	noComments bool
	goesOn     bool // after a mistake in a declaration, which becomes a comment, or in a comment
}

func newCSSText(text string, file *File) *cssText {
	t := &cssText{string: text, file: file}
	if file != nil && strings.ContainsFunc(text, func(r rune) bool { return r >= utf8.RuneSelf }) {
		t.units = make([]int32, len(text)+1)
		n := int32(0)
		for i := 0; i < len(text); {
			r, size := utf8.DecodeRuneInString(text[i:])
			next := n + int32(utf16.RuneLen(r))
			t.units[i] = n
			for j := 1; j < size; j++ { // the other bytes of the character
				t.units[i+j] = next - 1
			}
			i, n = i+size, next
		}
		t.units[len(text)] = n
	}
	return t
}

// place returns the place of the bytes from start to end.
func (t *cssText) place(start, end int) *Place {
	switch {
	case t.file == nil:
		return nil
	case t.units != nil:
		return &Place{t.file, int(t.units[start]), int(t.units[end])}
	}
	return &Place{t.file, start, end}
}

// commentEnd returns the end of the comment that starts at start, or start when
// nothing ends it. Then Tailwind goes on as if the `/` was not there. With the corrections
// that is a mistake in the stylesheet: #20797.
func (t *cssText) commentEnd(start int) int {
	if !t.noComments {
		if i := strings.Index(t.string[start+2:], "*/"); i >= 0 {
			return start + 2 + i + 1
		}
		t.noComments = true
	}
	if t.corrected && !t.goesOn {
		t.invalid(start, start+2, "", "Unterminated comment")
	}
	return start
}

// fail throws a mistake in the bytes from start to end.
func (t *cssText) fail(start, end int, format string, args ...any) {
	defer locate(t.place(start, end))
	throw(format, args...)
}

// invalid is fail for a declaration or a comment. It returns what takes the place of a declaration if
// the parser goes on.
func (t *cssText) invalid(start, end int, declaration, message string) *node {
	if t.goesOn {
		return asComment(declaration)
	}
	defer locate(t.place(start, end))
	panic(thrown{err: &Error{Message: message, inDeclaration: true}})
}

// parseCSS reads a stylesheet that is not from a file.
func (f fixes) parseCSS(text string) []*node {
	t := newCSSText(text, nil)
	t.fixes = f
	ast, _ := t.parse()
	return ast
}

// parse reads the stylesheet. License comments (`/*! … */`) are kept and come
// first; other comments are dropped. unclosed is the place of a `(` between the rules
// that nothing closes, if there is one. What comes after it is lost then.
func (t *cssText) parse() (ast []*node, unclosed *Place) {
	input := t.string
	var licenses []*node
	// add puts a node with its place in the tree
	add := func(parent, n *node, start, end int) {
		n.src = t.place(start, end)
		if parent != nil {
			parent.nodes = append(parent.nodes, n)
		} else {
			ast = append(ast, n)
		}
	}

	var stack []*node // the parents above parent
	var parent *node
	var buffer []byte   // what was read since the last node
	bufferStart := 0    // where that began
	var brackets []byte // the brackets that are open, as the ones that close them
	outermost := 0      // where the first of them is
	inParens := func() bool { return len(brackets) > 0 && brackets[len(brackets)-1] == ')' }
	// open opens a bracket
	open := func(closing byte, i int) {
		if len(brackets) == maxNesting {
			t.fail(i, i, tooDeep)
		}
		if len(brackets) == 0 {
			outermost = i
		}
		brackets = append(brackets, closing)
	}

	at := func(i int) byte {
		if i < len(input) {
			return input[i]
		}
		return 0
	}

	i := 0
	if strings.HasPrefix(input, "\uFEFF") { // a byte order mark
		i = len("\uFEFF")
	}
	for ; i < len(input); i++ {
		c := input[i]
		if t.corrected && (c == '\r' && at(i+1) != '\n' || c == '\f') {
			c = '\n' // these end a line too: #20630
		}

		switch {
		// Skip the \r of \r\n
		case c == '\r' && at(i+1) == '\n':

		// The next character is escaped, take both
		case c == '\\':
			if len(buffer) == 0 {
				bufferStart = i
			}
			buffer = append(buffer, input[i:min(i+2, len(input))]...)
			i++

		// Comments, except those inside strings and custom properties
		case c == '/' && at(i+1) == '*':
			start := i
			i = t.commentEnd(start)
			if text := input[start : i+1]; len(text) > 2 && text[2] == '!' {
				n := comment(text[2:max(len(text)-2, 2)])
				n.src = t.place(start, i+1)
				licenses = append(licenses, n)
			}

		// Strings
		case c == '\'' || c == '"':
			end := t.parseString(i)
			buffer = append(buffer, input[i:end+1]...)
			i = end

		// Skip whitespace when the next character is whitespace too: it
		// collapses into the last one
		case (c == ' ' || c == '\n' || c == '\t') &&
			(at(i+1) == ' ' || at(i+1) == '\n' || at(i+1) == '\t' || at(i+1) == '\r' && at(i+2) == '\n'):

		// Newlines become a space, unless there is one already
		case c == '\n':
			if len(buffer) == 0 {
				continue
			}
			if last := buffer[len(buffer)-1]; last != ' ' && last != '\n' && last != '\t' {
				buffer = append(buffer, ' ')
			}

		// `<!--` and `-->` between top-level rules are ignored
		case parent == nil && len(buffer) == 0 && strings.HasPrefix(input[i:], "-->"):
			i += 2
		case parent == nil && len(buffer) == 0 && strings.HasPrefix(input[i:], "<!--"):
			i += 3

		// Custom properties: their value is kept as it is written, with a
		// `{` in it not being the start of a block
		case c == '-' && at(i+1) == '-' && len(buffer) == 0:
			start := i
			end, colon, valueEnd := t.customPropertyEnd(start)
			i = end
			if i < len(input) && input[i] == '}' {
				i-- // the block ends here too
			}
			n := t.parseDeclaration(parent, input[start:end], colon, valueEnd)
			if n == nil {
				n = t.invalid(start, i, trim(input[start:end]), "Invalid custom property, expected a value")
			}
			add(parent, n, start, i)

		// The end of an at-rule without a body, such as `@charset "UTF-8";`
		case c == ';' && len(buffer) > 0 && buffer[0] == '@':
			add(parent, t.parseAtRule(string(buffer)), bufferStart, i)
			buffer = buffer[:0]

		// The end of a declaration. Not inside parens: those can be an
		// unquoted `url(data:image/png;base64,…)`
		case c == ';' && !inParens():
			text := string(buffer)
			n := t.parseDeclaration(parent, text, strings.IndexByte(text, ':'), len(text))
			if n == nil {
				if len(buffer) == 0 {
					continue
				}
				n = t.invalid(bufferStart, i, trim(text), "Invalid declaration: `"+trim(text)+"`")
			}
			add(parent, n, bufferStart, i)
			buffer = buffer[:0]

		// The start of a block
		case c == '{' && !inParens():
			open('}', i)
			n := t.rule(trim(string(buffer)))
			n.src = t.place(bufferStart, i)
			if parent != nil {
				parent.nodes = append(parent.nodes, n)
			}
			stack = append(stack, parent)
			parent = n
			buffer = buffer[:0]

		// The end of a block
		case c == '}' && !inParens():
			if len(brackets) == 0 {
				t.fail(i, i, "Missing opening {")
			}
			brackets = brackets[:len(brackets)-1]

			// What is left is a last at-rule or declaration without a `;`
			if len(buffer) > 0 {
				text := string(buffer)
				if text[0] == '@' {
					add(parent, t.parseAtRule(text), bufferStart, i)
				} else if parent != nil {
					n := t.parseDeclaration(parent, text, strings.IndexByte(text, ':'), len(text))
					if n == nil {
						n = t.invalid(bufferStart, i, trim(text), "Invalid declaration: `"+trim(text)+"`")
					}
					add(parent, n, bufferStart, i)
				}
			}

			var above *node
			if len(stack) > 0 {
				above = stack[len(stack)-1]
				stack = stack[:len(stack)-1]
			}
			// A top-level rule is complete
			if above == nil && parent != nil {
				ast = append(ast, parent)
			}
			parent = above
			buffer = buffer[:0]

		// An unquoted `url(…)` is taken as a whole: a `/*` in it is no comment
		case c == '(' && unquotedURLEnd(input, i) >= 0:
			end := unquotedURLEnd(input, i)
			buffer = append(buffer, input[i:end+1]...)
			i = end

		case c == '(':
			open(')', i)
			buffer = append(buffer, '(')

		case c == ')':
			if !inParens() {
				t.fail(i, i, "Missing opening (")
			}
			brackets = brackets[:len(brackets)-1]
			buffer = append(buffer, ')')

		// Skip leading whitespace
		case len(buffer) == 0 && (c == ' ' || c == '\t'):

		default:
			if len(buffer) == 0 {
				bufferStart = i
			}
			buffer = append(buffer, c)
		}
	}

	// What is left at the end of the file
	if len(buffer) > 0 {
		text := string(buffer)
		if text[0] == '@' {
			add(nil, t.parseAtRule(text), bufferStart, len(input))
		} else if len(brackets) == 0 {
			if n := t.parseDeclaration(parent, text, strings.IndexByte(text, ':'), len(text)); n != nil {
				add(parent, n, bufferStart, len(input))
			}
		}
	}

	if len(brackets) > 0 && parent != nil {
		if parent.src != nil {
			defer locate(&Place{t.file, parent.src.Start, parent.src.Start})
		}
		if parent.kind == ruleNode {
			throw("Missing closing } at %s", parent.selector)
		}
		throw("Missing closing } at %s %s", parent.name, parent.params)
	}
	if len(brackets) > 0 {
		unclosed = t.place(outermost, outermost)
	}

	return append(licenses, ast...), unclosed
}

// customPropertyEnd finds the end of the custom property that starts at start:
// the `;` or `}` after it, or the end of the input. It also returns where its
// colon is (-1 when it has none) and where its value ends without the comments
// and whitespace after it, both counted from start.
func (t *cssText) customPropertyEnd(start int) (end, colon, valueEnd int) {
	input := t.string
	colon = -1
	var brackets []byte
	for j := start + 2; j < len(input); j++ {
		c := input[j]
		switch {
		case c == '\\':
			j++
		case c == '\'' || c == '"':
			j = t.parseString(j)
		case c == '/' && j+1 < len(input) && input[j+1] == '*':
			j = t.commentEnd(j)
			continue
		case colon == -1 && c == ':':
			colon = j - start
		case (c == ';' || c == '}') && len(brackets) == 0:
			return j, colon, valueEnd
		case c == '(' && unquotedURLEnd(input, j) >= 0:
			j = unquotedURLEnd(input, j)
		case c == '(' || c == '[' || c == '{':
			if len(brackets) == maxNesting {
				t.fail(j, j, tooDeep)
			}
			brackets = append(brackets, closing(c))
		case c == ')' || c == ']' || c == '}':
			if len(brackets) > 0 && c == brackets[len(brackets)-1] {
				brackets = brackets[:len(brackets)-1]
			}
		}
		if c != ' ' && c != '\t' && c != '\n' && c != '\r' {
			valueEnd = j + 1 - start
		}
	}
	return len(input), colon, valueEnd
}

func (f fixes) parseAtRule(buffer string, nodes ...*node) *node {
	name, params := buffer, ""
	// The shortest at-rule with a body has five characters: `@page`
	for i := len("@page"); i < len(buffer); i++ {
		if c := buffer[i]; c == ' ' || c == '\t' || c == '(' {
			name, params = buffer[:i], trim(buffer[i:])
			break
		}
	}
	if name = trim(name); f.corrected {
		name = lowerLetters(name)
	}
	return atRule(name, params, nodes...)
}

// parseDeclaration returns nil when there is no colon. valueEnd is where the
// value ends when what follows it is only whitespace and comments. parent is what the
// declaration is in.
func (f fixes) parseDeclaration(parent *node, buffer string, colon, valueEnd int) *node {
	if colon == -1 {
		return nil
	}
	n := decl(trim(buffer[:colon]), "")
	value, important := f.withoutImportant(trimValue(slice(buffer, colon+1, valueEnd)))
	if n.important = important && !isEscaped(value, len(value)); n.important {
		n.value = trimValue(value)
	} else {
		n.value = trimValue(buffer[colon+1:])
	}
	if parent == nil || !parent.isPlugin() { // which gets its options as they are written
		n.value = f.wideKeyword(n.value)
	}
	return n
}

func (n *node) isPlugin() bool { return n.kind == atRuleNode && n.name == "@plugin" }

// slice is String.prototype.slice for indexes that are not negative.
func slice(s string, start, end int) string {
	end = min(end, len(s))
	if start >= end {
		return ""
	}
	return s[start:end]
}

// inner is s.slice(start, -1), where start is 1 or behind a word in ASCII. That is how
// the original takes quotes and brackets away, also where something else is in their
// place. Of a character that counts as two in JavaScript a half can stay, which gets
// printed as "\ufffd".
func inner(s string, start int) string {
	if end := len(s) - 1; start <= end && s[0] < utf8.RuneSelf && s[end] < utf8.RuneSelf {
		return s[start:end]
	}
	code := utf16.Encode([]rune(s))
	if end := len(code) - 1; start < end {
		return string(utf16.Decode(code[start:end]))
	}
	return ""
}

// trimValue trims whitespace, but not a space that is escaped, as in
// `--x: \ ;`.
func trimValue(value string) string {
	value = trimStart(value)
	trimmed := trimEnd(value)
	if len(trimmed) < len(value) && isEscaped(value, len(trimmed)) {
		return value[:len(trimmed)+1]
	}
	return trimmed
}

// isEscaped reports whether an odd number of backslashes comes before i.
func isEscaped(value string, i int) bool {
	n := 0
	for i-1-n >= 0 && value[i-1-n] == '\\' {
		n++
	}
	return n%2 == 1
}

// unquotedURLEnd returns the index of the `)` that ends an unquoted `url(…)`, when the
// `(` at i starts one, and else -1. It is a token of its own in CSS:
// https://www.w3.org/TR/css-syntax-3/#consume-ident-like-token
func unquotedURLEnd(input string, i int) int {
	if i < 3 || !strings.EqualFold(input[i-3:i], "url") {
		return -1
	}
	// The name has to start there: `my-url(…)`, `my\+url(…)` and `#url(…)` are none
	if i > 3 {
		c := input[i-4]
		if isIdentByte(c) || c == '\\' || c == '#' || c == '@' || isEscaped(input, i-4) || endsHexEscape(input, i-4) {
			return -1
		}
	}
	for j := i + 1; j < len(input); j++ {
		switch input[j] {
		case '\\':
			j++
		case ')':
			return j
		case '(', '\'', '"':
			return -1 // `url("…")` is a function, and `url(var(--x))` read as one
		}
	}
	return -1
}

// endsHexEscape reports whether the whitespace at i ends an escape, as the space in
// `\31 ` does. It is a part of the escape, so the name goes on after it.
func endsHexEscape(input string, i int) bool {
	switch input[i] {
	case '\n':
		if i > 0 && input[i-1] == '\r' {
			i--
		}
	case ' ', '\t', '\f', '\r':
	default:
		return false
	}
	for j := i - 1; j >= 0 && j >= i-7; j-- {
		if input[j] == '\\' {
			return j < i-1 && !isEscaped(input, j)
		}
		if !isHex(input[j]) {
			return false
		}
	}
	return false
}

// parseString returns the index of the quote that closes the string that
// starts at start, or start when it is not closed.
func (t *cssText) parseString(start int) int {
	input := t.string
	quote := input[start]
	for i := start + 1; i < len(input); i++ {
		c := input[i]
		newline := func(i int) bool {
			return i < len(input) && (input[i] == '\n' ||
				input[i] == '\r' && i+1 < len(input) && input[i+1] == '\n')
		}
		switch {
		case c == '\\':
			i++
		case c == quote:
			return i
		// A string cannot go over the end of a line
		case c == ';' && newline(i+1):
			t.fail(start, i+1, "Unterminated string: %s%c", input[start:i+1], quote)
		case newline(i):
			t.fail(start, i+1, "Unterminated string: %s%c", input[start:i], quote)
		}
	}
	return start
}
