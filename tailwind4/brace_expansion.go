package tailwind4

import (
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Port of utils/brace-expansion.ts.

var numericalRange = lazyregexp.New(`^(-?[0-9]+)\.\.(-?[0-9]+)(?:\.\.(-?[0-9]+))?$`)

// expandBraces expands a pattern such as `{hover:,}p-{1..3}` to everything it
// stands for.
func (b *budget) expandBraces(pattern string) []string { return b.expand(pattern, false) }

// expand is expandBraces with a choice of the order. It is the one of the npm package, which
// starts with all of the first braces for one of the last, or the one that people expect.
func (b *budget) expand(pattern string, inOrder bool) []string {
	checkNesting(pattern)

	// The text before each `{…}`, and what that stands for
	type group struct {
		before string
		parts  []string
	}
	var groups []group
	for {
		index := strings.IndexByte(pattern, '{')
		if index < 0 {
			break
		}
		before, rest := pattern[:index], pattern[index:]

		// Find the matching closing brace
		end := -1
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
			end = strings.LastIndexByte(rest, '}')
		}
		if end < 0 {
			throw("The pattern `%s` is not balanced.", pattern)
		}

		inside := rest[1:end]
		parts := segment(inside, ',')
		if m := numericalRange.FindStringSubmatch(inside); m != nil {
			parts = b.expandRange(m[1], m[2], m[3])
		}
		var expanded []string
		for _, part := range parts {
			expanded = append(expanded, b.expand(part, inOrder)...)
		}
		groups = append(groups, group{before, expanded})
		pattern = rest[end+1:]
	}

	result := []string{pattern}
	for _, g := range slices.Backward(groups) {
		var longer []string
		add := func(part, tail string) {
			b.spend(nodeSize + int64(len(g.before)+len(part)+len(tail)))
			longer = append(longer, g.before+part+tail)
		}
		if inOrder {
			for _, part := range g.parts {
				for _, tail := range result {
					add(part, tail)
				}
			}
		} else {
			for _, tail := range result {
				for _, part := range g.parts {
					add(part, tail)
				}
			}
		}
		result = longer
	}
	return result
}

// expandRange lists the numbers of a range such as `10..100..10`.
func (b *budget) expandRange(from, to, by string) []string {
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
		b.spend(nodeSize)
		result = append(result, numberString(i))
	}
	return result
}
