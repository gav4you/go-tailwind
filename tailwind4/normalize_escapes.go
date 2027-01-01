package tailwind4

import "strings"

// Port of normalizeEscapes in canonicalize-candidates.ts.

// normalizeEscapes replaces the escapes in the brackets of a class name that are not
// needed: `bg-[u\72l('a.png')]` is `bg-[url('a.png')]`. It does so for ASCII letters,
// digits and `-` in a name, and only where the CSS stays the same. These stay:
//
//   - `\_`, which is a real `_` in a class name;
//   - escapes in strings, such as `content-['\61']`;
//   - escapes of other characters, such as `\,` and `\)`;
//   - escapes that make a name of something else: `\31 0px` is the name `10px`, but
//     `10px` is a dimension.
func normalizeEscapes(input string) string {
	if !strings.Contains(input, `\`) || !strings.Contains(input, "[") {
		return input
	}
	e := escapes{input: input}
	return e.normalize()
}

type escapes struct {
	input  string
	output strings.Builder
}

// at returns the character at an index, or -1 after the end.
func (e *escapes) at(i int) int {
	if i < 0 || i >= len(e.input) {
		return -1
	}
	return int(e.input[i])
}

func (e *escapes) normalize() string {
	depth := 0              // of the brackets
	var functions []bool    // the open ones, and whether their underscores stay
	inPropertyName := false // of an arbitrary property, whose underscores stay too
	lastName, lastNameEnd := "", -1

	for i := 0; i < len(e.input); {
		c := e.at(i)

		if depth == 0 {
			if c == '\\' {
				end := min(i+2, len(e.input))
				e.output.WriteString(e.input[i:end])
				i = end
				continue
			}
			if c == '[' {
				depth, functions = 1, nil
				// `[color:red]` comes first or after the variants, and a property starts
				// with a-z or `-`, which an escape can become
				previous, next := e.at(i-1), e.at(i+1)
				inPropertyName = (i == 0 || previous == ':' || previous == '!') &&
					(next >= 'a' && next <= 'z' || next == '-' || next == '\\')
			}
			e.output.WriteByte(byte(c))
			i++
			continue
		}

		if c == '\\' || isNameChar(c) {
			// Where an `_` can stay an `_`, one after a hex escape is maybe not its end
			isSpace := !inPropertyName
			for _, keeps := range functions {
				isSpace = isSpace && !keeps
			}
			name, end := e.name(i, isSpace)
			if raw := e.input[i:end]; name != raw && e.keep(raw, name, end) {
				name = raw
			}
			if end == i { // a `\` at the end, which is no escape
				name = e.input[i : i+1]
				end++
			}
			e.output.WriteString(name)
			lastName, lastNameEnd = name, end
			i = end
			continue
		}

		switch c {
		case '\'', '"':
			end := min(skipString(e.input, i)+1, len(e.input))
			e.output.WriteString(e.input[i:end])
			i = end
			continue
		case '[':
			depth++
		case ']':
			depth--
		case ':':
			inPropertyName = false
		case '(':
			functions = append(functions, lastNameEnd == i && keepsUnderscores(lastName))
		case ')':
			if len(functions) > 0 {
				functions = functions[:len(functions)-1]
			}
		}
		e.output.WriteByte(byte(c))
		i++
	}
	return e.output.String()
}

// name returns the name at start without the escapes that it does not need, and where it
// ends in the input.
func (e *escapes) name(start int, underscoreIsSpace bool) (string, int) {
	var output strings.Builder

	// The first two characters of the new name, or a `\` for an escape. They say whether
	// it is a name or a number such as `10px`.
	first, second := -1, -1

	// The last escape that stays has hex digits and no whitespace after them, so another
	// hex digit would become a part of it
	openHexEscape := false

	i := start
	for i < len(e.input) {
		c := e.at(i)
		code := c
		if c == '\\' {
			escapeStart := i
			next := e.at(i + 1)
			if next < 0 {
				break
			}
			decoded, isHex, terminated, certain := next, isHexDigit(next), true, true
			if isHex {
				// Up to 6 digits, and one whitespace, which can still be an `_`
				end := i + 1
				decoded = 0
				for end < i+7 && isHexDigit(e.at(end)) {
					decoded = decoded<<4 | hexValue(e.at(end))
					end++
				}
				terminated = end-i-1 == 6
				i = end
				if after := e.at(i); isCSSSpace(after) {
					i++
					terminated = true
				} else if after == '_' {
					i++
					terminated, certain = true, underscoreIsSpace
				}
			} else {
				i = min(i+2, len(e.input))
			}

			replace := certain && isASCIINameChar(decoded) && !(openHexEscape && isHexDigit(decoded))
			if replace {
				switch {
				case first < 0 && isDigit(byte(decoded)):
					replace = false
				case first < 0 && decoded == '-': // `\-1` is not `-1`
					after := e.at(i)
					replace = isLetter(after) || after == '-' || after == '\\' || after >= 0x80
				case first >= 0:
					// `1\65 3` is 1 with the unit e3, but `1e3` is 1000
					if second >= 0 {
						replace = startsName(first, second)
					} else {
						replace = startsName(first, decoded)
					}
				}
			}
			if replace {
				output.WriteByte(byte(decoded))
				code = decoded
				openHexEscape = false
			} else {
				output.WriteString(e.input[escapeStart:i])
				code = '\\'
				openHexEscape = isHex && !terminated
			}
		} else if isNameChar(c) {
			output.WriteByte(byte(c))
			openHexEscape = false
			i++
		} else {
			break
		}
		if first < 0 {
			first = code
		} else if second < 0 {
			second = code
		}
	}
	return output.String(), i
}

// keep reports whether a name has to stay as it was, although it has escapes that could
// be replaced.
func (e *escapes) keep(raw, name string, end int) bool {
	// `-->` and `<!--` mean something of their own
	if name == "--" && e.at(end) == '>' {
		return true
	}
	if strings.HasPrefix(name, "--") && strings.HasSuffix(e.output.String(), "<!") {
		return true
	}
	// In `url(…)` an `_` stays, but not in `u\72l(…)`
	return e.at(end) == '(' && keepsUnderscores(name) && !keepsUnderscores(raw) && e.hasUnderscore(end)
}

// keepsUnderscores reports whether an `_` in a function with this name can stay one when
// the class name is decoded, as in `url(…)` or `no-repeat_url(…)`.
func keepsUnderscores(name string) bool {
	return strings.HasSuffix(name, "url") || strings.HasSuffix(name, "var") || strings.HasSuffix(name, "theme")
}

// hasUnderscore reports whether the function with the `(` at i has an `_` in it, also in
// strings.
func (e *escapes) hasUnderscore(i int) bool {
	depth := 0
	for ; i < len(e.input); i++ {
		switch c := e.input[i]; c {
		case '\\':
			i++
		case '\'', '"':
			end := min(skipString(e.input, i), len(e.input))
			for j := i + 1; j < end; j++ {
				if e.input[j] == '\\' {
					j++
				} else if e.input[j] == '_' {
					return true
				}
			}
			i = end
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				return false
			}
		case '_':
			return true
		}
	}
	return false
}

// startsName reports whether a name that starts with two characters is one, and not a
// number such as `10px` or `-1`. A `\` is an escape.
func startsName(first, second int) bool {
	if first == '-' {
		return isLetter(second) || second == '-' || second == '\\' || second >= 0x80
	}
	return isLetter(first) || first == '\\' || first >= 0x80
}

func isNameChar(c int) bool { return isASCIINameChar(c) || c >= 0x80 }

func isASCIINameChar(c int) bool {
	return isLetter(c) || c >= '0' && c <= '9' || c == '-'
}

func isLetter(c int) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func isHexDigit(c int) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func hexValue(c int) int {
	if c <= '9' {
		return c - '0'
	}
	return c&0xf + 9
}

func isCSSSpace[char byte | int](c char) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\f' || c == '\r'
}
