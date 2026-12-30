package prettiercss

import (
	"errors"
	"slices"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Port of postcss-values-parser 2.0.1 (lib/tokenize.js and lib/parser.js, with the option
// "loose"), and of src/language-css/parse/parse-value.js, which puts what is in
// parentheses and between commas into groups.

// value is a node of a value: a type of postcss-values-parser, or one of the groups.
type value struct {
	kind valueKind
	text string // node.value
	unit string // of a number
	// before is raws.before. hasBefore is false for a group, which has no raws.
	before    string
	hasBefore bool
	quote     string // of a string
	source    string // of a comment, all of it
	inline    bool   // it is a comment that begins with "//"
	// line is where it starts, counted from the first line of the value.
	line int
	// index is sourceIndex, and end is source.end, as an offset in the value. A function
	// ends behind its name.
	index, end int

	group       *value   // of a function, or of a value
	open, close *value   // of parentheses
	groups      []*value // of a group
	selector    *selector
	parent      *value
}

type valueKind uint8

const (
	valueRoot valueKind = iota // "root" and "value" in one
	wordValue
	atWordValue
	numberValue
	stringValue
	functionValue
	operatorValue
	colonValue
	commaValue
	commentValue
	unicodeRangeValue
	parenValue
	commaGroup // what is between two commas
	parenGroup // what is in parentheses, or all if there are commas
	textValue  // the text in url()
	selectorValue
)

type valueToken struct {
	kind               byte // 's' space, 'w' word, '@' atword, '"' string, '/' comment, 'o' operator, 'u' unicoderange, or itself
	text               string
	line, column       int
	endLine, endColumn int
	pos                int
}

var (
	errValue = errors.New("the value has a syntax error")

	valueAtEndRe   = lazyregexp.New(`[ \n\t\r{()'"\\;,/]`)
	valueWordEndRe = lazyregexp.New(`[ \n\t\r(){}*:;@!&'"+|~>,\[\]\\]|/\*`)
	valueNumEndRe  = lazyregexp.New(`[ \n\t\r(){}*:;@!&'"\-+|~>,\[\]\\]|/`)
	valueNumberRe  = lazyregexp.New(`^[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?`)
	hexColorRe     = lazyregexp.New(`^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)
)

func isSpace(c byte) bool { return c == ' ' || c == '\n' || c == '\t' || c == '\r' || c == '\f' }

func isAlphaNum(c byte) bool {
	return isDigit(c) || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

func tokenizeValue(css string) ([]valueToken, error) {
	var tokens []valueToken
	line, offset := 1, -1
	parens, inURL := 0, false
	next := 0
	// at is css.charCodeAt, with 0 for what is behind the end
	at := func(i int) byte {
		if i < len(css) {
			return css[i]
		}
		return 0
	}
	for pos := 0; pos < len(css); pos++ {
		push := func(kind byte, end int) { // end is exclusive
			tokens = append(tokens, valueToken{kind, css[pos:end], line, pos - offset, line, next - offset, pos})
		}
		// until finds the last character of the word that starts at pos
		until := func(end *lazyregexp.Regexp, from int) int {
			if from < len(css) {
				if m := end.FindStringIndex(css[from:]); m != nil {
					return from + m[0] - 1
				}
			}
			return len(css) - 1
		}
		c := css[pos]
		if c == '\n' {
			offset = pos
			line++
		}
		switch c {
		case '\n', ' ', '\t', '\r', '\f':
			for next = pos + 1; next < len(css) && isSpace(css[next]); next++ {
				if css[next] == '\n' {
					offset = next
					line++
				}
			}
			push('s', next)
			pos = next - 1
		case ':', ',':
			next = pos + 1
			push(c, next)
		case '{', '}':
			push('w', pos+1)
			tokens[len(tokens)-1].kind = c
		case '(':
			parens++
			inURL = !inURL && parens == 1 && len(tokens) > 0 &&
				tokens[len(tokens)-1].kind == 'w' && tokens[len(tokens)-1].text == "url"
			push(c, pos+1)
		case ')':
			parens--
			inURL = inURL && parens > 0
			push(c, pos+1)
		case '\'', '"':
			for next = pos + 1; ; next++ {
				i := strings.IndexByte(css[next:], c)
				if i < 0 {
					return nil, errValue
				}
				next += i
				escaped := false
				for before := next; before > 0 && css[before-1] == '\\'; before-- {
					escaped = !escaped
				}
				if !escaped {
					break
				}
			}
			push('"', next+1)
			pos = next
		case '@':
			next = until(valueAtEndRe, pos+1)
			push('@', next+1)
			pos = next
		case '\\':
			next = pos
			push('w', pos+1)
		case '+', '-', '*':
			next = pos + 1
			if c == '-' && at(next) == '-' {
				next++
				push('w', next)
			} else {
				push('o', next)
			}
			pos = next - 1
		default:
			switch {
			case c == '/' && (at(pos+1) == '*' || !inURL && at(pos+1) == '/'):
				end := len(css) // of the comment
				if at(pos+1) == '*' {
					i := strings.Index(css[pos+2:], "*/")
					if i < 0 {
						return nil, errValue
					}
					end = pos + 2 + i + 2
					next = end - 1
				} else if i := strings.IndexByte(css[pos+2:], '\n'); i >= 0 {
					end = pos + 2 + i
					next = end - 1
				} else {
					next = len(css)
				}
				content := css[pos:end]
				endLine, endOffset := line, offset
				if n := strings.Count(content, "\n"); n > 0 {
					endLine += n
					endOffset = next - (len(content) - strings.LastIndexByte(content, '\n') - 1)
				}
				tokens = append(tokens, valueToken{'/', content, line, pos - offset, endLine, next - endOffset, pos})
				line, offset = endLine, endOffset
				pos = next
			case c == '#' && !isAlphaNum(at(pos+1)):
				next = pos + 1
				push('#', next)
			case (c == 'u' || c == 'U') && at(pos+1) == '+':
				for next = pos + 3; next < len(css) && isUnicodeRange(css[next]); next++ {
				}
				next = min(next, len(css)) // the token's text ends there
				push('u', next)
				pos = next - 1
			case c == '/':
				next = pos + 1
				push('o', next)
			default:
				end := valueWordEndRe
				if isDigit(c) {
					end = valueNumEndRe
				}
				next = until(end, pos+1)
				// A number with an exponent
				if (isDigit(c) || c == '.') && (at(next) == 'e' || at(next) == 'E') &&
					(at(next+1) == '-' || at(next+1) == '+') && isDigit(at(next+2)) {
					next = until(valueNumEndRe, next+2)
				}
				push('w', next+1)
				pos = next
			}
		}
	}
	return tokens, nil
}

func isUnicodeRange(c byte) bool {
	return isDigit(c) || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F' || c == '?' || c == '-'
}

type valueParser struct {
	tokens   []valueToken
	position int
	css      string
	current  *parens
	cache    []*parens
	spaces   string
}

// parens is a function, or the value itself, while the parser is in it.
type parens struct {
	node       *value
	nodes      []*value
	unbalanced int // how many of its parentheses are open. -1: none so far
}

// parseValue reads a value. The error is errValue where Prettier leaves the value as it is,
// and another one where it gives up.
func parseValue(css string) (*value, error) {
	tokens, err := tokenizeValue(css)
	if err != nil {
		return nil, err
	}
	root := &parens{node: &value{kind: valueRoot, text: css}}
	p := valueParser{tokens: tokens, css: css, current: root}
	children := map[*value]*parens{}
	for p.position < len(p.tokens) {
		if err := p.next(children); err != nil {
			return nil, err
		}
	}
	return root.node, groupValues(root, children, root.node)
}

func (p *valueParser) token(i int) *valueToken {
	if i < len(p.tokens) {
		return &p.tokens[i]
	}
	return nil
}

// offset is lineColumnToIndex.
func (p *valueParser) offset(line, column int) int {
	index := 0
	for range line - 1 {
		index += strings.IndexByte(p.css[min(index, len(p.css)):], '\n') + 1
	}
	return index + column
}

func (p *valueParser) add(kind valueKind, text string, t *valueToken) *value {
	return p.append(&value{kind: kind, text: text, line: t.line, index: t.pos, end: p.offset(t.endLine, t.endColumn)})
}

func (p *valueParser) append(v *value) *value {
	v.before, v.hasBefore = p.spaces, true
	p.spaces = ""
	p.current.nodes = append(p.current.nodes, v)
	return v
}

func (p *valueParser) next(functions map[*value]*parens) error {
	t, following := p.token(p.position), p.token(p.position+1)
	last := func() *value {
		if n := len(p.current.nodes); n > 0 {
			return p.current.nodes[n-1]
		}
		return nil
	}
	switch t.kind {
	case 's':
		if following == nil || following.kind == ')' {
			if last() == nil {
				return errValue
			}
		} else {
			p.spaces = t.text
		}
	case ':':
		p.add(colonValue, t.text, t)
	case ',':
		p.add(commaValue, t.text, t)
	case '/':
		text, inline := strings.CutPrefix(strings.NewReplacer("/*", "", "*/", "").Replace(t.text), "//")
		v := p.add(commentValue, text, t)
		v.source, v.inline = t.text, inline
	case '(':
		unbalanced := 1
		for i := p.position + 1; i < len(p.tokens) && unbalanced > 0; i++ {
			switch p.tokens[i].kind {
			case '(':
				unbalanced++
			case ')':
				unbalanced--
			}
		}
		if unbalanced > 0 {
			return errValue
		}
		if f := functions[last()]; f != nil && f.unbalanced < 0 {
			f.unbalanced = 0
			p.current = f
		}
		p.current.unbalanced++
		p.add(parenValue, t.text, t).end = t.pos
	case ')':
		p.add(parenValue, t.text, t).end = t.pos + 1
		p.position++
		if p.position >= len(p.tokens)-1 && p.current.unbalanced == 0 {
			return nil
		}
		p.current.unbalanced--
		if p.current.unbalanced < 0 {
			return errValue
		}
		if p.current.unbalanced == 0 && len(p.cache) > 0 {
			p.current = p.cache[len(p.cache)-1]
			p.cache = p.cache[:len(p.cache)-1]
		}
		return nil
	case 'o':
		if t.text == "+" || t.text == "-" {
			if l := last(); l == nil || l.kind == operatorValue {
				if following == nil {
					return errValue
				}
				if following.kind == 'w' {
					p.word(functions)
					return nil
				}
			}
		}
		p.append(&value{kind: operatorValue, text: t.text, line: t.line, index: t.endLine, end: p.offset(t.line, t.column)})
	case '"':
		p.add(stringValue, t.text[1:len(t.text)-1], t).quote = t.text[:1]
	case 'u':
		p.add(unicodeRangeValue, t.text, t)
	default:
		p.word(functions)
		return nil
	}
	p.position++
	return nil
}

// word is splitWord: a word can be of several tokens, and have an "@" in it.
func (p *valueParser) word(functions map[*value]*parens) {
	word := p.token(p.position).text
	alone := word[0] == '{' || word[0] == '}' || word[0] == '#' && (len(word) == 1 || !isAlphaNum(word[1]))
	for !alone {
		following := p.token(p.position + 1)
		if following == nil || following.kind != 'w' {
			break
		}
		p.position++
		word += following.text
	}
	t, following := p.token(p.position), p.token(p.position+1)
	for start := 0; start < len(word) || start == 0; {
		end := len(word)
		if i := strings.IndexByte(word[min(start+1, len(word)):], '@'); i >= 0 {
			end = start + 1 + i
		}
		text := word[start:end]
		v := &value{text: text, line: t.line, index: t.pos + start, end: p.offset(t.endLine, t.column+end-1)}
		var f *parens
		switch {
		case strings.HasPrefix(text, "@"):
			v.kind, v.text = atWordValue, text[1:]
		case valueNumberRe.MatchString(t.text):
			v.kind, v.unit = numberValue, text[len(valueNumberRe.FindString(text)):]
			v.text = strings.Replace(text, v.unit, "", 1)
		case following != nil && following.kind == '(':
			v.kind = functionValue
			f = &parens{node: v, unbalanced: -1}
			functions[v] = f
			p.cache = append(p.cache, p.current)
		default:
			v.kind = wordValue
			// fixValueWordLoc
			if text != "-" && text != "--" && text[0] == '-' {
				back := 1
				if strings.HasPrefix(text, "--") {
					back = 2
				}
				v.index -= back
				v.end -= back
			}
		}
		p.append(v)
		start = end
	}
	p.position++
}

// groupValues is parseNestedValue for one function, or for the value itself: it puts the
// nodes into groups, those of the functions in it first.
func groupValues(in *parens, functions map[*value]*parens, root *value) error {
	for _, v := range in.nodes {
		if f := functions[v]; f != nil {
			if err := groupValues(f, functions, root); err != nil {
				return err
			}
		}
	}
	paren := &value{kind: parenGroup}
	comma := &value{kind: commaGroup}
	type level struct{ paren, comma *value }
	levels := []level{{paren, comma}}
	for i, v := range in.nodes {
		if v.kind == functionValue && (v.group.open == nil || v.group.close == nil) && (v.text == "selector" || v.text == "url") {
			return errors.New("a function without parentheses")
		}
		if v.kind == functionValue && v.text == "selector" {
			at := v.group.open.index + 1
			v.group.groups = []*value{{kind: selectorValue, selector: parseSelector(root.text[at:v.group.close.index]), index: at, end: v.group.close.index, parent: v.group}}
		}
		if v.kind == functionValue && v.text == "url" && isPlainURL(v.group) {
			text := trim(root.text[v.group.open.index+1 : v.group.close.index])
			v.group.groups = []*value{{kind: textValue, text: text, parent: v.group}}
		}
		top := &levels[len(levels)-1]
		switch {
		case v.kind == parenValue && v.text == "(":
			levels = append(levels, level{&value{kind: parenGroup, open: v}, &value{kind: commaGroup}})
		case v.kind == parenValue:
			if len(top.comma.groups) > 0 {
				top.paren.groups = append(top.paren.groups, top.comma)
			}
			top.paren.close = v
			if len(levels) == 1 {
				return errors.New("Unbalanced parenthesis")
			}
			outer := levels[len(levels)-2].comma
			outer.groups = append(outer.groups, top.paren)
			levels = levels[:len(levels)-1]
		case v.kind == commaValue:
			// One at the end, with a comment behind it
			if i == len(in.nodes)-3 && in.nodes[i+1].kind == commentValue && in.nodes[i+2].kind == parenValue && in.nodes[i+2].text == ")" {
				continue
			}
			top.paren.groups = append(top.paren.groups, top.comma)
			top.comma = &value{kind: commaGroup}
		default:
			top.comma.groups = append(top.comma.groups, v)
		}
	}
	if last := levels[len(levels)-1].comma; len(last.groups) > 0 {
		paren.groups = append(paren.groups, last)
	}
	in.node.group = flatten(paren)
	in.node.group.setParent(in.node)
	return nil
}

// isPlainURL says whether the text in url() is to stay as it is.
func isPlainURL(in *value) bool {
	var list []*value
	for _, v := range in.groups {
		if v.kind == commaGroup {
			list = append(list, v.groups...)
		} else {
			list = append(list, v)
		}
	}
	for i := len(list) - 1; i > 0; i-- {
		if list[i].kind == wordValue && list[i].text == "{" && list[i-1].kind == wordValue && strings.HasSuffix(list[i-1].text, "#") {
			return true
		}
	}
	return !slices.ContainsFunc(list, func(v *value) bool {
		return v.kind == stringValue || v.kind == functionValue && !strings.HasSuffix(v.text, `\`)
	})
}

// flatten is flattenGroups: a group of one is that one.
func flatten(v *value) *value {
	if len(v.groups) == 1 && (v.kind == commaGroup || v.kind == parenGroup && v.open == nil && v.close == nil) {
		return flatten(v.groups[0])
	}
	if v.kind == commaGroup || v.kind == parenGroup {
		for i, g := range v.groups {
			v.groups[i] = flatten(g)
		}
	}
	return v
}

func (v *value) setParent(parent *value) {
	v.parent = parent
	if v.kind == commaGroup || v.kind == parenGroup {
		for _, g := range v.groups {
			g.setParent(v)
		}
		if v.open != nil {
			v.open.parent = v
		}
		if v.close != nil {
			v.close.parent = v
		}
	}
}
