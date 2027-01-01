package tailwind4

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// Port of utils/is-valid-arbitrary.ts.

// isValidArbitrary reports whether a string can be an arbitrary value: its brackets
// and quotes are balanced, and it has no `;` and no comment outside of them. No class
// name needs a comment, and one that never ends hides the CSS after it.
//
// In the value of a declaration, such as `bg-[…]`, there can be a `/*` in an unquoted
// `url(…)`, where it starts no comment: `bg-[url(/a/*.png)]`. But PostCSS sees one in
// some forms, so these are not valid.
//
// Neither is a `</style`, which ends the element when the CSS stands in a page.
func (f fixes) isValidArbitrary(input string, isDeclarationValue bool) bool {
	var buf [16]byte
	stack := buf[:0]
	at := func(i int) byte {
		if i >= 0 && i < len(input) {
			return input[i]
		}
		return 0
	}
	startsComment := func(i int) bool { return at(i) == '/' && at(i+1) == '*' }

	// How deep the function is in which every `_` stays one, or -1. Those in other
	// places become spaces.
	underscoresStay := -1

	// Whether there is an escape in the word. CSS reads it in the name of a function
	// too: `u\72l(…)` is a `url(…)`. No class name needs that.
	escaped := false

	for i := 0; i < len(input); i++ {
		c := input[i]
		switch c {
		case '\\':
			if i+1 == len(input) {
				return false // it would escape what comes after the value, such as the `;`
			}
			next := input[i+1]
			if startsComment(i + 1) {
				return false // one for PostCSS, though not for CSS
			}
			// `\_` is an underscore in a class name, and no escape in CSS
			if next != '_' {
				escaped = true
			}
			i++
			// One whitespace after a hexadecimal escape belongs to it, and an `_`
			// becomes one: `u\72_l` is `url`
			if isHex(next) {
				for end := i + 5; i < end && isHex(at(i+1)); {
					i++
				}
				if isCSSSpace(at(i+1)) || at(i+1) == '_' {
					i++
				}
			}

		case '\'', '"':
			// A string has to end, and on the same line. Else its quote could go with
			// one in the CSS around it.
			for i++; i < len(input) && input[i] != c; i++ {
				switch input[i] {
				case '\\':
					i++
				case '\n', '\r', '\f':
					return false
				}
			}
			if i >= len(input) {
				return false
			}

		case '(':
			if escaped {
				return false
			}
			stay := isURLWithUnderscores(input[:i])
			underscoreIsSpace := underscoresStay < 0
			if isURLFunction(input[:i]) && !startsWithQuote(input[i+1:], underscoreIsSpace && !stay) {
				// An unquoted `url(…)` ends at the first `)`, whatever is in it. So a
				// quote or a `(` would not mean there what it means here.
				allowed := isDeclarationValue && isPostCSSURL(input, i, underscoreIsSpace)
				for i++; i < len(input) && input[i] != ')'; i++ {
					switch input[i] {
					case '\\':
						if !allowed && startsComment(i+1) {
							return false
						}
						i++
					case '\'', '"', '(':
						return false
					case '/':
						if !allowed && startsComment(i) {
							return false
						}
					}
				}
				if i >= len(input) {
					return false
				}
				break
			}
			if stay && underscoreIsSpace {
				underscoresStay = len(stack)
			}
			stack = append(stack, ')')

		case '[':
			stack = append(stack, ']')

		case '{':
			// Not tracked on purpose: `[&{color:red}]:flex` is not valid.
			if f.corrected { // Then also not `[a:{b]`, but `[a:var(--b,{})]` is: #20766
				if len(stack) == 0 {
					return false
				}
				stack = append(stack, '}')
			}

		case ')', ']', '}':
			if len(stack) == 0 {
				return false
			}
			if c == stack[len(stack)-1] {
				stack = stack[:len(stack)-1]
				if len(stack) == underscoresStay {
					underscoresStay = -1
				}
			} else if f.corrected || c != '}' {
				return false
			}

		case ';':
			if len(stack) == 0 {
				return false
			}

		case '/':
			if startsComment(i) {
				return false
			}
		}

		// The word ends at a character that cannot be in a name, and at an `_`
		if escaped && c != '\\' && !isNameByte(c) {
			escaped = false
		}
	}
	return len(stack) == 0 && !hasStyleEndTag(input)
}

// hasStyleEndTag reports whether there is a `</style` in the input, in any case, also
// with escapes such as `\3c /style` and `<\/style`.
func hasStyleEndTag(input string) bool {
	if !strings.ContainsAny(input, `<\`) {
		return false
	}
	decoded := make([]byte, 0, len(input))
	for i := 0; i < len(input); i++ {
		if input[i] != '\\' {
			decoded = append(decoded, input[i])
			continue
		}
		rest := input[i+1:]
		n := 0
		for n < min(len(rest), 6) && isHex(rest[n]) {
			n++
		}
		switch {
		case n > 0:
			code, _ := strconv.ParseInt(rest[:n], 16, 32)
			decoded = utf8.AppendRune(decoded, rune(code))
			// One whitespace ends the escape, and an `_` becomes one
			if strings.HasPrefix(rest[n:], "\r\n") {
				n += 2
			} else if n < len(rest) && (isCSSSpace(rest[n]) || rest[n] == '_') {
				n++
			}
		// The end of a line behind a backslash is no part of the text
		case strings.HasPrefix(rest, "\r\n"):
			n = 2
		case rest != "" && (rest[0] == '\n' || rest[0] == '\r' || rest[0] == '\f'):
			n = 1
		case rest != "":
			decoded = append(decoded, rest[0])
			n = 1
		}
		i += n
	}
	return strings.Contains(asciiLower(string(decoded)), "</style")
}

// isNameByte reports whether a byte can be in a name, where an `_` stands for a space.
func isNameByte(c byte) bool { return c != '_' && isIdentByte(c) }

// isURLFunction reports whether a `(` behind this text starts a `url(…)` for CSS, as in
// `no-repeat_url(`, but not in `my-url(`. `#url` and `@url` are other things there.
func isURLFunction(before string) bool {
	n := len(before) - 3
	if n < 0 || asciiLower(before[n:]) != "url" {
		return false
	}
	if n == 0 {
		return true
	}
	c := before[n-1]
	return !isNameByte(c) && c != '\\' && c != '#' && c != '@' && (c != '_' || !isEscaped(before, n-1))
}

// isPostCSSURL reports whether the `(` at i starts a `url(…)` for PostCSS too. It does
// at the start of the value and after whitespace, a `(` or a `:`, when the name is in
// lower case and no whitespace comes after the `(`.
func isPostCSSURL(input string, i int, underscoreIsSpace bool) bool {
	start := i - 3
	if input[start:i] != "url" || i+1 < len(input) && isCSSSpace(input[i+1]) {
		return false
	}
	if start == 0 {
		return true
	}
	switch c := input[start-1]; c {
	case '(', ' ', '\t', '\n', '\r', '\f':
		return true
	case ':':
		return !isInAtWord(input[:start-1])
	case '_': // `\\_` becomes `\_`
		return underscoreIsSpace && (start < 2 || input[start-2] != '\\')
	}
	return false
}

// isInAtWord reports whether PostCSS reads what comes after this text as a part of a
// word with an `@`.
func isInAtWord(before string) bool {
	for i := len(before) - 1; i >= 0; i-- {
		switch before[i] {
		case '@':
			return true
		case ' ', '\t', '\n', '\r', '\f', '"', '#', '\'', '(', ')', '/', ';', '[', '\\', ']', '{', '}':
			return false
		}
	}
	return false
}

// isURLWithUnderscores reports whether decodeArbitraryValue leaves each `_` in the function
// of this name, as in `url(…)` and `--my\_url(…)`.
func isURLWithUnderscores(name string) bool {
	n := len(name) - 3
	return n >= 0 && name[n:] == "url" && (n == 0 || !isNameByte(name[n-1]))
}

// startsWithQuote reports whether the argument of a function starts with a quote. CSS
// skips the whitespace before it.
func startsWithQuote(argument string, underscoreIsSpace bool) bool {
	for i := 0; i < len(argument); i++ {
		switch c := argument[i]; {
		case isCSSSpace(c) || c == '_' && underscoreIsSpace:
		default:
			return c == '\'' || c == '"'
		}
	}
	return false
}
