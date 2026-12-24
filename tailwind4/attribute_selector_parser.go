package tailwind4

// Port of attribute-selector-parser.ts.

// attributeSelector is a parsed `[attribute operator "value" sensitivity]`.
type attributeSelector struct {
	attribute   string
	operator    string // empty without a value
	quote       string // empty when the value has no quotes
	value       string
	sensitivity string // "i", "s" or empty
}

// parseAttributeSelector returns nil when the input is not a valid attribute
// selector.
func parseAttributeSelector(input string) *attributeSelector {
	if len(input) == 0 || input[0] != '[' || input[len(input)-1] != ']' {
		return nil
	}
	i, end := 1, len(input)-1
	skipSpace := func() {
		for i < len(input) && isASCIISpace(input[i]) {
			i++
		}
	}

	// Name: `[   data-foo   =value]`
	//            ^^^^^^^^
	skipSpace()
	start := i
	for ; i < end; i++ {
		if input[i] == '\\' {
			i++
		} else if !isIdentByte(input[i]) {
			break
		}
	}
	if start == i {
		return nil
	}
	s := &attributeSelector{attribute: slice(input, start, i)}

	skipSpace()
	if i == end {
		return s
	}

	// Operator: `[data-foo*=value]`
	//                     ^^
	at := func(i int) byte {
		if i < len(input) {
			return input[i]
		}
		return 0
	}
	switch c := at(i); {
	case c == '=':
		s.operator = "="
		i++
	case (c == '~' || c == '|' || c == '^' || c == '$' || c == '*') && at(i+1) == '=':
		s.operator = input[i : i+2]
		i += 2
	default:
		return nil
	}

	skipSpace()
	if i == end {
		return nil // an operator without a value
	}

	// Value: `[data-foo="value"]` or `[data-foo=value]`
	if c := at(i); c == '\'' || c == '"' {
		s.quote = input[i : i+1]
		i++
		start = i
		for j := i; j < end; j++ {
			if input[j] == c {
				i = j + 1
			} else if input[j] == '\\' {
				j++
			}
		}
		s.value = slice(input, start, i-1)
	} else {
		start = i
		for i < end && !isASCIISpace(input[i]) {
			i++
		}
		s.value = slice(input, start, i)
	}

	skipSpace()
	if i == end {
		return s
	}

	// Sensitivity: `[data-foo=value i]`
	//                                ^
	switch at(i) {
	case 'i', 'I':
		s.sensitivity = "i"
	case 's', 'S':
		s.sensitivity = "s"
	default:
		return nil
	}
	i++
	skipSpace()
	if i != end {
		return nil
	}
	return s
}

func isASCIISpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}
