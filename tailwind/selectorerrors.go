package tailwind

// Which selectors postcss-selector-parser refuses. In the stylesheet that ends
// the build. In a class it leaves the class out: what Tailwind takes for one in
// the content can be anything, such as data-[a.b(c)]:flex.

import (
	"fmt"
	"strings"
)

// selToken is a token of postcss-selector-parser's tokenizer. kind is its first
// character, ' ' for white space, '>' for the combinators > + ~ |, '"' for a
// string, 'w' for a word and 'c' for a comment.
type selToken struct {
	kind byte
	text string
}

// selTokens splits a selector. It can have one mistake: an open string or comment.
func selTokens(s string) (tokens []selToken, mistake string) {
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
				return nil, "Unclosed quote"
			}
			i++
		case strings.HasPrefix(s[i:], "/*"):
			kind = 'c'
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				return nil, "Unclosed comment"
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
	return tokens, ""
}

// selectorMistake is what postcss-selector-parser says when it can't parse s, or
// "" if it can. It is that parser without what it makes: the functions have its
// names, and return false where it throws.
func selectorMistake(s string) string {
	if plainSelector(s) {
		return ""
	}
	tokens, mistake := selTokens(s)
	c := &selChecker{tokens: tokens, mistake: mistake}
	for c.mistake == "" && c.i < len(tokens) {
		c.parse(true)
	}
	return c.mistake
}

// plainSelector reports whether s has only names, spaces and combinators, which
// cannot go wrong. Most selectors do.
func plainSelector(s string) bool {
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c >= 0x80:
		case strings.IndexByte("-_.# >+~,", c) >= 0:
		case c == '\\' && i+1 < len(s) && s[i+1] > ' ':
			i++
		case c == ':' && i+1 < len(s) && ('a' <= s[i+1] && s[i+1] <= 'z' || s[i+1] == '-' || s[i+1] == ':'):
		default:
			return false
		}
	}
	return true
}

type selChecker struct {
	tokens []selToken
	i      int
	depth  int // of the parentheses
	// last is the kind of the last node in the selector that is being read,
	// ':' for a pseudo-class and 0 when there is none. comments is set while
	// all of them are comments.
	last     byte
	comments bool
	mistake  string
}

// refuse notes what is wrong, and returns false.
func (c *selChecker) refuse(format string, a ...any) bool {
	c.mistake = fmt.Sprintf(format, a...)
	return false
}

// expected refuses the selector for something that is not there.
func (c *selChecker) expected(what string) bool {
	article := "a"
	if strings.IndexByte("aeiou", what[0]) >= 0 {
		article = "an"
	}
	return c.refuse("Expected %s %s.", article, what)
}

// unexpected refuses the token at c.i.
func (c *selChecker) unexpected() bool {
	return c.refuse(`Unexpected '%s'. Escaping special characters with \ may help.`, c.tokens[c.i].text)
}

// missing is the error of JavaScript for the field of a token after the end.
func (c *selChecker) missing(field int) bool {
	return c.refuse("Cannot read properties of undefined (reading '%d')", field)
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
		return !top || c.expected("opening parenthesis")
	case '[':
		return c.attribute()
	case '$', '^', '=', 'w':
		return c.word()
	case ':':
		for c.kind(0) == ':' {
			c.i++
		}
		if c.kind(0) != 'w' {
			return c.expected("pseudo-class or pseudo-element")
		}
		return c.splitWord(':')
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
	case ']':
		return c.expected("opening square bracket")
	case ';':
		return c.refuse("Expected a backslash preceding the semicolon.")
	}
	return c.unexpected()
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
			return c.unexpected()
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
	case 0:
		return c.missing(0)
	}
	return c.refuse("Unexpected '|'.")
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
				return c.refuse("Misplaced parenthesis.")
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
	if (c.last == ':' || c.last == 0) && c.kind(0) == 0 {
		return c.missing(1)
	}
	if c.last == ':' {
		last, comments := c.last, c.comments
		c.last = 0
		if c.depth++; c.depth > maxSelectorDepth {
			return c.refuse(tooDeep, "parse", maxSelectorDepth)
		}
		for c.kind(0) != 0 && open > 0 {
			if count(); open == 0 {
				c.i++
			} else if !c.parse(false) {
				return false
			}
		}
		c.depth--
		c.last, c.comments = last, comments
		return open == 0 || c.missing(5)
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
	return open == 0 || c.missing(5)
}

func (c *selChecker) attribute() bool {
	c.i++
	start := c.i
	for c.kind(0) != ']' {
		if c.kind(0) == 0 {
			return c.missing(0)
		}
		c.i++
	}
	in := c.tokens[start:c.i]
	c.i++
	if len(in) == 1 && in[0].kind != 'w' {
		return c.expected("attribute")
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
				return c.missing(0)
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
				return c.missing(0)
			case '=':
				hasOperator, last = true, operator
			}
		case '>':
			if t.text != "~" && t.text != "|" {
				break
			}
			switch next(i) {
			case 0:
				return c.missing(0)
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
				return c.refuse("Cannot read properties of undefined (reading 'value')")
			default:
				last = value
			}
		case '"':
			if !hasAttribute || !hasOperator {
				return c.refuse("Expected an attribute followed by an operator preceding the string.")
			}
			text = t.text[1 : len(t.text)-1]
			hasValue, quoted, raws, last = true, true, true, value
		case '=':
			if !hasAttribute {
				return c.refuse(`Expected an attribute, found "=" instead.`)
			}
			if text != "" {
				return c.refuse(`Unexpected "=" found; an operator was already defined.`)
			}
			hasOperator, last = true, operator
		case 'c':
			raws = raws || last != nothing
			continue
		default:
			return c.refuse("Unexpected %q found.", t.text)
		}
		spaced = false
	}
	return c.node('[')
}
