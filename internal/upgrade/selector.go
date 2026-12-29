package upgrade

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/classfind"
)

// ClassAt is a class in a selector.
type ClassAt struct {
	Name       string // without escapes
	Start, End int    // of the text with its dot
	compound   int    // where the part between two combinators starts that it is in
}

// ClassesIn lists the classes of a selector, but not those in `:not(…)`.
func ClassesIn(selector string) (classes []ClassAt) {
	compound := 0
	var outer []int // the compounds around the open parentheses
	isAfterCombinator := true
	start := func(i int) {
		if isAfterCombinator {
			compound, isAfterCombinator = i, false
		}
	}
	for i := 0; i < len(selector); {
		switch c := selector[i]; c {
		case ' ', '\t', '\n', '\r', '\f', '>', '+', '~', ',':
			isAfterCombinator = true
			i++
		case '\\':
			start(i)
			i += 2
		case '"', '\'':
			i = endOfString(selector, i)
		case '[':
			start(i)
			for i++; i < len(selector) && selector[i] != ']'; {
				switch selector[i] {
				case '"', '\'':
					i = endOfString(selector, i)
				case '\\':
					i += 2
				default:
					i++
				}
			}
			i++
		case '(':
			if strings.HasSuffix(strings.ToLower(selector[:i]), ":not") {
				i = EndOfParentheses(selector, i)
				continue
			}
			outer = append(outer, compound)
			isAfterCombinator = true
			i++
		case ')':
			if len(outer) > 0 {
				compound, outer = outer[len(outer)-1], outer[:len(outer)-1]
			}
			isAfterCombinator = false
			i++
		case '.':
			start(i)
			end := EndOfName(selector, i+1)
			if end > i+1 {
				classes = append(classes, ClassAt{classfind.Unescape(selector[i+1 : end]), i, end, compound})
			}
			i = max(end, i+1)
		default:
			start(i)
			i++
		}
	}
	return classes
}

// HasClass reports whether a selector goes by a class.
func HasClass(selector, class string) bool {
	return slices.ContainsFunc(ClassesIn(selector), func(c ClassAt) bool { return c.Name == class })
}

// EndOfName returns where the name of a class or the like ends that starts at i.
func EndOfName(text string, i int) int {
	for i < len(text) && isNameByte(text[i]) {
		if text[i] != '\\' {
			i++
			continue
		}
		digits := i + 1
		for digits < len(text) && digits < i+7 && strings.IndexByte("0123456789abcdefABCDEF", text[digits]) >= 0 {
			digits++
		}
		switch {
		case digits == i+1:
			i += 2
		case digits < len(text) && isSpace(text[digits]): // \32 xl is 2xl
			i = digits + 1
		default:
			i = digits
		}
	}
	return min(i, len(text))
}

func isNameByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '\\' || c >= 0x80
}

// endOfString returns where the text goes on after a string that starts at i.
func endOfString(text string, i int) int {
	quote := text[i]
	for i++; i < len(text); i++ {
		switch text[i] {
		case '\\':
			i++
		case quote:
			return i + 1
		}
	}
	return len(text)
}

// EndOfParentheses returns where the text goes on after the parenthesis for the one at i.
func EndOfParentheses(text string, i int) int {
	depth := 0
	for i < len(text) {
		switch text[i] {
		case '\\':
			i++
		case '"', '\'':
			i = endOfString(text, i)
			continue
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				return i + 1
			}
		}
		i++
	}
	return len(text)
}

// nested returns the selector for a rule inside the `@utility` for one of its classes: `&` is
// in its place, and at the start of its compound, so `.a.b` is `&.a` for b. It is false when
// the selector doesn't have the class.
func nested(selector, class string) (string, bool) {
	found := false
	for _, c := range slices.Backward(ClassesIn(selector)) {
		if c.Name == class {
			found = true
			selector = selector[:c.compound] + "&" + selector[c.compound:c.Start] + selector[c.End:]
		}
	}
	return selector, found
}

// SplitList splits a list at its commas, but not at those in parentheses, brackets or strings.
func SplitList(text string, separator byte) (parts []string) {
	start, depth := 0, 0
	for i := 0; i < len(text); {
		switch c := text[i]; {
		case c == '\\':
			i++
		case c == '"' || c == '\'':
			i = endOfString(text, i)
			continue
		case c == '(' || c == '[' || c == '{':
			depth++
		case c == ')' || c == ']' || c == '}':
			depth--
		case c == separator && depth == 0:
			parts = append(parts, text[start:i])
			start = i + 1
		}
		i++
	}
	return append(parts, text[start:])
}
