package scanner

import (
	"slices"
	"strings"
)

// This file is a port of the Rust library fast-glob, which Tailwind's scanner
// uses to match a file with the pattern of a source.

// matchPattern tells whether a path matches a pattern. Both start with a `/`.
func matchPattern(pattern, path string) bool {
	m := matcher{pattern: pattern, path: path}
	return m.match(position{})
}

type matcher struct {
	pattern, path string
	braces        []brace // those that the position is in
}

// A brace is a `{` in the pattern, and the start of the alternative that is
// being tried.
type brace struct{ start, alternative int }

// A position is how far the pattern and the path have been compared.
type position struct {
	pattern, path, depth int

	// Where to go on when the rest does not match, with one more character for
	// the last `*` or one more folder for the last `**`
	star, folders struct{ pattern, path, depth int }
}

// match compares the rest of the pattern with the rest of the path.
func (m *matcher) match(at position) bool {
	for at.pattern < len(m.pattern) || at.path < len(m.path) {
		if at.pattern < len(m.pattern) {
			c := m.pattern[at.pattern]
			switch {
			case c == '*':
				m.wildcard(&at)
				continue
			case c == '{':
				i := slices.IndexFunc(m.braces, func(b brace) bool { return b.start == at.pattern })
				if i < 0 {
					return m.alternatives(at)
				}
				at.pattern = m.braces[i].alternative
				at.depth++
				continue
			case (c == ',' || c == '}') && at.depth > 0:
				m.skipAlternatives(&at)
				continue
			case at.path == len(m.path):
				// Nothing is left that it could match
			case c == '?':
				if m.path[at.path] != '/' {
					at.pattern++
					at.path++
					continue
				}
			case c == '[':
				matches, ok := m.class(&at)
				if !ok {
					return false
				}
				if matches {
					at.path++
					continue
				}
			default:
				c, ok := m.character(&at)
				if !ok {
					return false
				}
				if c == m.path[at.path] {
					at.path++
					if c == '/' {
						at.star = at.folders
					}
					continue
				}
			}
		}
		if at.star.path == 0 || at.star.path > len(m.path) {
			return false
		}
		at.pattern, at.path, at.depth = at.star.pattern, at.star.path, at.star.depth
	}
	return true
}

// character reads a character of the pattern, which can have a `\` before it.
func (m *matcher) character(at *position) (c byte, ok bool) {
	c = m.pattern[at.pattern]
	at.pattern++
	if c != '\\' {
		return c, true
	}
	if at.pattern == len(m.pattern) {
		return 0, false
	}
	c = m.pattern[at.pattern]
	at.pattern++
	switch c {
	case 'b':
		c = '\b'
	case 'n':
		c = '\n'
	case 'r':
		c = '\r'
	case 't':
		c = '\t'
	}
	return c, true
}

// wildcard reads a `*` or `**`. It matches nothing at first.
func (m *matcher) wildcard(at *position) {
	double := strings.HasPrefix(m.pattern[at.pattern:], "**")
	if double {
		// `**/**` is the same as `**`
		for strings.HasPrefix(m.pattern[at.pattern+2:], "/**/") || m.pattern[at.pattern+2:] == "/**" {
			at.pattern += 3
		}
	}
	at.star.pattern, at.star.path, at.star.depth = at.pattern, at.path+1, at.depth

	at.pattern++
	if double {
		at.pattern++
		end := at.pattern == len(m.pattern)
		// It stands for folders only if it is a part of the path by itself
		if (at.pattern < 3 || m.pattern[at.pattern-3] == '/') && (end || m.pattern[at.pattern] == '/') {
			if !end {
				at.pattern++
			}
			if at.path == len(m.path) {
				at.star.path++
				return
			}
			next := strings.IndexByte(m.path[at.path:], '/')
			switch {
			case next >= 0:
				at.star.path = at.path + next + 1
			case end:
				at.star.path = len(m.path)
			default:
				at.star.path = len(m.path) + 1
			}
			at.folders = at.star
			return
		}
	}
	if at.path < len(m.path) && m.path[at.path] == '/' {
		at.star = at.folders
	}
}

// class reads a `[…]` and tells whether the next character of the path is one
// of it.
func (m *matcher) class(at *position) (matches, ok bool) {
	at.pattern++
	negated := false
	if at.pattern < len(m.pattern) && (m.pattern[at.pattern] == '^' || m.pattern[at.pattern] == '!') {
		negated = true
		at.pattern++
	}
	c := m.path[at.path]
	for first := true; at.pattern < len(m.pattern) && (first || m.pattern[at.pattern] != ']'); first = false {
		low, ok := m.character(at)
		if !ok {
			return false, false
		}
		high := low
		if at.pattern+1 < len(m.pattern) && m.pattern[at.pattern] == '-' && m.pattern[at.pattern+1] != ']' {
			at.pattern++
			if high, ok = m.character(at); !ok {
				return false, false
			}
		}
		matches = matches || low <= c && c <= high
	}
	if at.pattern == len(m.pattern) {
		return false, false
	}
	at.pattern++
	return matches != negated, true
}

// alternatives tries the alternatives in braces.
func (m *matcher) alternatives(at position) bool {
	depth, inClass := 0, false
	start, alternative := at.pattern, 0
	try := func() bool {
		m.braces = append(m.braces, brace{start, alternative})
		next := at
		next.pattern, next.depth = alternative, len(m.braces)
		matches := m.match(next)
		m.braces = m.braces[:len(m.braces)-1]
		return matches
	}
	for i := start; i < len(m.pattern); i++ {
		switch c := m.pattern[i]; {
		case c == '{' && !inClass:
			depth++
			if depth == 1 {
				alternative = i + 1
			}
		case c == '}' && !inClass:
			depth--
			if depth == 0 {
				return try()
			}
		case c == ',' && depth == 1:
			if try() {
				return true
			}
			alternative = i + 1
		case c == '[':
			inClass = true
		case c == ']':
			inClass = false
		case c == '\\':
			i++
		}
	}
	return false
}

// skipAlternatives goes to the end of the braces, after an alternative that
// matches.
func (m *matcher) skipAlternatives(at *position) {
	inClass := false
	for ; at.pattern < len(m.pattern); at.pattern++ {
		switch c := m.pattern[at.pattern]; {
		case c == '{' && !inClass:
			at.depth++
		case c == '}' && !inClass:
			at.depth--
			if at.depth == 0 {
				at.pattern++
				return
			}
		case c == '[':
			inClass = true
		case c == ']':
			inClass = false
		case c == '\\':
			at.pattern++
		}
	}
	at.pattern = len(m.pattern)
}
