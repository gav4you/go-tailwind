package prettiercss

import (
	"errors"
	"strings"

	"github.com/gav4you/go4wind/internal/lazyregexp"
)

// Port of postcss-selector-parser 2.2.3 (dist/tokenize.js and dist/parser.js), of
// src/language-css/parse/parse-selector.js, and of the parts for selectors of
// printer-postcss.js.

// selector is a node of a selector.
type selector struct {
	kind      selectorKind
	text      string // node.value
	namespace *string
	nodes     []*selector

	// Of an attribute
	name, operator string
	insensitive    bool
}

type selectorKind uint8

const (
	selectorList selectorKind = iota // "root"
	oneSelector
	unknownSelector // what the parser doesn't know, which stays as it is
	commentSelector
	stringSelector
	tagSelector
	idSelector
	classSelector
	attributeSelector
	combinatorSelector
	universalSelector
	pseudoSelector
	nestingSelector
)

var (
	errSelector       = errors.New("the selector has a syntax error")
	quotedRe          = lazyregexp.New(`"[^"]+"|'[^']+'`)
	selectorAtEndRe   = lazyregexp.New(`[ \n\t\r{()'"\\;/]`)
	selectorWordEndRe = lazyregexp.New(`[ \n\t\r()*:;@!&'"+|~>,\[\]\\]|/\*`)
	attributeRe       = lazyregexp.New(`[*~^$|]?=`)
	insensitiveRe     = lazyregexp.New(`[\s\v\x{feff}\pZ]+i[\s\v\x{feff}\pZ]*$`)
)

func parseSelector(css string) *selector {
	// With a comment it would come out as garbage
	if plain := quotedRe.ReplaceAllString(css, ""); strings.Contains(plain, "//") || strings.Contains(plain, "/*") {
		return &selector{kind: unknownSelector, text: trim(css)}
	}
	tokens, err := tokenizeSelector(css)
	if err == nil {
		root := &selector{kind: selectorList, nodes: []*selector{{kind: oneSelector}}}
		p := selectorParser{tokens: tokens, list: root, current: root.nodes[0]}
		for err == nil && p.position < len(p.tokens) {
			before := p.position
			if err = p.next(true); p.position == before && err == nil {
				err = errSelector // postcss-selector-parser would try it for ever
			}
		}
		if err == nil {
			return root
		}
	}
	return &selector{kind: unknownSelector, text: css}
}

type selectorToken struct {
	kind byte // 's' space, 'w' word, '@' at-word, '"' string, '/' comment, '+' combinator, or itself
	text string
}

func tokenizeSelector(css string) ([]selectorToken, error) {
	var tokens []selectorToken
	for pos := 0; pos < len(css); {
		c, end := css[pos], pos+1
		kind := c
		until := func(re *lazyregexp.Regexp) {
			if m := re.FindStringIndex(css[end:]); m != nil {
				end += m[0]
			} else {
				end = len(css)
			}
		}
		switch c {
		case ' ', '\n', '\t', '\r', '\f':
			kind = 's'
			for end < len(css) && isSpace(css[end]) {
				end++
			}
		case '+', '>', '~', '|':
			kind = '+'
			for end < len(css) && strings.IndexByte("+>~|", css[end]) >= 0 {
				end++
			}
		case '*', '&', ',', '[', ']', ':', ';', '(', ')':
		case '\'', '"':
			kind = '"'
			for {
				i := strings.IndexByte(css[end:], c)
				if i < 0 {
					return nil, errSelector
				}
				end += i + 1
				escaped := false
				for before := end - 1; before > 0 && css[before-1] == '\\'; before-- {
					escaped = !escaped
				}
				if !escaped {
					break
				}
			}
		case '@':
			until(selectorAtEndRe)
		case '\\':
			kind = 'w'
			escape := true
			for end < len(css) && css[end] == '\\' {
				end++
				escape = !escape
			}
			if escape && end < len(css) && css[end] != '/' && !isSpace(css[end]) {
				end++
			}
		default:
			if strings.HasPrefix(css[pos:], "/*") {
				kind = '/'
				i := strings.Index(css[pos+2:], "*/")
				if i < 0 {
					return nil, errSelector
				}
				end = pos + 2 + i + 2
				break
			}
			kind = 'w'
			until(selectorWordEndRe)
		}
		tokens = append(tokens, selectorToken{kind, css[pos:end]})
		pos = end
	}
	return tokens, nil
}

type selectorParser struct {
	tokens   []selectorToken
	position int
	list     *selector // what the selector that is being read is in
	current  *selector
}

// kind is the kind of the token at position i, or 0.
func (p *selectorParser) kind(i int) byte {
	if i >= 0 && i < len(p.tokens) {
		return p.tokens[i].kind
	}
	return 0
}

func (p *selectorParser) text(i int) string {
	if i >= 0 && i < len(p.tokens) {
		return p.tokens[i].text
	}
	return ""
}

func (p *selectorParser) add(n *selector, namespace *string) {
	n.namespace = namespace
	p.current.nodes = append(p.current.nodes, n)
}

func (p *selectorParser) last() *selector {
	if n := len(p.current.nodes); n > 0 {
		return p.current.nodes[n-1]
	}
	return nil
}

// next reads what starts at the current token.
func (p *selectorParser) next(outside bool) error {
	kind, text := p.kind(p.position), p.text(p.position)
	switch kind {
	case 's':
		before, after := p.kind(p.position-1), p.kind(p.position+1)
		if p.position == 0 || before == ',' || before == '(' {
			p.position++
		} else if p.position == len(p.tokens)-1 || after == ',' || after == ')' {
			if p.last() == nil {
				return errSelector
			}
			p.position++
		} else {
			return p.combinator()
		}
	case '/':
		p.add(&selector{kind: commentSelector, text: text}, nil)
		p.position++
	case '(':
		return p.parentheses()
	case ')':
		if outside {
			return errSelector
		}
	case '[':
		return p.attribute()
	case ']', ';':
		return errSelector
	case '@', 'w':
		return p.word(nil)
	case ':':
		return p.pseudo()
	case ',':
		if p.position < len(p.tokens)-1 {
			p.current = &selector{kind: oneSelector}
			p.list.nodes = append(p.list.nodes, p.current)
		}
		p.position++
	case '*':
		return p.universal(nil)
	case '&':
		p.add(&selector{kind: nestingSelector, text: text}, nil)
		p.position++
	case '+':
		return p.combinator()
	case '"':
		p.add(&selector{kind: stringSelector, text: text}, nil)
		p.position++
	}
	return nil
}

func (p *selectorParser) attribute() error {
	var text strings.Builder
	p.position++
	for p.position < len(p.tokens) && p.kind(p.position) != ']' {
		text.WriteString(p.text(p.position))
		p.position++
	}
	if p.position == len(p.tokens) {
		return errSelector
	}
	n := &selector{kind: attributeSelector, name: text.String()}
	if m := attributeRe.FindStringIndex(n.name); m != nil {
		n.name, n.operator, n.text = n.name[:m[0]], n.name[m[0]:m[1]], n.name[m[1]:]
	}
	var namespace *string
	if ns, name, ok := strings.Cut(n.name, "|"); ok {
		namespace = &ns
		n.name, _, _ = strings.Cut(name, "|")
	}
	if m := insensitiveRe.FindStringIndex(n.text); m != nil {
		n.text, n.insensitive = n.text[:m[0]], true
	}
	p.add(n, namespace)
	p.position++
	return nil
}

func (p *selectorParser) combinator() error {
	if p.text(p.position) == "|" {
		return p.inNamespace()
	}
	n := &selector{kind: combinatorSelector}
	for kind := p.kind(p.position); kind == 's' || kind == '+'; kind = p.kind(p.position) {
		if p.kind(p.position+1) != '+' && p.kind(p.position-1) != '+' {
			n.text = p.text(p.position)
		}
		p.position++
	}
	p.add(n, nil)
	return nil
}

// inNamespace reads what is behind a "|".
func (p *selectorParser) inNamespace() error {
	namespace := p.text(p.position - 1)
	switch p.kind(p.position + 1) {
	case 'w':
		p.position++
		return p.word(&namespace)
	case '*':
		p.position++
		return p.universal(&namespace)
	}
	return errSelector
}

func (p *selectorParser) universal(namespace *string) error {
	if p.text(p.position+1) == "|" {
		p.position++
		return p.inNamespace()
	}
	p.add(&selector{kind: universalSelector, text: p.text(p.position)}, namespace)
	p.position++
	return nil
}

func (p *selectorParser) parentheses() error {
	last := p.last()
	if last == nil {
		return errSelector
	}
	balanced := 1
	p.position++
	if last.kind != pseudoSelector {
		last.text += "("
		for ; p.position < len(p.tokens) && balanced > 0; p.position++ {
			switch p.kind(p.position) {
			case '(':
				balanced++
			case ')':
				balanced--
			}
			last.text += p.text(p.position)
		}
	} else {
		list, current := p.list, p.current
		p.list, p.current = last, &selector{kind: oneSelector}
		last.nodes = append(last.nodes, p.current)
		for p.position < len(p.tokens) && balanced > 0 {
			switch p.kind(p.position) {
			case '(':
				balanced++
			case ')':
				balanced--
			}
			if balanced == 0 {
				p.position++
			} else if err := p.next(false); err != nil {
				return err
			}
		}
		p.list, p.current = list, current
	}
	if balanced > 0 {
		return errSelector
	}
	return nil
}

func (p *selectorParser) pseudo() error {
	colons := ""
	for p.kind(p.position) == ':' {
		colons += ":"
		p.position++
	}
	if p.kind(p.position) != 'w' {
		return errSelector
	}
	return p.splitWord(nil, colons)
}

func (p *selectorParser) word(namespace *string) error {
	if p.text(p.position+1) == "|" {
		p.position++
		return p.inNamespace()
	}
	return p.splitWord(namespace, "")
}

// splitWord reads a word, which can have classes and IDs in it. Behind colons it starts
// with a pseudo class.
func (p *selectorParser) splitWord(namespace *string, colons string) error {
	word := p.text(p.position)
	for p.kind(p.position+1) == 'w' {
		p.position++
		word += p.text(p.position)
		if strings.HasSuffix(p.text(p.position), `\`) && p.kind(p.position+1) == 's' {
			p.position++
			word += p.text(p.position)
		}
	}
	for start := 0; start < len(word); {
		end := start + 1
		for end < len(word) && word[end] != '.' && (word[end] != '#' || strings.HasPrefix(word[end:], "#{")) {
			end++
		}
		text := word[start:end]
		switch {
		case start == 0 && colons != "":
			p.add(&selector{kind: pseudoSelector, text: colons + text}, nil)
			if end < len(word) && p.kind(p.position+1) == '(' {
				return errSelector
			}
		case text[0] == '.':
			p.add(&selector{kind: classSelector, text: text[1:]}, namespace)
		case text[0] == '#' && !strings.HasPrefix(text, "#{"):
			p.add(&selector{kind: idSelector, text: text[1:]}, namespace)
		default:
			p.add(&selector{kind: tagSelector, text: text}, namespace)
		}
		start = end
	}
	p.position++
	return nil
}

// ---- Printing ----

// printSelector prints a selector, or a list of them.
func (p *printer) printSelector(s *selector, at place) doc {
	switch s.kind {
	case selectorList:
		separator := list{",", hardline}
		if at.inAtRule("extend", "custom-selector", "nest") {
			separator[1] = line
		}
		var name doc = ""
		if at.inAtRule("custom-selector") {
			name = list{at.customSelector, line}
		}
		return group(list{name, join(separator, p.printSelectors(s, at))})
	case oneSelector:
		docs := p.printSelectors(s, at)
		if len(s.nodes) > 2 {
			return group(indent(docs))
		}
		return group(docs)
	}
	return s.text
}

func (p *printer) printSelectors(parent *selector, at place) list {
	docs := make(list, len(parent.nodes))
	for i, s := range parent.nodes {
		if s.kind <= oneSelector {
			docs[i] = p.printSelector(s, at)
			continue
		}
		isLast := i == len(parent.nodes)-1
		namespace := ""
		if s.namespace != nil {
			namespace = trim(*s.namespace) + "|"
		}
		switch s.kind {
		case stringSelector:
			docs[i] = adjustStrings(s.text)
		case tagSelector:
			text := s.text
			if i == 0 || parent.nodes[i-1].kind != nestingSelector {
				if low := strings.ToLower(text); (low == "from" || low == "to") && at.atRule != nil &&
					strings.HasSuffix(strings.ToLower(at.atRule.Name), "keyframes") {
					text = low
				}
				text = adjustNumbers(text)
			}
			docs[i] = namespace + text
		case universalSelector:
			docs[i] = namespace + s.text
		case idSelector:
			docs[i] = "#" + s.text
		case classSelector:
			docs[i] = "." + adjustNumbers(adjustStrings(s.text))
		case attributeSelector:
			docs[i] = printAttribute(s, namespace)
		case combinatorSelector:
			switch s.text {
			case "+", ">", "~", ">>>":
				var before doc = line
				if parent.kind == oneSelector && i == 0 {
					before = ""
				}
				after := " "
				if isLast {
					after = ""
				}
				docs[i] = list{before, s.text, after}
			default:
				var before doc = ""
				if strings.HasPrefix(trimLeft(s.text), "(") {
					before = line
				}
				var text doc = adjustNumbers(adjustStrings(trim(s.text)))
				if text == "" {
					text = line
				}
				docs[i] = list{before, text}
			}
		case pseudoSelector:
			docs[i] = lower(s.text)
			if len(s.nodes) > 0 {
				docs[i] = list{docs[i], group(list{"(", indent(list{softline, join(list{",", line}, p.printSelectors(s, at))}), softline, ")"})}
			}
		default:
			docs[i] = s.text
		}
	}
	return docs
}

func printAttribute(s *selector, namespace string) doc {
	parts := list{"[" + namespace + trim(s.name) + s.operator}
	if s.text != "" {
		value := quoteAttributeValue(adjustStrings(trim(s.text)))
		var lines list
		for text := range strings.SplitSeq(value, "\n") {
			lines = append(lines, text)
		}
		parts = append(parts, join(literalline, lines)...)
	}
	if s.insensitive {
		parts = append(parts, " i")
	}
	return append(parts, "]")
}
