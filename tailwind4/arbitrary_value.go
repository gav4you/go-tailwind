package tailwind4

import (
	"bytes"
	"slices"
	"strings"
)

// Port of utils/decode-arbitrary-value.ts and utils/math-operators.ts.

// decodeArbitraryValue turns what stands between the brackets of a class name
// into CSS: underscores become spaces and math gets its whitespace.
func (f fixes) decodeArbitraryValue(input string) string {
	if strings.IndexByte(input, '(') < 0 {
		return underscoresToSpaces(input)
	}
	ast := f.parseValue(input)
	f.decodeUnderscores(ast)
	return addWhitespaceAroundMathOperators(valueToCSS(ast))
}

var underscores = strings.NewReplacer(`\_`, "_", "_", " ")

// underscoresToSpaces converts `_` to a space and `\_` to `_`.
func underscoresToSpaces(input string) string { return underscores.Replace(input) }

// unescapeUnderscores only converts `\_` to `_`.
func unescapeUnderscores(input string) string {
	return strings.ReplaceAll(input, `\_`, "_")
}

func (f fixes) decodeUnderscores(ast []*valueNode) {
	for _, n := range ast {
		if n.kind != functionValue {
			n.value = underscoresToSpaces(n.value)
			continue
		}
		switch name := n.value; {
		case name == "url" || strings.HasSuffix(name, "_url"):
			// Underscores inside `url()` stay
			n.value = underscoresToSpaces(name)
		case name == "var" || strings.HasSuffix(name, "_var"),
			name == "theme" || strings.HasSuffix(name, "_theme"),
			f.corrected && (calls(name, "var") || calls(name, "theme")):
			n.value = underscoresToSpaces(name)
			rest := n.nodes
			if len(rest) > 0 && rest[0].kind == wordValue {
				// and so do those in the name of a variable
				rest[0].value = unescapeUnderscores(rest[0].value)
				rest = rest[1:]
			}
			f.decodeUnderscores(rest)
		default:
			n.value = underscoresToSpaces(name)
			f.decodeUnderscores(n.nodes)
		}
	}
}

var mathFunctions = []string{
	"abs", "acos", "asin", "atan", "atan2", "calc", "clamp", "cos", "exp", "hypot", "log",
	"max", "min", "mod", "pow", "rem", "round", "sign", "sin", "sqrt", "tan",
}

func isMathFunction(name string) bool { return slices.Contains(mathFunctions, asciiLower(name)) }

// identStart returns where the identifier that ends at end starts.
func identStart(input string, end int) int {
	for end > 0 && isIdentByte(input[end-1]) {
		end--
	}
	return end
}

// hasMathFunction reports whether a value calls a math function.
func hasMathFunction(input string) bool {
	for i := 1; i < len(input); i++ {
		// `--my-calc(…)` is none
		if input[i] == '(' && isMathFunction(input[identStart(input, i):i]) {
			return true
		}
	}
	return false
}

// startsMathFunction reports whether the name of a math function at start is that of a
// function. A `-` before it can be an operator (`1px-min(…)`) or a sign (`-min(…)`), or
// it is a part of a name (`--my-calc(…)`).
func startsMathFunction(input string, start int) bool {
	if start == 0 {
		return true
	}
	if input[start-1] != '-' {
		return !isIdentByte(input[start-1])
	}
	return !strings.HasPrefix(input[identStart(input, start-1):], "--")
}

func addWhitespaceAroundMathOperators(input string) string {
	if !slices.ContainsFunc(mathFunctions, func(name string) bool { return strings.Contains(input, name) }) {
		return input
	}

	result := make([]byte, 0, len(input)+16)
	var format []bool // for every open paren, whether it is part of a math function
	formatting := func() bool { return len(format) > 0 && format[len(format)-1] }

	// Where the last character of a number with its unit is, -1 outside one
	valuePos, lastValuePos := -1, -1

	for i := 0; i < len(input); i++ {
		c := input[i]

		switch {
		case isDigit(c), valuePos >= 0 && (c == '%' || isLower(c) || isUpper(c)):
			valuePos = i
		default:
			lastValuePos, valuePos = valuePos, -1
		}

		switch {
		// What is escaped and what is in quotes stays as it is
		case c == '\\':
			result = append(result, input[i:min(i+2, len(input))]...)
			i++

		case c == '\'' || c == '"':
			end := min(skipString(input, i)+1, len(input))
			result = append(result, input[i:end]...)
			i = end - 1

		case c == '(':
			result = append(result, c)
			start := i
			for start > 0 && (isDigit(input[start-1]) || isLower(input[start-1]) || isUpper(input[start-1])) {
				start--
			}
			name := input[start:i]
			// Parens without a name belong to the function they are in
			format = append(format, isMathFunction(name) && startsMathFunction(input, start) || formatting() && name == "")

		case c == ')':
			result = append(result, c)
			if len(format) > 0 {
				format = format[:len(format)-1]
			}

		case c == ',' && formatting():
			result = append(result, ", "...)

		case c == ' ' && formatting() && len(result) > 0 && result[len(result)-1] == ' ':
			// Skip repeated whitespace

		case isOperator(c) && formatting():
			trimmed := bytes.TrimRightFunc(result, isJSSpace)
			prev, prevPrev, next := byte(0), byte(0), byte(0)
			if len(trimmed) > 0 {
				prev = trimmed[len(trimmed)-1]
			}
			if len(trimmed) > 1 {
				prevPrev = trimmed[len(trimmed)-2]
			}
			if i+1 < len(input) {
				next = input[i+1]
			}
			switch {
			case (prev == 'e' || prev == 'E') && isDigit(prevPrev), // `-3.4e-2`
				isOperator(prev),
				prev == '(' || prev == ',': // the start of an argument
				result = append(result, c)
			case i > 0 && input[i-1] == ' ':
				result = append(result, c, ' ')
			case isDigit(prev), isDigit(next),
				prev == ')', next == '(',
				isOperator(next),
				lastValuePos >= 0 && lastValuePos == i-1:
				result = append(result, ' ', c, ' ')
			default:
				result = append(result, c)
			}

		default:
			result = append(result, c)
		}
	}
	return string(result)
}

func isOperator(c byte) bool { return c == '+' || c == '*' || c == '/' || c == '-' }
