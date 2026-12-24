package tailwind4

import (
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Port of utils/brace-expansion.ts.

var numericalRange = lazyregexp.New(`^(-?[0-9]+)\.\.(-?[0-9]+)(?:\.\.(-?[0-9]+))?$`)

// expandBraces expands a pattern such as `{hover:,}p-{1..3}` to everything it
// stands for.
func expandBraces(pattern string) []string {
	index := strings.IndexByte(pattern, '{')
	if index < 0 {
		return []string{pattern}
	}
	pre, rest := pattern[:index], pattern[index:]

	// Find the matching closing brace
	end := strings.LastIndexByte(rest, '}')
	depth := 0
	for i := 0; i < len(rest); i++ {
		if rest[i] == '{' {
			depth++
		} else if rest[i] == '}' {
			if depth--; depth == 0 {
				end = i
				break
			}
		}
	}
	if end < 0 {
		throw("The pattern `%s` is not balanced.", pattern)
	}

	inside, post := rest[1:end], rest[end+1:]
	parts := segment(inside, ',')
	if m := numericalRange.FindStringSubmatch(inside); m != nil {
		parts = expandRange(m[1], m[2], m[3])
	}
	var expanded []string
	for _, part := range parts {
		expanded = append(expanded, expandBraces(part)...)
	}

	var result []string
	for _, tail := range expandBraces(post) {
		for _, part := range expanded {
			result = append(result, pre+part+tail)
		}
	}
	return result
}

// expandRange lists the numbers of a range such as `10..100..10`.
func expandRange(from, to, by string) []string {
	start, end := toNumber(from), toNumber(to)
	step := 1.0
	if by != "" {
		step = toNumber(by)
		if step == 0 {
			throw("Step cannot be zero in sequence expansion.")
		}
	}
	increasing := start < end
	if increasing != (step > 0) {
		step = -step
	}
	var result []string
	for i := start; increasing && i <= end || !increasing && i >= end; i += step {
		result = append(result, numberString(i))
	}
	return result
}
