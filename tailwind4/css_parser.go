package tailwind4

import "strings"

// Port of css-parser.ts.

// parseCSS reads a stylesheet that is not from a file.
func parseCSS(input string) []*node {
	ast, _ := parseSheet(input)
	return ast
}

// parseSheet reads a stylesheet. License comments (`/*! … */`) are kept and come
// first; other comments are dropped. unclosed is the byte with a `(` between the rules
// that nothing closes, or -1. What comes after it is lost then.
func parseSheet(input string) (ast []*node, unclosed int) {
	// Skip a byte order mark
	size := len(input)
	input = strings.TrimPrefix(input, "\uFEFF")
	unclosed = -1

	var licenses []*node
	add := func(parent, n *node) {
		if parent != nil {
			parent.nodes = append(parent.nodes, n)
		} else {
			ast = append(ast, n)
		}
	}

	var stack []*node // the parents above parent
	var parent *node
	var buffer []byte   // what was read since the last node
	var brackets []byte // the brackets that are open, as the ones that close them
	outermost := 0      // where the first of them is
	inParens := func() bool { return len(brackets) > 0 && brackets[len(brackets)-1] == ')' }

	at := func(i int) byte {
		if i < len(input) {
			return input[i]
		}
		return 0
	}

	for i := 0; i < len(input); i++ {
		c := input[i]

		switch {
		// Skip the \r of \r\n
		case c == '\r' && at(i+1) == '\n':

		// The next character is escaped, take both
		case c == '\\':
			buffer = append(buffer, input[i:min(i+2, len(input))]...)
			i++

		// Comments, except those inside strings and custom properties
		case c == '/' && at(i+1) == '*':
			start := i
			if end := strings.Index(input[min(i+2, len(input)):], "*/"); end >= 0 {
				i += 2 + end + 1
			}
			if text := input[start : i+1]; len(text) > 2 && text[2] == '!' {
				licenses = append(licenses, comment(text[2:max(len(text)-2, 2)]))
			}

		// Strings
		case c == '\'' || c == '"':
			end := parseString(input, i)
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
			end, colon, valueEnd := customPropertyEnd(input, i)
			text := input[i:end]
			i = end
			if i < len(input) && input[i] == '}' {
				i-- // the block ends here too
			}
			n := parseDeclaration(text, colon, valueEnd)
			if n == nil {
				throw("Invalid custom property, expected a value")
			}
			add(parent, n)

		// The end of an at-rule without a body, such as `@charset "UTF-8";`
		case c == ';' && len(buffer) > 0 && buffer[0] == '@':
			add(parent, parseAtRule(string(buffer)))
			buffer = buffer[:0]

		// The end of a declaration. Not inside parens: those can be an
		// unquoted `url(data:image/png;base64,…)`
		case c == ';' && !inParens():
			text := string(buffer)
			n := parseDeclaration(text, strings.IndexByte(text, ':'), len(text))
			if n == nil {
				if len(buffer) == 0 {
					continue
				}
				throw("Invalid declaration: `%s`", trim(text))
			}
			add(parent, n)
			buffer = buffer[:0]

		// The start of a block
		case c == '{' && !inParens():
			brackets = append(brackets, '}')
			n := rule(trim(string(buffer)))
			if parent != nil {
				parent.nodes = append(parent.nodes, n)
			}
			stack = append(stack, parent)
			parent = n
			buffer = buffer[:0]

		// The end of a block
		case c == '}' && !inParens():
			if len(brackets) == 0 {
				throw("Missing opening {")
			}
			brackets = brackets[:len(brackets)-1]

			// What is left is a last at-rule or declaration without a `;`
			if len(buffer) > 0 {
				text := string(buffer)
				if text[0] == '@' {
					add(parent, parseAtRule(text))
				} else if parent != nil {
					n := parseDeclaration(text, strings.IndexByte(text, ':'), len(text))
					if n == nil {
						throw("Invalid declaration: `%s`", trim(text))
					}
					add(parent, n)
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

		case c == '(':
			if len(brackets) == 0 {
				outermost = i
			}
			brackets = append(brackets, ')')
			buffer = append(buffer, '(')

		case c == ')':
			if !inParens() {
				throw("Missing opening (")
			}
			brackets = brackets[:len(brackets)-1]
			buffer = append(buffer, ')')

		// Skip leading whitespace
		case len(buffer) == 0 && (c == ' ' || c == '\t'):

		default:
			buffer = append(buffer, c)
		}
	}

	// What is left at the end of the file
	if len(buffer) > 0 {
		text := string(buffer)
		if text[0] == '@' {
			ast = append(ast, parseAtRule(text))
		} else if len(brackets) == 0 {
			if n := parseDeclaration(text, strings.IndexByte(text, ':'), len(text)); n != nil {
				add(parent, n)
			}
		}
	}

	if len(brackets) > 0 && parent != nil {
		if parent.kind == ruleNode {
			throw("Missing closing } at %s", parent.selector)
		}
		throw("Missing closing } at %s %s", parent.name, parent.params)
	}
	if len(brackets) > 0 {
		unclosed = size - len(input) + outermost
	}

	return append(licenses, ast...), unclosed
}

// customPropertyEnd finds the end of the custom property that starts at start:
// the `;` or `}` after it, or the end of the input. It also returns where its
// colon is (-1 when it has none) and where its value ends without the comments
// and whitespace after it, both counted from start.
func customPropertyEnd(input string, start int) (end, colon, valueEnd int) {
	colon = -1
	var brackets []byte
	for j := start + 2; j < len(input); j++ {
		c := input[j]
		switch {
		case c == '\\':
			j++
		case c == '\'' || c == '"':
			j = parseString(input, j)
		case c == '/' && j+1 < len(input) && input[j+1] == '*':
			if k := strings.Index(input[j+2:], "*/"); k >= 0 {
				j += 2 + k + 1
			}
			continue
		case colon == -1 && c == ':':
			colon = j - start
		case (c == ';' || c == '}') && len(brackets) == 0:
			return j, colon, valueEnd
		case c == '(' || c == '[' || c == '{':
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

func parseAtRule(buffer string, nodes ...*node) *node {
	// The shortest at-rule with a body has five characters: `@page`
	for i := len("@page"); i < len(buffer); i++ {
		if c := buffer[i]; c == ' ' || c == '\t' || c == '(' {
			return atRule(trim(buffer[:i]), trim(buffer[i:]), nodes...)
		}
	}
	return atRule(trim(buffer), "", nodes...)
}

// parseDeclaration returns nil when there is no colon. valueEnd is where the
// value ends when what follows it is only whitespace and comments.
func parseDeclaration(buffer string, colon, valueEnd int) *node {
	if colon == -1 {
		return nil
	}
	property := trim(buffer[:colon])

	const important = "!important"
	value := trimValue(slice(buffer, colon+1, valueEnd))
	if bang := len(value) - len(important); strings.HasSuffix(value, important) && !isEscaped(value, bang) {
		n := decl(property, trimValue(value[:bang]))
		n.important = true
		return n
	}
	return decl(property, trimValue(buffer[colon+1:]))
}

// slice is String.prototype.slice for indexes that are not negative.
func slice(s string, start, end int) string {
	end = min(end, len(s))
	if start >= end {
		return ""
	}
	return s[start:end]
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

// parseString returns the index of the quote that closes the string that
// starts at start, or start when it is not closed.
func parseString(input string, start int) int {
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
			throw("Unterminated string: %s%c", input[start:i+1], quote)
		case newline(i):
			throw("Unterminated string: %s%c", input[start:i], quote)
		}
	}
	return start
}
