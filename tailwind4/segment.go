package tailwind4

// Port of utils/segment.ts and utils/is-valid-arbitrary.ts.

// skipString returns the index of the quote that closes the string opened at
// i, or len(s) when it is never closed.
func skipString(s string, i int) int {
	quote := s[i]
	for i++; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case quote:
			return i
		}
	}
	return len(s)
}

// closing maps an opening bracket to the one that closes it.
func closing(c byte) byte {
	switch c {
	case '(':
		return ')'
	case '[':
		return ']'
	}
	return '}'
}

// segment splits a string on a separator, but only outside brackets and
// strings:
//
//	var(--a, 0 0 1px rgb(0, 0, 0)), 0 0 1px rgb(0, 0, 0)
//	       ┬              ┬  ┬    ┬
//	       x              x  x    ╰──────── Split because top-level
//	       ╰──────────────┴──┴───────────── Ignored: inside parens
func segment(input string, separator byte) []string {
	parts := make([]string, 0, 4)
	var buf [16]byte
	stack := buf[:0]
	last := 0
	for i := 0; i < len(input); i++ {
		c := input[i]
		if len(stack) == 0 && c == separator {
			parts = append(parts, input[last:i])
			last = i + 1
			continue
		}
		switch c {
		case '\\':
			i++
		case '\'', '"':
			i = skipString(input, i)
		case '(', '[', '{':
			stack = append(stack, closing(c))
		case ')', ']', '}':
			if len(stack) > 0 && c == stack[len(stack)-1] {
				stack = stack[:len(stack)-1]
			}
		}
	}
	return append(parts, input[last:])
}

// isValidArbitrary reports whether a string can be an arbitrary value: its
// brackets are balanced and it has no `;` outside them.
func (f fixes) isValidArbitrary(input string) bool {
	var buf [16]byte
	stack := buf[:0]
	for i := 0; i < len(input); i++ {
		c := input[i]
		switch c {
		case '\\':
			i++
		case '\'', '"':
			i = skipString(input, i)
		case '(', '[':
			stack = append(stack, closing(c))
		case '{':
			// Not tracked on purpose: `[&{color:red}]:flex` is not valid.
			if f.corrected { // Then also not `[a:{b]`, but `[a:var(--b,{})]` is: #20766
				if len(stack) == 0 {
					return false
				}
				stack = append(stack, closing(c))
			}
		case ')', ']', '}':
			if len(stack) == 0 {
				return false
			}
			if c == stack[len(stack)-1] {
				stack = stack[:len(stack)-1]
			} else if f.corrected || c != '}' {
				return false
			}
		case ';':
			if len(stack) == 0 {
				return false
			}
		}
	}
	return len(stack) == 0
}
