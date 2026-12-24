package scanner

import (
	"iter"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// This file expands braces the way the scanner of the npm package does. It was
// written from what that scanner returns, not from the source of the library
// that it uses.

// expandBraces returns the patterns that one with braces stands for, such as
// `src/{a,b}/*.html` or `page-{1..3}.html`.
//
// Before a brace or a `\`, and inside braces before a `,`, a `\` makes it plain
// text. A pattern with a `\` elsewhere, or with braces that do not match,
// stands for itself, and an empty one for nothing.
func expandBraces(pattern string) []string {
	if pattern == "" {
		return nil
	}
	b := braces{text: pattern}
	if patterns, ok := b.sequence(false); ok {
		return patterns
	}
	return []string{pattern}
}

type braces struct {
	text string
	pos  int
}

// sequence reads up to the end of the pattern, or inside braces up to the `,`
// or `}` that ends the part.
func (b *braces) sequence(inside bool) (patterns []string, ok bool) {
	special := `\{}`
	if inside {
		special = `\{},`
	}

	patterns = []string{""}
	for b.pos < len(b.text) {
		next := []string{""}
		length := strings.IndexAny(b.text[b.pos:], special)
		switch {
		case length < 0:
			length = len(b.text) - b.pos
			fallthrough
		case length > 0:
			next[0] = b.text[b.pos : b.pos+length]
			b.pos += length
		case b.text[b.pos] == '{':
			if next, ok = b.group(); !ok {
				return nil, false
			}
		case b.text[b.pos] == '\\':
			if b.pos+1 == len(b.text) || !strings.Contains(special, b.text[b.pos+1:b.pos+2]) {
				return nil, false
			}
			next[0] = b.text[b.pos+1 : b.pos+2]
			b.pos += 2
		default:
			return patterns, inside
		}

		combined := make([]string, 0, len(patterns)*len(next))
		for _, start := range patterns {
			for _, end := range next {
				combined = append(combined, start+end)
			}
		}
		patterns = combined
	}
	return patterns, !inside
}

// group reads braces and what is in them.
func (b *braces) group() (patterns []string, ok bool) {
	if patterns, length := expandRange(b.text[b.pos:]); length > 0 {
		b.pos += length
		return patterns, true
	}
	for b.text[b.pos] != '}' {
		b.pos++ // the `{` or a `,`
		part, ok := b.sequence(true)
		if !ok {
			return nil, false
		}
		patterns = append(patterns, part...)
	}
	b.pos++
	return patterns, true
}

var (
	numberRange    = lazyregexp.New(`^\{([+-]?[0-9]+)\.\.([+-]?[0-9]+)(?:\.\.([0-9]+))?\}`)
	characterRange = lazyregexp.New(`(?s)^\{([^\\{},.]|\\.)\.\.([^\\{},.]|\\.)(?:\.\.([0-9]+))?\}`)
)

// expandRange returns what a range at the start of the text stands for, such as
// `{1..10}`, `{a..e}` or `{10..0..5}`, and its length.
func expandRange(text string) (parts []string, length int) {
	if m := numberRange.FindStringSubmatch(text); m != nil {
		from, err1 := strconv.ParseInt(m[1], 10, 64)
		to, err2 := strconv.ParseInt(m[2], 10, 64)
		step, ok := rangeStep(m[3], 64)
		if err1 == nil && err2 == nil && ok {
			for n := range steps(from, to, step) {
				parts = append(parts, strconv.FormatInt(n, 10))
			}
			return parts, len(m[0])
		}
	}
	if m := characterRange.FindStringSubmatch(text); m != nil {
		from, _ := utf8.DecodeLastRuneInString(m[1])
		to, _ := utf8.DecodeLastRuneInString(m[2])
		if step, ok := rangeStep(m[3], 32); ok {
			for n := range steps(int64(from), int64(to), step) {
				if utf8.ValidRune(rune(n)) {
					parts = append(parts, string(rune(n)))
				}
			}
			return parts, len(m[0])
		}
	}
	return nil, 0
}

func rangeStep(text string, bits int) (step uint64, ok bool) {
	if text == "" {
		return 1, true
	}
	step, err := strconv.ParseUint(text, 10, bits)
	return max(step, 1), err == nil
}

// steps goes through the numbers of a range, up or down.
func steps(from, to int64, step uint64) iter.Seq[int64] {
	return func(yield func(int64) bool) {
		left := uint64(max(from, to)) - uint64(min(from, to))
		for n := from; yield(n) && left >= step; left -= step {
			if from < to {
				n += int64(step)
			} else {
				n -= int64(step)
			}
		}
	}
}
