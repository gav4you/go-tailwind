package tailwind

// Which selectors postcss-selector-parser refuses. Tailwind then leaves the
// class out: what it takes for a class in the content can be anything, such as
// data-[a.b(c)]:flex.

import "strings"

// selToken is a token of postcss-selector-parser's tokenizer. kind is its first
// character, ' ' for white space, '>' for the combinators > + ~ |, '"' for a
// string, 'w' for a word and 'c' for a comment.
type selToken struct {
	kind byte
	text string
}

// selTokens splits a selector. ok is false when a string or comment is open.
func selTokens(s string) (tokens []selToken, ok bool) {
	for i := 0; i < len(s); {
		start, kind := i, s[i]
		switch c := s[i]; {
		case strings.IndexByte(" \t\n\r\f", c) >= 0:
			kind = ' '
			for i < len(s) && strings.IndexByte(" \t\n\r\f", s[i]) >= 0 {
				i++
			}
		case strings.IndexByte(">+~|", c) >= 0:
			kind = '>'
			for i < len(s) && strings.IndexByte(">+~|", s[i]) >= 0 {
				i++
			}
		case strings.IndexByte("*&!,=$^[]:;()", c) >= 0:
			i++
		case c == '"' || c == '\'':
			kind = '"'
			for i++; i < len(s) && s[i] != c; i++ {
				if s[i] == '\\' {
					i++
				}
			}
			if i >= len(s) {
				return nil, false
			}
			i++
		case strings.HasPrefix(s[i:], "/*"):
			kind = 'c'
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				return nil, false
			}
			i += end + 4
		case c == '/':
			i++
		default:
			kind = 'w'
			for i < len(s) && strings.IndexByte(" \t\n\r\f>+~|*&!,=$^[]:;()\"'/", s[i]) < 0 {
				if s[i] == '\\' {
					i = consumeEscape(s, i)
				} else {
					i++
				}
			}
		}
		tokens = append(tokens, selToken{kind, s[start:i]})
	}
	return tokens, true
}

// validSelector reports whether postcss-selector-parser can parse s. It is that
// parser without what it makes: the functions have its names, and return false
// where it throws.
func validSelector(s string) bool {
	tokens, ok := selTokens(s)
	c := &selChecker{tokens: tokens}
	for ok && c.i < len(tokens) {
		ok = c.parse(true)
	}
	return ok
}

type selChecker struct {
	tokens []selToken
	i      int
	// last is the kind of the last node in the selector that is being read,
	// ':' for a pseudo-class and 0 when there is none. comments is set while
	// all of them are comments.
	last     byte
	comments bool
}

// kind is the kind of the token n places further on, 0 after the end.
func (c *selChecker) kind(n int) byte {
	if i := c.i + n; i >= 0 && i < len(c.tokens) {
		return c.tokens[i].kind
	}
	return 0
}

func (c *selChecker) pipe(n int) bool {
	return c.kind(n) == '>' && c.tokens[c.i+n].text == "|"
}

func (c *selChecker) node(kind byte) bool {
	c.comments = kind == 'c' && (c.last == 0 || c.comments)
	c.last = kind
	return true
}

func (c *selChecker) parse(top bool) bool {
	switch c.kind(0) {
	case ' ':
		return c.space()
	case 'c', '"':
		c.i++
		return c.node(c.tokens[c.i-1].kind)
	case '(':
		return c.parentheses()
	case ')':
		return !top
	case '[':
		return c.attribute()
	case '$', '^', '=', 'w':
		return c.word()
	case ':':
		for c.kind(0) == ':' {
			c.i++
		}
		return c.kind(0) == 'w' && c.splitWord(':')
	case ',':
		if c.kind(1) != 0 {
			c.last = 0
		}
		c.i++
		return true
	case '*':
		return c.universal()
	case '&':
		c.i++
		return c.pipe(0) || c.node('&')
	case '/', '>':
		return c.combinator()
	}
	return false
}

func (c *selChecker) space() bool {
	before, after := c.kind(-1), c.kind(1)
	if before == 0 || before == ',' || before == '(' || c.last == 0 || c.comments || after == 0 || after == ',' || after == ')' {
		c.i++
		return true
	}
	return c.combinator()
}

func (c *selChecker) combinator() bool {
	if c.pipe(0) {
		return c.namespace()
	}
	spaces := false
	for c.kind(0) == ' ' || c.kind(0) == 'c' {
		spaces = true
		c.i++
	}
	switch c.kind(0) {
	case 0, ',', ')':
		return true
	case '>':
		c.i++
	default:
		if c.kind(0) == '/' && c.kind(1) == 'w' && c.kind(2) == '/' {
			c.i += 3
		} else if !spaces {
			return false
		}
	}
	if c.kind(0) == ' ' {
		c.i++
	}
	return c.node('>')
}

func (c *selChecker) namespace() bool {
	c.i++
	switch c.kind(0) {
	case 'w':
		return c.word()
	case '*':
		return c.universal()
	}
	return false
}

func (c *selChecker) universal() bool {
	c.i++
	if c.pipe(0) {
		return c.namespace()
	}
	return c.node('*')
}

func (c *selChecker) word() bool {
	if c.pipe(1) {
		c.i++
		return c.namespace()
	}
	return c.splitWord('w')
}

// splitWord reads a word such as a.b#c, which is several nodes. first is the
// kind of the first one.
func (c *selChecker) splitWord(first byte) bool {
	word := c.tokens[c.i].text
	for c.i++; c.kind(0) != 0 && strings.IndexByte("$^=w", c.kind(0)) >= 0; c.i++ {
		text := c.tokens[c.i].text
		word += text
		if strings.HasSuffix(text, `\`) && c.kind(1) == ' ' {
			c.i++
			word += c.tokens[c.i].text
		}
	}
	c.node(first)
	for i := 1; i < len(word); i++ {
		if word[i-1] != '\\' && (word[i] == '.' || word[i] == '#' && !strings.HasPrefix(word[i:], "#{")) {
			c.node('w')
			if first == ':' && c.kind(0) == '(' {
				return false
			}
		}
	}
	return true
}

func (c *selChecker) parentheses() bool {
	c.i++
	open := 1
	count := func() {
		switch c.kind(0) {
		case '(':
			open++
		case ')':
			open--
		}
	}
	if c.last == ':' {
		last, comments := c.last, c.comments
		c.last = 0
		for c.kind(0) != 0 && open > 0 {
			if count(); open == 0 {
				c.i++
			} else if !c.parse(false) {
				return false
			}
		}
		c.last, c.comments = last, comments
		return open == 0
	}
	for {
		for c.kind(0) != 0 && open > 0 {
			count()
			c.i++
		}
		if open > 0 || c.last == 0 || c.kind(0) != '(' {
			break
		}
		open = 1
		c.i++
	}
	if c.last == 0 {
		c.node('"')
	}
	return open == 0
}

func (c *selChecker) attribute() bool {
	c.i++
	start := c.i
	for c.kind(0) != ']' {
		if c.kind(0) == 0 {
			return false
		}
		c.i++
	}
	in := c.tokens[start:c.i]
	c.i++
	if len(in) == 1 && in[0].kind != 'w' {
		return false
	}
	next := func(i int) byte {
		if i+1 < len(in) {
			return in[i+1].kind
		}
		return 0
	}
	const (
		nothing = iota
		namespace
		attribute
		operator
		value
		flag
	)
	last := nothing
	var hasNamespace, hasAttribute, hasOperator, hasValue, quoted, raws, spaced bool
	text := "" // of the value
	for i, t := range in {
		switch t.kind {
		case ' ':
			spaced = true
			continue
		case '*':
			switch n := next(i); {
			case n == 0:
				return false
			case n == '=':
				hasOperator, last = true, operator
			case !hasNamespace || last == namespace && !spaced:
				hasNamespace, last = true, namespace
			}
		case '$', '^':
			if t.kind == '$' && last == value {
				text += "$"
				continue
			}
			switch next(i) {
			case 0:
				return false
			case '=':
				hasOperator, last = true, operator
			}
		case '>':
			if t.text != "~" && t.text != "|" {
				break
			}
			switch next(i) {
			case 0:
				return false
			case '=':
				hasOperator, last = true, operator
			default:
				if t.text == "|" && !hasNamespace && !hasAttribute {
					hasNamespace = true
				}
			}
		case 'w':
			switch {
			case next(i) == '>' && in[i+1].text == "|" && i+2 < len(in) && in[i+2].kind != '=' && !hasOperator && !hasNamespace:
				hasNamespace, last = true, namespace
			case !hasAttribute || last == attribute && !spaced:
				hasAttribute, last = true, attribute
			case !hasValue || last == value && !(spaced || quoted):
				text += unesc(t.text)
				raws = raws || unesc(t.text) != t.text
				hasValue, quoted, last = true, false, value
			case quoted || spaced:
				raws = raws || t.text != "i"
				last = flag
			case !raws:
				return false
			default:
				last = value
			}
		case '"':
			if !hasAttribute || !hasOperator {
				return false
			}
			text = t.text[1 : len(t.text)-1]
			hasValue, quoted, raws, last = true, true, true, value
		case '=':
			if !hasAttribute || text != "" {
				return false
			}
			hasOperator, last = true, operator
		case 'c':
			raws = raws || last != nothing
			continue
		default:
			return false
		}
		spaced = false
	}
	return c.node('[')
}
